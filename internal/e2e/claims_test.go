//go:build e2e && linux

package e2e

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/nats-io/nats.go"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
)

func testApproved(t *testing.T, c gatewayClient, a *testApprover, js nats.JetStreamContext) {
	t.Run("04_claim_after_intent", func(t *testing.T) {
		before, uses, start := file(t, lines), a.uses.Load(), nextAuditSequence(t, js)
		command := appendCommand("claimed")
		id := approve(t, c, a, command)
		assertFile(t, lines, before)
		if nextAuditSequence(t, js) != start {
			t.Fatal("proposal created an intent")
		}
		// Inspect the stored message while Use is still waiting to be handled.
		observed := make(chan bool, 1)
		a.intercept(t, approver.UsePath, func(w http.ResponseWriter, r *http.Request) {
			msg, err := js.GetMsg(auditName, start)
			var intent object
			valid := err == nil && json.Unmarshal(msg.Data, &intent) == nil && intent["phase"] == "intent" &&
				intent["approval_id"] == id && intent["approval_state"] == "unspent"
			reply := httptest.NewRecorder()
			a.StandIn.ServeHTTP(reply, r)
			var receipt approver.Receipt
			observed <- valid && reply.Code == 200 && json.Unmarshal(reply.Body.Bytes(), &receipt) == nil &&
				receipt.ApprovalID == id && receipt.EventID == intent["id"]
			w.WriteHeader(reply.Code)
			_, _ = w.Write(reply.Body.Bytes())
		})
		out := step(t, c, id, 0, command)
		if !out.OK || out.ExitCode == nil || *out.ExitCode != 0 || out.ResultUnconfirmed || out.AuditUnconfirmed || a.uses.Load() != uses+1 || !<-observed {
			t.Fatalf("claim or intent order: %+v", out)
		}
		auditPair(t, js, start, targetName, "exited")
		if auditRecord(t, js, start+1)["approval_state"] != "spent" {
			t.Fatal("missing spent state")
		}
		assertFile(t, lines, before+"claimed\n")
		t.Run("05_replay", func(t *testing.T) {
			if out := step(t, c, id, 0, command); out.OK || out.Code != "step_used" || a.uses.Load() != uses+1 {
				t.Fatalf("replay: %+v", out)
			}
			assertFile(t, lines, before+"claimed\n")
		})
	})
	t.Run("05_simultaneous", func(t *testing.T) {
		command := appendCommand("race")
		id := approve(t, c, a, command)
		before, uses := file(t, lines), a.uses.Load()
		// Both requests must obtain the same valid grant before either may claim it.
		release := make(chan struct{})
		var ready atomic.Int32
		a.intercept(t, approver.LookupPath, func(w http.ResponseWriter, r *http.Request) {
			reply := httptest.NewRecorder()
			a.StandIn.ServeHTTP(reply, r)
			if reply.Code == 200 && ready.Add(1) == 2 {
				close(release)
			}
			select {
			case <-release:
				w.WriteHeader(reply.Code)
				_, _ = w.Write(reply.Body.Bytes())
			case <-r.Context().Done():
			}
		})
		type result struct {
			out execution
			err error
		}
		results := make(chan result, 2)
		for range 2 {
			req := toolRequest(t, c, "execute-command", stepArgs(targetName, id, 0, command))
			go func() {
				var r result
				r.err = readTool(c, req, &r.out, false)
				results <- r
			}()
		}
		first, second := <-results, <-results
		must(t, first.err)
		must(t, second.err)
		win, lose := first.out, second.out
		if !win.OK {
			win, lose = lose, win
		}
		if ready.Load() != 2 || !win.OK || win.ExitCode == nil || *win.ExitCode != 0 || win.ResultUnconfirmed || win.AuditUnconfirmed ||
			lose.OK || lose.Outcome != "not_started" || lose.ApprovalState != "refused" || a.uses.Load() != uses+1 {
			t.Fatalf("expected one claim: %+v %+v", win, lose)
		}
		assertFile(t, lines, before+"race\n")
	})
}

func testIdentity(t *testing.T, c gatewayClient, a *testApprover) {
	t.Run("20_identity", func(t *testing.T) {
		command := appendCommand("identity")
		id := approve(t, c, a, command)
		before, uses := file(t, lines), a.uses.Load()
		for _, which := range []string{"caller", "peer", "role"} {
			t.Run(which, func(t *testing.T) {
				client := c
				req := toolRequest(t, c, "execute-command", stepArgs(targetName, id, 0, command))
				want := "caller_refused"
				switch which {
				case "caller":
					req.Header.Set("X-Fixture-Caller", "another")
					want = "approval_not_found"
				case "role":
					req.Header.Set("X-Fixture-Role", "another")
				case "peer":
					d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.IPv4(127, 0, 0, 2)}}
					client.Client = &http.Client{Transport: &http.Transport{DialContext: d.DialContext}, Timeout: c.Timeout}
					defer client.CloseIdleConnections()
				}
				var out execution
				must(t, readTool(client, req, &out, false))
				if out.OK || out.Code != want || uses != a.uses.Load() {
					t.Fatalf("wrong %s: %+v", which, out)
				}
				assertFile(t, lines, before)
			})
		}
	})
	t.Run("21_no_fallback", func(t *testing.T) {
		id := approve(t, c, a, appendCommand("different"))
		other := appendCommand("other")
		approve(t, c, a, other)
		before, standing, uses := file(t, lines), file(t, targetDir+"files/writes"), a.uses.Load()
		for _, cmd := range []string{other, "echo recorded | tee -a " + targetDir + "files/writes"} {
			if out := step(t, c, id, 0, cmd); out.OK || out.Code != "approval_mismatch" || out.ApprovalState != "unspent" || a.uses.Load() != uses {
				t.Fatalf("wrong approval: %+v", out)
			}
			assertFile(t, lines, before)
			assertFile(t, targetDir+"files/writes", standing)
		}
	})
}

// Settings are loaded at startup. Replace just one entry and keep the HTTP
// ledger alive across the restart. Check the new policy with a separate read.
func testRestart(t *testing.T, c gatewayClient, a *testApprover) {
	const read = "cat " + targetDir + "allowed.txt"
	command := appendCommand("stale")
	before, uses := file(t, lines), a.uses.Load()
	if !execute(t, c, changed, read).OK {
		t.Fatal("initial read failed")
	}
	old := approveOn(t, c, a, changed, command)
	unchanged := approve(t, c, a, command)
	writeFile(t, fixtureDir+"restart", nil, 0o644, 0)
	waitFor(t, "gateway replacement", func() error { _, err := os.Stat(fixtureDir + "restarted"); return err })
	initialize(t, c)
	t.Run("08_changed_entry", func(t *testing.T) {
		if out := execute(t, c, changed, read); out.OK || out.Stage == nil {
			t.Fatalf("changed entry not active: %+v", out)
		}
		var out execution
		call(t, c, "execute-command", stepArgs(changed, old, 0, command), &out)
		if out.OK || out.Code != "approval_not_found" || a.uses.Load() != uses {
			t.Fatalf("stale revision: %+v", out)
		}
		assertFile(t, lines, before)
	})
	t.Run("17_restart", func(t *testing.T) {
		if out := step(t, c, unchanged, 0, command); out.OK || out.Code != "approval_not_found" || !strings.Contains(out.Error, "propose") || a.uses.Load() != uses {
			t.Fatalf("stale approval: %+v", out)
		}
		if approve(t, c, a, command) == unchanged {
			t.Fatal("proposal reused old approval")
		}
		assertFile(t, lines, before)
	})
}
