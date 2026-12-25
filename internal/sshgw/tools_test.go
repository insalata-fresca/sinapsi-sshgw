package sshgw

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"reflect"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

type fakeTransport struct {
	calls                            []string
	server, command, directory, path string
	timeout, cap                     *int
	exec                             sshclient.ExecResult
	read                             sshclient.ReadResult
	realPath                         string
	err, realPathErr                 error
}

func (f *fakeTransport) Execute(_ context.Context, entry registry.ServerEntry, cmd string, timeout *int, directory string) (sshclient.ExecResult, error) {
	f.calls = append(f.calls, "execute")
	f.server, f.command, f.timeout, f.directory = entry.Name, cmd, timeout, directory
	return f.exec, f.err
}

func (f *fakeTransport) ResolveWriteParent(_ context.Context, _ registry.ServerEntry, file string, _ bool, _ *int) (string, error) {
	if f.realPath != "" || f.realPathErr != nil {
		return f.realPath, f.realPathErr
	}
	return path.Dir(file), nil
}

func (f *fakeTransport) ResolveRealPath(_ context.Context, entry registry.ServerEntry, path string) (string, error) {
	f.calls = append(f.calls, "resolve")
	f.server, f.path = entry.Name, path
	return f.realPath, f.realPathErr
}

func (f *fakeTransport) ReadFile(_ context.Context, entry registry.ServerEntry, path string, cap *int) (sshclient.ReadResult, error) {
	f.calls = append(f.calls, "read")
	f.server, f.path, f.cap = entry.Name, path, cap
	return f.read, f.err
}

func (f *fakeTransport) Upload(ctx context.Context, entry registry.ServerEntry, file sshclient.Upload, src io.Reader) (string, error) {
	f.calls = append(f.calls, "upload")
	f.server, f.path = entry.Name, file.Path
	if f.err != nil {
		return "", f.err
	}
	return "", file.CopyVerified(ctx, io.Discard, src)
}

func testTools(t *testing.T) *Tools {
	t.Helper()
	return fixtureTools(t, &fakeTransport{}, false, nil)
}

