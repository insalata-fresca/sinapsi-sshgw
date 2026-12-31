package approverserver

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approvertest"
)

const (
	fakeHook = "https://hooks.slack.com/services/Tfixture/Bfixture/synthetic"
	fakeBot  = "12345:synthetic_fixture"
)

func noticeFile(t *testing.T, value string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture")
	if err := os.WriteFile(path, []byte(value+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNotificationConfig(t *testing.T) {
	f := setup(t)
	if f.app.notices != nil || f.app.ledger.notify != nil {
		t.Fatal("notifications enabled by default")
	}
	hook, token, chat := noticeFile(t, fakeHook), noticeFile(t, fakeBot), noticeFile(t, "-123")
	public := noticeFile(t, fakeHook)
	if err := os.Chmod(public, 0644); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []Config{
		{SlackWebhookFile: hook, Origin: f.cfg.Origin},
		{SlackWebhookFile: public},
		{SlackWebhookFile: fakeHook},
		{SlackWebhookFile: noticeFile(t, "https://example.test/services/T/B/synthetic")},
		{SlackWebhookFile: noticeFile(t, fakeHook+"?query")},
		{SlackWebhookFile: noticeFile(t, fakeHook+machine)},
		{SlackWebhookFile: hook, Origin: "https://" + operator + ".example.test"},
		{TelegramTokenFile: token},
		{TelegramChatIDFile: chat},
		{TelegramTokenFile: token, TelegramChatIDFile: noticeFile(t, "not numeric")},
		{TelegramTokenFile: noticeFile(t, fakeBot+"/path"), TelegramChatIDFile: chat},
		{TelegramTokenFile: noticeFile(t, "123:"+operator), TelegramChatIDFile: chat},
	} {
		cfg.Database, cfg.TokenFile, cfg.OperatorFile = f.cfg.Database, f.cfg.TokenFile, f.cfg.OperatorFile
		if cfg.Origin == "" {
			cfg.Origin = "https://review.example.test"
		}
		s, err := New(cfg)
		if err == nil {
			s.Close()
			t.Fatal("invalid notification configuration accepted")
		}
		for _, sensitive := range []string{"synthetic", machine, operator, "fixture", "https://"} {
			if strings.Contains(err.Error(), sensitive) {
				t.Fatal("configuration error disclosed input")
			}
		}
	}
	for _, cfg := range []Config{{SlackWebhookFile: hook}, {TelegramTokenFile: token, TelegramChatIDFile: chat}} {
		ds, err := readDestinations(cfg, true, machine, operator)
		if err != nil || len(ds) != 1 {
			t.Fatal("single connector", err)
		}
	}
}

// Both provider names terminate on one local TLS fixture. Never resolve them,
// even if production code constructs an unexpected destination.
func loopbackProviders(t *testing.T, client *http.Client, handler http.HandlerFunc) {
	t.Helper()
	fake := httptest.NewTLSServer(handler)
	t.Cleanup(fake.Close)
	dialer := &tls.Dialer{Config: fake.Client().Transport.(*http.Transport).TLSClientConfig}
	tr := client.Transport.(*http.Transport)
	if tr.Proxy != nil {
		t.Fatal("unexpected proxy")
	}
	tr.DialTLSContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dialer.DialContext(ctx, network, fake.Listener.Addr().String())
	}
	tr.DialContext = func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("unexpected non-TLS dial")
	}
}

func TestNotificationDelivery(t *testing.T) {
	f := setup(t)
	// Align fixture deadlines with the HTTP client's wall clock.
	f.clock.Store(time.Now().Unix())
	for i := range f.proposals {
		p := &f.proposals[i]
		p.ValidUntil = f.clock.Load() + int64(i+1)*120
		p.RequestDigest, _ = approver.RequestDigest(*p)
	}
	ui := httptest.NewUnstartedServer(nil)
	cfg := f.cfg
	cfg.Origin = "https://" + ui.Listener.Addr().String()
	cfg.SlackWebhookFile = noticeFile(t, fakeHook)
	cfg.TelegramTokenFile = noticeFile(t, fakeBot)
	cfg.TelegramChatIDFile = noticeFile(t, "-123")
	s, err := newServer(cfg, f.now)
	if err != nil {
		t.Fatal(err)
	}
	ui.Config.Handler = s
	ui.StartTLS()
	t.Cleanup(ui.Close)
	browser := approvertest.NewBrowser(ui.URL)
	browser.Client.Transport = ui.Client().Transport
	api := httptest.NewServer(s)
	t.Cleanup(api.Close)
	client, err := approver.NewHTTP(api.URL, cfg.TokenFile)
	if err != nil {
		t.Fatal(err)
	}

	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(old) })
	slack, telegram := make(chan string, 8), make(chan string, 8)
	release := make(chan struct{})
	loopbackProviders(t, s.notices.client, func(w http.ResponseWriter, r *http.Request) {
		b, err := io.ReadAll(r.Body)
		if err != nil || r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" ||
			r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Error("unexpected notification request")
		}
		switch "https://" + r.Host + r.RequestURI {
		case fakeHook:
			slack <- string(b)
			select {
			case <-release:
			case <-r.Context().Done():
				return
			}
			w.Header().Set("Location", "/redirect")
			w.WriteHeader(307)
		case "https://api.telegram.org/bot" + fakeBot + "/sendMessage":
			telegram <- string(b)
			http.Error(w, "synthetic provider detail", 503)
		default:
			t.Error("unexpected destination or redirect")
		}
	})
	t.Cleanup(func() { s.Close() })
	receive := func(ch chan string) string {
		t.Helper()
		select {
		case body := <-ch:
			return body
		case <-time.After(3 * time.Second):
			t.Fatal("missing notification")
			return ""
		}
	}

	p := f.proposals[0]
	open := func(p approver.Proposal) string {
		t.Helper()
		opened, err := client.Open(t.Context(), p)
		if err != nil || opened.ApprovalURL != ui.URL+"/approvals/"+opened.ApprovalID {
			t.Fatal("unexpected Open result", err)
		}
		return opened.ApprovalURL
	}
	check := func(ch chan string, link string) {
		t.Helper()
		text := `"text":"A request is awaiting review.\n` + link + `"`
		want := `{` + text + `,"unfurl_links":false,"unfurl_media":false}`
		if ch == telegram {
			want = `{"chat_id":-123,"link_preview_options":{"is_disabled":true},` + text + `}`
		}
		if receive(ch) != want {
			t.Fatal("incorrect or duplicate notification body")
		}
	}
	link := open(p)
	check(slack, link)
	check(telegram, link)
	_, err = client.Open(t.Context(), p)
	refusal(t, err, "duplicate_proposal")

	// A slow provider and a failed one cannot block or decide the request.
	path := strings.TrimPrefix(link, ui.URL)
	id := strings.TrimPrefix(path, "/approvals/")
	if page := browser.Page(t, path, nil, 200); !strings.Contains(page, "Sign in") || strings.Contains(page, p.Server) {
		t.Fatal("preview bypassed login")
	}
	_, err = client.Lookup(t.Context(), id, 0, p.Caller)
	refusal(t, err, approver.Pending)
	browser.Page(t, path, url.Values{"credential": {operator}}, 303)
	form := approvertest.DecisionForm(t, browser.Page(t, path, nil, 200), "approved")
	browser.Page(t, path, form, 303)
	if _, err := client.Lookup(t.Context(), id, 0, p.Caller); err != nil {
		t.Fatal(err)
	}

	// Queue another link behind the stalled Slack POST. Only Telegram
	// should see it before expiry. A fresh Open fences both FIFO queues.
	short := p
	short.ProposalID = strings.Repeat("e", 32)
	short.RequestDigest, _ = approver.RequestDigest(short)
	check(telegram, open(short))
	f.clock.Store(short.ValidUntil)
	close(release)
	last := open(f.proposals[1])
	check(slack, last)
	check(telegram, last)
	s.Close()
	if len(slack)+len(telegram) != 0 || !strings.Contains(logs.String(), "notification failed") ||
		strings.Contains(logs.String(), "synthetic") || strings.Contains(logs.String(), link) {
		t.Fatal("unexpected repeat or unsafe failure log")
	}
}

