package approver_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approvertest"
)

func tokenFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func newAdapter(t *testing.T, handler http.Handler, token string) *approver.HTTP {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	a, err := approver.NewHTTP(server.URL+"/", tokenFile(t, token+"\n"))
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func proposal(t *testing.T, commands ...string) approver.Proposal {
	t.Helper()
	p := approver.Proposal{
		Action: approver.Action, ProposalID: strings.Repeat("0a", 16), Caller: "agent@example.test", Server: "demo",
		Revision: "r1", TableID: strings.Repeat("0b", 32), ValidUntil: time.Now().Add(5 * time.Minute).Unix(),
	}
	for i, command := range commands {
		p.Steps = append(p.Steps, approver.ProposalStep{Index: i, Command: command, StepDigest: approver.StepDigest(command)})
	}
	var err error
	if p.RequestDigest, err = approver.RequestDigest(p); err != nil {
		t.Fatal(err)
	}
	return p
}

// logged collects the log of the adapter.
func logged(t *testing.T) *bytes.Buffer {
	var out bytes.Buffer
	log.SetOutput(&out)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	return &out
}

func TestHTTPFullCycle(t *testing.T) {
	standIn := approvertest.New(fixtureToken, nil)
	a := newAdapter(t, standIn, fixtureToken)
	ctx := t.Context()
	p := proposal(t, "touch '/srv/demo/<a> & b'", "touch /srv/demo/ü")
	opened, err := a.Open(ctx, p)
	if err != nil || opened.ProposalID != p.ProposalID || opened.RequestDigest != p.RequestDigest || !approver.ValidURL(opened.ApprovalURL) {
		t.Fatal(opened, err)
	}
	if _, err := a.Lookup(ctx, opened.ApprovalID, 0, p.Caller); !errors.Is(err, approver.Pending) {
		t.Fatal(err)
	}
	standIn.Decide(opened.ApprovalID, true)
	if _, err := a.Lookup(ctx, opened.ApprovalID, 1, p.Caller); !errors.Is(err, approver.StepBlocked) {
		t.Fatal(err)
	}
	if _, err := a.Lookup(ctx, opened.ApprovalID, 0, "other"); !errors.Is(err, approver.NotFound) {
		t.Fatal(err)
	}
	for i, step := range p.Steps {
		grant, err := a.Lookup(ctx, opened.ApprovalID, i, p.Caller)
		want := approver.Grant{
			LookupRequest: approver.LookupRequest{ApprovalID: opened.ApprovalID, Step: i, Caller: p.Caller},
			ProposalID:    p.ProposalID, RequestDigest: p.RequestDigest, StepDigest: step.StepDigest, ValidUntil: p.ValidUntil,
		}
		if err != nil || grant != want {
			t.Fatal(grant, err)
		}
		receipt, err := a.Use(ctx, grant, "event")
		if err != nil || receipt != (approver.Receipt{ReceiptID: receipt.ReceiptID, ApprovalID: opened.ApprovalID, Step: i, EventID: "event"}) || receipt.ReceiptID == "" {
			t.Fatal(receipt, err)
		}
		if _, err := a.Use(ctx, grant, "again"); !errors.Is(err, approver.ErrUseRefused) || !errors.Is(err, approver.StepUsed) {
			t.Fatal(err)
		}
		if err := a.Finish(ctx, receipt, approver.Succeeded); err != nil {
			t.Fatal(err)
		}
		if err := a.Finish(ctx, receipt, approver.Failed); err == nil {
			t.Fatal("a conflicting result was confirmed")
		}
	}
}

// each calls the four operations once.
func each(ctx context.Context, a *approver.HTTP, p approver.Proposal) map[string]error {
	_, open := a.Open(ctx, p)
	_, lookup := a.Lookup(ctx, "id", 0, p.Caller)
	_, use := a.Use(ctx, approver.Grant{LookupRequest: approver.LookupRequest{ApprovalID: "id", Caller: p.Caller}}, "event")
	finish := a.Finish(ctx, approver.Receipt{ReceiptID: "r", ApprovalID: "id", EventID: "event"}, approver.Succeeded)
	return map[string]error{"open": open, "lookup": lookup, "use": use, "finish": finish}
}

// Each unusable answer is an error of every operation, is no refusal of Use and
// is asked for once.
func TestHTTPUnusableAnswers(t *testing.T) {
	const answer = `"proposal_id":"p","request_digest":"d","approval_id":"id","step":0,"caller":"c","step_digest":"s","valid_until":1,"receipt_id":"r","event_id":"event"`
	good := map[string]int{approver.OpenPath: 201, approver.LookupPath: 200, approver.UsePath: 200, approver.FinishPath: 204}
	body := func(text string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			status := good[r.URL.Path]
			if status == 204 {
				status = 200 // a body belongs to no 204
			}
			w.WriteHeader(status)
			io.WriteString(w, text)
		}
	}
	status := func(code int, text string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(code)
			io.WriteString(w, text)
		}
	}
	for name, handler := range map[string]http.HandlerFunc{
		"lost reply": func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"cut reply": func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "1000")
			io.WriteString(w, "{"+answer+"}")
		},
		"large body":           body("{" + answer + "}" + strings.Repeat(" ", approver.MaxBodyBytes)),
		"large header":         func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Large", strings.Repeat("a", 64<<10)) },
		"empty":                body(""),
		"no object":            body("[]"),
		"missing members":      body("{}"),
		"other case":           body("{" + strings.NewReplacer("approval_id", "Approval_id").Replace(answer) + "}"),
		"repeated member":      body("{" + answer + `,"approval_id":"other"}`),
		"escaped repetition":   body("{" + answer + `,"approval\u005fid":"other"}`),
		"null member":          body("{" + strings.Replace(answer, `"approval_id":"id"`, `"approval_id":null`, 1) + "}"),
		"wrong type":           body("{" + strings.Replace(answer, `"approval_id":"id"`, `"approval_id":7`, 1) + "}"),
		"lone surrogate":       body("{" + strings.Replace(answer, `"approval_id":"id"`, `"approval_id":"\ud800"`, 1) + "}"),
		"invalid UTF-8":        body("{" + answer + ",\"more\":\"\xff\"}"),
		"trailing value":       body("{" + answer + "}{}"),
		"wrong success status": status(202, "{"+answer+"}"),
		"server error":         status(500, `{"error":"internal"}`),
		"unknown code":         status(409, `{"error":"new_code"}`),
		"code of other status": status(500, `{"error":"step_used"}`),
		"error without code":   status(409, `step_used`),
	} {
		t.Run(name, func(t *testing.T) {
			out := logged(t)
			var asked atomic.Int32
			a := newAdapter(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				asked.Add(1)
				handler(w, r)
			}), fixtureToken)
			for op, err := range each(t.Context(), a, proposal(t, "touch /srv/demo/a")) {
				if err == nil || errors.Is(err, approver.ErrUseRefused) {
					t.Errorf("%s: %v", op, err)
				}
			}
			if asked.Load() != 4 {
				t.Errorf("4 calls sent %d requests", asked.Load())
			}
			if strings.Contains(out.String(), fixtureToken) || strings.Count(out.String(), "approver /v2/") != 4 {
				t.Error(out)
			}
		})
	}
	// The same members are accepted when nothing is wrong, with others beside them.
	a := newAdapter(t, body("{"+answer+`,"more":[null]}`), fixtureToken)
	if g, err := a.Lookup(t.Context(), "id", 0, "c"); err != nil || g.ValidUntil != 1 {
		t.Fatal(g, err)
	}
}