func fixtureTools(t *testing.T, f Transport, shadow bool, emit func(DecisionEvent)) *Tools {
	t.Helper()
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"},{"name":"other"},{"name":"limited","readFilePolicy":{"allow":["/safe/**"]}}]`))
	if err != nil {
		t.Fatal(err)
	}
	tools, err := NewTools(reg, f, config.Defaults(), shadow, emit)
	if err != nil {
		t.Fatal(err)
	}
	return tools
}

func callTool(t *testing.T, tools *Tools, name, args string) (object, bool) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":`+args+`}}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	w := httptest.NewRecorder()
	Handler(tools).ServeHTTP(w, r)
	var body struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.Result.Content) != 1 {
		t.Fatalf("bad tool response %d: %s", w.Code, w.Body)
	}
	msg := body.Result.Content[0].Text
	var out object
	if !json.Valid([]byte(msg)) {
		return object{"error": msg}, body.Result.IsError
	}
	if err := json.Unmarshal([]byte(msg), &out); err != nil {
		t.Fatal(err)
	}
	return out, body.Result.IsError
}

func TestToolGuards(t *testing.T) {
	for _, c := range []struct{ name, tool, args, refusal string }{
		{"execute invalid selector", "execute-command", `{"connectionName":"a\nb","cmdString":"ls"}`, "connectionName contains control characters"},
		{"execute newline", "execute-command", `{"cmdString":"ls\nwhoami"}`, "cmdString contains control characters or newlines"},
		{"execute empty", "execute-command", `{"cmdString":""}`, "cmdString is required"},
		{"execute unknown server", "execute-command", `{"connectionName":"missing","cmdString":"ls"}`, "unknown server 'missing'"},
		{"execute secret", "execute-command", `{"cmdString":"cat /root/.ssh/id_ed25519"}`, "secret-policy-blocked"},
		{"execute unknown verb", "execute-command", `{"cmdString":"frobnicate"}`, "not a recognised read command"},
		{"read invalid selector", "read_file", `{"connectionName":"a\nb","remotePath":"/safe/file"}`, "connectionName contains control characters"},
		{"read blank selector", "read_file", `{"connectionName":"","remotePath":"/safe/file"}`, "connectionName is required"},
		{"read flag", "read_file", `{"connectionName":"default","remotePath":"-x"}`, "remotePath must not start with '-'"},
		{"read invalid path", "read_file", `{"connectionName":"default","remotePath":"/safe/fi\nle"}`, "control characters or newlines"},
		{"read outside allowlist", "read_file", `{"connectionName":"limited","remotePath":"/elsewhere"}`, "path not in read_file allowlist"},
		{"read unknown server", "read_file", `{"connectionName":"missing","remotePath":"/safe/file"}`, "unknown server 'missing'"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeTransport{}
			out, isError := callTool(t, fixtureTools(t, fake, false, nil), c.tool, c.args)
			if isError || out["ok"] != false || !strings.Contains(out["error"].(string), c.refusal) || len(fake.calls) != 0 {
				t.Fatalf("result=%v isError=%v calls=%v", out, isError, fake.calls)
			}
		})
	}
}

func TestSelectorAliases(t *testing.T) {
	for _, c := range []struct{ name, tool, args, server, command, refusal string }{
		{"execute alias", "execute-command", `{"server":"other","cmdString":"ls"}`, "other", "ls", ""},
		{"execute primary wins", "execute-command", `{"connectionName":"default","server":"other","cmdString":"ls"}`, "default", "ls", ""},
		{"execute fallback", "execute-command", `{"cmdString":"ls"}`, "default", "ls", ""},
		{"execute unknown alias", "execute-command", `{"server":"x","cmdString":"ls"}`, "", "", "unknown server 'x'"},
		{"execute blank alias", "execute-command", `{"server":"","cmdString":"ls"}`, "", "", "connectionName is required"},
		{"command alias", "execute-command", `{"command":"ls"}`, "default", "ls", ""},
		{"cmd alias", "execute-command", `{"cmd":"ls"}`, "default", "ls", ""},
		{"command primary wins", "execute-command", `{"cmdString":"ls","command":"whoami","cmd":"uname"}`, "default", "ls", ""},
		{"command first alias wins", "execute-command", `{"command":"ls","cmd":"uname"}`, "default", "ls", ""},
		{"command absent", "execute-command", `{}`, "", "", "no command specified: pass cmdString (aliases: command, cmd)"},
		{"read alias", "read_file", `{"connectionName":null,"server":"other","remotePath":"/a"}`, "other", "", ""},
		{"read primary wins", "read_file", `{"connectionName":"default","server":"other","remotePath":"/a"}`, "default", "", ""},
		{"read no selector", "read_file", `{"connectionName":null,"remotePath":"/a"}`, "", "", "no server specified: pass connectionName (or server)"},
		{"read unknown alias", "read_file", `{"connectionName":null,"server":"x","remotePath":"/a"}`, "", "", "unknown server 'x'"},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeTransport{}
			out, isError := callTool(t, fixtureTools(t, fake, false, nil), c.tool, c.args)
			if isError || fake.server != c.server || fake.command != c.command {
				t.Fatalf("result=%v calls=%+v", out, fake)
			}
			if c.refusal != "" && (out["error"] != c.refusal || len(fake.calls) != 0) {
				t.Fatalf("result=%v calls=%v", out, fake.calls)
			}
			if c.refusal == "" && (out["ok"] != true || len(fake.calls) == 0) {
				t.Fatalf("result=%v calls=%v", out, fake.calls)
			}
		})
	}
}

func TestAuthorizationFailure(t *testing.T) {
	for _, c := range []struct {
		name      string
		authorize func(context.Context, string, string, core.Policy) core.CommandAnswer
	}{
		{"panic", func(context.Context, string, string, core.Policy) core.CommandAnswer { panic("fixture") }},
		{"error even with allow", func(context.Context, string, string, core.Policy) core.CommandAnswer {
			return core.CommandAnswer{Result: core.Result{Decision: core.Allow}, Err: errors.New("fixture")}
		}},
		{"zero verdict", func(context.Context, string, string, core.Policy) core.CommandAnswer { return core.CommandAnswer{} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			fake := &fakeTransport{}
			tools := fixtureTools(t, fake, true, func(DecisionEvent) { t.Error("invalid verdict was emitted") })
			tools.authorize = c.authorize
			for range 2 * cap(tools.slots) {
				out, isError := callTool(t, tools, "execute-command", `{"cmdString":"ls","timeout":1}`)
				if !isError || out["error"] != "An error occurred invoking 'execute-command'." || len(fake.calls) != 0 {
					t.Fatalf("result=%v isError=%v calls=%v", out, isError, fake.calls)
				}
			}
		})
	}
}

func TestSurrogatesBeforeAuthorization(t *testing.T) {
	fake := &fakeTransport{}
	tools := fixtureTools(t, fake, true, nil)
	tools.authorize = func(context.Context, string, string, core.Policy) core.CommandAnswer {
		t.Error("bad argument reached authorizer")
		return core.CommandAnswer{}
	}
	for _, body := range []string{
		`{"cmdString":"ls \ud800"}`, `{"cmdString":"ls \udc00"}`,
		`{"cmdString":"ls","ignored":"\udfff"}`, `{"cmdString":"\ud800","cmdString":"ls"}`,
		`{"cmdString":"ls","\ud800":null}`,
	} {
		r := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"execute-command","arguments":`+body+`}}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		w := httptest.NewRecorder()
		Handler(tools).ServeHTTP(w, r)
		if !strings.Contains(w.Body.String(), `"code":-32603`) || len(fake.calls) != 0 {
			t.Fatalf("body=%s calls=%v", w.Body, fake.calls)
		}
	}
}

func TestToolErrors(t *testing.T) {
	for _, c := range []struct {
		name, tool, args string
		fake             fakeTransport
		want             object
		isError          bool
	}{
		{"redacted stderr", "execute-command", `{"cmdString":"ls"}`, fakeTransport{exec: sshclient.ExecResult{ExitCode: 1, Stderr: "password=fixture-value"}}, object{"ok": false, "exitCode": float64(1), "stdout": "", "stderr": "password= [redacted]"}, false},
		{"raw verdict", "execute-command", `{"cmdString":"ls"}`, fakeTransport{exec: sshclient.ExecResult{Stderr: "token: fixture-value"}}, object{"ok": true, "exitCode": float64(0), "stdout": "", "stderr": "token: [redacted]"}, false},
		{"nonzero exit", "execute-command", `{"cmdString":"ls"}`, fakeTransport{exec: sshclient.ExecResult{ExitCode: 42, Stdout: "hello", Stderr: "oops"}}, object{"ok": false, "exitCode": float64(42), "stdout": "hello", "stderr": "oops"}, false},
		{"empty stderr", "execute-command", `{"cmdString":"ls"}`, fakeTransport{}, object{"ok": true, "exitCode": float64(0), "stdout": "", "stderr": nil}, false},
		{"verbatim read", "read_file", `{"connectionName":"default","remotePath":"/fixture/log"}`, fakeTransport{read: sshclient.ReadResult{Bytes: []byte("token: fixture-value"), TotalSize: 20}}, object{"ok": true, "path": "/fixture/log", "size": float64(20), "returned_bytes": float64(20), "truncated": false, "encoding": "utf-8", "content": "token: fixture-value"}, false},
		{"not found", "read_file", `{"connectionName":"default","remotePath":"/fixture/log"}`, fakeTransport{read: sshclient.ReadResult{NotFound: true}}, object{"ok": false, "error": "file not found: /fixture/log"}, false},
		{"command timeout", "execute-command", `{"cmdString":"ls"}`, fakeTransport{err: context.DeadlineExceeded}, object{"error": "An error occurred invoking 'execute-command'."}, true},
		{"read timeout", "read_file", `{"connectionName":"default","remotePath":"/fixture/log"}`, fakeTransport{err: context.DeadlineExceeded}, object{"error": "An error occurred invoking 'read_file'."}, true},
		{"signal only", "execute-command", `{"cmdString":"ls"}`, fakeTransport{exec: sshclient.ExecResult{ExitCode: -1, ExitSignal: "TERM"}}, object{"ok": false, "exitCode": float64(-1), "stdout": "", "stderr": nil}, false},
		{"output cap", "execute-command", `{"cmdString":"ls"}`, fakeTransport{exec: sshclient.ExecResult{ExitCode: -1, Stdout: "partial", StdoutTruncated: true, StderrTruncated: true}, err: sshclient.ErrOutputLimitExceeded}, object{"ok": false, "error": "command output limit exceeded; output is incomplete", "stdout_truncated": true, "stderr_truncated": true, "stdout": "partial", "stderr": nil}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, isError := callTool(t, fixtureTools(t, &c.fake, false, nil), c.tool, c.args)
			if c.name == "verbatim read" {
				if digest, ok := out["sha256"].(string); !ok || len(digest) != 64 {
					t.Fatalf("missing sha256: %v", out)
				}
				delete(out, "sha256")
			}
			if isError != c.isError || !reflect.DeepEqual(out, c.want) {
				t.Fatalf("got %v (isError=%v), want %v (isError=%v)", out, isError, c.want, c.isError)
			}
		})
	}
}

func TestParityFeatures(t *testing.T) {
	for _, c := range []struct {
		name, args, directory string
		timeout               int
	}{
		{"default server", `{"cmdString":"ls"}`, "", 0},
		{"pass working directory", `{"cmdString":"ls","directory":"/srv"}`, "/srv", 0},
		{"authorize raw command", `{"cmdString":"ls /safe","directory":"/etc"}`, "/etc", 0},
		{"explicit timeout", `{"cmdString":"ls","timeout":1234}`, "", 1234},
		{"omitted timeout", `{"cmdString":"ls"}`, "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeTransport{}
			out, isError := callTool(t, fixtureTools(t, f, false, nil), "execute-command", c.args)
			if isError || out["ok"] != true || f.server != "default" || f.directory != c.directory ||
				(c.timeout == 0 && f.timeout != nil) || (c.timeout != 0 && (f.timeout == nil || *f.timeout != c.timeout)) {
				t.Fatalf("result=%v fake=%+v", out, f)
			}
		})
	}
	for _, dir := range []string{"/srv; rm -rf /", "/srv && cat /etc/shadow", "/srv/$(reboot)", "/srv/`reboot`", "relative/dir", "/srv/*/x", "/srv/a|b"} {
		t.Run(dir, func(t *testing.T) {
			f := &fakeTransport{}
			out, isError := callTool(t, fixtureTools(t, f, false, nil), "execute-command",
				`{"cmdString":"ls","directory":`+quote(dir)+`}`)
			if isError || out["ok"] != false || len(f.calls) != 0 {
				t.Fatalf("result=%v calls=%v", out, f.calls)
			}
		})
	}
	for _, c := range []struct {
		name, server, original, resolved, path, refusal string
	}{
		{"symlink to allowed file", "limited", "/safe/link", "/safe/real", "/safe/real", ""},
		{"symlink escaping allowlist", "limited", "/safe/link", "/elsewhere/file", "", "symlink target blocked: path not in read_file allowlist for this server"},
		{"symlink to sensitive operand", "default", "/safe/link", "/tmp/sshgw-fixture/config.env", "", "symlink target blocked: path blocked by read_file secret denylist"},
		{"symlink to secret", "default", "/safe/link", "/root/.ssh/id_ed25519", "", "symlink target blocked: path blocked by read_file secret denylist"},
		{"unchanged canonical path", "default", "/safe/dir/../file", "/safe/file", "/safe/file", ""},
		{"unresolved path", "default", "/safe/file", "", "/safe/file", ""},
		{"malformed relative realpath", "default", "/safe/link", "elsewhere/file", "", "symlink target blocked: remotePath must be an absolute path"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeTransport{realPath: c.resolved}
			out, isError := callTool(t, fixtureTools(t, f, false, nil), "read_file",
				`{"connectionName":`+quote(c.server)+`,"remotePath":`+quote(c.original)+`}`)
			if isError || len(f.calls) == 0 || f.calls[0] != "resolve" {
				t.Fatalf("result=%v calls=%v", out, f.calls)
			}
			if c.refusal != "" {
				if out["error"] != c.refusal || len(f.calls) != 1 {
					t.Fatalf("result=%v calls=%v", out, f.calls)
				}
			} else if out["path"] != c.path || f.path != c.path || len(f.calls) != 2 || *f.cap != config.DefaultReadFileDefaultMaxBytes {
				t.Fatalf("result=%v fake=%+v", out, f)
			}
		})
	}
}

