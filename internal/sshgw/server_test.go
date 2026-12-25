package sshgw

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

func TestInitialize(t *testing.T) {
	for _, tc := range []struct {
		requested string
		want      string
	}{
		{"2025-06-18", "2025-06-18"},
		{"2025-11-25", "2025-11-25"},
		{"2025-03-26", "2025-03-26"},
		{"2024-11-05", "2024-11-05"},
		{"2099-01-01", "2025-11-25"},
	} {
		t.Run(tc.requested, func(t *testing.T) {
			body := fmt.Sprintf(`{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":%q,"capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`, tc.requested)
			w := postMCP(t, body)
			var reply struct {
				JSONRPC string
				ID      string
				Result  struct {
					ProtocolVersion string
					Capabilities    struct{ Tools json.RawMessage }
					ServerInfo      struct{ Name, Version string }
				}
			}
			if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &reply) != nil {
				t.Fatalf("initialize returned %d: %s", w.Code, w.Body)
			}
			if reply.JSONRPC != "2.0" || reply.ID != "init" || reply.Result.ProtocolVersion != tc.want ||
				reply.Result.ServerInfo.Name != "sshgw-mcp" || reply.Result.ServerInfo.Version == "" ||
				string(reply.Result.Capabilities.Tools) != "{}" {
				t.Fatalf("unexpected initialize response: %s", w.Body)
			}
		})
	}
}

func TestToolsList(t *testing.T) {
	const body = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`
	for _, tc := range []struct {
		name    string
		headers []string
		status  int
	}{
		{"omitted", nil, http.StatusOK},
		{"empty", []string{""}, http.StatusOK},
		{"2025-06-18", []string{"2025-06-18"}, http.StatusOK},
		{"2025-03-26", []string{"2025-03-26"}, http.StatusOK},
		{"2024-11-05", []string{"2024-11-05"}, http.StatusOK},
		{"unsupported", []string{"2099-01-01"}, http.StatusBadRequest},
		{"2025-11-25", []string{"2025-11-25"}, http.StatusOK},
		{"duplicate", []string{"2025-06-18", "2025-06-18"}, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := postMCP(t, body, tc.headers...)
			if w.Code != tc.status {
				t.Fatalf("tools/list returned %d, want %d: %s", w.Code, tc.status, w.Body)
			}
			if tc.status == http.StatusOK {
				var reply struct {
					ID     int
					Result struct{ Tools []json.RawMessage }
				}
				if json.Unmarshal(w.Body.Bytes(), &reply) != nil || reply.ID != 2 ||
					reply.Result.Tools == nil || len(reply.Result.Tools) != 4 {
					t.Fatalf("expected four tools: %s", w.Body)
				}
			}
		})
	}
}

func TestHealth(t *testing.T) {
	w := httptest.NewRecorder()
	Handler(testTools(t)).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" ||
		strings.TrimSpace(w.Body.String()) != `{"cores":{"commands":"go","names":"go","parents":"go","paths":"go","uploads":"go","verdict":"go","words":"go","writes":"go"},"registry_loaded":true,"rules_sha256":"`+rules.Checksum+`","status":"ok"}` {
		t.Fatalf("health returned %d: %s", w.Code, w.Body)
	}
}

func TestMCPTransport(t *testing.T) {
	w := postMCP(t, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, "2025-06-18")
	if w.Code != http.StatusAccepted || w.Body.Len() != 0 {
		t.Fatalf("notification returned %d: %s", w.Code, w.Body)
	}

	w = httptest.NewRecorder()
	Handler(testTools(t)).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/mcp", nil))
	if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "POST" {
		t.Fatalf("MCP GET returned %d with Allow %q", w.Code, w.Header().Get("Allow"))
	}

	w = httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	r.Header.Set("Origin", "https://example.test")
	Handler(testTools(t)).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("request with Origin returned %d", w.Code)
	}
}

func postMCP(t *testing.T, body string, versions ...string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	for _, version := range versions {
		r.Header.Add("MCP-Protocol-Version", version)
	}
	Handler(testTools(t)).ServeHTTP(w, r)
	return w
}

func TestToolBodyLimit(t *testing.T) {
	fake := &fakeTransport{}
	gateway := Handler(fixtureTools(t, fake, false, nil))
	command := strings.Repeat(`\u0078`, 8189)
	body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"execute-command","arguments":{` +
		`"cmdString":"ls ` + command + `","command":"ls ` + command + `","cmd":"ls ` + command + `"}}}`
	if len(body) <= 64<<10 || len(body) >= maxRequestBytes {
		t.Fatalf("unexpected fixture length %d", len(body))
	}
	send := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		gateway.ServeHTTP(w, r)
		return w
	}
	if w := send(body); w.Code != 200 || len(fake.calls) != 1 {
		t.Fatalf("maximum-length command was refused: %d, %s", w.Code, w.Body)
	}
	if w := send(body + strings.Repeat(" ", maxRequestBytes)); w.Code != 400 || len(fake.calls) != 1 {
		t.Fatalf("oversized request reached dispatch: %d, %s", w.Code, w.Body)
	}
	duplicate := strings.Replace(body, `"method":"tools/call"`, `"method":"ping","method":"tools/call"`, 1)
	if w := send(duplicate); w.Code != 400 || len(fake.calls) != 1 {
		t.Fatalf("duplicate method reached dispatch: %d, %s", w.Code, w.Body)
	}
}

