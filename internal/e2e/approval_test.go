//go:build e2e && linux

package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nats-io/nats.go"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approvertest"
)

func startBroker(t *testing.T) func() {
	t.Helper()
	cmd := exec.Command("e2e-broker", "-c", fixtureDir+"nats.conf")
	cmd.Stderr = os.Stderr
	must(t, cmd.Start())
	stop := sync.OnceFunc(func() {
		must(t, cmd.Process.Signal(os.Interrupt))
		must(t, cmd.Wait())
	})
	t.Cleanup(stop)
	return stop
}

type testApprover struct {
	*approvertest.StandIn
	opens, uses atomic.Int32
	failFinish  atomic.Bool
	hook        atomic.Pointer[http.HandlerFunc]
	server      *http.Server
}

func startApprover(t *testing.T) *testApprover {
	a := &testApprover{StandIn: approvertest.New(file(t, fixtureDir+"approver-token"), nil)}
	a.listen(t)
	return a
}

func (a *testApprover) listen(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:9205")
	must(t, err)
	server := &http.Server{Handler: a, ReadHeaderTimeout: 2 * time.Second}
	t.Cleanup(func() { must(t, server.Close()) })
	a.server = server
	go func() { _ = server.Serve(listener) }()
}

func (a *testApprover) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == approver.UsePath {
		a.uses.Add(1)
	}
	if hook := a.hook.Load(); hook != nil {
		(*hook)(w, r)
		return
	}
	switch r.URL.Path {
	case approver.OpenPath:
		a.opens.Add(1)
	case approver.FinishPath:
		if a.failFinish.Load() {
			// Record success but lose its confirmation. The approver would
			// allow the next step, so the gateway must block it locally.
			reply := httptest.NewRecorder()
			a.StandIn.ServeHTTP(reply, r)
			if reply.Code == http.StatusNoContent {
				a.failFinish.Store(false)
			}
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
	}
	a.StandIn.ServeHTTP(w, r)
}

// Interpose at one HTTP boundary. All other calls still use the same ledger.
func (a *testApprover) intercept(t *testing.T, path string, handle http.HandlerFunc) {
	t.Helper()
	var hook http.HandlerFunc = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == path {
			handle(w, r)
		} else {
			a.StandIn.ServeHTTP(w, r)
		}
	}
	a.hook.Store(&hook)
	t.Cleanup(func() { a.hook.Store(nil) })
}

func (a *testApprover) watchFinish(t *testing.T) <-chan approver.FinishRequest {
	done := make(chan approver.FinishRequest, 1)
	a.intercept(t, approver.FinishPath, func(w http.ResponseWriter, r *http.Request) {
		var body bytes.Buffer
		r.Body = io.NopCloser(io.TeeReader(r.Body, &body))
		reply := httptest.NewRecorder()
		a.StandIn.ServeHTTP(reply, r)
		var finish approver.FinishRequest
		if reply.Code == http.StatusNoContent && json.Unmarshal(body.Bytes(), &finish) == nil {
			done <- finish
		}
		w.WriteHeader(reply.Code)
	})
	return done
}

func appendCommand(line string) string { return "echo " + line + " | tee -a " + lines }

func approve(t *testing.T, client gatewayClient, a *testApprover, commands ...string) string {
	t.Helper()
	return approveOn(t, client, a, targetName, commands...)
}

func approveOn(t *testing.T, client gatewayClient, a *testApprover, server string, commands ...string) string {
	t.Helper()
	var out struct {
		OK     bool   `json:"ok"`
		Status string `json:"status"`
		ID     string `json:"approval_id"`
		Error  string `json:"error"`
	}
	call(t, client, "propose_batch", object{"server": server, "commands": commands}, &out)
	if !out.OK || out.Status != "approval_required" || !a.Decide(out.ID, true) {
		t.Fatalf("could not approve batch: %s %s", out.Status, out.Error)
	}
	return out.ID
}

func step(t *testing.T, client gatewayClient, id string, index int, command string) execution {
	t.Helper()
	var out execution
	call(t, client, "execute-command", stepArgs(targetName, id, index, command), &out)
	return out
}

func stepArgs(server, id string, index int, command string) object {
	return object{"server": server, "cmdString": command, "approvalId": id, "seq_index": index}
}