func TestShadowExecution(t *testing.T) {
	for _, c := range []struct {
		name, command, verdict string
		shadow, blocked        bool
	}{
		{"classified deny enforced", "frobnicate", "deny", false, true},
		{"classified deny shadowed", "frobnicate", "deny", true, false},
		{"approval enforced", "systemctl stop fixture", "requiresApproval", false, true},
		{"approval shadowed", "systemctl stop fixture", "requiresApproval", true, false},
		{"secret enforce", "cat /root/.ssh/id_ed25519", "deny", false, true},
		{"secret shadow", "cat /root/.ssh/id_ed25519", "deny", true, true},
		{"read allowed", "ls", "allow", false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := &fakeTransport{}
			var events []DecisionEvent
			tools := fixtureTools(t, f, c.shadow, func(e DecisionEvent) {
				if len(f.calls) > 0 {
					t.Error("decision was emitted after transport")
				}
				events = append(events, e)
			})
			out, isError := callTool(t, tools, "execute-command", `{"cmdString":`+quote(c.command)+`}`)
			if len(events) != 1 || events[0].Verdict != c.verdict || events[0].Shadow != c.shadow || *events[0].Enforced != c.blocked ||
				isError || (out["ok"] == true) == c.blocked || (len(f.calls) > 0) == c.blocked {
				t.Fatalf("result=%v calls=%v events=%v", out, f.calls, events)
			}
		})
	}
}

