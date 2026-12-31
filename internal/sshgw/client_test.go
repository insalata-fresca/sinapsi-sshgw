package sshgw

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
)

const (
	clientToken  = "client-fixture-token"
	clientCaller = "local-operator"
	clientPeer   = "127.0.0.1:40000"
)

func bearer(values ...string) http.Header { return http.Header{"Authorization": values} }

func fixtureClient(t *testing.T) config.Client {
	t.Helper()
	client, err := config.NewClient(clientCaller, clientToken)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// clientGateway has no approver yet.
func clientGateway(t *testing.T, emit func(DecisionEvent)) (*Tools, *fakeTransport) {
	t.Helper()
	reg, err := testSite(t).ParseJSON([]byte(touchServer))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTransport{}
	tools, err := testGateway(t, reg, f, config.Defaults(), false, emit)
	if err != nil {
		t.Fatal(err)
	}
	if err := tools.EnableClient(fixtureClient(t)); err != nil {
		t.Fatal(err)
	}
	return tools, f
}

func TestClientAuthentication(t *testing.T) {
	tools, f := clientGateway(t, nil)
	good := "Bearer " + clientToken
	serve := func(method, path, peer string, headers http.Header) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"execute-command","arguments":{"cmdString":"uname -s"}}}`))
		r.Header = headers.Clone()
		if r.Header == nil {
			r.Header = http.Header{}
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.RemoteAddr = peer
		w := httptest.NewRecorder()
		Handler(tools).ServeHTTP(w, r)
		return w
	}
	for name, tt := range map[string]struct {
		peer    string
		headers http.Header
		status  int
	}{
		"valid":             {clientPeer, bearer(good), 200},
		"IPv6":              {"[::1]:40000", bearer(good), 200},
		"mapped":            {"[::ffff:127.0.0.1]:40000", bearer(good), 200},
		"scheme case":       {clientPeer, bearer("bearer " + clientToken), 200},
		"loopback alone":    {clientPeer, nil, 401},
		"identity headers":  {clientPeer, identityHeaders(clientCaller, "operator"), 401},
		"wrong token":       {clientPeer, bearer("Bearer wrong-fixture-token"), 401},
		"prefix":            {clientPeer, bearer(good[:len(good)-1]), 401},
		"longer":            {clientPeer, bearer(good + "x"), 401},
		"empty":             {clientPeer, bearer("Bearer "), 401},
		"no scheme":         {clientPeer, bearer(clientToken), 401},
		"basic":             {clientPeer, bearer("Basic " + clientToken), 401},
		"repeated":          {clientPeer, bearer(good, good), 401},
		"other peer":        {"192.0.2.1:40000", bearer(good), 403},
		"unknown peer":      {"", bearer(good), 403},
		"other, no token":   {"192.0.2.1:40000", nil, 403},
		"forwarded address": {"192.0.2.1:40000", http.Header{"Authorization": {good}, "X-Forwarded-For": {"127.0.0.1"}}, 403},
	} {
		t.Run(name, func(t *testing.T) {
			f.calls = nil
			w := serve(http.MethodPost, "/mcp", tt.peer, tt.headers)
			if w.Code != tt.status || (len(f.calls) == 1) != (tt.status == 200) {
				t.Fatal(w.Code, w.Body, f.calls)
			}
			if (w.Header().Get("WWW-Authenticate") != "") != (tt.status == 401) || strings.Contains(fmt.Sprint(w.Header(), w.Body), clientToken) {
				t.Fatal(w.Header(), w.Body)
			}
		})
	}
	// No method and no spelling of the path gets around the token.
	f.calls = nil
	for _, method := range []string{"GET", "HEAD", "PUT", "DELETE", "OPTIONS", "CONNECT", "POST"} {
		for _, path := range []string{"/mcp", "/%6dcp", "/mcp?token=" + clientToken} {
			if w := serve(method, path, clientPeer, nil); w.Code != 401 {
				t.Error(method, path, w.Code)
			}
		}
		for _, path := range []string{"//mcp", "/mcp/", "/./mcp"} {
			if w := serve(method, path, clientPeer, nil); w.Code == 200 {
				t.Error(method, path, w.Code)
			}
		}
	}
	if w := serve(http.MethodGet, "/mcp", clientPeer, bearer(good)); w.Code != 405 || w.Header().Get("Allow") != "POST" {
		t.Error(w.Code, w.Header())
	}
	if w := serve(http.MethodGet, "/healthz", clientPeer, nil); w.Code != 200 {
		t.Error("health needs no token", w.Code)
	}
	if len(f.calls) != 0 {
		t.Error("ran a command", f.calls)
	}
}

func TestEnableClient(t *testing.T) {
	client := fixtureClient(t)
	header, _ := approvalGateway(t, touchServer, newContractApprover())
	if header.EnableClient(client) == nil {
		t.Error("accepted a client beside a trusted peer")
	}
	tools, _ := clientGateway(t, nil)
	if tools.EnableClient(config.Client{}) == nil {
		t.Error("accepted no client")
	}
	if tools.EnableApprovals(newContractApprover(), testIdentity) == nil || tools.approver != nil {
		t.Error("accepted a trusted peer beside a client")
	}
	if err := tools.EnableApprovals(newContractApprover(), config.Identity{}); err != nil {
		t.Error(err)
	}
}

// The approval still belongs to one caller and one exact command, needs a
// decision of its own and is spent once.
func TestClientApproval(t *testing.T) {
	tools, f := clientGateway(t, nil)
	a := newContractApprover()
	if err := tools.EnableApprovals(a, config.Identity{}); err != nil {
		t.Fatal(err)
	}
	call := func(tool string, args object) object {
		t.Helper()
		// Identity headers are only text here.
		headers := identityHeaders("someone-else", "operator")
		headers.Set("Authorization", "Bearer "+clientToken)
		return callToolFrom(t, tools, tool, clientPeer, headers, args)
	}
	out := call(proposeTool, batch(noteCommand))
	id, _ := out["approval_id"].(string)
	if out["ok"] != true || id == "" || tools.proposals.byApproval[id].Caller != clientCaller {
		t.Fatal(out)
	}
	args := approvedArgs(id, 0, noteCommand)
	if out := call("execute-command", args); out["code"] != "approval_pending" {
		t.Fatal(out)
	}
	if !a.Decide(id, true) {
		t.Fatal("not approved")
	}
	if out := call("execute-command", object{"cmdString": noteCommand}); out["ok"] == true || out["requiresApproval"] != true {
		t.Fatal("ran without naming the approval", out)
	}
	if out := call("execute-command", approvedArgs(id, 0, otherCommand)); out["code"] != "approval_mismatch" {
		t.Fatal(out)
	}
	if out := call("execute-command", args); out["error"] != "write audit unavailable" || len(f.calls) != 0 {
		t.Fatal("ran without an audit", out)
	}
	tools.SetWritePublisher(ackingPublisher(t))
	if out := call("execute-command", args); out["ok"] != true || len(f.calls) != 1 {
		t.Fatal(out, f.calls)
	}
	if out := call("execute-command", args); out["code"] != "step_used" || len(f.calls) != 1 {
		t.Fatal(out, f.calls)
	}
}

func TestClientTokenNeverLeaves(t *testing.T) {
	var logs bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logs)
	var events []DecisionEvent
	tools, f := clientGateway(t, func(e DecisionEvent) { events = append(events, e) })
	if err := tools.EnableApprovals(newContractApprover(), config.Identity{}); err != nil {
		t.Fatal(err)
	}
	carrying := "echo x" + clientToken + "x"
	for name, tt := range map[string]struct {
		tool, request string
		args          object
	}{
		"command":     {"execute-command", "", object{"cmdString": carrying}},
		"alias":       {"execute-command", "", object{"cmd": carrying}},
		"directory":   {"execute-command", "", object{"cmdString": "ls", "directory": "/srv/" + clientToken}},
		"server":      {"execute-command", "", object{"connectionName": clientToken, "cmdString": "ls"}},
		"request ID":  {"execute-command", clientToken, object{"cmdString": "ls"}},
		"approval":    {"execute-command", "", approvedArgs(clientToken, 0, noteCommand)},
		"proposal":    {proposeTool, "", batch(noteCommand, "touch /srv/demo/"+clientToken)},
		"batch":       {proposeTool, "", object{"server": clientToken, "commands": []string{noteCommand}}},
		"remote path": {"read_file", "", object{"connectionName": "default", "remotePath": "/srv/" + clientToken}},
		"upload path": {"upload", "", object{"server": "default", "remotePath": "/srv/" + clientToken, "size": 1, "sha256": strings.Repeat("0", 64)}},
	} {
		t.Run(name, func(t *testing.T) {
			headers := bearer("Bearer " + clientToken)
			if tt.request != "" {
				headers.Set("X-Request-Id", tt.request)
			}
			out := callToolFrom(t, tools, tt.tool, clientPeer, headers, tt.args)
			if out["ok"] != false || out["code"] != "invalid_request" || !strings.Contains(fmt.Sprint(out["error"]), "credential of this gateway") {
				t.Fatal(out)
			}
			if strings.Contains(fmt.Sprint(out), clientToken) {
				t.Fatal("the answer shows the token")
			}
		})
	}
	if len(f.calls) != 0 || len(events) != 0 || len(tools.proposals.byApproval) != 0 {
		t.Error("the token went on", f.calls, events)
	}
	if strings.Contains(logs.String(), clientToken) {
		t.Error("the log shows the token")
	}
}
