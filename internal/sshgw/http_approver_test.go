package sshgw

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approvertest"
)

const httpToken = "http-fixture-token"

// httpGateway connects a gateway to the stand-in with the adapter that the
// program uses. Answers to one path can be replaced after the stand-in did its work.
func httpGateway(t *testing.T, token string) (tools *Tools, f *fakeTransport, standIn *approvertest.StandIn, spoil *atomic.Pointer[spoiled]) {
	t.Helper()
	standIn = approvertest.New(httpToken, nil)
	spoil = &atomic.Pointer[spoiled]{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s := spoil.Load(); s != nil && r.URL.Path == s.path {
			s.asked.Add(1)
			standIn.ServeHTTP(httptest.NewRecorder(), r)
			s.answer(w, r)
			return
		}
		standIn.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	file := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(file, []byte(token), 0600); err != nil {
		t.Fatal(err)
	}
	a, err := approver.NewHTTP(server.URL, file)
	if err != nil {
		t.Fatal(err)
	}
	tools, f = approvalGateway(t, touchRuns, a)
	return tools, f, standIn, spoil
}

type spoiled struct {
	path   string
	answer http.HandlerFunc
	asked  atomic.Int32
}

func proposed(t *testing.T, tools *Tools, standIn *approvertest.StandIn, commands ...string) string {
	t.Helper()
	out := proposeBatch(t, tools, batch(commands...))
	id, _ := out["approval_id"].(string)
	if out["ok"] != true || !standIn.Decide(id, true) {
		t.Fatal(out)
	}
	return id
}

func TestHTTPApproverRunsBatch(t *testing.T) {
	tools, f, standIn, _ := httpGateway(t, httpToken)
	id := proposed(t, tools, standIn, otherCommand, noteCommand)
	for i, command := range []string{otherCommand, noteCommand} {
		if out := callApproved(t, tools, approvedArgs(id, i, command)); out["ok"] != true || len(f.calls) != i+1 {
			t.Fatal(out, f.calls)
		}
	}
	if out := callApproved(t, tools, approvedArgs(id, 1, noteCommand)); out["code"] != "step_used" || len(f.calls) != 2 {
		t.Fatal(out, f.calls)
	}
}

// Whatever goes wrong with an answer, nothing runs, no answer is asked for
// twice and a claim that may exist is reported as unknown.
func TestHTTPApproverSpoiledAnswers(t *testing.T) {
	for name, answer := range map[string]http.HandlerFunc{
		"lost reply": func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) },
		"redirect": func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, r.URL.Path+"/again", http.StatusTemporaryRedirect)
		},
		"large body": func(w http.ResponseWriter, _ *http.Request) {
			io.WriteString(w, `{"more":"`+strings.Repeat("a", approver.MaxBodyBytes)+`"}`)
		},
	} {
		for _, path := range []string{approver.OpenPath, approver.LookupPath, approver.UsePath, approver.FinishPath} {
			t.Run(name+path, func(t *testing.T) {
				tools, f, standIn, spoil := httpGateway(t, httpToken)
				s := &spoiled{path: path, answer: answer}
				if path == approver.OpenPath {
					spoil.Store(s)
					if out := proposeBatch(t, tools, batch(otherCommand)); out["code"] != "approver_unavailable" || len(tools.proposals.byApproval) != 0 || s.asked.Load() != 1 {
						t.Fatal(out, s.asked.Load())
					}
					return
				}
				id := proposed(t, tools, standIn, otherCommand, noteCommand)
				spoil.Store(s)
				out := callApproved(t, tools, approvedArgs(id, 0, otherCommand))
				runs := 0
				switch path {
				case approver.LookupPath:
					if out["code"] != "approver_unavailable" {
						t.Fatal(out)
					}
				case approver.UsePath:
					if out["outcome"] != outcomeNotStarted || out["approval_state"] != approvalUnknown {
						t.Fatal(out)
					}
				case approver.FinishPath:
					runs = 1
					if out["approval_result_unconfirmed"] != true || out["exitCode"] != 0.0 {
						t.Fatal(out)
					}
				}
				if len(f.calls) != runs || s.asked.Load() != 1 {
					t.Fatal(f.calls, s.asked.Load())
				}
				spoil.Store(nil)
				if path != approver.LookupPath {
					// The step is not repeated and the next one stays closed.
					for i, command := range []string{otherCommand, noteCommand} {
						if out := callApproved(t, tools, approvedArgs(id, i, command)); out["ok"] == true || len(f.calls) != runs {
							t.Fatal(out, f.calls)
						}
					}
				}
			})
		}
	}
}

func TestHTTPApproverBadToken(t *testing.T) {
	const wrong = "wrong-fixture-token"
	tools, f, _, _ := httpGateway(t, wrong)
	if out := proposeBatch(t, tools, batch(otherCommand)); out["code"] != "approver_unavailable" || strings.Contains(fmt.Sprint(out), wrong) || len(f.calls) != 0 {
		t.Fatal(out)
	}
}

// The credential of the gateway goes neither to the approver nor to a server or
// into a decision event.
func TestCommandWithApproverToken(t *testing.T) {
	tools, f, _, spoil := httpGateway(t, httpToken)
	s := &spoiled{path: approver.OpenPath, answer: func(http.ResponseWriter, *http.Request) {}}
	spoil.Store(s)
	events := 0
	tools.emit = func(DecisionEvent) { events++ }
	for name, out := range map[string]object{
		"propose":   proposeBatch(t, tools, batch(otherCommand, "touch /srv/demo/"+httpToken)),
		"execute":   callApproved(t, tools, object{"cmdString": "ls /srv/demo/" + httpToken}),
		"directory": callApproved(t, tools, object{"cmdString": "ls", "directory": "/srv/" + httpToken}),
	} {
		if out["code"] != "invalid_request" || !strings.Contains(fmt.Sprint(out["error"]), "credential of this gateway") || strings.Contains(fmt.Sprint(out), httpToken) {
			t.Error(name, out)
		}
	}
	if len(f.calls) != 0 || s.asked.Load() != 0 || events != 0 {
		t.Fatal(f.calls, s.asked.Load(), events)
	}
	if out := callApproved(t, tools, object{"cmdString": "ls /srv/demo"}); out["ok"] != true || len(f.calls) != 1 {
		t.Fatal(out)
	}
}
