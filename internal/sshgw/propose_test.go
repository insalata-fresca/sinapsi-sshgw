package sshgw

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

const otherCommand = "touch /srv/demo/other"

func proposeBatch(t *testing.T, tools *Tools, args object) object {
	t.Helper()
	return callToolFrom(t, tools, proposeTool, testPeer, identityHeaders(testCaller, "operator"), args)
}

func batch(commands ...string) object { return object{"server": "default", "commands": commands} }

// Neither the proposal nor its approval runs anything, also not later. Each step
// runs once, by a call of its own.
func TestApprovalAloneNeverExecutes(t *testing.T) {
	a := newContractApprover()
	tools, f := approvalGateway(t, touchServer, a)
	p := &Publisher{queue: make(chan brokerEvent, 8)}
	tools.SetWritePublisher(p) // nobody reads the queue, so each record stays visible
	before := time.Now().Unix()
	out := proposeBatch(t, tools, batch(noteCommand, otherCommand))
	id, _ := out["approval_id"].(string)
	expires, err := time.Parse(time.RFC3339, fmt.Sprint(out["expires_at"]))
	if out["ok"] != true || out["status"] != "approval_required" || out["server"] != "default" || id == "" ||
		out["url"] != "https://approver.example.test/approvals/"+id || err != nil || expires.Unix() < before+600 || expires.Unix() > time.Now().Unix()+600 {
		t.Fatal(out, err)
	}
	steps := out["steps"].([]any)
	for i, command := range []string{noteCommand, otherCommand} {
		if step := steps[i].(object); len(steps) != 2 || step["seq_index"] != float64(i) || step["command"] != command {
			t.Fatal(steps)
		}
	}
	untouched := func(when string) {
		t.Helper()
		if len(f.calls) != 0 || len(p.queue) != 0 || a.looked.Load() != 0 || a.asked.Load() != 0 {
			t.Fatal(when, f.calls, len(p.queue), a.looked.Load(), a.asked.Load())
		}
	}
	untouched("after the proposal")
	if out := callApproved(t, tools, approvedArgs(id, 0, noteCommand)); out["code"] != "approval_pending" || len(f.calls) != 0 || a.asked.Load() != 0 {
		t.Fatal("ran before the approval", out)
	}
	a.looked.Store(0)
	if !a.Decide(id, true) {
		t.Fatal("not approved")
	}
	time.Sleep(200 * time.Millisecond)
	untouched("after the approval")
	// A call without the approval still asks, and says how.
	if out := callApproved(t, tools, object{"cmdString": noteCommand}); out["code"] != "approval_required" || out["requiresApproval"] != true || !strings.Contains(fmt.Sprint(out["error"]), proposeTool) {
		t.Fatal(out)
	}
	untouched("after a call without approval")
	tools.SetWritePublisher(ackingPublisher(t))
	for i, command := range []string{noteCommand, otherCommand} {
		if out := callApproved(t, tools, approvedArgs(id, i, command)); out["ok"] != true || len(f.calls) != i+1 || f.command != command {
			t.Fatal(i, out, f.calls)
		}
	}
	if out := callApproved(t, tools, approvedArgs(id, 1, otherCommand)); out["code"] != "step_used" || len(f.calls) != 2 {
		t.Fatal(out, f.calls)
	}
}

// Scenario 6: the client is gone, the approval comes later and nobody calls again.
func TestLateApprovalAfterClientLeft(t *testing.T) {
	a := newContractApprover()
	var id string
	ctx, leave := context.WithCancel(t.Context())
	tools, f := approvalGateway(t, touchServer, &openApprover{contractApprover: a, edit: func(o *approver.Opened) error {
		id = o.ApprovalID
		leave()
		return nil
	}})
	server := "default"
	tools.propose(ctx, arguments{identity: testCaller, text: map[string]*string{"server": &server}, commands: []string{noteCommand}}, "")
	if ctx.Err() == nil || !a.Decide(id, true) {
		t.Fatal("no late approval")
	}
	time.Sleep(200 * time.Millisecond)
	if len(f.calls) != 0 || a.looked.Load() != 0 || a.asked.Load() != 0 {
		t.Fatal("a late approval ran the command", f.calls)
	}
}

