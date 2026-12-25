package sshgw

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"unicode"
	"unicode/utf16"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

// Every value to hide in these tests contains this word.
const canary = "hunter2"

// eventProbe sends commands through the real tool call to a server without and one
// with write access, and keeps what each of them publishes.
type eventProbe struct {
	tools     *Tools
	ssh       *fakeTransport
	acked     bool // Whether the write audit confirms an intent.
	decisions []DecisionEvent
	intents   []object
	writes    []object
}

func newEventProbe(t *testing.T) *eventProbe {
	t.Helper()
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"reads"},{"name":"writes","writable":true,"writeUnits":[],"writeRoots":["/srv/app/files"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	probe := &eventProbe{ssh: &fakeTransport{exec: sshclient.ExecResult{ExitCode: 3, Stdout: "four", Stderr: "six"}}}
	probe.tools, err = NewTools(reg, probe.ssh, config.Defaults(), false, func(e DecisionEvent) {
		e.CorrelationID = "fixture"
		probe.decisions = append(probe.decisions, e)
	})
	if err != nil {
		t.Fatal(err)
	}
	return probe
}

// send returns the answer. It expects exactly one decision or one finished write
// audit.
func (p *eventProbe) send(t *testing.T, server, command string) object {
	t.Helper()
	p.decisions, p.intents, p.writes = nil, nil, nil
	audit := &Publisher{queue: make(chan brokerEvent, 8)}
	p.tools.SetWritePublisher(audit)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for event := range audit.queue {
			switch e := event.(type) {
			case writeIntent:
				p.intents = append(p.intents, e.data)
				e.ready <- p.acked
			case writeEvent:
				p.writes = append(p.writes, maps.Clone(e.data))
			}
		}
	}()
	answer, _ := callTool(t, p.tools, "execute-command", `{"connectionName":"`+server+`","cmdString":`+quote(command)+`}`)
	close(audit.queue)
	<-done
	if len(p.decisions)+len(p.writes) != 1 {
		t.Fatalf("%s: %q: %d decisions and %d write audits", server, command, len(p.decisions), len(p.writes))
	}
	return answer
}

// texts returns every published text that can repeat the caller.
func (p *eventProbe) texts() map[string]string {
	texts := map[string]string{}
	for _, e := range p.decisions {
		data := e.data()
		for _, name := range []string{"command", "verb", "reason"} {
			texts[name] = data[name].(string)
		}
	}
	for _, e := range append(p.intents, p.writes...) {
		texts["write command"] = e["command"].(string)
		if reason, ok := e["reason"]; ok {
			texts["write reason"] = reason.(string)
		}
	}
	return texts
}

// before is the data of a decision event as it was published before the text was
// hidden. Nothing here comes from the event or from the code that builds it.
func before(t *testing.T, server, command string) object {
	t.Helper()
	verdict := gate.CheckDirectory(command, "", gate.NewAuthorizer(mustPolicy(t)).Authorize(command))
	logged := command
	if summary, content := gate.ContentSummary(command); content {
		logged = summary
	} else if server == "writes" {
		logged = auditCommand(command)
	}
	verb := strings.TrimLeftFunc(logged, unicode.IsSpace)
	if end := strings.IndexAny(verb, " \t"); end >= 0 {
		verb = verb[:end]
	}
	if i := strings.LastIndexByte(verb, '/'); i >= 0 && i+1 < len(verb) {
		verb = verb[i+1:]
	}
	shown, units := gate.Sanitize(logged), 0
	for i, r := range shown {
		width := len(utf16.Encode([]rune{r}))
		if units+width > 240 {
			shown = shown[:i] + strings.Repeat("\uFFFD", 240-units) + "\u2026"
			break
		}
		units += width
	}
	label := map[gate.Decision]string{gate.DecisionAllow: "allow", gate.DecisionDeny: "deny", gate.DecisionRequiresApproval: "requiresApproval"}[verdict.Decision]
	return object{
		"rules_sha256": rules.Checksum, "layer": "q2", "question": "command-safety", "surface": "in-mcp-authorizer", "tool": "sshgw.execute-command",
		"server": server, "verb": verb, "verdict": label, "tier": gate.TierLabel(verdict.Tier), "reason": verdict.Reason,
		"command": shown, "correlation_id": "fixture", "mode": "enforce", "enforced": label != "allow",
		"request_digest": fmt.Sprintf("%x", sha256.Sum256([]byte("sshgw.execute-command|"+server+"|"+logged))),
	}
}

