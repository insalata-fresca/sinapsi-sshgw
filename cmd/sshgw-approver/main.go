// Command sshgw-approver serves the machine API and the operator inbox on loopback.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approverserver"
)

var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "version" {
		fmt.Printf("sshgw-approver %s commit=%s\n", version, commit)
		return
	}
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	var cfg approverserver.Config
	listen := flag.String("listen", "127.0.0.1:9214", "literal loopback address and port")
	flag.StringVar(&cfg.Database, "db", "", "SQLite file in a private directory")
	flag.StringVar(&cfg.Origin, "origin", "", "operator origin for links and POST checks")
	flag.StringVar(&cfg.TokenFile, "token-file", "", "gateway bearer file")
	flag.StringVar(&cfg.OperatorFile, "operator-file", "", "operator credential file")
	flag.StringVar(&cfg.SlackWebhookFile, "slack-webhook-file", "", "optional Slack incoming webhook file")
	flag.StringVar(&cfg.TelegramTokenFile, "telegram-token-file", "", "optional Telegram bot token file (requires chat ID file)")
	flag.StringVar(&cfg.TelegramChatIDFile, "telegram-chat-id-file", "", "Telegram numeric chat ID file (requires bot token file)")
	flag.Parse()
	addr, err := netip.ParseAddrPort(*listen)
	if flag.NArg() != 0 || err != nil || !addr.Addr().IsLoopback() || addr.Port() == 0 || cfg.Database == "" {
		return errors.New("provide a loopback listener and database path, see -help")
	}
	app, err := approverserver.New(cfg)
	if err != nil {
		return err
	}
	defer app.Close()
	server := &http.Server{Addr: addr.String(), Handler: app, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 30 * time.Second,
		MaxHeaderBytes: 16 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-ctx.Done():
			deadline, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			return server.Shutdown(deadline)
		case <-ticker.C:
			if app.Prune() != nil {
				log.Print("command retention sweep failed")
			}
		}
	}
}
