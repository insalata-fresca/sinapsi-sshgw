package sshgw

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"slices"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

// Each place where a refusal can repeat the caller, from the tool call to the
// broker payload, the local journal and the log.
func TestEventPlaces(t *testing.T) {
	const (
		url    = "curl https://u:a/hunter2@h.example"
		cut    = "curl https://[redacted]"
		first  = "TOKEN=hunter2 ls"
		option = "demo --db.password hunter2"
		short  = "demo -p hunter2"
		target = "echo hunter2 > /srv/app/files/x"
		none   = "[decision unavailable]"
		// The audit text ends at -p and loses the sign that closes the address.
		late   = "ls https://u:hunter2 -p x@h.example"
		filter = `,"writeDenyTokens":["demo-word"]`
		write  = `,"writable":true,"writeUnits":[],"writeRoots":["/srv/app/files"]`
	)
	refused, limit := core.ErrRefused.Error(), "command exceeds a limit (64 stages, 512 words)"
	failing := func(op p.Op) func(*testing.T) *core.Decider {
		return func(*testing.T) *core.Decider {
			return core.NewDecider(func(asked p.Op) core.Core {
				if asked == op {
					return failedCore{}
				}
				return core.GoCore{}
			})
		}
	}
	external := func(mode string, compare bool) func(*testing.T) *core.Decider {
		return func(t *testing.T) *core.Decider { return fixtureDecider(t, mode, compare, 1000) }
	}
	if logged := auditCommand(late); logged != "ls https://u:hunter2[redacted]" || credentialMark(logged) >= 0 {
		t.Fatalf("the audit text %q still holds the sign", logged)
	}
	border := "demo " + strings.Repeat("x", 221) + " https://" // 235 units
	decision := func(command, verb, reason string) object {
		return object{"command": command, "verb": verb, "reason": reason}
	}
	audit := func(command, reason string) object { return object{"command": command, "reason": reason} }
	for _, tc := range []struct {
		name, fields, command string
		decider               func(*testing.T) *core.Decider
		want                  []object
		answer                string // Empty when the caller gets the last reason.
	}{
		{"core fails", filter, url, failing(p.OpWords), []object{decision(cut, "curl", refused), audit(cut, refused)}, ""},
		{"core fails, first word", filter, first, failing(p.OpCommands), []object{decision("[redacted]", "[redacted]", refused), audit("[redacted]", refused)}, ""},
		{"core fails, option", write, option, failing(p.OpVerdict), []object{decision("demo --db.[redacted]", "demo", refused), audit("demo --db.[redacted]", refused)}, ""},
		{"core fails, content", write, target, failing(p.OpWrites), []object{decision("echo > /srv/app/files/x", "echo", refused), audit("echo > /srv/app/files/x", refused)}, ""},
		{"limit", "", url + strings.Repeat(" x", 512), builtinCore, []object{decision(cut, "curl", limit)}, ""},
		{"limit, sign behind the audit cut", write, late + strings.Repeat(" x", 512), builtinCore, []object{decision("ls https://[redacted]", "ls", limit), audit("ls https://[redacted]", limit)}, ""},
		{"read, sign behind the audit cut", write, late, builtinCore, []object{
			{"command": "ls https://[redacted]", "verb": "ls", "reason": "", "verdict": "allow", "enforced": false}}, ""},
		{"marker across the length limit", "", border + "u:hunter2@h.example", builtinCore, []object{
			decision(border+"[reda\u2026", "demo", "[redacted] is not a recognised read command")}, "'demo' is not a recognised read command"},
		{"parent core fails", write, target, failing(p.OpParents), []object{
			{"command": "echo > /srv/app/files/x", "phase": "intent"}, decision("echo > /srv/app/files/x", "echo", refused), audit("echo > /srv/app/files/x", refused)}, ""},
		{"compared core differs", filter, url, external("different", true), []object{decision(none, "[decision", core.ErrDisagree.Error()), audit(none, core.ErrDisagree.Error())}, ""},
		{"compared parent differs", write, target, external("different-parent", true), []object{
			{"command": "[decision pending]", "phase": "intent"}, decision(none, "[decision", core.ErrDisagree.Error()), audit(none, core.ErrDisagree.Error())}, ""},
		{"external core fails", write, url, external("bad-writes", false), []object{decision(none, "[decision", refused), audit(none, refused)}, ""},
		{"external reason", "", url, external("tell-commands", false), []object{decision(cut, "curl", hiddenText)}, "no: " + url},
		{"external reason, harmless", "", "ls /srv/a", external("tell-commands", false), []object{decision("ls /srv/a", "ls", "no: ls /srv/a")}, ""},
		{"external write reason", write, url, external("tell-writes", false), []object{audit(cut, hiddenText)}, "no: " + url},
		{"external write reason, content", write, target, external("tell-writes", false), []object{audit("echo > /srv/app/files/x", hiddenText)}, "no: " + target},
		{"external write reason, short option", write, short, external("tell-writes", false), []object{audit("demo[redacted]", hiddenText)}, "no: " + short},
		{"external write reason, harmless", write, "touch /srv/a", external("tell-writes", false), []object{audit("touch /srv/a", "no: touch /srv/a")}, ""},
		{"external core, reason from Go", "", "TOKEN=hunter2 x", external("normal", false), []object{decision("TOKEN= [redacted]", hiddenText, "[redacted] is not a recognised read command")}, "'TOKEN=hunter2' is not a recognised read command"},
		{"filter", filter, url + "/demo-word", builtinCore, []object{audit(cut, "server denied command token")}, ""},
		{"invalid command", write, url + "\n", builtinCore, []object{audit("[redacted]", "invalid command or working directory")}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			old := log.Writer()
			log.SetOutput(&logs)
			defer log.SetOutput(old)
			reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"` + tc.fields + `}]`))
			if err != nil {
				t.Fatal(err)
			}
			publisher := &Publisher{queue: make(chan brokerEvent, 16)}
			transport := &fakeTransport{}
			tools, err := NewToolsWithDecider(reg, transport, config.Defaults(), false, publisher.Emit, tc.decider(t))
			if err != nil {
				t.Fatal(err)
			}
			tools.SetWritePublisher(publisher)
			c := &auditConnection{}
			done := make(chan struct{})
			go func() {
				defer close(done)
				publisher.run(t.Context(), func() (eventConnection, error) { return c, nil })
			}()
			var got object
			journal := captureJournal(t, func() {
				got, _ = callTool(t, tools, "execute-command", `{"cmdString":`+quote(tc.command)+`}`)
			})
			publisher.StopAccepting()
			<-done
			executed := 0
			if tc.want[0]["verdict"] == "allow" {
				executed = 1
			}
			if len(transport.calls) != executed || len(c.payloads) != len(tc.want) {
				t.Fatalf("calls %v, records %v", transport.calls, c.payloads)
			}
			if all := strings.Join(c.payloads, "") + journal + logs.String(); strings.Contains(all, canary) {
				t.Errorf("shows the value: %s", all)
			}
			lines := strings.Split(strings.TrimSpace(journal), "\n")
			for i, want := range tc.want {
				var record object
				if err := json.Unmarshal([]byte(c.payloads[i]), &record); err != nil {
					t.Fatal(err)
				}
				if data, ok := record["data"].(map[string]any); ok {
					// The digest still covers the text from before it was hidden.
					logged := auditCommand(tc.command)
					if want["command"] == none {
						logged = none
					} else if tc.fields == "" && want["reason"] != limit {
						logged = tc.command // An ordinary decision on a read server.
					}
					if data["request_digest"] != fmt.Sprintf("%x", sha256.Sum256([]byte("sshgw.execute-command|default|"+logged))) {
						t.Error("request digest changed")
					}
					if _, ok := want["verdict"]; !ok && (data["verdict"] != "deny" || data["enforced"] != true) {
						t.Errorf("record %d: verdict %v, enforced %v", i, data["verdict"], data["enforced"])
					}
					record = data
				} else if verdict := map[bool]string{true: "allow", false: "deny"}[want["phase"] == "intent"]; record["decision"] != verdict {
					t.Errorf("record %d: audit decision %v, want %s", i, record["decision"], verdict)
				} else if record["cmd_sha256"] != fmt.Sprintf("%x", sha256.Sum256([]byte(tc.command))) {
					t.Error("command digest changed")
				} else if !slices.Contains(lines, c.payloads[i]) {
					t.Error("the journal differs from the broker record")
				}
				for name, value := range want {
					if record[name] != value {
						t.Errorf("record %d: %s is %q, want %q", i, name, record[name], value)
					}
				}
			}
			answer := tc.answer
			if answer == "" {
				answer = tc.want[len(tc.want)-1]["reason"].(string)
			}
			if executed == 1 {
				if got["ok"] != true || transport.command != tc.command {
					t.Errorf("got %v, ran %q", got, transport.command)
				}
			} else if got["error"] != answer {
				t.Errorf("the caller got %q, want %q", got["error"], answer)
			}
		})
	}
}

func builtinCore(*testing.T) *core.Decider { return core.Builtin() }