func mustPolicy(t *testing.T) *gate.ReadFilePolicy {
	t.Helper()
	policy, err := gate.NewReadFilePolicy(nil)
	if err != nil {
		t.Fatal(err)
	}
	return policy
}

// check compares what was published with the text from before. Nothing new may be
// visible, and nothing outside of these texts may change.
func (p *eventProbe) check(t *testing.T, server, command string) (changed bool) {
	t.Helper()
	for _, e := range append(p.intents, p.writes...) {
		if now, old := e["command"].(string), auditCommand(command); now != old {
			changed = true
			checkShorter(t, command, now, old)
		}
		if digest := fmt.Sprintf("%x", sha256.Sum256([]byte(command))); e["cmd_sha256"] != digest || e["target"] != server {
			t.Fatalf("%s: %q: write audit %v", server, command, e)
		}
	}
	for _, e := range p.decisions {
		now, old := e.data(), before(t, server, command)
		if len(now) != len(old) {
			t.Fatalf("%s: %q: fields %v, were %v", server, command, now, old)
		}
		for name, value := range old {
			if now[name] == value {
				continue
			}
			changed = true
			switch name {
			case "command":
				checkShorter(t, command, now[name].(string), value.(string))
			case "verb":
				if now[name] != hiddenText {
					t.Fatalf("%s: %q: verb %q, was %q", server, command, now[name], value)
				}
			case "reason":
				first, last := strings.IndexByte(value.(string), '\''), strings.LastIndexByte(value.(string), '\'')
				if first < 0 || now[name] != value.(string)[:first]+hiddenText+value.(string)[last+1:] {
					t.Fatalf("%s: %q: reason %q, was %q", server, command, now[name], value)
				}
			default:
				t.Fatalf("%s: %q: %s is %v, was %v", server, command, name, now[name], value)
			}
		}
	}
	return changed
}

// checkShorter requires a beginning of the old text and the marker, which can be
// cut itself at 240 characters.
func checkShorter(t *testing.T, command, now, old string) {
	t.Helper()
	text, cut := strings.CutSuffix(now, "\u2026")
	for n := len(hiddenText); n > 0; n-- {
		if shown, ok := strings.CutSuffix(text, hiddenText[:n]); ok && (cut || n == len(hiddenText)) && strings.HasPrefix(old, shown) {
			return
		}
	}
	t.Fatalf("%q: %q is no beginning of %q", command, now, old)
}

