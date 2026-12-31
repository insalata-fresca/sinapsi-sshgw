package sshgw

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"io"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

type testEngine func(context.Context, []byte) ([]byte, error)

func (f testEngine) Exchange(ctx context.Context, b []byte) ([]byte, error) { return f(ctx, b) }

type failedCore struct{ crash bool }

func (f failedCore) Exchange(context.Context, []byte) ([]byte, error) {
	if f.crash {
		panic("fixture")
	}
	return nil, errors.New("fixture")
}

func TestCoreRefusalEvent(t *testing.T) {
	const limit = "The command has too many words or stages. (stage 65535, word 65535)"
	for _, server := range []struct {
		name, fields string
		shadow       bool
	}{
		{"read", "", false}, {"filtered", `,"writeDenyTokens":["demo"]`, false}, {"writable", `,"writable":true,"writeUnits":[],"writeDenyTokens":["demo"],"writeRoots":["/srv/app/files"]`, false},
	} {
		reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"` + server.fields + `}]`))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name, command string
			op            byte
			crash         bool
			reason        string
		}{
			{"words limit", "echo sample" + strings.Repeat(" x", 511), 0, false, limit},
			{"stage limit", "echo sample" + strings.Repeat(" | cat", 64), 0, false, limit},
			{"words", "echo sample", p.Decide, false, core.ErrMissing.Error()},
			{"commands", "echo sample", p.Decide, false, core.ErrMissing.Error()},
			{"verdict", "echo sample", p.Decide, false, core.ErrMissing.Error()},
			{"panic", "echo sample", p.Decide, true, core.ErrMissing.Error()},
			{"writes", "ls", p.Decide, false, core.ErrMissing.Error()},
		} {
			t.Run(server.name+"/"+tc.name, func(t *testing.T) {
				var events []DecisionEvent
				f := &fakeTransport{}
				fail := true
				d := core.NewDecider(testEngine(func(ctx context.Context, b []byte) ([]byte, error) {
					if fail && p.Operation4(b[0]) == tc.op {
						return (failedCore{tc.crash}).Exchange(ctx, b)
					}
					return p.Core4(b), nil
				}))
				tools, err := NewToolsWithDecider(reg, f, config.Defaults(), server.shadow, func(e DecisionEvent) { events = append(events, e) }, d)
				if err != nil {
					t.Fatal(err)
				}
				got, bad := callTool(t, tools, "execute-command", `{"cmdString":`+quote(tc.command)+`}`)
				if bad || got["error"] != tc.reason || len(events) != 1 || len(f.calls) != 0 {
					t.Fatalf("got %v events %v calls %v", got, events, f.calls)
				}
				if tc.op == 0 && (got["stage"] != float64(p.Absent) || got["word"] != float64(p.Absent)) {
					t.Fatal("missing numeric positions", got)
				}
				e := events[0]
				if e.Verdict != "deny" || e.Tier != "unknown" || e.Enforced == nil || !*e.Enforced || e.Reason != tc.reason || e.Server != "default" || e.Shadow != server.shadow || strings.Contains(e.Command, "sample") {
					t.Fatal(e)
				}
				fail = false
				got, bad = callTool(t, tools, "execute-command", `{"cmdString":"ls"}`)
				if bad || got["ok"] != true || len(f.calls) != 1 {
					t.Fatal("subsequent call", got)
				}
			})
		}
	}
}

func TestReadFileLimitMessage(t *testing.T) {
	for _, long := range []string{"/" + strings.Repeat("x", 4096), "/" + strings.Repeat("é", 2048)} {
		for _, resolved := range []bool{false, true} {
			f := &fakeTransport{}
			name, want := long, "decision core: LIMIT_EXCEEDED"
			if resolved {
				f.realPath, name, want = long, "/srv/report", "symlink target blocked: "+want
			}
			got, bad := callTool(t, fixtureTools(t, f, false, nil), "read_file", `{"connectionName":"default","remotePath":`+quote(name)+`}`)
			if bad || got["error"] != want || len(f.calls) > 1 || len(f.calls) == 1 && f.calls[0] != "resolve" {
				t.Fatal(got, f.calls)
			}
		}
	}
}

func TestPolicyLimitsAtStartup(t *testing.T) {
	list := func(n, size int) string {
		return "[" + strings.TrimSuffix(strings.Repeat(quote(strings.Repeat("a", size))+",", n), ",") + "]"
	}
	for _, tc := range []struct{ fields, want string }{
		{`"readFilePolicy":{"allow":` + list(54, 1) + `,"deny":["x"]}`, ""},
		{`"readFilePolicy":{"allow":` + list(54, 256) + `,"deny":` + list(1, 256) + `}`, ""},
		{`"readFilePolicy":{"allow":` + list(55, 1) + `,"deny":["x"]}`, ""},
		{`"readFilePolicy":{"deny":` + list(1, 257) + `}`, "readFilePolicy"},
		{`"writeUnits":` + list(1025, 1), "256"},
		{`"writable":true,"writeUnits":[],"writeRoots":[],"writeAllow":` + list(1, 4097), "writeAllow"},
		{`"writeDenyTokens":` + list(1024, 1), "256"},
		{`"writeUnits":` + list(65, 4096), "writeUnits"},
	} {
		site, err := registry.ParseSite([]byte(`{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":["demo"]}`))
		if err != nil {
			t.Fatal(err)
		}
		reg, err := site.ParseJSON([]byte(`[{"name":"test-server",` + tc.fields + `}]`))
		if err != nil {
			t.Fatal(err)
		}
		_, err = testGateway(t, reg, &fakeTransport{}, config.Defaults(), false, nil)
		if tc.want == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "test-server") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("want %q, got %v", tc.want, err)
		}
	}
}

