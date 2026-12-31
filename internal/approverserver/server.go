package approverserver

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approverapi"
)

type Config struct {
	Database, Origin, TokenFile, OperatorFile               string
	SlackWebhookFile, TelegramTokenFile, TelegramChatIDFile string
}

type Server struct {
	ledger           *ledger
	notices          *notifications
	api              approverapi.Handler
	host, cookieName string
	secure           bool
	operator         [32]byte
	mu               sync.Mutex
	current          session
}

func New(cfg Config) (*Server, error) {
	return newServer(cfg, time.Now)
}

func newServer(cfg Config, now func() time.Time) (*Server, error) {
	origin := strings.TrimSuffix(cfg.Origin, "/")
	u, err := url.Parse(origin)
	if cfg.Database == "" {
		return nil, errors.New("provide a ledger path")
	}
	if err != nil || !approver.ValidURL(origin+"/approvals/"+strings.Repeat("0", 64)) ||
		u.Path != "" || strings.ContainsAny(origin, "?#") || u.Host == "" {
		return nil, errors.New("use an HTTPS origin or HTTP with a literal loopback address")
	}
	for _, path := range []string{cfg.TokenFile, cfg.OperatorFile} {
		info, err := os.Stat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
			return nil, errors.New("provide two private credential files")
		}
	}
	token, err := approver.ReadToken(cfg.TokenFile)
	if err != nil {
		return nil, err
	}
	operator, err := approver.ReadToken(cfg.OperatorFile)
	if err != nil || token == operator {
		return nil, errors.New("use a separate operator credential in token file format")
	}
	destinations, err := readDestinations(cfg, u.Scheme == "https", token, operator)
	if err != nil {
		return nil, err
	}
	l, err := openLedger(cfg.Database, origin, now)
	if err != nil {
		return nil, errors.New("cannot open ledger in private directory")
	}
	s := &Server{ledger: l, api: approverapi.Handler{Store: l, Token: token}, host: u.Host,
		secure: u.Scheme == "https", cookieName: "sshgw_session", operator: sha256.Sum256([]byte(operator))}
	if s.secure {
		s.cookieName = "__Host-sshgw_session"
	}
	if len(destinations) != 0 {
		s.notices = startNotifications(destinations, now)
		l.notify = s.notices.enqueue
	}
	return s, nil
}

func (s *Server) Close() error {
	if s.notices != nil {
		s.notices.cancel()
		s.notices.workers.Wait()
	}
	return s.ledger.db.Close()
}

// Prune removes old command text, retaining receipts for late Finish calls.
func (s *Server) Prune() error { return s.ledger.prune() }

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
	switch {
	case r.URL.Path == "/healthz" && r.Method == "GET":
		var present bool
		if err := s.ledger.db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM approvals)").Scan(&present); err != nil {
			w.WriteHeader(503)
			return
		}
		w.WriteHeader(200)
	case r.URL.Path == "/" || r.URL.Path == "/style.css" || strings.HasPrefix(r.URL.Path, "/approvals/"):
		s.web(w, r)
	default:
		s.api.ServeHTTP(w, r)
	}
}