func TestProposeRefusals(t *testing.T) {
	a := newContractApprover()
	opens := 0
	o := &openApprover{contractApprover: a, edit: func(*approver.Opened) error { opens++; return nil }}
	tools, f := approvalGateway(t, touchRuns, o)
	var events []DecisionEvent
	tools.emit = func(e DecisionEvent) { events = append(events, e) }
	with := func(name string, value any) object {
		args := batch(otherCommand)
		args[name] = value
		return args
	}
	for name, tt := range map[string]struct {
		args object
		want string
	}{
		"denied step":       {batch(otherCommand, "unlisted"), "step 1: The command is unknown."},
		"read":              {batch(otherCommand, "uptime"), "step 1 only reads"},
		"nothing to ask":    {batch(noteCommand), "every command may run without approval"},
		"no commands":       {batch([]string{}...), "1 to 20 commands"},
		"21 commands":       {batch(slices.Repeat([]string{otherCommand}, 21)...), "1 to 20 commands"},
		"empty command":     {batch(""), "step 0: "},
		"no server":         {object{"commands": []string{otherCommand}}, "no server specified"},
		"unknown server":    {with("server", "missing"), "unknown server"},
		"lifetime too low":  {with("ttl_seconds", 59), "60 to 900 seconds"},
		"lifetime too high": {with("ttl_seconds", 901), "60 to 900 seconds"},
		"command text":      {with("commands", otherCommand), "An error occurred"},
		"null command":      {with("commands", []any{nil}), "An error occurred"},
		"null commands":     {with("commands", nil), "An error occurred"},
		"argv":              {with("commands", [][]string{{"touch", "/srv/demo/other"}}), "An error occurred"},
		"unknown field":     {with("directory", "/srv/demo"), "An error occurred"},
	} {
		if out := proposeBatch(t, tools, tt.args); out["ok"] == true || out["approval_id"] != nil || !strings.Contains(fmt.Sprint(out["error"]), tt.want) || opens != 0 {
			t.Errorf("%s: %v, opened %d", name, out, opens)
		}
	}
	for name, headers := range map[string]http.Header{"no identity": nil, "wrong role": identityHeaders(testCaller, "viewer")} {
		if out := callToolFrom(t, tools, proposeTool, testPeer, headers, batch(otherCommand)); out["code"] != "caller_refused" || opens != 0 {
			t.Error(name, out)
		}
	}
	if len(f.calls) != 0 || len(tools.proposals.byApproval) != 0 {
		t.Fatal("a refused proposal left a trace")
	}
	// A write with a standing permission can stand between approved ones.
	events = nil
	out := proposeBatch(t, tools, batch(noteCommand, otherCommand))
	if out["ok"] != true || opens != 1 || len(events) != 2 || events[0].Verdict != "allow" || events[1].Verdict != "requiresApproval" || events[1].Tool != "sshgw.propose_batch" {
		t.Fatal(out, events)
	}
	for range approver.MaxOpenPerCaller - 1 {
		proposeBatch(t, tools, batch(otherCommand))
	}
	if out := proposeBatch(t, tools, batch(otherCommand)); out["code"] != "too_many_open" {
		t.Fatal(out)
	}
	// The error of a transport can name an address.
	o.edit = func(*approver.Opened) error { return errors.New("dial 192.0.2.7: refused") }
	if out := callToolFrom(t, tools, proposeTool, testPeer, identityHeaders("second@example.test", "operator"), batch(otherCommand)); out["code"] != "approver_unavailable" || strings.Contains(fmt.Sprint(out), "192.0.2.7") {
		t.Fatal(out)
	}
	// Without an approver the tool does not exist.
	tools.approver = nil
	if out := proposeBatch(t, tools, batch(otherCommand)); out["rpc_error"] != "Unknown tool: 'propose_batch'" {
		t.Fatal(out)
	}
	for _, approving := range []bool{false, true} {
		listed := slices.ContainsFunc(catalog(true, true, approving), func(d object) bool { return d["name"] == proposeTool })
		if listed != approving {
			t.Error("listed", listed, "with approver", approving)
		}
	}
}