func TestEventHidesCredentials(t *testing.T) {
	long := strings.Repeat("x", 3000)
	probe := newEventProbe(t)
	for command, want := range map[string]string{
		"curl https://u:hunter2@h.example/x":                 "curl https://[redacted]",
		"curl https://hunter2@h.example":                     "curl https://[redacted]",
		"curl https://u:a/hunter2@h.example":                 "curl https://[redacted]",
		"curl https://u:a@hunter2@h.example":                 "curl https://[redacted]",
		"curl 'https://u:my hunter2@h.example/'":             "curl 'https://[redacted]",
		"curl https://u:' hunter2'@h.example":                "curl https://[redacted]",
		"curl https:''//u:hunter2@h.example":                 "curl https:''//[redacted]",
		"curl https:/''/u:hunter2@h.example":                 "curl https:/''/[redacted]",
		`curl "https:/"\/u:hunter2@h.example`:                "[redacted]", // The shell rules refuse a backslash, so nothing is shown.
		"curl https://u:hunter2" + long + "@h.example":       "curl https://[redacted]",
		"curl -s https://u:hunter2@h.example/etc/shadow":     "curl -s https://[redacted]",
		"curl 'https://u:hunter2@h.example/?token=hunter2'":  "curl 'https://[redacted]",
		"curl 'https://h.example/?token=hunter2'":            "curl 'https://h.example/?token= [redacted]",
		"demo --password hunter2":                            "demo --pass[redacted]",
		"demo --pass'word' hunter2":                          "demo --pass[redacted]",
		"demo '--passphrase=hunter2' next":                   "demo '--pass[redacted]",
		"demo --db-password hunter2":                         "demo --db-pass[redacted]",
		"demo --api-key hunter2":                             "demo --api-key[redacted]",
		"demo --auth-token hunter2":                          "demo --auth-token[redacted]",
		"PGPASSWORD=hunter2 psql":                            "PGPASSWORD=[redacted]",
		"PGPASS'WORD'='hunter2' psql":                        "PGPASS'WORD'=[redacted]",
		"/opt/hunter2//u:hunter2@h.example/x arg":            "/opt/hunter2//[redacted]",
		"env AWS_SECRET_ACCESS_KEY=hunter2 aws":              "env AWS_SECRET_ACCESS_KEY=[redacted]",
		"demo DB_PWD=hunter2":                                "demo DB_PWD=[redacted]",
		"demo GH_TOKEN=hunter2":                              "demo GH_TOKEN=[redacted]",
		"demo X_SECRET=hunter2":                              "demo X_SECRET=[redacted]",
		"demo X_CRED=hunter2":                                "demo X_CRED=[redacted]",
		"demo X_AUTH=hunter2":                                "demo X_AUTH=[redacted]",
		"demo X_BEARER=hunter2":                              "demo X_BEARER=[redacted]",
		"demo --db.password hunter2":                         "demo --db.pass[redacted]",
		"curl -d 'user[password]=hunter2' https://h.example": "curl -d 'user[password]=[redacted]",
		"demo 'a[auth][0]' = hunter2":                        "demo 'a[auth][0]' =[redacted]",
		"demo --key:hunter2-token x":                         "demo --key:[redacted]",
		"demo DB_KEY = hunter2":                              "demo DB_KEY =[redacted]",
		"demo db.password.main: hunter2":                     "demo db.password.main:[redacted]",
		"cat password = /root/.ssh/hunter2":                  "cat password = [redacted]", // The reason quotes the path.
		`demo '{"token": "hunter2"}'`:                        `demo '{"token":[redacted]`,
		"demo Authorization: Bearer hunter2":                 "demo Authorization: [redacted]",
		"password = hunter2 and hunter2":                     "password = [redacted]",
		"password:hunter2 x":                                 "password: [redacted]",
		"KEY='-----BEGIN PRIVATE KEY-----hunter2' x":         "KEY=[redacted]",
		"demo '-----BEGIN PRIVATE KEY-----hunter2":           "[redacted]", // Not closed, so the summary hides it all.
		"demo '-----BEGIN PRIVATE KEY----- hunter2'":         "demo '-----BEGIN [redacted]",
	} {
		for _, server := range []string{"reads", "writes"} {
			answer := probe.send(t, server, command)
			probe.check(t, server, command)
			for name, text := range probe.texts() {
				if strings.HasPrefix(command, "/opt/") {
					text = strings.TrimPrefix(text, "/opt/"+canary) // Stands before the mark.
				}
				if strings.Contains(text, canary) {
					t.Errorf("%s: %q: %s shows the value: %q", server, command, name, text)
				}
			}
			for _, e := range probe.decisions {
				// The rule of the write audit can hide more on the other server.
				if got := e.data()["command"]; server == "reads" && got != want {
					t.Errorf("%q: command %q, want %q", command, got, want)
				}
				if reason := before(t, server, command)["reason"]; e.Verdict != "allow" && answer["error"] != reason {
					t.Errorf("%s: %q: the caller got %q, want %q", server, command, answer["error"], reason)
				}
			}
		}
	}
}

func TestEventKeepsHarmlessText(t *testing.T) {
	probe := newEventProbe(t)
	for _, command := range []string{
		"curl https://h.example:8080/x", "journalctl -u user@1000.service", "journalctl _SYSTEMD_UNIT=cron.service",
		"systemctl status token-refresh", "zfs list tank/data@monday", "ls -la /srv/passwords", "cat /srv//a", "frobnicate --keep x", "ls --sort=token-name",
		"grep -n connectionName /srv/hooks/ask.py", "ls " + strings.Repeat("\U0001f600", 200), "ls x" + strings.Repeat("\U0001f600", 200),
	} {
		for _, server := range []string{"reads", "writes"} {
			probe.send(t, server, command)
			if probe.check(t, server, command) {
				t.Errorf("%s: %q: now %q", server, command, probe.texts())
			}
		}
	}
}

// What stands before the mark stays.
func TestEventKeepsTextBeforeTheMark(t *testing.T) {
	probe := newEventProbe(t)
	probe.send(t, "reads", "/usr/bin/curl https://u:hunter2@h.example/x")
	if texts := probe.texts(); texts["verb"] != "curl" || texts["command"] != "/usr/bin/curl https://[redacted]" {
		t.Errorf("now %q", texts)
	}
}

// A write that carries content shows its target and none of the content, also
// when the content is a protected path that a refusal would repeat. The target
// stays even behind a credential: an audit has to name the file.
func TestEventHidesContent(t *testing.T) {
	probe := newEventProbe(t)
	for _, content := range []string{"hunter2", "PASSWORD=hunter2", "https://u:hunter2@h.example", "/root/.ssh/hunter2"} {
		for server, name := range map[string]string{"reads": "command", "writes": "write command"} {
			probe.send(t, server, "echo "+content+" > /srv/app/files/x")
			probe.check(t, server, "echo "+content+" > /srv/app/files/x")
			texts := probe.texts()
			if texts[name] != "echo > /srv/app/files/x" {
				t.Errorf("%s: %q", server, texts)
			}
			for field, text := range texts {
				if strings.Contains(text, canary) {
					t.Errorf("%s: %q: %s shows the content: %q", server, content, field, text)
				}
			}
		}
	}
}

