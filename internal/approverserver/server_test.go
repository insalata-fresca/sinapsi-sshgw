package approverserver

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approvertest"
)

const (
	machine  = "fixture-machine-token"
	operator = "fixture-operator-token"
)

type fixture struct {
	cfg       Config
	clock     atomic.Int64
	app       *Server
	web       *approvertest.Browser
	client    *approver.HTTP
	proposals []approver.Proposal
}

func setup(t *testing.T) *fixture {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	listener := httptest.NewUnstartedServer(nil)
	f := &fixture{cfg: Config{Origin: "http://" + listener.Listener.Addr().String(), Database: filepath.Join(dir, "test.sqlite"),
		TokenFile: filepath.Join(dir, "machine"), OperatorFile: filepath.Join(dir, "operator")}}
	for path, secret := range map[string]string{f.cfg.TokenFile: machine, f.cfg.OperatorFile: operator} {
		if err := os.WriteFile(path, []byte(secret), 0600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := os.ReadFile("../approver/testdata/digests-v2.json")
	if err != nil {
		t.Fatal(err)
	}
	var data struct {
		Now     int64
		Vectors []struct{ Proposal approver.Proposal }
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	f.clock.Store(data.Now)
	for _, v := range data.Vectors {
		f.proposals = append(f.proposals, v.Proposal)
	}
	f.app, err = newServer(f.cfg, f.now)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.app.Close() })
	listener.Config.Handler = f.app
	listener.Start()
	t.Cleanup(listener.Close)
	f.client, err = approver.NewHTTP(listener.URL, f.cfg.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	f.web = approvertest.NewBrowser(listener.URL)
	return f
}

func (f *fixture) now() time.Time { return time.Unix(f.clock.Load(), 0) }
func (f *fixture) login(t *testing.T) {
	t.Helper()
	f.web.Page(t, "/", url.Values{"credential": {operator}}, 303)
}
func (f *fixture) open(t *testing.T, p approver.Proposal) string {
	t.Helper()
	opened, err := f.client.Open(t.Context(), p)
	if err != nil || opened.ProposalID != p.ProposalID || opened.RequestDigest != p.RequestDigest ||
		opened.ApprovalURL != f.cfg.Origin+"/approvals/"+opened.ApprovalID {
		t.Fatal("bad Open answer", err)
	}
	return opened.ApprovalID
}
func (f *fixture) approve(t *testing.T, p approver.Proposal) string {
	t.Helper()
	id := f.open(t, p)
	path := "/approvals/" + id
	form := approvertest.DecisionForm(t, f.web.Page(t, path, nil, 200), "approved")
	f.web.Page(t, path, form, 303)
	return id
}
func refusal(t *testing.T, err error, want approver.Refusal) {
	t.Helper()
	if !errors.Is(err, want) {
		t.Fatalf("got %v, want %v", err, want)
	}
}

func TestPersistentVectors(t *testing.T) {
	f := setup(t)
	f.login(t)
	ctx := t.Context()
	for _, p := range f.proposals {
		id := f.approve(t, p)
		_, err := f.client.Open(ctx, p)
		refusal(t, err, "duplicate_proposal")
		_, err = f.client.Lookup(ctx, id, 0, p.Caller+" ")
		refusal(t, err, approver.NotFound)
		for _, step := range p.Steps {
			g, err := f.client.Lookup(ctx, id, step.Index, p.Caller)
			if err != nil || g != (approver.Grant{LookupRequest: approver.LookupRequest{ApprovalID: id, Step: step.Index, Caller: p.Caller},
				ProposalID: p.ProposalID, RequestDigest: p.RequestDigest, StepDigest: step.StepDigest, ValidUntil: p.ValidUntil}) {
				t.Fatal("incorrect grant", err)
			}
			wrong := g
			wrong.ValidUntil++
			_, err = f.client.Use(ctx, wrong, "changed")
			refusal(t, err, "approval_mismatch")
			r, err := f.client.Use(ctx, g, "evt")
			if err != nil || r.ApprovalID != id || r.Step != step.Index || r.EventID != "evt" || !approver.ValidID(r.ReceiptID) {
				t.Fatal("receipt", err)
			}
			_, err = f.client.Use(ctx, g, "evt")
			refusal(t, err, approver.StepUsed)
			bad := r
			bad.EventID = "other"
			refusal(t, f.client.Finish(ctx, bad, approver.Succeeded), "receipt_not_found")
			for range 2 {
				if err = f.client.Finish(ctx, r, approver.Succeeded); err != nil {
					t.Fatal(err)
				}
			}
			refusal(t, f.client.Finish(ctx, r, approver.Unknown), "finish_conflict")
		}
	}
}

func TestWebBoundary(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	p := f.proposals[1]
	p.Steps[0].Command = "<example>\t\n\u202e\u200b\x00"
	_, err := f.client.Open(ctx, p)
	refusal(t, err, "digest_mismatch")
	p.Steps[0].StepDigest = approver.StepDigest(p.Steps[0].Command)
	_, err = f.client.Open(ctx, p)
	refusal(t, err, "digest_mismatch")
	p.RequestDigest, _ = approver.RequestDigest(p)
	id := f.open(t, p)
	path := "/approvals/" + id
	if page := f.web.Page(t, path, nil, 200); strings.Contains(page, p.Server) || !strings.Contains(page, "Sign in") {
		t.Fatal("preview disclosed request")
	}
	f.web.Page(t, "/", url.Values{"credential": {machine}}, 401)
	f.login(t)
	if !strings.Contains(f.web.Page(t, "/", nil, 200), path) {
		t.Fatal("missing inbox item")
	}
	page := f.web.Page(t, path, nil, 200)
	if strings.Contains(page, "<example>") || strings.ContainsAny(page, "\u202e\u200b") ||
		!strings.Contains(page, `&lt;example&gt;\t\n\u202e\u200b\x00`) || !strings.Contains(page, p.RequestDigest) ||
		strings.Index(page, "Step 0") >= strings.Index(page, "Step 1") {
		t.Fatal("review text or order")
	}
	form := approvertest.DecisionForm(t, page, "approved")
	approvertest.NewBrowser(f.cfg.Origin).Page(t, path, form, 401)
	f.web.Page(t, path, url.Values{"decision": {"approved"}, "digest": {p.RequestDigest}}, 403)
	other := "/approvals/" + f.open(t, f.proposals[0])
	f.web.Page(t, other, form, 403)
	form.Set("digest", f.proposals[0].RequestDigest)
	f.web.Page(t, path, form, 403)
	form.Set("digest", p.RequestDigest)
	_, err = f.client.Lookup(ctx, id, 0, p.Caller)
	refusal(t, err, approver.Pending)
	f.web.Page(t, path, form, 303)
	f.web.Page(t, path, form, 409)
	form.Set("decision", "denied")
	f.web.Page(t, path, form, 409)
	page = f.web.Page(t, path, nil, 200)
	if !strings.Contains(page, "Approved · waiting for the gateway") || !strings.Contains(page, "by operator") || strings.Contains(page, "Approve once") {
		t.Fatal("decision state")
	}
	f.web.Page(t, other, approvertest.DecisionForm(t, f.web.Page(t, other, nil, 200), "denied"), 303)
	_, err = f.client.Lookup(ctx, strings.TrimPrefix(other, "/approvals/"), 0, f.proposals[0].Caller)
	refusal(t, err, approver.Denied)
	f.clock.Add(int64(lifetime.Seconds()))
	if !strings.Contains(f.web.Page(t, path, nil, 200), "Sign in") {
		t.Fatal("session still active")
	}
}

func TestTwoWritersAndLateFinish(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	f.login(t)
	p := f.proposals[1]
	id := f.approve(t, p)
	g, err := f.client.Lookup(ctx, id, 0, p.Caller)
	if err != nil {
		t.Fatal(err)
	}
	second, err := newServer(f.cfg, f.now)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	peer := httptest.NewServer(second)
	defer peer.Close()
	client, err := approver.NewHTTP(peer.URL, f.cfg.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	type reply struct {
		r   approver.Receipt
		err error
	}
	replies := make(chan reply, 12)
	start := make(chan struct{})
	for i := range cap(replies) {
		c := []*approver.HTTP{client, f.client}[i%2]
		go func() {
			<-start
			r, err := c.Use(ctx, g, fmt.Sprintf("event-%d", i))
			replies <- reply{r, err}
		}()
	}
	close(start)
	var winner approver.Receipt
	wins := 0
	for range cap(replies) {
		result := <-replies
		if result.err != nil {
			refusal(t, result.err, approver.StepUsed)
			continue
		}
		winner = result.r
		wins++
	}
	if wins != 1 {
		t.Fatalf("%d successful claims", wins)
	}
	_, err = client.Lookup(ctx, id, 1, p.Caller)
	refusal(t, err, approver.StepBlocked)
	f.clock.Store(p.ValidUntil + 86400)
	if err = f.app.Prune(); err != nil {
		t.Fatal(err)
	}
	if err = client.Finish(ctx, winner, approver.Unknown); err != nil {
		t.Fatal(err)
	}
	if err = f.client.Finish(ctx, winner, approver.Unknown); err != nil {
		t.Fatal(err)
	}
	refusal(t, client.Finish(ctx, winner, approver.Succeeded), "finish_conflict")
	f.login(t)
	page := f.web.Page(t, "/approvals/"+id, nil, 200)
	if !strings.Contains(page, "Check the server before retrying") || strings.Contains(page, "printf") ||
		!strings.Contains(page, "Command text retired") {
		t.Fatal("retention or unknown result")
	}
}

func TestExpiredAndUnwritable(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	f.login(t)
	p := f.proposals[0]
	path := "/approvals/" + f.open(t, p)
	form := approvertest.DecisionForm(t, f.web.Page(t, path, nil, 200), "approved")
	p = f.proposals[1]
	id := f.approve(t, p)
	g, err := f.client.Lookup(ctx, id, 0, p.Caller)
	if err != nil {
		t.Fatal(err)
	}
	// A second API instance with the same on-disk fixture opened read-only.
	ro, err := sql.Open("sqlite", "file:"+f.cfg.Database+"?mode=ro&_txlock=immediate")
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	api := f.app.api
	api.Store = &ledger{db: ro, now: f.now, origin: f.cfg.Origin}
	server := httptest.NewServer(api)
	defer server.Close()
	client, err := approver.NewHTTP(server.URL, f.cfg.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.Lookup(ctx, id, 0, p.Caller); err != nil {
		t.Fatal(err)
	}
	if r, err := client.Use(ctx, g, "unwritable"); err == nil || errors.Is(err, approver.ErrUseRefused) || r.ReceiptID != "" {
		t.Fatal("expected unknown claim state")
	}
	if _, err = f.client.Lookup(ctx, id, 0, p.Caller); err != nil {
		t.Fatal(err)
	}
	f.clock.Store(p.ValidUntil)
	f.web.Page(t, path, form, 409)
	_, err = f.client.Use(ctx, g, "expired")
	refusal(t, err, approver.Expired)
}

// Observe the claim from a separate connection at the first response header,
// then drop the connection without delivering a receipt.
type lostReply struct {
	http.ResponseWriter
	check func(int)
}

func (w lostReply) WriteHeader(status int) {
	w.check(status)
	panic(http.ErrAbortHandler)
}

func TestLostReceiptAndReopen(t *testing.T) {
	f := setup(t)
	ctx := t.Context()
	f.login(t)
	p := f.proposals[1]
	id := f.approve(t, p)
	g, err := f.client.Lookup(ctx, id, 0, p.Caller)
	if err != nil {
		t.Fatal(err)
	}
	lost := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.app.ServeHTTP(lostReply{w, func(status int) {
			if status != 200 {
				t.Errorf("claim status %d", status)
			}
			if _, err := f.client.Lookup(ctx, id, 0, p.Caller); !errors.Is(err, approver.StepUsed) {
				t.Errorf("claim invisible at first response header: %v", err)
			}
		}}, r)
	}))
	defer lost.Close()
	client, err := approver.NewHTTP(lost.URL, f.cfg.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = client.Use(ctx, g, "lost"); err == nil || errors.Is(err, approver.ErrUseRefused) {
		t.Fatal("expected ambiguous result")
	}
	if err = f.app.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := newServer(f.cfg, f.now)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	srv := httptest.NewServer(reopened)
	defer srv.Close()
	client, err = approver.NewHTTP(srv.URL, f.cfg.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	_, err = client.Use(ctx, g, "lost")
	refusal(t, err, approver.StepUsed)
	_, err = client.Lookup(ctx, id, 1, p.Caller)
	refusal(t, err, approver.StepBlocked)
}

func TestMachineAndOperatorSeparate(t *testing.T) {
	f := setup(t)
	f.login(t)
	for _, token := range []string{"", operator} {
		req, _ := http.NewRequest("POST", f.cfg.Origin+approver.OpenPath, strings.NewReader("{}"))
		req.Header.Set("Authorization", "Bearer "+token)
		res, err := f.web.Client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != 401 || string(body) != "{\"error\":\"unauthorized\"}\n" {
			t.Fatal("machine authentication")
		}
	}
	cfg := f.cfg
	cfg.OperatorFile = cfg.TokenFile
	if _, err := New(cfg); err == nil {
		t.Fatal("shared credentials accepted")
	}
	for _, origin := range []string{"http://example.test", "https://example.test/path", "https://user@example.test", "https://example.test?query"} {
		cfg = f.cfg
		cfg.Origin = origin
		if _, err := New(cfg); err == nil {
			t.Fatal("accepted invalid origin")
		}
	}
}

func TestOpenSlotsAndHalt(t *testing.T) {
	for _, outcome := range []approver.Outcome{approver.Failed, approver.Unknown, approver.Succeeded} {
		t.Run(string(outcome), func(t *testing.T) {
			f := setup(t)
			f.login(t)
			ctx := t.Context()
			p := f.proposals[1]
			id := f.approve(t, p)
			for i := 1; i < approver.MaxOpenPerCaller; i++ {
				p.ProposalID = fmt.Sprintf("%032x", i)
				p.RequestDigest, _ = approver.RequestDigest(p)
				f.open(t, p)
			}
			p.ProposalID = strings.Repeat("a", 32)
			p.RequestDigest, _ = approver.RequestDigest(p)
			g, err := f.client.Lookup(ctx, id, 0, p.Caller)
			if err != nil {
				t.Fatal(err)
			}
			receipt, err := f.client.Use(ctx, g, "step-0")
			if err != nil {
				t.Fatal(err)
			}
			_, err = f.client.Open(ctx, p)
			refusal(t, err, approver.TooManyOpen)
			if err = f.client.Finish(ctx, receipt, outcome); err != nil {
				t.Fatal(err)
			}
			next, err := f.client.Lookup(ctx, id, 1, p.Caller)
			if outcome == approver.Succeeded {
				if err != nil {
					t.Fatal(err)
				}
				_, err = f.client.Open(ctx, p)
				refusal(t, err, approver.TooManyOpen)
				receipt, err = f.client.Use(ctx, next, "step-1")
				if err != nil {
					t.Fatal(err)
				}
				if err = f.client.Finish(ctx, receipt, outcome); err != nil {
					t.Fatal(err)
				}
			} else {
				refusal(t, err, approver.StepBlocked)
			}
			f.open(t, p)
		})
	}
}

func TestUseWaitsForWriterBeforeCheckingExpiry(t *testing.T) {
	f := setup(t)
	f.login(t)
	p := f.proposals[0]
	id := f.approve(t, p)
	g, err := f.client.Lookup(t.Context(), id, 0, p.Caller)
	if err != nil {
		t.Fatal(err)
	}
	db := f.app.ledger.db
	hold, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Rollback()
	reply := make(chan error, 1)
	go func() {
		_, err := f.client.Use(t.Context(), g, "wait-for-writer")
		reply <- err
	}()
	deadline := time.Now().Add(3 * time.Second)
	for db.Stats().InUse < 2 {
		if time.Now().After(deadline) {
			t.Fatal("claim never waited for writer")
		}
		time.Sleep(time.Millisecond)
	}
	f.clock.Store(p.ValidUntil)
	if err = hold.Rollback(); err != nil {
		t.Fatal(err)
	}
	refusal(t, <-reply, approver.Expired)
}

func TestBrowserFormReferrerPolicy(t *testing.T) {
	f := setup(t)
	path := "/approvals/" + f.open(t, f.proposals[0])
	// The HTTP fixture supplies Origin itself. A browser derives it from
	// the policy on the document containing the form.
	check := func(path string) {
		t.Helper()
		res, err := f.web.Client.Get(f.cfg.Origin + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		policy := res.Header.Values("Referrer-Policy")
		if res.StatusCode != 200 || len(policy) != 1 || policy[0] != "same-origin" {
			t.Errorf("GET %s: status %d, Referrer-Policy %q", path, res.StatusCode, policy)
		}
	}
	check(path) // sign in
	f.login(t)
	check("/")  // inbox and sign out
	check(path) // approval and denial
}

func TestHTTPSOriginAndSession(t *testing.T) {
	f := setup(t)
	cfg := f.cfg
	cfg.Origin = "https://operator.example.test"
	s, err := newServer(cfg, f.now)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	login := func(origin string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", cfg.Origin+"/", strings.NewReader(url.Values{"credential": {operator}}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		s.ServeHTTP(w, req)
		return w
	}
	for _, origin := range []string{"", "null", "https://other.example.test"} {
		if login(origin).Code != 403 {
			t.Fatalf("expected refusal for Origin %q", origin)
		}
	}
	result := login(cfg.Origin)
	cookies := result.Result().Cookies()
	if result.Code != 303 || len(cookies) != 1 || !cookies[0].Secure || !cookies[0].HttpOnly ||
		cookies[0].SameSite != http.SameSiteStrictMode || cookies[0].Domain != "" || cookies[0].Path != "/" ||
		!strings.HasPrefix(cookies[0].Name, "__Host-") {
		t.Fatal("session cookie")
	}
	login(cfg.Origin)
	req := httptest.NewRequest("GET", cfg.Origin+"/", nil)
	req.AddCookie(cookies[0])
	w := httptest.NewRecorder()
	s.ServeHTTP(w, req)
	if !strings.Contains(w.Body.String(), "Sign in") {
		t.Fatal("old session was still valid")
	}
}