// finishApprover answers Finish as told and keeps what it heard.
type finishApprover struct {
	*contractApprover
	heard  []approver.Outcome
	finish func(ctx context.Context, send func() error) error
}

func (a *finishApprover) Finish(ctx context.Context, r approver.Receipt, o approver.Outcome) error {
	a.heard = append(a.heard, o)
	send := func() error { return a.contractApprover.Finish(ctx, r, o) }
	if a.finish != nil {
		return a.finish(ctx, send)
	}
	return send()
}

// The next step opens only after exit code 0, an acknowledged completion record
// and a confirmed Finish. The gateway decides that alone: an approver that would
// let the next step pass changes nothing.
func TestBatchHalt(t *testing.T) {
	exit := func(code int) sshclient.ExecResult { return sshclient.ExecResult{ExitCode: code} }
	lost := errors.New("connection reset")
	for name, tt := range map[string]struct {
		exec    sshclient.ExecResult
		err     error
		noAck   bool
		finish  func(context.Context, func() error) error
		heard   approver.Outcome
		flags   string
		exit    any
		proceed bool
	}{
		"success":            {exec: exit(0), heard: approver.Succeeded, exit: 0., proceed: true},
		"exit code":          {exec: exit(3), heard: approver.Failed, exit: 3.},
		"signal":             {exec: sshclient.ExecResult{ExitCode: -1, ExitSignal: "KILL", SignalOnly: true}, heard: approver.Unknown},
		"signal with status": {exec: sshclient.ExecResult{ExitCode: -1, ExitSignal: "KILL"}, heard: approver.Unknown, exit: -1.},
		"outcome unknown":    {err: lost, heard: approver.Unknown},
		"completion lost":    {exec: exit(0), noAck: true, heard: approver.Unknown, flags: "completion_audit_unconfirmed", exit: 0.},
		"finish not sent":    {exec: exit(0), finish: func(context.Context, func() error) error { return lost }, heard: approver.Succeeded, flags: "approval_result_unconfirmed", exit: 0.},
		"finish reply lost":  {exec: exit(0), finish: func(_ context.Context, send func() error) error { _ = send(); return lost }, heard: approver.Succeeded, flags: "approval_result_unconfirmed", exit: 0.},
		"both lost":          {exec: exit(0), noAck: true, finish: func(context.Context, func() error) error { return lost }, heard: approver.Unknown, flags: "completion_audit_unconfirmed approval_result_unconfirmed", exit: 0.},
		"all lost":           {err: lost, noAck: true, finish: func(context.Context, func() error) error { return lost }, heard: approver.Unknown, flags: "completion_audit_unconfirmed approval_result_unconfirmed"},
	} {
		t.Run(name, func(t *testing.T) {
			a := &finishApprover{contractApprover: newContractApprover(), finish: tt.finish}
			// Standing permission for the first command: it must not help either.
			tools, f := approvalGateway(t, touchRuns, a)
			f.exec, f.err = tt.exec, tt.err
			if tt.noAck {
				tools.SetWritePublisher(intentOnlyPublisher(t))
			}
			id := approve(t, tools, a.contractApprover, testCaller, "default", noteCommand, noteCommand, otherCommand)
			if out := callApproved(t, tools, approvedArgs(id, 1, noteCommand)); out["code"] != "step_blocked" || len(f.calls) != 0 {
				t.Fatal("started in the middle", out)
			}
			out := callApproved(t, tools, approvedArgs(id, 0, noteCommand))
			if !slices.Equal(a.heard, []approver.Outcome{tt.heard}) || out["exitCode"] != tt.exit || len(f.calls) != 1 {
				t.Fatal(out, a.heard, f.calls)
			}
			if tt.exec.ExitSignal != "" && (out["exitSignal"] != tt.exec.ExitSignal || out["outcome"] != outcomeExited) {
				t.Fatalf("lost signal: %v", out)
			}
			text, _ := out["error"].(string)
			for _, flag := range []string{"completion_audit_unconfirmed", "approval_result_unconfirmed"} {
				if got := out[flag] == true || strings.Contains(text, flag); got != strings.Contains(tt.flags, flag) {
					t.Errorf("%s = %v: %v", flag, got, out)
				}
			}
			// Everything works again, but the end of the first step stays as it was.
			f.exec, f.err, a.finish = exit(0), nil, nil
			tools.SetWritePublisher(ackingPublisher(t))
			looked := a.looked.Load()
			out = callApproved(t, tools, approvedArgs(id, 1, noteCommand))
			if tt.proceed {
				if out["ok"] != true || len(f.calls) != 2 {
					t.Fatal("the next step did not open", out)
				}
				return
			}
			if out["code"] != "step_blocked" || len(f.calls) != 1 || a.looked.Load() != looked || a.asked.Load() != 1 {
				t.Fatal("the next step was not blocked", out, f.calls)
			}
			for step, want := range map[int]string{0: "step_used", 2: "step_blocked"} {
				command := []string{noteCommand, noteCommand, otherCommand}[step]
				if out := callApproved(t, tools, approvedArgs(id, step, command)); out["code"] != want || len(f.calls) != 1 {
					t.Fatal(step, out)
				}
			}
		})
	}
}