// Every field of a confirmed and finished write, and of a refused one.
func TestEventWriteAuditFields(t *testing.T) {
	probe := newEventProbe(t)
	probe.acked = true
	for _, c := range []struct {
		command, logged string
		intent, final   object
	}{
		{"echo hunter2 > /srv/app/files/x", "echo > /srv/app/files/x", object{"phase": "intent", "decision": "allow"},
			object{"phase": "completion", "decision": "allow", "exit_code": 3, "bytes_out": 7}},
		{"touch /srv/app/files/x", "touch /srv/app/files/x", object{"phase": "intent", "decision": "allow"},
			object{"phase": "completion", "decision": "allow", "exit_code": 3, "bytes_out": 7}},
		{"demo https://u:a/hunter2@h.example", "demo https://[redacted]", nil,
			object{"decision": "deny", "bytes_out": 0, "reason": "unsupported or unsafe write operation"}},
	} {
		probe.ssh.calls, probe.ssh.command = nil, ""
		probe.send(t, "writes", c.command)
		events := []object{c.final}
		if c.intent != nil {
			events = []object{c.intent, c.final}
			if probe.ssh.command != c.command {
				t.Errorf("%q: ran %q", c.command, probe.ssh.command)
			}
		}
		got := append(probe.intents, probe.writes...)
		if len(got) != len(events) {
			t.Fatalf("%q: %v", c.command, got)
		}
		for i, want := range events {
			want["caller"], want["peer"], want["target"], want["command"] = "192.0.2.1", "192.0.2.1", "writes", c.logged
			want["rules_sha256"], want["cmd_sha256"] = rules.Checksum, fmt.Sprintf("%x", sha256.Sum256([]byte(c.command)))
			for _, name := range []string{"id", "ts", "duration_ms"} {
				if _, ok := got[i][name]; !ok && (name != "duration_ms" || want["phase"] != "intent") {
					t.Errorf("%q: no %s in %v", c.command, name, got[i])
				}
				delete(got[i], name)
			}
			if !reflect.DeepEqual(got[i], want) {
				t.Errorf("%q: %v, want %v", c.command, got[i], want)
			}
		}
	}
}

// Generated commands go through the real authorization on both kinds of server.
// Each event is compared with the one from before, and nothing behind a planted
// credential may be visible in it.
func TestEventNeverShowsMore(t *testing.T) {
	parts := []string{
		" ", " ", " ", " ", "'", "\"", "=", ":", "@", "/", "//", "\\", "\u200c", "\u00e9", " | ", " > /srv/x ", " && ",
		"https://", "--pass", "--password=", "-p", "password=", "TOKEN: ", "PGPASSWORD=", "api_key=", "bearer",
		"-----BEGIN PRIVATE KEY-----", "-----END PRIVATE KEY-----", "ls ", "cat /etc/hosts", "cat /etc/shadow", "curl ", "echo ", "word",
		"/usr/bin/", strings.Repeat("x", 230), strings.Repeat("y", 1990),
	}
	planted := []string{"https://u:" + canary + "@h ", "--password " + canary, "PGPASSWORD=" + canary, "token: " + canary, "https:/''/" + canary + "@h"}
	random := rand.New(rand.NewPCG(1, 2))
	changed := map[string]int{}
	probe := newEventProbe(t)
	for range 300 {
		var b strings.Builder
		for range random.IntN(8) {
			b.WriteString(parts[random.IntN(len(parts))])
		}
		b.WriteString(planted[random.IntN(len(planted))])
		for range random.IntN(5) {
			b.WriteString(parts[random.IntN(len(parts))])
		}
		for _, server := range []string{"reads", "writes"} {
			probe.send(t, server, b.String())
			if probe.check(t, server, b.String()) {
				changed[server]++
			}
			for name, text := range probe.texts() {
				if strings.Contains(text, canary) {
					t.Fatalf("%s: %q: %s shows the value: %q", server, b.String(), name, text)
				}
			}
		}
	}
	if changed["reads"] == 0 || changed["writes"] == 0 {
		t.Fatalf("no text was shortened: %v", changed)
	}
	t.Logf("shorter than before: %v", changed)
}