// A redirect is not followed, so neither the token nor the command goes elsewhere.
func TestHTTPRedirect(t *testing.T) {
	var elsewhere atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { elsewhere.Add(1) }))
	defer other.Close()
	for _, code := range []int{301, 302, 303, 307, 308} {
		var asked atomic.Int32
		a := newAdapter(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			asked.Add(1)
			target := other.URL + r.URL.Path
			if code == 308 {
				target = "/moved" // the same server counts too
			}
			http.Redirect(w, r, target, code)
		}), fixtureToken)
		for op, err := range each(t.Context(), a, proposal(t, "touch /srv/demo/a")) {
			if err == nil || errors.Is(err, approver.ErrUseRefused) {
				t.Error(code, op, err)
			}
		}
		if asked.Load() != 4 || elsewhere.Load() != 0 {
			t.Fatal(code, asked.Load(), elsewhere.Load())
		}
	}
}

func TestHTTPBadToken(t *testing.T) {
	standIn := approvertest.New(fixtureToken, nil)
	out := logged(t)
	const wrong = "another-test-token"
	for op, err := range each(t.Context(), newAdapter(t, standIn, wrong), proposal(t, "touch /srv/demo/a")) {
		if !errors.Is(err, approver.Refusal("unauthorized")) || errors.Is(err, approver.ErrUseRefused) != (op == "use") {
			t.Error(op, err)
		}
	}
	if !strings.Contains(out.String(), "unauthorized") || strings.Contains(out.String(), wrong) {
		t.Fatal(out)
	}
}