// intentOnlyPublisher acknowledges the intent and loses the completion.
func intentOnlyPublisher(t *testing.T) *Publisher {
	p := &Publisher{queue: make(chan brokerEvent, 8)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for e := range p.queue {
			switch x := e.(type) {
			case writeIntent:
				x.ready <- true
			case writeCompletion:
				x.ready <- false
			}
		}
	}()
	t.Cleanup(func() { close(p.queue); <-done })
	return p
}

// The approver hears of the end after the completion record, also when the
// client is gone, and the wait has a limit. An unspent approval has no end.
func TestFinishOrder(t *testing.T) {
	f := newOrderFixture(t, 0, false, nil)
	a := &finishApprover{contractApprover: f.approver}
	f.tools.approver = a
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a.finish = func(finish context.Context, send func() error) error {
		f.step("finish")
		if limit, ok := finish.Deadline(); !ok || time.Until(limit) > finishWait || finish.Err() != nil || ctx.Err() == nil {
			t.Error("the report has no limit of its own", limit, finish.Err(), ctx.Err())
		}
		return send()
	}
	f.serve = func(_ *ssh.ServerConn, ch ssh.Channel, req *ssh.Request) {
		_ = req.Reply(true, nil)
		cancel()
		_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
	}
	_, _ = f.run(ctx)
	if got := strings.Join(f.seen(), " "); got != "intent channel exec completion finish" {
		t.Fatal(got)
	}

	g := newOrderFixture(t, 0, false, nil)
	b := &finishApprover{contractApprover: g.approver}
	g.tools.approver = b
	g.noAck.Store(true)
	if out, err := g.run(t.Context()); err != nil || out.(toolFailure).ApprovalState != approvalUnspent || len(b.heard) != 0 {
		t.Fatal(out, err, b.heard)
	}
}

// A claimed step that did not start is reported as unknown and halts the batch.
func TestFinishAfterStepDidNotStart(t *testing.T) {
	f := newOrderFixture(t, 0, false, nil)
	a := &finishApprover{contractApprover: f.approver}
	f.tools.approver = a
	f.serve = func(_ *ssh.ServerConn, _ ssh.Channel, r *ssh.Request) { _ = r.Reply(false, nil) }
	out, err := f.run(t.Context())
	if r, ok := out.(toolFailure); err != nil || !ok || r.Outcome != outcomeNotStarted || r.ApprovalState != approvalSpent || !slices.Equal(a.heard, []approver.Outcome{approver.Unknown}) {
		t.Fatal(out, err, a.heard)
	}
}

const leaked = "kept\npassword=hunter2\nAPI_KEY: abc\n" +
	"-----BEGIN OPENSSH PRIVATE KEY-----\nb3BlbnNzaC1rZXk\nAAAABG5vbmU\n-----END OPENSSH PRIVATE KEY-----\n" +
	"see /etc/shadow\r\nhttps://user:pw@example.test/\nkept too\nserver word blue\n"

