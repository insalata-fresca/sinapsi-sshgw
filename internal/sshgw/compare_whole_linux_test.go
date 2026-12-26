package sshgw

import (
	"errors"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// The two answers differ only behind the verdict: one leaves out the files to
// look at.
func TestCompareWholeAnswer(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(touchRuns))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTransport{}
	d := fixtureDecider(t, "no-checks", true, 5000)
	tools, err := NewToolsWithDecider(reg, f, config.Defaults(), false, nil, d)
	if err != nil {
		t.Fatal(err)
	}
	tools.SetWritePublisher(ackingPublisher(t))
	q := tools.targets["default"].question(v.Decide, tools.rules.TableID)
	q.Command, q.Table = "touch /srv/demo/note", tools.rules.Table.RowsFor("touch")
	if _, err := d.Ask(t.Context(), q); !errors.Is(err, core.ErrDisagree) {
		t.Error(err)
	}
	if out, _ := callTool(t, tools, "execute-command", `{"cmd":"touch /srv/demo/note"}`); out["ok"] == true || len(f.calls) != 0 {
		t.Fatal(out, f.calls)
	}
}
