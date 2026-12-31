//go:build linux

// Command sandbox is the entry point of the disposable demo container that
// scripts/sandbox.sh builds. It creates throwaway keys and tokens, starts
// OpenSSH, the gateway and the approver under separate accounts on loopback,
// then drives them as an MCP client. Nothing outlives the container.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

const (
	gatewayBin  = "/usr/local/bin/sinapsi-sshgw"
	approverBin = "/usr/local/bin/sshgw-approver"
	sshdBin     = "/usr/sbin/sshd.pam"

	testLimit   = 3 * time.Minute
	guidedLimit = time.Hour
)

func main() {
	test := flag.Bool("test", false, "decide through the web forms without a person, then exit")
	mcpPort := flag.Int("mcp-port", 9204, "loopback port of the gateway")
	webPort := flag.Int("web-port", 9214, "loopback port of the approver")
	shell := flag.String("shell", "", "host command that runs a program in a container, for hints")
	flag.Parse()
	// The setup writes to fixed paths and changes owners. Only a container
	// that exists for this purpose has this program as its first process.
	if os.Getpid() != 1 {
		fmt.Fprintln(os.Stderr, "run scripts/sandbox.sh, this program only runs inside its container")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s := &sandbox{
		test:   *test,
		shell:  *shell,
		mcpURL: fmt.Sprintf("http://127.0.0.1:%d", *mcpPort),
		webURL: fmt.Sprintf("http://127.0.0.1:%d", *webPort),
		http:   &http.Client{Timeout: 30 * time.Second},
	}
	if s.shell != "" {
		// Both engines set the host name to the start of the container ID.
		if name, err := os.Hostname(); err == nil {
			s.shell += " " + name
		}
	}
	err := s.run(ctx, *mcpPort, *webPort)
	switch {
	case ctx.Err() != nil && (err == nil || errors.Is(err, context.Canceled)):
		fmt.Println("\nStopped.")
		if !s.finished {
			os.Exit(130)
		}
	case err != nil:
		fmt.Fprintln(os.Stderr, "\nFAIL:", err)
		s.printLogs(os.Stderr)
		os.Exit(1)
	}
}

type sandbox struct {
	test           bool
	finished       bool
	shell          string
	mcpURL, webURL string
	http           *http.Client
	fixture        fixture
	children       []*child
}

func (s *sandbox) run(ctx context.Context, mcpPort, webPort int) error {
	limit := guidedLimit
	if s.test {
		limit = testLimit
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()

	var err error
	if s.fixture, err = prepare(); err != nil {
		return fmt.Errorf("prepare fixtures: %w", err)
	}
	defer s.stopChildren()
	if err := s.startAll(ctx, mcpPort, webPort); err != nil {
		return err
	}
	if !s.test {
		for _, port := range []int{mcpPort, webPort} {
			if err := relay(port); err != nil {
				return fmt.Errorf("relay: %w", err)
			}
		}
	}
	if err := s.walk(ctx); err != nil {
		return err
	}
	s.finished = true
	if s.test {
		// A clean stop is part of the check. It flushes the audit file.
		return s.stopChildren()
	}
	s.printClientSettings()
	<-ctx.Done()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		fmt.Println("\nThe sandbox stops by itself after", guidedLimit)
	}
	return nil
}

func (s *sandbox) startAll(ctx context.Context, mcpPort, webPort int) error {
	gatewayEnv := []string{
		fmt.Sprintf("LISTEN_ADDR=127.0.0.1:%d", mcpPort),
		"SSHGW_CONFIG_FILE=" + gatewayDir + "/servers.json",
		"SSHGW_SITE_FILE=" + gatewayDir + "/site.json",
		"SSHGW_REQUIRE_HOST_KEY_PIN=true",
		"SSHGW_CORE=go",
		"SSHGW_AUTHZ_MODE=enforce",
		"SSHGW_CLIENT_TOKEN_FILE=" + gatewayDir + "/client-token",
		"SSHGW_AUDIT_FILE=" + auditFile,
		"SSHGW_APPROVER=http",
		"SSHGW_APPROVER_URL=" + s.webURL,
		"SSHGW_APPROVER_TOKEN_FILE=" + gatewayDir + "/approver-token",
	}
	if err := s.start("sshd", nil, nil, sshdBin, "-D", "-e", "-f", sshDir+"/sshd_config"); err != nil {
		return err
	}
	if err := s.start("approver", &s.fixture.approver, nil, approverBin,
		"-listen", fmt.Sprintf("127.0.0.1:%d", webPort), "-origin", s.webURL,
		"-db", approverDir+"/ledger.sqlite", "-token-file", approverDir+"/gateway-token",
		"-operator-file", approverDir+"/operator"); err != nil {
		return err
	}
	if err := waitFor(ctx, "OpenSSH", func() error {
		conn, err := net.DialTimeout("tcp", sshAddr, time.Second)
		if err != nil {
			return err
		}
		return conn.Close()
	}); err != nil {
		return err
	}
	// The same preflight an operator runs: settings, pin, key and SSH login.
	doctor := command(ctx, &s.fixture.gateway, gatewayEnv, gatewayBin, "doctor", "--ssh", serverName)
	if out, err := doctor.CombinedOutput(); err != nil {
		return fmt.Errorf("doctor: %w\n%s", err, out)
	}
	if err := s.start("gateway", &s.fixture.gateway, gatewayEnv, gatewayBin); err != nil {
		return err
	}
	for name, url := range map[string]string{"gateway": s.mcpURL, "approver": s.webURL} {
		if err := waitFor(ctx, name, func() error {
			res, err := s.http.Get(url + "/healthz")
			if err != nil {
				return err
			}
			defer res.Body.Close()
			if res.StatusCode != http.StatusOK {
				return errors.New(res.Status)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

type child struct {
	name string
	cmd  *exec.Cmd
}

// command runs with an explicit environment and, except for sshd, without
// root. Its own process group keeps a terminal interrupt with this program.
func command(ctx context.Context, as *account, env []string, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = "/"
	cmd.Env = append([]string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin"}, env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if as != nil {
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(as.uid), Gid: uint32(as.gid)}
	}
	return cmd
}

func (s *sandbox) start(name string, as *account, env []string, binary string, args ...string) error {
	log, err := os.OpenFile(logFile(name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := command(context.Background(), as, env, binary, args...)
	cmd.Stdout, cmd.Stderr = log, log
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", name, err)
	}
	s.children = append(s.children, &child{name, cmd})
	return nil
}

// stopChildren stops in reverse order, so the gateway goes before what it uses.
func (s *sandbox) stopChildren() error {
	var problems []error
	for i := len(s.children) - 1; i >= 0; i-- {
		c := s.children[i]
		_ = c.cmd.Process.Signal(syscall.SIGTERM)
		kill := time.AfterFunc(25*time.Second, func() { _ = c.cmd.Process.Kill() })
		err := c.cmd.Wait()
		kill.Stop()
		// sshd exits with a status of its own after SIGTERM.
		if err != nil && c.name != "sshd" {
			problems = append(problems, fmt.Errorf("stop %s: %w", c.name, err))
		}
	}
	s.children = nil
	return errors.Join(problems...)
}

func (s *sandbox) printLogs(out io.Writer) {
	for _, name := range []string{"sshd", "approver", "gateway"} {
		data, err := os.ReadFile(logFile(name))
		if err != nil || len(data) == 0 {
			continue
		}
		lines := strings.Split(strings.TrimSpace(string(data)), "\n")
		fmt.Fprintf(out, "--- %s log, last lines\n%s\n", name, strings.Join(lines[max(0, len(lines)-15):], "\n"))
	}
}

func waitFor(ctx context.Context, what string, ready func() error) error {
	deadline := time.Now().Add(20 * time.Second)
	for {
		err := ready()
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s did not start: %w", what, err)
		}
		if err := sleep(ctx, 100*time.Millisecond); err != nil {
			return err
		}
	}
}

func sleep(ctx context.Context, d time.Duration) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(d):
		return nil
	}
}

// relay forwards the container's own address to loopback. Both services accept
// only loopback listeners, and a published port arrives on the container
// address. scripts/sandbox.sh publishes the ports on 127.0.0.1 of the host.
func relay(port int) error {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return err
	}
	for _, addr := range addrs {
		ip, ok := addr.(*net.IPNet)
		if !ok || ip.IP.IsLoopback() || ip.IP.To4() == nil {
			continue
		}
		l, err := net.Listen("tcp", net.JoinHostPort(ip.IP.String(), fmt.Sprint(port)))
		if err != nil {
			return err
		}
		go func() {
			for {
				conn, err := l.Accept()
				if err != nil {
					return
				}
				go forward(conn, port)
			}
		}()
	}
	return nil
}

func forward(in net.Conn, port int) {
	defer in.Close()
	out, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return
	}
	defer out.Close()
	done := make(chan struct{}, 2)
	pipe := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		if tcp, ok := dst.(*net.TCPConn); ok {
			_ = tcp.CloseWrite()
		}
		done <- struct{}{}
	}
	go pipe(out, in)
	go pipe(in, out)
	<-done
	<-done
}
