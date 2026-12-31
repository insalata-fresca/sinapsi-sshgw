package sshgw

import (
	"context"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// The text and the folder in the question are those that the transport gets,
// byte for byte, also with spaces around them.
func TestJudgedTextIsSentText(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"}]`))
	if err != nil {
		t.Fatal(err)
	}
	var asked v.Request
	d := core.NewDecider(testEngine(func(_ context.Context, b []byte) ([]byte, error) {
		if q, status := v.DecodeRequest4(b); status == v.OK && q.Op == v.Decide {
			asked = q
		}
		return v.Core4(b), nil
	}))
	f := &fakeTransport{}
	tools, err := NewToolsWithDecider(reg, f, config.Defaults(), false, nil, d)
	if err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"ls /srv/demo", "  ls  /srv/demo ", "ls '/srv/demo' ; echo  'a  b' "} {
		f.calls = nil
		out, _ := callTool(t, tools, "execute-command", `{"cmd":`+quote(cmd)+`,"directory":"/srv/demo"}`)
		if out["ok"] != true || len(f.calls) != 1 {
			t.Fatal(cmd, out)
		}
		if asked.Command != cmd || f.command != cmd || asked.Directory != "/srv/demo" || f.directory != "/srv/demo" {
			t.Errorf("asked %q in %q, sent %q in %q", asked.Command, asked.Directory, f.command, f.directory)
		}
	}
}
