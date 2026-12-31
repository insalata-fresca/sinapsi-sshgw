package sshgw

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approvertest"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

const (
	testCaller = "agent@example.test"
	testPeer   = "192.0.2.1:1234" // httptest.NewRequest uses this address
)

var testIdentity = config.Identity{Peer: netip.MustParseAddr("192.0.2.1"), CallerHeader: "X-Caller", RoleHeader: "X-Role", Role: "operator"}

// contractApprover speaks to the stand-in through its real HTTP handler, so
// that every request and answer follows the contract.
type contractApprover struct {
	*approvertest.StandIn
	looked, asked, used atomic.Int32
}

func newContractApprover() *contractApprover {
	return &contractApprover{StandIn: approvertest.New("fixture-token", nil)}
}

func (a *contractApprover) post(ctx context.Context, path string, in, out any) error {
	body, err := json.Marshal(in)
	if err != nil {
		return err
	}
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, path, bytes.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer fixture-token")
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	if w.Code >= 300 {
		var e approver.ErrorResponse
		if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil {
			return err
		}
		return approver.Refusal(e.Error)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(w.Body.Bytes(), out)
}

func (a *contractApprover) Open(ctx context.Context, p approver.Proposal) (o approver.Opened, err error) {
	return o, a.post(ctx, approver.OpenPath, p, &o)
}

func (a *contractApprover) Lookup(ctx context.Context, id string, step int, caller string) (g approver.Grant, err error) {
	a.looked.Add(1)
	return g, a.post(ctx, approver.LookupPath, approver.LookupRequest{ApprovalID: id, Step: step, Caller: caller}, &g)
}

func (a *contractApprover) Use(ctx context.Context, g approver.Grant, eventID string) (r approver.Receipt, err error) {
	a.asked.Add(1)
	if err := a.post(ctx, approver.UsePath, approver.UseRequest{Grant: g, EventID: eventID}, &r); err != nil {
		return r, fmt.Errorf("%w: %w", ErrUseRefused, err)
	}
	a.used.Add(1)
	return r, nil
}

func (a *contractApprover) Finish(ctx context.Context, r approver.Receipt, o approver.Outcome) error {
	return a.post(ctx, approver.FinishPath, approver.FinishRequest{Receipt: r, Outcome: o}, nil)
}

// approve proposes the commands for a caller and approves them.
func approve(t *testing.T, tools *Tools, a *contractApprover, caller, server string, commands ...string) string {
	t.Helper()
	_, opened, err := tools.openProposal(t.Context(), caller, server, commands, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	id := opened.ApprovalID
	if !a.Decide(id, true) {
		t.Fatal("not approved")
	}
	return id
}

func approvalGateway(t *testing.T, servers string, a Approver) (*Tools, *fakeTransport) {
	t.Helper()
	reg, err := testSite(t).ParseJSON([]byte(servers))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTransport{}
	tools, err := testGateway(t, reg, f, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := tools.EnableApprovals(a, testIdentity); err != nil {
		t.Fatal(err)
	}
	tools.SetWritePublisher(ackingPublisher(t))
	return tools, f
}

func approvedArgs(id string, step int, command string) object {
	return object{"cmdString": command, "approvalId": id, "seq_index": step}
}

func identityHeaders(caller, role string) http.Header {
	return http.Header{"X-Caller": {caller}, "X-Role": {role}}
}

// callFrom calls execute-command over HTTP from a chosen peer with chosen headers.
func callFrom(t *testing.T, tools *Tools, peer string, headers http.Header, args object) object {
	t.Helper()
	return callToolFrom(t, tools, "execute-command", peer, headers, args)
}

func callToolFrom(t *testing.T, tools *Tools, tool, peer string, headers http.Header, args object) object {
	t.Helper()
	body, err := json.Marshal(object{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": object{"name": tool, "arguments": args}})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/mcp", bytes.NewReader(body))
	for name, values := range headers {
		r.Header[name] = values
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.RemoteAddr = peer
	w := httptest.NewRecorder()
	Handler(tools).ServeHTTP(w, r)
	var reply struct {
		Result struct{ Content []struct{ Text string } }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &reply); err == nil && w.Code == 200 && len(reply.Result.Content) == 0 {
		var failed struct{ Error struct{ Message string } }
		_ = json.Unmarshal(w.Body.Bytes(), &failed)
		return object{"rpc_error": failed.Error.Message}
	} else if err != nil || w.Code != 200 || len(reply.Result.Content) != 1 {
		t.Fatalf("%d: %s", w.Code, w.Body)
	}
	var out object
	if err := json.Unmarshal([]byte(reply.Result.Content[0].Text), &out); err != nil {
		return object{"error": reply.Result.Content[0].Text}
	}
	return out
}

func callApproved(t *testing.T, tools *Tools, args object) object {
	t.Helper()
	return callFrom(t, tools, testPeer, identityHeaders(testCaller, "operator"), args)
}

const noteCommand = "touch /srv/demo/note"

// Scenario 20: nobody but the proposer, vouched for by the trusted peer, can use
// an approval, and a refusal leaves it for the proposer.
func TestApprovalNeedsCallerIdentity(t *testing.T) {
	good := identityHeaders(testCaller, "operator")
	with := func(name string, values ...string) http.Header {
		h := good.Clone()
		h[name] = values
		return h
	}
	for name, tt := range map[string]struct {
		peer    string
		headers http.Header
		code    string
	}{
		"other caller":       {testPeer, with("X-Caller", "other@example.test"), "approval_not_found"},
		"caller letter case": {testPeer, with("X-Caller", "Agent@example.test"), "approval_not_found"},
		"wrong peer":         {"192.0.2.2:1234", good, "caller_refused"},
		"no peer":            {"", good, "caller_refused"},
		"wrong role":         {testPeer, with("X-Role", "viewer"), "caller_refused"},
		"role list":          {testPeer, with("X-Role", "viewer, operator"), "caller_refused"},
		"role twice":         {testPeer, with("X-Role", "operator", "operator"), "caller_refused"},
		"no role":            {testPeer, with("X-Role"), "caller_refused"},
		"caller twice":       {testPeer, with("X-Caller", testCaller, "other@example.test"), "caller_refused"},
		"caller list":        {testPeer, with("X-Caller", testCaller+",other@example.test"), "caller_refused"},
		"empty caller":       {testPeer, with("X-Caller", ""), "caller_refused"},
		"control character":  {testPeer, with("X-Caller", testCaller+"\x01"), "caller_refused"},
		"no headers":         {testPeer, nil, "caller_refused"},
	} {
		t.Run(name, func(t *testing.T) {
			a := newContractApprover()
			// The standing permission must not step in either.
			tools, f := approvalGateway(t, touchRuns, a)
			id := approve(t, tools, a, testCaller, "default", noteCommand)
			out := callFrom(t, tools, tt.peer, tt.headers, approvedArgs(id, 0, noteCommand))
			if out["ok"] != false || out["code"] != tt.code || len(f.calls) != 0 || a.looked.Load() != 0 || a.asked.Load() != 0 {
				t.Fatal(out, f.calls, a.looked.Load(), a.asked.Load())
			}
			if out := callApproved(t, tools, approvedArgs(id, 0, noteCommand)); out["ok"] != true || len(f.calls) != 1 || a.used.Load() != 1 {
				t.Fatal("the approval was lost", out, f.calls)
			}
		})
	}
}

const twoServers = `[
{"name":"default","writable":true,"writeUnits":[],"writeRoots":["/srv/demo"],"writeAllow":["touch"],"writeRuns":[{"command":"touch","effect":2,"options":[],"args":["/srv/demo/note"]}]},
{"name":"second","host":"192.0.2.9","writable":true,"writeUnits":[],"writeRoots":["/srv/demo"],"writeAllow":["touch"],"writeRuns":[{"command":"touch","effect":2,"options":[],"args":["/srv/demo/note"]}]}]`

// Scenario 21: the named approval does not fit. Another approval, a standing
// permission or a plain read would, and none of them may run the command.
func TestApprovalMismatchNeverFallsBack(t *testing.T) {
	const third = "touch /srv/demo/third"
	for name, tt := range map[string]struct {
		edit   func(object)
		change func(*Tools)
	}{
		"standing permission fits": {edit: func(o object) { o["cmdString"] = noteCommand }},
		"other approval fits":      {edit: func(o object) { o["cmdString"] = third }},
		"plain read":               {edit: func(o object) { o["cmdString"] = "uptime" }},
		"refused command":          {edit: func(o object) { o["cmdString"] = "unlisted" }},
		"extra space":              {edit: func(o object) { o["cmdString"] = "touch  /srv/demo/other" }},
		"working folder":           {edit: func(o object) { o["directory"] = "/srv/demo" }},
		"other server":             {edit: func(o object) { o["server"] = "second" }},
		"server settings changed": {change: func(tools *Tools) {
			s := tools.targets["default"]
			s.revision = strings.Repeat("0", 64)
			tools.targets["default"] = s
		}},
	} {
		t.Run(name, func(t *testing.T) {
			a := newContractApprover()
			tools, f := approvalGateway(t, twoServers, a)
			var events []DecisionEvent
			tools.emit = func(e DecisionEvent) { events = append(events, e) }
			const command = "touch /srv/demo/other"
			id := approve(t, tools, a, testCaller, "default", command)
			for _, fits := range []string{noteCommand, third} {
				approve(t, tools, a, testCaller, "default", fits)
				approve(t, tools, a, testCaller, "second", fits)
			}
			approve(t, tools, a, testCaller, "second", command)
			before := tools.targets["default"]
			args := approvedArgs(id, 0, command)
			if tt.edit != nil {
				tt.edit(args)
			}
			if tt.change != nil {
				tt.change(tools)
			}
			out := callApproved(t, tools, args)
			if out["ok"] != false || out["code"] != "approval_mismatch" || out["approval_state"] != approvalUnspent || out["requiresApproval"] != nil {
				t.Fatal(out)
			}
			if len(f.calls) != 0 || a.asked.Load() != 0 {
				t.Fatal("ran or used an approval", f.calls, a.asked.Load())
			}
			if len(events) != 1 || events[0].Verdict != "deny" || !strings.HasPrefix(events[0].Reason, "approval_mismatch") {
				t.Fatalf("%+v", events)
			}
			tools.targets["default"] = before
			if out := callApproved(t, tools, approvedArgs(id, 0, command)); out["ok"] != true || f.command != command || a.used.Load() != 1 {
				t.Fatal("the approval was lost", out)
			}
		})
	}
}

// Half an approval, a misspelled one or one that does not exist is no call
// without an approval: the standing permission would run it.
func TestIncompleteApprovalNeverRuns(t *testing.T) {
	a := newContractApprover()
	tools, f := approvalGateway(t, touchRuns, a)
	id := approve(t, tools, a, testCaller, "default", noteCommand)
	for name, tt := range map[string]struct {
		args object
		code any
	}{
		"no step":          {object{"approvalId": id}, "invalid_request"},
		"no approval":      {object{"seq_index": 0}, "invalid_request"},
		"empty approval":   {object{"approvalId": "", "seq_index": 0}, "invalid_request"},
		"unknown approval": {object{"approvalId": "other", "seq_index": 0}, "approval_not_found"},
		"step below":       {object{"approvalId": id, "seq_index": -1}, "approval_not_found"},
		"step above":       {object{"approvalId": id, "seq_index": 1}, "approval_not_found"},
		"other spelling":   {object{"approval_id": id, "seq_index": 0}, nil},
		"only misspelled":  {object{"approval_id": id}, nil},
		"step misspelled":  {object{"seqIndex": 0}, nil},
	} {
		tt.args["cmdString"] = noteCommand
		if out := callApproved(t, tools, tt.args); out["ok"] == true || out["code"] != tt.code || len(f.calls) != 0 || a.looked.Load() != 0 {
			t.Fatal(name, out, f.calls)
		}
	}
	// Without an approver the same names refuse as well.
	tools.approver = nil
	if out := callApproved(t, tools, approvedArgs(id, 0, noteCommand)); out["code"] != "approval_unavailable" || len(f.calls) != 0 {
		t.Fatal(out)
	}
	if out := callApproved(t, tools, object{"cmdString": noteCommand}); out["ok"] != true || len(f.calls) != 1 {
		t.Fatal("the standing permission alone does not run", out)
	}
}

// A call that names no approval never uses one, even if one would fit.
func TestCallWithoutApprovalCarriesNoTicket(t *testing.T) {
	a := newContractApprover()
	tools, f := approvalGateway(t, touchServer, a)
	approve(t, tools, a, testCaller, "default", noteCommand)
	out := callApproved(t, tools, object{"cmdString": noteCommand})
	if out["requiresApproval"] != true || len(f.calls) != 0 || a.looked.Load() != 0 || a.asked.Load() != 0 {
		t.Fatal(out, f.calls)
	}
}

func TestLookupAnswers(t *testing.T) {
	a := newContractApprover()
	l := &lookupApprover{contractApprover: a}
	tools, f := approvalGateway(t, touchRuns, l)
	_, opened, err := tools.openProposal(t.Context(), testCaller, "default", []string{noteCommand, noteCommand}, 5*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	id := opened.ApprovalID
	refused := func(name string, step int, code string) {
		t.Helper()
		out := callApproved(t, tools, approvedArgs(id, step, noteCommand))
		if code == "approver_unavailable" && out["outcome"] != outcomeNotStarted {
			t.Fatal(name, out)
		}
		if out["ok"] != false || out["code"] != code || len(f.calls) != 0 || a.asked.Load() != 0 {
			t.Fatal(name, out)
		}
	}
	refused("pending", 0, "approval_pending")
	a.Decide(id, true)
	refused("second step first", 1, "step_blocked")
	l.err = errors.New("connection to 192.0.2.7 refused")
	refused("approver down", 0, "approver_unavailable")
	l.err = approver.Refusal("something else")
	refused("undocumented", 0, "approver_unavailable")
	l.err = nil
	for name, edit := range map[string]func(*approver.Grant){
		"approval":       func(g *approver.Grant) { g.ApprovalID = "other" },
		"step":           func(g *approver.Grant) { g.Step = 1 },
		"caller":         func(g *approver.Grant) { g.Caller = "other" },
		"proposal":       func(g *approver.Grant) { g.ProposalID = strings.Repeat("0", 32) },
		"request digest": func(g *approver.Grant) { g.RequestDigest = strings.Repeat("0", 64) },
		"step digest":    func(g *approver.Grant) { g.StepDigest = strings.Repeat("0", 64) },
		"expiry":         func(g *approver.Grant) { g.ValidUntil++ },
	} {
		l.edit = edit
		refused("changed "+name, 0, "approval_mismatch")
	}
	l.edit = nil
	if out := callApproved(t, tools, approvedArgs(id, 0, noteCommand)); out["ok"] != true || a.used.Load() != 1 {
		t.Fatal(out)
	}
}

type lookupApprover struct {
	*contractApprover
	err  error
	edit func(*approver.Grant)
}

func (l *lookupApprover) Lookup(ctx context.Context, id string, step int, caller string) (approver.Grant, error) {
	if l.err != nil {
		return approver.Grant{}, l.err
	}
	g, err := l.contractApprover.Lookup(ctx, id, step, caller)
	if l.edit != nil {
		l.edit(&g)
	}
	return g, err
}

// gatherTransport lets no request go on before all have an open channel. That
// is after each of them looked the approval up and before any uses it.
type gatherTransport struct {
	*fakeTransport
	waiting atomic.Int32
	all     chan struct{}
	runs    atomic.Int32
}

func (g *gatherTransport) ExecuteDispatch(ctx context.Context, _ registry.ServerEntry, _ string, _ *int, _ string, d sshclient.Dispatch) (sshclient.ExecResult, error) {
	if g.waiting.Add(-1) == 0 {
		close(g.all)
	}
	select {
	case <-g.all:
	case <-ctx.Done():
	case <-time.After(10 * time.Second):
		return sshclient.ExecResult{Phase: sshclient.NotStarted}, errors.New("the requests did not meet")
	}
	if err := d.Before(ctx, nil); err != nil {
		return sshclient.ExecResult{Phase: sshclient.NotStarted}, err
	}
	g.runs.Add(1)
	return sshclient.ExecResult{Phase: sshclient.Exited}, nil
}

// Identical requests at the same moment have different event IDs. Exactly one
// wins, and the approver hears of one use only.
func TestTwoUsesAtOnce(t *testing.T) {
	const requests = 8
	a := newContractApprover()
	// A standing permission would run the losers.
	tools, f := approvalGateway(t, touchRuns, a)
	g := &gatherTransport{fakeTransport: f, all: make(chan struct{})}
	g.waiting.Store(requests)
	tools.ssh = g
	p := &Publisher{queue: make(chan brokerEvent, 4*requests)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for e := range p.queue {
			switch x := e.(type) {
			case writeIntent:
				x.ready <- true
			case writeCompletion:
				x.ready <- true
			}
		}
	}()
	defer func() { close(p.queue); <-done }()
	tools.SetWritePublisher(p)
	command, step := noteCommand, 0
	id := approve(t, tools, a, testCaller, "default", command)
	results := make(chan any, requests)
	for range requests {
		go func() {
			out, err := tools.execute(t.Context(), arguments{arrived: time.Now(), identity: testCaller,
				text: map[string]*string{"cmd": &command, "approvalId": &id}, number: map[string]*int{"seq_index": &step}}, "", "192.0.2.1", func() error { return nil })
			if err != nil {
				out = err
			}
			results <- out
		}()
	}
	won, lost := 0, 0
	for range requests {
		switch r := (<-results).(type) {
		case execOutput:
			won++
		case toolFailure:
			if r.Outcome != outcomeNotStarted || r.ApprovalState != approvalRefused {
				t.Errorf("%+v", r)
			}
			lost++
		default:
			t.Errorf("%+v", r)
		}
	}
	if won != 1 || lost != requests-1 || g.runs.Load() != 1 || a.asked.Load() != 1 || a.looked.Load() != requests {
		t.Fatalf("won %d, lost %d, runs %d, asked %d, looked %d", won, lost, g.runs.Load(), a.asked.Load(), a.looked.Load())
	}
}

// Two gateways know the same proposal. The approver lets only one of them win.
func TestSecondGatewayCannotWin(t *testing.T) {
	a := newContractApprover()
	h := &useApprover{contractApprover: a}
	first, f1 := approvalGateway(t, touchServer, h)
	second, f2 := approvalGateway(t, touchServer, a)
	id := approve(t, first, a, testCaller, "default", noteCommand)
	second.proposals.reserve(time.Now())
	second.proposals.add(id, first.proposals.byApproval[id].Proposal)
	h.before = func() {
		if out := callApproved(t, second, approvedArgs(id, 0, noteCommand)); out["ok"] != true {
			t.Error(out)
		}
	}
	out := callApproved(t, first, approvedArgs(id, 0, noteCommand))
	if out["outcome"] != outcomeNotStarted || out["approval_state"] != approvalRefused || len(f1.calls) != 0 || len(f2.calls) != 1 || a.used.Load() != 1 {
		t.Fatal(out, f1.calls, f2.calls)
	}
}

type useApprover struct {
	*contractApprover
	before func()
	after  func(*approver.Receipt) error
}

func (u *useApprover) Use(ctx context.Context, g approver.Grant, eventID string) (approver.Receipt, error) {
	if u.before != nil {
		u.before()
	}
	r, err := u.contractApprover.Use(ctx, g, eventID)
	if err == nil && u.after != nil {
		err = u.after(&r)
	}
	return r, err
}

// A lost or wrong answer to Use leaves the approval unknown. Nothing runs and
// the step is never asked for again.
func TestUnusableReceipt(t *testing.T) {
	for name, after := range map[string]func(*approver.Receipt) error{
		"reply lost":     func(*approver.Receipt) error { return errors.New("connection reset") },
		"no receipt":     func(r *approver.Receipt) error { *r = approver.Receipt{}; return nil },
		"no receipt ID":  func(r *approver.Receipt) error { r.ReceiptID = ""; return nil },
		"other event":    func(r *approver.Receipt) error { r.EventID = "other"; return nil },
		"other approval": func(r *approver.Receipt) error { r.ApprovalID = "other"; return nil },
		"other step":     func(r *approver.Receipt) error { r.Step = 1; return nil },
	} {
		t.Run(name, func(t *testing.T) {
			a := newContractApprover()
			tools, f := approvalGateway(t, touchRuns, &useApprover{contractApprover: a, after: after})
			id := approve(t, tools, a, testCaller, "default", noteCommand)
			args := approvedArgs(id, 0, noteCommand)
			if out := callApproved(t, tools, args); out["outcome"] != outcomeNotStarted || out["approval_state"] != approvalUnknown || len(f.calls) != 0 {
				t.Fatal(out, f.calls)
			}
			if out := callApproved(t, tools, args); out["code"] != "step_used" || len(f.calls) != 0 || a.asked.Load() != 1 {
				t.Fatal(out, f.calls, a.asked.Load())
			}
		})
	}
}

func TestRestartForgetsApprovals(t *testing.T) {
	a := newContractApprover()
	tools, _ := approvalGateway(t, touchRuns, a)
	id := approve(t, tools, a, testCaller, "default", noteCommand)
	restarted, f := approvalGateway(t, touchRuns, a)
	if out := callApproved(t, restarted, approvedArgs(id, 0, noteCommand)); out["code"] != "approval_not_found" || len(f.calls) != 0 || a.looked.Load() != 0 {
		t.Fatal(out, f.calls)
	}
}

func TestExpiredApproval(t *testing.T) {
	a := newContractApprover()
	tools, f := approvalGateway(t, touchRuns, a)
	id := approve(t, tools, a, testCaller, "default", noteCommand)
	tools.proposals.byApproval[id].ValidUntil = time.Now().Unix()
	if out := callApproved(t, tools, approvedArgs(id, 0, noteCommand)); out["code"] != "approval_expired" || out["outcome"] != outcomeNotStarted || len(f.calls) != 0 || a.looked.Load() != 0 {
		t.Fatal(out)
	}
}

func TestApprovedWriteRecords(t *testing.T) {
	f := newOrderFixture(t, 0, false, nil)
	if out, err := f.run(t.Context()); err != nil || !out.(execOutput).OK {
		t.Fatal(out, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.records) != 2 {
		t.Fatal(f.records)
	}
	for i, e := range f.records {
		if e["permission"] != "ticket" || e["approval_id"] != f.approval || e["seq_index"] != 0 || e["proposal_id"] == "" || e["request_digest"] == "" ||
			e["caller"] != testCaller || e["peer"] != "192.0.2.1" || (e["receipt_id"] != nil) != (i == 1) {
			t.Fatal(e)
		}
	}
}

// openApprover answers Open as told.
type openApprover struct {
	*contractApprover
	edit func(*approver.Opened) error
}

func (o *openApprover) Open(ctx context.Context, p approver.Proposal) (approver.Opened, error) {
	opened, err := o.contractApprover.Open(ctx, p)
	if err == nil && o.edit != nil {
		err = o.edit(&opened)
	}
	return opened, err
}

func TestOpenProposal(t *testing.T) {
	a := newContractApprover()
	o := &openApprover{contractApprover: a}
	tools, f := approvalGateway(t, touchServer, o)
	open := func(caller, server string, lifetime time.Duration, commands ...string) (approver.Proposal, string, error) {
		p, opened, err := tools.openProposal(t.Context(), caller, server, commands, lifetime)
		return p, opened.ApprovalID, err
	}
	p, first, err := open(testCaller, "default", 5*time.Minute, noteCommand, "touch /srv/demo/other")
	if err != nil || len(p.Steps) != 2 || p.TableID != tools.rules.ID() || p.Revision != tools.targets["default"].revision || p.Caller != testCaller {
		t.Fatalf("%+v, %v", p, err)
	}
	p.Steps[0].Command = "changed"
	if tools.proposals.byApproval[first].Steps[0].Command != noteCommand {
		t.Fatal("the store shares memory with its caller")
	}
	if q, _, err := open(testCaller, "default", 5*time.Minute, noteCommand); err != nil || q.ProposalID == p.ProposalID {
		t.Fatal("proposal ID repeated", err)
	}
	stored := len(tools.proposals.byApproval)
	many := slices.Repeat([]string{noteCommand}, approver.MaxSteps+1)
	for name, call := range map[string]func() error{
		"no caller":      func() error { _, _, err := open("", "default", time.Minute*5, noteCommand); return err },
		"unknown server": func() error { _, _, err := open(testCaller, "other", time.Minute*5, noteCommand); return err },
		"too short":      func() error { _, _, err := open(testCaller, "default", 59*time.Second, noteCommand); return err },
		"too long":       func() error { _, _, err := open(testCaller, "default", 901*time.Second, noteCommand); return err },
		"no step":        func() error { _, _, err := open(testCaller, "default", time.Minute*5); return err },
		"21 steps":       func() error { _, _, err := open(testCaller, "default", time.Minute*5, many...); return err },
		"empty step":     func() error { _, _, err := open(testCaller, "default", time.Minute*5, ""); return err },
		"invalid UTF-8":  func() error { _, _, err := open(testCaller, "default", time.Minute*5, "touch \xff"); return err },
	} {
		if call() == nil {
			t.Error("accepted", name)
		}
	}
	for name, edit := range map[string]func(*approver.Opened) error{
		"reply lost":        func(*approver.Opened) error { return errors.New("lost") },
		"other proposal":    func(o *approver.Opened) error { o.ProposalID = strings.Repeat("0", 32); return nil },
		"other digest":      func(o *approver.Opened) error { o.RequestDigest = strings.Repeat("0", 64); return nil },
		"no approval ID":    func(o *approver.Opened) error { o.ApprovalID = ""; return nil },
		"known approval ID": func(o *approver.Opened) error { o.ApprovalID = first; return nil },
		"unusable link":     func(o *approver.Opened) error { o.ApprovalURL = "http://192.0.2.7/a"; return nil },
	} {
		o.edit = edit
		if _, _, err := open(testCaller, "default", 5*time.Minute, "touch /srv/demo/third"); err == nil {
			t.Error("accepted", name)
		}
	}
	if len(tools.proposals.byApproval) != stored || tools.proposals.opening != 0 || tools.proposals.byApproval[first].Steps[0].Command != noteCommand || len(f.calls) != 0 {
		t.Fatal("a failed proposal left a trace")
	}
}

func TestProposalStoreIsBounded(t *testing.T) {
	var s proposalStore
	now := time.Now()
	for i := range maxProposals {
		if !s.reserve(now) || !s.add(fmt.Sprint(i), approver.Proposal{ValidUntil: now.Unix() + 60, Steps: make([]approver.ProposalStep, 1)}) {
			t.Fatal(i)
		}
		s.release()
	}
	if s.reserve(now) {
		t.Fatal("no limit")
	}
	s.byApproval["7"].ValidUntil = now.Unix()
	if !s.reserve(now) || len(s.byApproval) != maxProposals-1 {
		t.Fatal("an expired proposal keeps its place")
	}
	// The place of a proposal that is being opened counts too.
	if s.reserve(now) {
		t.Fatal("reserved twice")
	}
}

func TestEnableApprovals(t *testing.T) {
	tools, _ := approvalGateway(t, touchServer, newContractApprover())
	if err := tools.EnableApprovals(nil, testIdentity); err == nil {
		t.Error("accepted no approver")
	}
	if err := tools.EnableApprovals(newContractApprover(), config.Identity{}); err == nil {
		t.Error("accepted an approver without identity settings")
	}
	for _, approving := range []bool{false, true} {
		schema := catalog(true, true, approving)[1]["inputSchema"].(object)["properties"].(object)
		for _, name := range []string{"approvalId", "seq_index"} {
			if (schema[name] != nil) != approving {
				t.Error(name, approving)
			}
		}
	}
	// The core still decides by the exact ticket that the store builds.
	step := approvedStep{grant: approver.Grant{ValidUntil: 7}, context: "c", command: "x"}
	if step.ticket() != (v.Ticket{Kind: v.CommandTicket, Context: "c", Text: "x", Expires: 7}) {
		t.Error(step.ticket())
	}
}