// The credential filter covers approved commands on every server. The words of
// the server count as well, without any setting for reads.
func TestApprovedOutputFilter(t *testing.T) {
	const filtered = "kept\nkept too\n[filtered: 9 lines matching protected tokens]"
	for name, exec := range map[string]sshclient.ExecResult{
		"exit 0":     {Stdout: leaked, Stderr: leaked},
		"exit 1":     {ExitCode: 1, Stdout: leaked, Stderr: leaked},
		"output cap": {Stdout: leaked, Stderr: leaked, StdoutTruncated: true},
	} {
		for _, noFinish := range []bool{false, true} {
			t.Run(fmt.Sprint(name, " unconfirmed ", noFinish), func(t *testing.T) {
				a := &finishApprover{contractApprover: newContractApprover()}
				if noFinish {
					a.finish = func(context.Context, func() error) error { return errors.New("lost") }
				}
				tools, f := approvalGateway(t, touchRuns, a)
				s := tools.targets["default"]
				s.server.Words = append(s.server.Words, "blue")
				tools.targets["default"] = s
				f.exec = exec
				id := approve(t, tools, a.contractApprover, testCaller, "default", noteCommand)
				out := callApproved(t, tools, approvedArgs(id, 0, noteCommand))
				if out["stdout"] != filtered || out["stderr"] != filtered || out["exitCode"] != float64(exec.ExitCode) || (out["approval_result_unconfirmed"] == true) != noFinish {
					t.Fatalf("%q", out)
				}
				// The same command on its standing permission keeps its output.
				if out := callApproved(t, tools, object{"cmdString": noteCommand}); out["stdout"] != leaked {
					t.Fatalf("%q", out)
				}
			})
		}
	}
}

func TestCredentialLines(t *testing.T) {
	for text, want := range map[string]string{
		"":                               "",
		"Number  Start  End\n1 34 2047":  "Number  Start  End\n1 34 2047",
		"see https://example.test/a@b\n": "see https://example.test/a@b\n",
		// A key without its end takes the rest with it, and a key on one line only itself.
		"a\n-----BEGIN RSA PRIVATE KEY-----\nMIIE\nAQAB\n":                          "a\n[filtered: 3 lines matching protected tokens]",
		"x -----BEGIN EC PRIVATE KEY-----\\nMHc\\n-----END EC PRIVATE KEY-----\nb":  "b\n[filtered: 1 lines matching protected tokens]",
		"---- BEGIN SSH2 PRIVATE KEY ----\nP2/5\n---- END SSH2 PRIVATE KEY ----\nb": "b\n[filtered: 3 lines matching protected tokens]",
		"Authorization: Basic YTpi\nClient Secret x\nssh-ed25519 AAAA\nBEARER x\n":  "[filtered: 4 lines matching protected tokens]",
	} {
		if got := dropLines(text, credentialLines(nil)); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

// The exit status stays visible when only the connection failed after it.
func TestApprovedExitSurvivesConnectionLoss(t *testing.T) {
	r := sshclient.ExecResult{Phase: sshclient.Exited, ExitCode: 4, Stdout: "a\ntoken x\n"}
	out, err := target{}.writeResult(r, errors.New("connection lost at 192.0.2.7"), true)
	f, ok := out.(outputFailure)
	if err != nil || !ok || f.OK || f.ExitCode == nil || *f.ExitCode != 4 || !f.StdoutTruncated || strings.Contains(f.Stdout, "token x") || strings.Contains(f.Error, "192.0.2.7") {
		t.Fatalf("%+v, %v", out, err)
	}
	out, err = target{}.writeResult(sshclient.ExecResult{ExitCode: -1}, errors.New("lost"), true)
	if f, ok := out.(outputFailure); err != nil || !ok || f.OK || f.Outcome != outcomeUnknown || f.ExitCode != nil {
		t.Fatalf("unexpected unknown end: %+v, %v", out, err)
	}
}