func TestExactJSONFieldsBeforeDispatch(t *testing.T) {
	var verdicts int
	fake := &fakeTransport{}
	tools := fixtureTools(t, fake, false, nil)
	authorize := tools.authorize
	tools.authorize = func(ctx context.Context, command, dir string, p core.Policy) core.CommandAnswer {
		verdicts++
		return authorize(ctx, command, dir, p)
	}
	for _, c := range []struct {
		name, method, params, errorCode string
	}{
		{"initialize duplicate", "initialize", `{"protocolVersion":"2025-06-18","protocolVersion":"2025-11-25"}`, "-32603"},
		{"initialize case variant", "initialize", `{"ProtocolVersion":"2025-06-18"}`, "-32602"},
		{"initialize nested duplicate", "initialize", `{"clientInfo":{"name":"one","name":"two"}}`, "-32603"},
		{"initialize client info case variant", "initialize", `{"clientInfo":{"Name":"fixture"}}`, "-32602"},
		{"duplicate name", "tools/call", `{"name":"execute-command","name":"execute-command","arguments":{"cmdString":"ls"}}`, "-32603"},
		{"case variant params", "tools/call", `{"name":"execute-command","Arguments":{"cmdString":"ls"}}`, "-32603"},
		{"mixed case params", "tools/call", `{"name":"execute-command","arguments":{"cmdString":"ls"},"Arguments":null}`, "-32603"},
		{"duplicate arguments", "tools/call", `{"name":"execute-command","arguments":null,"arguments":{"cmdString":"ls"}}`, "-32603"},
		{"case variant argument", "tools/call", `{"name":"execute-command","arguments":{"CmdString":"ls"}}`, "-32603"},
		{"escaped duplicate argument", "tools/call", `{"name":"execute-command","arguments":{"cmdString":"ls","\u0063mdString":"ls"}}`, "-32603"},
		{"duplicate unknown extension", "tools/call", `{"name":"execute-command","arguments":{"cmdString":"ls","extension":[{"flag":true,"flag":false}]}}`, "-32603"},
		{"duplicate metadata", "tools/call", `{"name":"execute-command","arguments":{"cmdString":"ls"},"_meta":{"fixture":1,"fixture":2}}`, "-32603"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest("POST", "/mcp", strings.NewReader(
				`{"jsonrpc":"2.0","id":1,"method":`+quote(c.method)+`,"params":`+c.params+`}`))
			r.Header.Set("Accept", "application/json, text/event-stream")
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			Handler(tools).ServeHTTP(w, r)
			if w.Code != 200 || !strings.Contains(w.Body.String(), `"code":`+c.errorCode) {
				t.Fatalf("status %d: %s", w.Code, w.Body)
			}
			if verdicts != 0 || len(fake.calls) != 0 {
				t.Fatalf("ambiguous input reached authorization or transport")
			}
		})
	}
	result, isError := callTool(t, tools, "execute-command", `{"\u0063mdString":"ls","extension":{"flag":true}}`)
	if isError || result["ok"] != true || verdicts != 1 || len(fake.calls) != 1 {
		t.Fatalf("valid escaped member or extension was refused: %v", result)
	}
}
