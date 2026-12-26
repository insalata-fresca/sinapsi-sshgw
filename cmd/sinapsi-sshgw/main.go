package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshgw"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		r, err := rules.Load()
		if err != nil {
			return err
		}
		fmt.Printf("sinapsi-sshgw %s commit=%s rules_sha256=%s\n", version, commit, r.ID())
		return nil
	}
	addr, err := listenAddress()
	if err != nil {
		return err
	}
	check := len(os.Args) == 2 && os.Args[1] == "check"
	if len(os.Args) > 1 && !check {
		if len(os.Args) != 2 || os.Args[1] != "healthcheck" {
			return errors.New("usage: sinapsi-sshgw [check|healthcheck|version]")
		}
		return healthcheck(addr)
	}

	if err := config.CheckEnvironment(os.Environ()); err != nil {
		return err
	}
	var problems []error
	if sshgw.ShadowFromEnvironment() {
		problems = append(problems, errors.New(sshgw.NoShadow))
	}
	decider, err := core.FromEnvironment()
	if err != nil {
		problems = append(problems, err)
	} else {
		defer decider.Close()
		h := decider.Health()
		switch {
		case h == nil:
			fmt.Println("decision core: built-in Go")
		case h.Compare:
			fmt.Printf("decision core: Go and external %s %s compared\n", h.Name, h.Version)
		default:
			fmt.Printf("decision core: external %s %s decides alone\n", h.Name, h.Version)
		}
	}
	r, err := rules.Load()
	if err != nil {
		problems = append(problems, err)
	} else {
		for _, source := range r.Sources {
			fmt.Fprintln(os.Stdout, "rules", source)
		}
		fmt.Fprintln(os.Stdout, "tableId", r.ID())
	}
	opts, err := config.FromEnvironment()
	if err != nil {
		problems = append(problems, err)
	}
	reg, err := registry.LoadOffline(opts.ServerRegistryPath, os.Getenv("SSHGW_SITE_FILE"))
	if err != nil {
		problems = append(problems, err)
	}
	publisher, err := sshgw.PublisherFromEnvironment()
	if err != nil {
		problems = append(problems, err)
	}
	upload, err := config.UploadFromEnvironment()
	if err != nil {
		problems = append(problems, err)
	}
	if len(problems) > 0 {
		return errors.Join(problems...)
	}
	client, err := sshclient.New(opts)
	if err != nil {
		return err
	}
	tools, err := sshgw.Start(reg, client, opts, decider, r, publisher, os.Stdout)
	if err != nil {
		return err
	}
	var data *http.Server
	if upload.Address != "" {
		handler, err := tools.EnableUploads(upload, publisher)
		if err != nil {
			return err
		}
		timeout := time.Duration(opts.CommandTimeoutMs) * time.Millisecond
		data = &http.Server{Handler: handler, TLSConfig: upload.TLS, ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout: timeout, WriteTimeout: timeout + 10*time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	}

	if check {
		return nil
	}
	if err := reg.Resolve(); err != nil {
		return err
	}
	server := &http.Server{
		Handler:           sshgw.Handler(tools),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		// Cover the body read, slot wait, and read_file's two separately
		// timed SSH operations, including their connection handshakes.
		WriteTimeout: 37 * time.Minute,
		IdleTimeout:  120 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if publisher != nil {
		publishCtx, cancel := context.WithCancel(context.Background())
		defer cancel()
		publishDone := make(chan struct{})
		go func() {
			defer close(publishDone)
			publisher.Run(publishCtx)
		}()
		defer func() {
			publisher.StopAccepting()
			timer := time.NewTimer(2 * time.Second)
			defer timer.Stop()
			select {
			case <-publishDone:
			case <-timer.C:
				cancel()
				publisher.DiscardPending()
			}
		}()
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer listener.Close()
	names := tools.CoreNames()
	extra := ""
	if health := decider.Health(); health != nil {
		if !health.Compare {
			log.Printf("decision core %s decides alone for table, decide, file, upload, parent", health.Name)
		}
		extra = fmt.Sprintf(" external=%+v", *health)
	}
	log.Printf("listening on %s rules_sha256=%s cores=%v%s", listener.Addr(), r.ID(), names, extra)
	servers := []*http.Server{server}
	results := make(chan error, 2)
	if data != nil {
		dl, err := net.Listen("tcp", upload.Address)
		if err != nil {
			return err
		}
		defer dl.Close()
		servers = append(servers, data)
		go func() {
			if data.TLSConfig != nil {
				results <- data.ServeTLS(dl, "", "")
			} else {
				results <- data.Serve(dl)
			}
		}()
	}
	go func() { results <- server.Serve(listener) }()
	select {
	case <-ctx.Done():
	case err = <-results:
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, s := range servers {
		if s.Shutdown(shutdown) != nil {
			_ = s.Close()
		}
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

func listenAddress() (string, error) {
	host, port := os.Getenv("SSHGW_MCP_HOST"), os.Getenv("SSHGW_MCP_PORT")
	if host == "" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = "9204"
	}
	n, err := strconv.Atoi(strings.Trim(port, " \t\r\n\v\f"))
	if err != nil || n < 1 || n > 65535 {
		return "", errors.New("invalid SSHGW_MCP_PORT")
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	if !validBindHost(host) {
		return "", errors.New("invalid SSHGW_MCP_HOST")
	}
	if addr := os.Getenv("LISTEN_ADDR"); addr != "" {
		h, p, err := net.SplitHostPort(addr)
		number, parseErr := strconv.Atoi(p)
		if err != nil || parseErr != nil || number < 0 || number > 65535 || !validBindHost(h) {
			return "", errors.New("invalid LISTEN_ADDR")
		}
		return addr, nil
	}
	return net.JoinHostPort(host, strconv.Itoa(n)), nil
}

func validBindHost(host string) bool {
	return !strings.ContainsAny(host, "/?#@[]") && !strings.ContainsFunc(host, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	})
}

func healthcheck(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return errors.New("invalid health check address")
	}
	if host == "" || host == "0.0.0.0" {
		host = "127.0.0.1"
	} else if host == "::" {
		host = "::1"
	}
	client := http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{}}
	response, err := client.Get("http://" + net.JoinHostPort(host, port) + "/healthz")
	if err != nil {
		return errors.New("health probe failed")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("health probe returned a non-200 status")
	}
	return nil
}