func TestNotificationCommitBoundary(t *testing.T) {
	f := setup(t)
	calls := 0
	p := f.proposals[0]
	f.app.ledger.notify = func(link string, expiry int64) {
		calls++
		id := strings.TrimPrefix(link, f.cfg.Origin+"/approvals/")
		_, err := f.client.Lookup(t.Context(), id, 0, p.Caller)
		refusal(t, err, approver.Pending)
		if expiry != p.ValidUntil {
			t.Fatal("incorrect expiry")
		}
	}
	// Force a step insert to fail inside the transaction.
	bad := p
	bad.Steps = append(bad.Steps, bad.Steps[0])
	if _, err := f.app.ledger.Open(bad); err == nil || calls != 0 {
		t.Fatal("notification on rollback")
	}
	if _, err := f.app.ledger.Open(p); err != nil || calls != 1 {
		t.Fatal("missing post-commit notification", err)
	}
	if _, err := f.app.ledger.Open(p); err == nil || calls != 1 {
		t.Fatal("duplicate notification")
	}
}

func TestNotificationProviderReplies(t *testing.T) {
	client := notificationClient()
	replies := make(chan string, 1)
	loopbackProviders(t, client, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		io.WriteString(w, <-replies)
	})
	slack := destination{endpoint: fakeHook}
	telegram := destination{endpoint: "https://api.telegram.org/bot" + fakeBot + "/sendMessage", chatID: -123}
	for _, tc := range []struct {
		d     destination
		reply string
		want  bool
	}{
		{slack, "ok", true},
		{slack, "invalid_payload", false},
		{telegram, `{"ok":true,"result":{}}`, true},
		{telegram, `{"ok":false}`, false},
	} {
		replies <- tc.reply
		if tc.d.send(t.Context(), client, notice{"https://review.example.test/", time.Now().Add(time.Minute)}) != tc.want {
			t.Fatal("incorrect provider outcome")
		}
	}
}

func TestNotificationInFlightExpiry(t *testing.T) {
	client := notificationClient()
	d := destination{endpoint: fakeHook}
	started := make(chan struct{})
	loopbackProviders(t, client, func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(4 * time.Second):
			t.Error("provider request remained active")
		}
	})
	expiry := time.Now().Add(500 * time.Millisecond)
	if d.send(t.Context(), client, notice{"https://review.example.test/", expiry}) {
		t.Fatal("unexpected success")
	}
	select {
	case <-started:
	default:
		t.Fatal("request never reached local provider")
	}
	if time.Now().Before(expiry) || time.Since(expiry) > time.Second {
		t.Fatal("request did not end at expiry")
	}
}