func TestHTTPRequest(t *testing.T) {
	var seen *http.Request
	var body []byte
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r
		body, _ = io.ReadAll(r.Body)
		w.WriteHeader(204)
	})
	finish := func(url string) error {
		a, err := approver.NewHTTP(url+"/base/", tokenFile(t, fixtureToken+"\r\n"))
		if err != nil {
			t.Fatal(err)
		}
		return a.Finish(t.Context(), approver.Receipt{ReceiptID: "r", ApprovalID: "id", EventID: "event"}, approver.Unknown)
	}
	secure := httptest.NewUnstartedServer(handler)
	secure.Config.ErrorLog = log.New(io.Discard, "", 0)
	secure.StartTLS()
	defer secure.Close()
	if err := finish(secure.URL); err == nil || seen != nil {
		t.Fatal("sent to a server with an unknown certificate", err)
	}
	plain := httptest.NewServer(handler)
	defer plain.Close()
	if err := finish(plain.URL); err != nil {
		t.Fatal(err)
	}
	authorization := seen.Header.Values("Authorization")
	if seen.Method != http.MethodPost || seen.URL.String() != "/base"+approver.FinishPath || len(authorization) != 1 || authorization[0] != "Bearer "+fixtureToken ||
		seen.Header.Get("Content-Type") != "application/json" || string(bytes.TrimSpace(body)) != `{"receipt_id":"r","approval_id":"id","step":0,"event_id":"event","outcome":"unknown"}` {
		t.Fatal(seen.Method, seen.URL, seen.Header, string(body))
	}
}

func TestHTTPCommandWithToken(t *testing.T) {
	var asked atomic.Int32
	a := newAdapter(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }), fixtureToken)
	if _, err := a.Open(t.Context(), proposal(t, "touch /srv/demo/a", "touch /srv/"+fixtureToken+"/b")); !errors.Is(err, approver.ErrCarriesToken) {
		t.Fatal(err)
	}
	if _, err := a.Open(t.Context(), proposal(t, "touch "+strings.Repeat("a", approver.MaxBodyBytes))); !errors.Is(err, approver.ErrBodyTooLarge) {
		t.Fatal(err)
	}
	if asked.Load() != 0 {
		t.Fatal("sent")
	}
}

func TestHTTPTimeLimits(t *testing.T) {
	release := make(chan struct{})
	a := newAdapter(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		w.(http.Flusher).Flush() // the header arrives and the body never does
		<-release
	}), fixtureToken)
	defer close(release)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := a.Use(ctx, approver.Grant{}, "event"); !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, approver.ErrUseRefused) {
		t.Fatal(err)
	}
	if testing.Short() {
		return
	}
	// The limit of the adapter itself has to end the call before this one.
	ctx, cancel = context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	start := time.Now()
	if _, err := a.Use(ctx, approver.Grant{}, "event"); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 12*time.Second {
		t.Fatal(err, time.Since(start))
	}
}

func TestNewHTTP(t *testing.T) {
	good := tokenFile(t, fixtureToken)
	for url, valid := range map[string]bool{
		"https://approver.example.test":        true,
		"https://approver.example.test/base/":  true,
		"http://127.0.0.1:8080":                true,
		"http://[::1]:8080":                    true,
		"http://approver.example.test":         false,
		"http://localhost:8080":                false,
		"http://192.0.2.7":                     false,
		"https://user@approver.example.test":   false,
		"https://approver.example.test?a=1":    false,
		"https://approver.example.test/#there": false,
		"unix:///run/approver.sock":            false,
		"":                                     false,
	} {
		if a, err := approver.NewHTTP(url, good); (err == nil) != valid || (a != nil) != valid {
			t.Error(url, err)
		} else if err != nil && (!strings.Contains(err.Error(), "SSHGW_APPROVER_URL") || strings.Contains(err.Error(), "example.test")) {
			t.Error(err)
		}
	}
	for name, path := range map[string]string{
		"no path": "", "missing": good + "-missing", "folder": filepath.Dir(good), "device": os.DevNull,
		"empty": tokenFile(t, ""), "short": tokenFile(t, "short"), "two lines": tokenFile(t, fixtureToken+"\n"+fixtureToken),
		"space": tokenFile(t, "Bearer "+fixtureToken), "comma": tokenFile(t, fixtureToken+","), "not ASCII": tokenFile(t, fixtureToken+"ü"),
		"large": tokenFile(t, strings.Repeat("a", 5000)),
	} {
		if _, err := approver.NewHTTP("https://approver.example.test", path); err == nil || !strings.Contains(err.Error(), "SSHGW_APPROVER_TOKEN_FILE") || strings.Contains(err.Error(), fixtureToken) {
			t.Error(name, err)
		}
	}
}
