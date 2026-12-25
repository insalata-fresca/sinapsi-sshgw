package sshgw

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

type failedCore struct{ crash bool }

func (f failedCore) Exchange(context.Context, []byte) ([]byte, error) {
	if f.crash {
		panic("fixture")
	}
	return nil, errors.New("fixture")
}

func TestCoreRefusalEvent(t *testing.T) {
	const limit = "command exceeds a limit (64 stages, 512 words)"
	for _, server := range []struct {
		name, fields string
		shadow       bool
	}{
		{"read", "", false}, {"shadow", "", true}, {"filtered", `,"writeDenyTokens":["demo"]`, false}, {"writable", `,"writable":true,"writeUnits":[],"writeDenyTokens":["demo"],"writeRoots":["/srv/app/files"]`, false},
	} {
		reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"` + server.fields + `}]`))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name, command string
			op            p.Op
			crash         bool
			reason        string
		}{
			{"words limit", "echo sample" + strings.Repeat(" x", 511), 0, false, limit},
			{"stage limit", "echo sample" + strings.Repeat(" | cat", 64), 0, false, limit},
			{"words", "echo sample", p.OpWords, false, core.ErrRefused.Error()},
			{"commands", "echo sample", p.OpCommands, false, core.ErrRefused.Error()},
			{"verdict", "echo sample", p.OpVerdict, false, core.ErrRefused.Error()},
			{"panic", "echo sample", p.OpWords, true, core.ErrRefused.Error()},
			{"writes", "ls", p.OpWrites, false, core.ErrRefused.Error()},
		} {
			if tc.op == p.OpWrites && server.fields == "" {
				continue
			}
			t.Run(server.name+"/"+tc.name, func(t *testing.T) {
				var events []DecisionEvent
				f := &fakeTransport{}
				fail := true
				d := core.NewDecider(func(op p.Op) core.Core {
					if fail && op == tc.op {
						return failedCore{tc.crash}
					}
					return core.GoCore{}
				})
				tools, err := NewToolsWithDecider(reg, f, config.Defaults(), server.shadow, func(e DecisionEvent) { events = append(events, e) }, d)
				if err != nil {
					t.Fatal(err)
				}
				got, bad := callTool(t, tools, "execute-command", `{"cmdString":`+quote(tc.command)+`}`)
				if bad || got["error"] != tc.reason || len(events) != 1 || len(f.calls) != 0 {
					t.Fatalf("got %v events %v calls %v", got, events, f.calls)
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
			name, want := long, "path exceeds a limit (4096 bytes)"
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
		{`"readFilePolicy":{"allow":` + list(106, 1) + `,"deny":["x"]}`, ""},
		{`"readFilePolicy":{"allow":` + list(106, 256) + `,"deny":` + list(1, 256) + `}`, ""},
		{`"readFilePolicy":{"allow":` + list(107, 1) + `,"deny":["x"]}`, "107 globs"},
		{`"readFilePolicy":{"deny":` + list(1, 257) + `}`, "256 bytes"},
		{`"writeUnits":` + list(1025, 1), "1024 entries"},
		{`"writeAllow":` + list(1, 4097), "4096 bytes"},
		{`"writeDenyTokens":` + list(1024, 1), "1024 entries"},
		{`"writeUnits":` + list(65, 4096), "262144 bytes"},
	} {
		site, err := registry.ParseSite([]byte(`{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":["demo"]}`))
		if err != nil {
			t.Fatal(err)
		}
		reg, err := site.ParseJSON([]byte(`[{"name":"test-server",` + tc.fields + `}]`))
		if err != nil {
			t.Fatal(err)
		}
		_, err = NewTools(reg, &fakeTransport{}, config.Defaults(), false, nil)
		if tc.want == "" {
			if err != nil {
				t.Fatal(err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "test-server") || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("want %q, got %v", tc.want, err)
		}
	}
}

type testRoute struct{ core.GoCore }

func (testRoute) Name() string { return "example" }

func TestHealthUsesRoute(t *testing.T) {
	tools := testTools(t)
	tools.decider = core.NewDecider(func(op p.Op) core.Core {
		if op == p.OpNames {
			return testRoute{}
		}
		return core.GoCore{}
	})
	recorder := httptest.NewRecorder()
	Handler(tools).ServeHTTP(recorder, httptest.NewRequest("GET", "/healthz", nil))
	var health struct{ Cores map[string]string }
	if err := json.Unmarshal(recorder.Body.Bytes(), &health); err != nil {
		t.Fatal(err)
	}
	if health.Cores["names"] != "example" || health.Cores["words"] != "go" || !maps.Equal(health.Cores, tools.CoreNames()) {
		t.Fatal(health)
	}
}

func TestParentCoreRefusalEvent(t *testing.T) {
	publisher := &Publisher{queue: make(chan brokerEvent, 16)}
	f := &fakeTransport{}
	tools := writeTools(t, f, publisher)
	tools.decider = core.NewDecider(func(op p.Op) core.Core {
		if op == p.OpParents {
			return failedCore{crash: true}
		}
		return core.GoCore{}
	})
	tools.authorize = tools.decider.Command
	var events []DecisionEvent
	tools.emit = func(e DecisionEvent) { events = append(events, e) }
	c := &auditConnection{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		publisher.run(t.Context(), func() (eventConnection, error) { return c, nil })
	}()
	got, bad := callTool(t, tools, "execute-command", `{"cmdString":"echo sample >/srv/app/files/report"}`)
	publisher.StopAccepting()
	<-done
	if bad || got["error"] != core.ErrRefused.Error() || len(events) != 1 || len(f.calls) != 0 {
		t.Fatalf("got %v events %v calls %v", got, events, f.calls)
	}
	e := events[0]
	if e.Verdict != "deny" || e.Tier != "unknown" || e.Enforced == nil || !*e.Enforced || e.Reason != got["error"] || strings.Contains(e.Command, "sample") {
		t.Fatal(e)
	}
	if len(c.payloads) != 2 || !strings.Contains(c.payloads[1], `"decision":"deny"`) {
		t.Fatal(c.payloads)
	}
}

// Capture the local journal separately from the broker payloads.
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

func TestRefusalRecords(t *testing.T) {
	const (
		userInfo = "example:fixture-value"
		url      = "https://" + userInfo + "@host.example/demo"
		read     = "curl -s " + url
		filter   = `,"writeDenyTokens":["demo"]`
		write    = `,"writable":true,"writeUnits":[],"writeRoots":[]`
	)
	site, err := registry.ParseSite([]byte(`{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":["site-block"]}`))
	if err != nil {
		t.Fatal(err)
	}
	// D is a decision, W a write audit. The local journal survives broker absence.
	for _, server := range []struct {
		name, fields, ruleCommand string
		rule, fault               string
		journal                   bool
	}{
		{"read", "", "frobnicate", "D", "D", false},
		{"filtered", filter, read, "W", "DW", true},
		{"writable", write, read + "/site-block", "W", "DW", true},
		{"both", write + filter, read, "W", "DW", true},
	} {
		reg, err := site.ParseJSON([]byte(`[{"name":"default"` + server.fields + `}]`))
		if err != nil {
			t.Fatal(err)
		}
		for _, ending := range []struct {
			name, command, records string
			op                     p.Op
			crash                  bool
		}{
			{"rule", server.ruleCommand, server.rule, 0, false},
			{"limit", read + strings.Repeat(" x", 512), server.fault, 0, false},
			{"error", read, server.fault, p.OpCommands, false},
			{"panic", read, server.fault, p.OpWords, true},
			{"writes", read, server.fault, p.OpWrites, false},
		} {
			if ending.op == p.OpWrites && server.name == "read" {
				continue
			}
			for _, broker := range []bool{true, false} {
				t.Run(server.name+"/"+ending.name+"/broker="+strconv.FormatBool(broker), func(t *testing.T) {
					d := core.NewDecider(func(op p.Op) core.Core {
						if op == ending.op {
							return failedCore{crash: ending.crash}
						}
						return core.GoCore{}
					})
					f := &fakeTransport{}
					var publisher *Publisher
					var emit func(DecisionEvent)
					want := ""
					if broker {
						publisher = &Publisher{queue: make(chan brokerEvent, 8)}
						emit, want = publisher.Emit, ending.records
					}
					tools, err := NewToolsWithDecider(reg, f, config.Defaults(), false, emit, d)
					if err != nil {
						t.Fatal(err)
					}
					tools.SetWritePublisher(publisher)
					var reason string
					line := captureJournal(t, func() {
						got, bad := callTool(t, tools, "execute-command", `{"cmdString":`+quote(ending.command)+`}`)
						reason, _ = got["error"].(string)
						if bad || reason == "" {
							t.Fatal("expected a refusal")
						}
					})
					if len(f.calls) != 0 || strings.Contains(line, "fixture-value") || (line != "") != server.journal {
						t.Fatal("unexpected transport call or journal content")
					}
					check := func(data object, key string) {
						if data[key] != "deny" || data["reason"] != reason {
							t.Error("wrong verdict or reason")
						}
						if (server.journal || ending.name != "rule") && data["command"] != "curl -s https[redacted]" {
							t.Error("wrong audit shortening")
						}
					}
					if server.journal {
						var data object
						if strings.Count(line, "\n") != 1 || json.Unmarshal([]byte(line), &data) != nil {
							t.Fatal("expected one journal record")
						}
						check(data, "decision")
					}
					c := &auditConnection{}
					if broker {
						publisher.StopAccepting()
						publisher.run(t.Context(), func() (eventConnection, error) { return c, nil })
					}
					got := ""
					for i, payload := range c.payloads {
						var event object
						if strings.Contains(payload, "fixture-value") || json.Unmarshal([]byte(payload), &event) != nil {
							t.Fatal("unsafe or malformed broker record")
						}
						switch c.subjects[i] {
						case subjectBase + "deny.cse":
							got += "D"
							check(event["data"].(map[string]any), "verdict")
						case writeSubject + "default":
							got += "W"
							check(event, "decision")
						default:
							t.Error("unexpected subject")
						}
					}
					if got != want {
						t.Errorf("broker records %q, want %q", got, want)
					}
				})
			}
		}
	}
}

// Records at 13cd5ad5. Each column gives the only expected record.
// W is a write denial, D a decision denial, P approval, A allow, - none.
func TestExistingCommandRecords(t *testing.T) {
	const (
		filter = `,"writeDenyTokens":["demo"]`
		write  = `,"writable":true,"writeUnits":[],"writeRoots":[]`
	)
	for column, server := range []struct{ name, fields string }{
		{"read", ""}, {"shadow", ""}, {"filtered", filter}, {"empty", `,"writeDenyTokens":[]`}, {"writable", write}, {"both", write + filter},
	} {
		reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"` + server.fields + `}]`))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ name, cmd, dir, records string }{
			{"verb", "NAME=fixture-value ls", "", "DDDDWW"},
			{"secret", "cat /srv/sample/.env", "", "DDDDWW"},
			{"syntax", "ls |", "", "DDDDWW"},
			{"approval", "systemctl stop fixture", "", "PPPPWW"},
			{"invalid", "", "", "----WW"},
			{"directory", "ls", "relative", "----WW"},
			{"busy", "ls", "", "------"},
			{"unclassified", "frobnicate", "", "----WW"},
			{"allowed", "ls", "", "AAAAAA"},
			{"denied token", "ls demo", "", "AAWAAW"},
		} {
			for _, broker := range []bool{false, true} {
				t.Run(server.name+"/"+tc.name+"/broker="+strconv.FormatBool(broker), func(t *testing.T) {
					var pub *Publisher
					var emit func(DecisionEvent)
					if broker {
						pub = &Publisher{queue: make(chan brokerEvent, 8)}
						emit = pub.Emit
					}
					tools, err := NewTools(reg, &fakeTransport{}, config.Defaults(), server.name == "shadow", emit)
					if err != nil {
						t.Fatal(err)
					}
					tools.SetWritePublisher(pub)
					if tc.name == "unclassified" {
						tools.authorize = func(context.Context, string, string, core.Policy) core.CommandAnswer {
							return core.CommandAnswer{Result: core.Result{Decision: core.Deny}, Rules: rules.Digest}
						}
					}
					args := arguments{text: map[string]*string{"cmdString": &tc.cmd, "directory": &tc.dir}}
					line := captureJournal(t, func() {
						result, _ := tools.execute(t.Context(), args, "test", "peer", func() error {
							if tc.name == "busy" {
								return errors.New("busy")
							}
							return nil
						})
						if tc.name == "verb" && column == 2 && !strings.Contains(result.(toolFailure).Error, "fixture-value") {
							t.Error("caller reason changed")
						}
					})
					want := tc.records[column]
					if (line != "") != (want == 'W') || strings.Contains(line, "fixture-value") || strings.Count(line, "\n") > 1 {
						t.Error("unexpected journal record")
					}
					if !broker {
						return
					}
					pub.StopAccepting()
					var records string
					for record := range pub.queue {
						b, err := json.Marshal(record.envelope("", ""))
						if err != nil || want == 'W' && strings.Contains(string(b), "fixture-value") {
							t.Fatal("unredacted event")
						}
						switch e := record.(type) {
						case DecisionEvent:
							records += map[string]string{"allow": "A", "deny": "D", "requiresApproval": "P"}[e.Verdict]
							if tc.name == "verb" {
								digest := sha256.Sum256([]byte("sshgw.execute-command|default|" + tc.cmd))
								if e.Command != tc.cmd || e.data()["request_digest"] != fmt.Sprintf("%x", digest) {
									t.Error("request digest changed")
								}
							}
						case writeEvent:
							records += "W"
							if e.data["decision"] != "deny" {
								t.Error("wrong write verdict")
							}
						}
					}
					if records == "" {
						records = "-"
					}
					if records != string(want) {
						t.Errorf("records %s, want %c", records, want)
					}
				})
			}
		}
	}
}