func quote(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

func TestAdmissionAfterValidationAndAuthorization(t *testing.T) {
	fake := &fakeTransport{}
	var events []DecisionEvent
	tools := fixtureTools(t, fake, false, func(event DecisionEvent) { events = append(events, event) })
	tools.opts.CommandTimeoutMs = 1
	for range cap(tools.slots) {
		tools.slots <- struct{}{}
	}
	for _, c := range []struct {
		tool, arguments, expected string
		busy                      bool
	}{
		{"execute-command", `{"cmdString":""}`, "cmdString is required", false},
		{"execute-command", `{"cmdString":"fixture-unknown"}`, "not a recognised read command", false},
		{"execute-command", `{"cmdString":"ls","server":"fixture-unknown"}`, "unknown server", false},
		{"read_file", `{"connectionName":"limited","remotePath":"/fixture.txt"}`, "path not in read_file allowlist", false},
		{"execute-command", `{"cmdString":"ls"}`, "SSH gateway busy", true},
		{"read_file", `{"connectionName":"default","remotePath":"/fixture.txt"}`, "SSH gateway busy", true},
	} {
		result, isError := callTool(t, tools, c.tool, c.arguments)
		message, _ := result["error"].(string)
		if isError != c.busy || !strings.Contains(message, c.expected) {
			t.Errorf("%s %s returned %v (isError=%v), want %s", c.tool, c.arguments, result, isError, c.expected)
		}
	}
	if len(fake.calls) != 0 || len(events) != 1 || events[0].Verdict != "deny" {
		t.Fatalf("transport calls %v, audit events %v", fake.calls, events)
	}
}

func TestListServersOmitsIdentityPaths(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"fixture","host":"localhost","privateKey":"/private/key","certificate":"/private/cert.pub"}]`))
	if err != nil {
		t.Fatal(err)
	}
	tools, err := NewTools(reg, &fakeTransport{}, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, failed := callTool(t, tools, "list-servers", "{}")
	want := object{"count": float64(1), "servers": []any{map[string]any{
		"name": "fixture", "host": "localhost", "username": "root", "port": float64(22), "readonly": true, "authz_mode": "enforce",
	}}}
	if failed || !reflect.DeepEqual(got, want) {
		t.Fatalf("unexpected list-servers response: %v", got)
	}
}

func testSite(t *testing.T) registry.SitePolicy {
	t.Helper()
	site, err := registry.ParseSite([]byte(`{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	return site
}