func captureJournal(t *testing.T, call func()) string {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	stdout := os.Stdout
	os.Stdout = writer
	defer func() { os.Stdout = stdout }()
	call()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	line, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(line)
}

func TestParentCoreRefusalEvent(t *testing.T) {
	f := &fakeTransport{}
	tools := writeTools(t, f, nil)
	tools.decider = core.NewDecider(testEngine(func(ctx context.Context, b []byte) ([]byte, error) {
		if p.Operation4(b[0]) == p.Parent {
			return nil, nil
		}
		return p.Core4(b), nil
	}))
	var events []DecisionEvent
	tools.emit = func(e DecisionEvent) { events = append(events, e) }
	out, _ := callTool(t, tools, "execute-command", `{"cmd":"touch /srv/app/files/a"}`)
	if len(f.calls) != 0 || len(events) != 1 || events[0].Verdict != "deny" || out["error"] != core.ErrMissing.Error() {
		t.Fatal(out, events)
	}
}

func TestHealthUsesRoute(t *testing.T) {
	tools := testTools(t)
	w := httptest.NewRecorder()
	Handler(tools).ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
	var body struct {
		Cores   map[string]string
		TableID string
		Rules   string `json:"rules_sha256"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != 200 || len(body.Cores) != 5 || body.TableID != tools.rules.ID() || body.Rules != body.TableID {
		t.Fatal(w.Body)
	}
	for _, op := range []string{"table", "decide", "file", "parent", "upload"} {
		if body.Cores[op] != tools.decider.Name() {
			t.Fatal(body)
		}
	}
}

func TestExistingCommandRecords(t *testing.T) {
	for _, tc := range []struct {
		cmd, verdict string
		audit        bool
	}{
		{"ls", "allow", false},
		{"unknown", "deny", false},
		{"cat /etc/shadow", "deny", false},
		{"touch /srv/other/note", "deny", true},
		{"ls |", "deny", false},
		{"", "deny", false},
		{"ls 9001", "deny", false},
		{"mkdir /srv/app/files/demo", "requiresApproval", false},
	} {
		f := &fakeTransport{}
		p := &Publisher{queue: make(chan brokerEvent, 3)}
		tools := writeTools(t, f, p)
		tools.emit = p.Emit
		journal := captureJournal(t, func() { callTool(t, tools, "execute-command", `{"cmd":`+quote(tc.cmd)+`}`) })
		if len(p.queue) == 0 {
			t.Fatal("missing decision")
		}
		e := (<-p.queue).(DecisionEvent)
		if e.Verdict != tc.verdict || (len(f.calls) == 1) != (tc.verdict == "allow") || (journal != "") != tc.audit {
			t.Fatal(tc, e)
		}
		for _, key := range []string{"class", "code", "detail", "stage", "word", "core", "tableId"} {
			if _, ok := e.data()[key]; !ok {
				t.Fatal(key)
			}
		}
		if tc.audit {
			if len(p.queue) != 1 {
				t.Fatal("missing audit")
			}
			audit := (<-p.queue).(writeEvent)
			if audit.data["decision"] != "deny" || audit.data["code"] != e.data()["code"] || audit.data["tableId"] != tools.rules.ID() {
				t.Fatal(audit)
			}
		}
		if len(p.queue) != 0 {
			t.Fatal("extra record")
		}
	}
}

func TestRefusalRecords(t *testing.T) {
	for _, fields := range []string{"", `,"writeDenyTokens":["demo"]`, `,"writable":true,"writeUnits":[],"writeRoots":[]`} {
		reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"` + fields + `}]`))
		if err != nil {
			t.Fatal(err)
		}
		pub := &Publisher{queue: make(chan brokerEvent, 4)}
		tools, err := testGateway(t, reg, &fakeTransport{}, config.Defaults(), false, pub.Emit)
		if err != nil {
			t.Fatal(err)
		}
		tools.SetWritePublisher(pub)
		for _, cmd := range []string{"unknown", "ls" + strings.Repeat(" | cat", 64)} {
			journal := captureJournal(t, func() { callTool(t, tools, "execute-command", `{"cmd":`+quote(cmd)+`}`) })
			if len(pub.queue) == 0 || (<-pub.queue).(DecisionEvent).Verdict != "deny" || journal != "" {
				t.Fatal(fields)
			}
			if len(pub.queue) != 0 {
				t.Fatal("extra event")
			}
		}
	}
}
