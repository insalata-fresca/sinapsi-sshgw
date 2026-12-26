package sshgw

import (
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// v0.3.1 refused these reads on every server with writable or writeDenyTokens.
// The common read rules now apply. Tell the owner before serving.
func TestNoSilentOpening(t *testing.T) {
	for _, tc := range []struct{ name, reg, cmd string }{
		{"writable, system folder", `[{"name":"default","writable":true,"writeUnits":[],"writeRoots":["/srv/demo/app"]}]`, "cat /etc/cron.d/demo"},
		{"words, system folder", `[{"name":"default","writeDenyTokens":["other"]}]`, "cat /etc/systemd/system/demo.service"},
		{"writable, allowlist over the default refusals", `[{"name":"default","writable":true,"writeUnits":[],"writeRoots":["/srv/demo/app"],"readFilePolicy":{"allow":["/srv/**"]}}]`, "cat /srv/demo/app/demo.db"},
		{"words, allowlist over the default refusals", `[{"name":"default","writeDenyTokens":["other"],"readFilePolicy":{"allow":["/srv/**"]}}]`, "cat /srv/demo/app/demo.sqlite"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reg, err := testSite(t).ParseJSON([]byte(tc.reg))
			if err != nil {
				t.Fatal(err)
			}
			f := &fakeTransport{}
			tools, err := testGateway(t, reg, f, config.Defaults(), false, nil)
			if err != nil {
				t.Fatal(err)
			}
			out, _ := callTool(t, tools, "execute-command", `{"cmd":`+quote(tc.cmd)+`}`)
			if out["ok"] != true || len(f.calls) != 1 {
				t.Fatal(out)
			}
			line, err := checkLine(t, tc.reg)
			if err != nil || !strings.Contains(line, "more files can be read here than with v0.3.1") || !strings.Contains(line, "docs/upgrading.md") {
				t.Fatal(line, err)
			}
		})
	}
}

// v0.3.1 refused a control character in the path of read_file.
func TestReadFileControlCharacter(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"}]`))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTransport{}
	var events []DecisionEvent
	tools, err := testGateway(t, reg, f, config.Defaults(), false, func(e DecisionEvent) { events = append(events, e) })
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/srv/demo/a\nb", "/etc/ssl/private/a\nb"} {
		f.calls = nil
		events = nil
		callTool(t, tools, "read_file", `{"connectionName":"default","remotePath":`+quote(path)+`}`)
		if len(events) != 1 || events[0].Answer.Code != v.ControlCharacter || events[0].QuestionSHA256 != "" {
			t.Fatalf("expected control character refusal: %v", events)
		}
		if len(f.calls) != 0 {
			t.Errorf("%q reached the server", path)
		}
	}
}

func TestReadExceptions(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default","writeDenyTokens":["other"],"readFilePolicy":{"allow":["/srv/**"],"deny":["/srv/demo/**.db"]}}]`))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTransport{}
	tools, err := testGateway(t, reg, f, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, ext := range []string{".db", ".creds"} {
		out, _ := callTool(t, tools, "execute-command", `{"cmd":"cat /srv/demo/app/demo`+ext+`"}`)
		if out["ok"] != false || len(f.calls) != 0 {
			t.Fatal(ext, out)
		}
	}
}

func TestUpgradeReadCommands(t *testing.T) {
	f := &fakeTransport{}
	tools := fixtureTools(t, f, false, nil)
	for _, cmd := range []string{"cat /srv/demo/sample | strings -a", "od -x /srv/demo/sample", "hexdump -C /srv/demo/sample", "ps -e -o pid,user,comm", "ps -eo pid,user,pcpu,rss,comm", "last", "hostnamectl status", "pgrep demo", "pgrep -x demo", "who", "tail -n 20 /srv/demo/sample", "od -a /srv/demo/sample", "od -b /srv/demo/sample"} {
		out, _ := callTool(t, tools, "execute-command", `{"cmd":`+quote(cmd)+`}`)
		if out["ok"] != true || f.command != cmd {
			t.Error(cmd, out)
		}
	}
	for _, cmd := range []string{"ps aux", "ps -ef", "top -bn1", "docker stats --no-stream", "lsof", "pgrep", "last -n 5", "w", "hostnamectl", "tail -f /srv/demo/sample", "strings /srv/demo/sample"} {
		f.calls = nil
		out, _ := callTool(t, tools, "execute-command", `{"cmd":`+quote(cmd)+`}`)
		if out["ok"] != false || len(f.calls) > 0 {
			t.Error(cmd, out)
		}
	}
}