func testUnconfirmed(t *testing.T, client gatewayClient, a *testApprover, js nats.JetStreamContext) {
	for _, which := range []string{"completion", "finish"} {
		t.Run(which, func(t *testing.T) {
			before := file(t, lines)
			first, next := appendCommand(which), appendCommand("blocked")
			id := approve(t, client, a, first, next)
			start := nextAuditSequence(t, js)
			loseAudit := which == "completion"
			uses := a.uses.Load()
			var restore func()
			if loseAudit {
				// Let the intent fill the stream. JetStream will reject the
				// completion with a negative acknowledgement.
				info, err := js.StreamInfo(auditName)
				must(t, err)
				limited := info.Config
				limited.MaxMsgs = int64(info.State.Msgs) + 1
				limited.Discard = nats.DiscardNew
				_, err = js.UpdateStream(&limited)
				must(t, err)
				restore = sync.OnceFunc(func() { _, err := js.UpdateStream(&info.Config); must(t, err) })
				t.Cleanup(restore)
			} else {
				a.failFinish.Store(true)
				defer a.failFinish.Store(false)
			}
			out := step(t, client, id, 0, first)
			if !out.OK || out.ExitCode == nil || *out.ExitCode != 0 || out.AuditUnconfirmed != loseAudit ||
				out.ResultUnconfirmed == loseAudit || a.failFinish.Load() {
				t.Fatalf("lost %s changed the result or flags: %+v", which, out)
			}
			if loseAudit {
				if nextAuditSequence(t, js) != start+1 || auditRecord(t, js, start)["phase"] != "intent" {
					t.Fatal("expected only an acknowledged intent")
				}
				restore()
			} else {
				auditPair(t, js, start, targetName, "exited")
			}
			assertFile(t, lines, before+which+"\n")
			if out := step(t, client, id, 1, next); out.OK || out.Code != "step_blocked" || a.uses.Load() != uses+1 {
				t.Fatalf("next step after lost %s: %+v", which, out)
			}
			assertFile(t, lines, before+which+"\n")
		})
	}
}

func testOutage(t *testing.T, client, uploadOnly gatewayClient, a *testApprover, js nats.JetStreamContext, stop func()) {
	const path = uploadDir + "only"
	// A successful control proves the upload-only gateway discovered the stream.
	if uploadOnly.Client != nil {
		checkUpload(t, uploadOnly, js, targetName, path, "original", "original", 200, "committed")
		assertFile(t, path, "original")
	}
	command := appendCommand("recovered")
	before, uses := file(t, lines), a.uses.Load()
	id := approve(t, client, a, command)
	start := nextAuditSequence(t, js)
	stop()

	if uploadOnly.Client != nil {
		t.Run("18_upload_only_offline", func(t *testing.T) {
			commands := file(t, targetDir+"commands")
			checkUpload(t, uploadOnly, nil, targetName, path, "replacement", "replacement", 503, "not_started")
			assertFile(t, targetDir+"commands", commands)
			assertFile(t, path, "original")
		})
	}
	t.Run("09_broker_outage", func(t *testing.T) {
		out := step(t, client, id, 0, command)
		if out.OK || out.Outcome != "not_started" || out.Error != "write audit unavailable" ||
			out.ApprovalState != "unspent" || a.uses.Load() != uses {
			t.Fatalf("broker outage: %+v", out)
		}
		assertFile(t, lines, before)

		startBroker(t)
		recovered := jetStream(t)
		if nextAuditSequence(t, recovered) != start {
			t.Fatal("unexpected records during the outage")
		}
		// The publisher backs off for one second after a failed dial. Wait
		// that out instead of retrying a potentially mutating call.
		time.Sleep(1100 * time.Millisecond)
		out = step(t, client, id, 0, command)
		if !out.OK || out.ExitCode == nil || *out.ExitCode != 0 || out.AuditUnconfirmed || out.ResultUnconfirmed || a.uses.Load() != uses+1 {
			t.Fatalf("same approval after recovery: %+v", out)
		}
		assertFile(t, lines, before+"recovered\n")
		auditPair(t, recovered, start, targetName, "exited")
	})
}

func auditRecord(t *testing.T, js nats.JetStreamContext, seq uint64) object {
	t.Helper()
	msg, err := js.GetMsg(auditName, seq)
	must(t, err)
	var record object
	must(t, json.Unmarshal(msg.Data, &record))
	return record
}