func TestExecuteDirectoryPolicy(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default","readFilePolicy":{"deny":["/srv/example/**"]}}]`))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"/srv/example", "/srv/other"} {
		f := &fakeTransport{}
		tools, err := NewTools(reg, f, config.Defaults(), true, nil)
		if err != nil {
			t.Fatal(err)
		}
		out, failed := callTool(t, tools, "execute-command", `{"cmdString":"cat report","directory":`+quote(dir)+`}`)
		want := dir == "/srv/other"
		if failed || out["ok"] != want || (len(f.calls) > 0) != want {
			t.Errorf("directory %q: %v calls %v", dir, out, f.calls)
		}
	}
}

func TestReadFileRecordPolicy(t *testing.T) {
	for _, suffix := range []string{".journal", ".journal~"} {
		for _, resolved := range []bool{false, true} {
			f := &fakeTransport{}
			name := "/srv/example/report"
			expectedCalls := 0
			if resolved {
				f.realPath = name + suffix
				expectedCalls = 1
			} else {
				name += suffix
			}
			out, failed := callTool(t, fixtureTools(t, f, false, nil), "read_file", `{"connectionName":"default","remotePath":`+quote(name)+`}`)
			if failed || out["ok"] != false || len(f.calls) != expectedCalls || (resolved && f.calls[0] != "resolve") {
				t.Errorf("suffix %q resolved %v: %v calls %v", suffix, resolved, out, f.calls)
			}
		}
	}
}

func TestWritableAuthorizationFailure(t *testing.T) {
	f := &fakeTransport{}
	tools := writeTools(t, f, nil)
	tools.authorize = func(context.Context, string, string, core.Policy) core.CommandAnswer {
		return core.CommandAnswer{Result: core.Result{Decision: core.Allow}, Err: errors.New("fixture")}
	}
	got, _ := callTool(t, tools, "execute-command", `{"cmdString":"ls"}`)
	if got["error"] != "read authorization failed" || len(f.calls) != 0 {
		t.Fatal(got, f.calls)
	}
}
