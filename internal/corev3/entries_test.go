package corev3_test

import (
	"os"
	"strings"
	"testing"

	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// Feed the manual examples to the decision core only.
func TestManualEntries(t *testing.T) {
	data, err := os.ReadFile("../../spec/table-format.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(data), "| Command that should run | Entry |")
	if !ok {
		t.Fatal("missing example table")
	}
	block, _, _ := strings.Cut(section, "\n\n")
	rows := strings.Split(block, "\n")[2:]
	entries := []c.RunEntry{
		{Words: []string{"zfs", "destroy"}, Effect: 2, Args: []string{"demo/backup/*@auto-*"}},
		{Words: []string{"systemctl", "restart"}, Effect: 2, Args: []string{"demo.service"}},
		{Words: []string{"rm"}, Effect: 2, Options: []string{"-f"}, Args: []string{"/srv/demo/cache/*"}},
		{Words: []string{"cp"}, Effect: 2, Args: []string{"/srv/demo/live.conf", "/srv/demo/backup/*"}},
	}
	if len(rows) != len(entries) {
		t.Fatal("manual entries changed")
	}
	r := publicRules(t)
	if err := c.CheckRuns(r.Table, entries); err != nil {
		t.Fatal(err)
	}
	q := c.Request{Op: c.Decide, Table: r.Table, Policy: r.Policy, Server: c.Server{Runs: entries, Roots: []string{"/srv/demo"}, Units: []string{"demo.service"}}}
	for i, row := range rows {
		q.Command = strings.Split(row, "\x60")[1]
		a, _ := c.Explain(q)
		if a.Code != c.RunsUnasked || int(a.Detail) != i {
			t.Errorf("example %d: %+v", i, a)
		}
	}
	for _, cmd := range []string{"cp /srv/demo/backup/a /srv/demo/live.conf", "zfs destroy demo/backup/b/a@auto-1"} {
		q.Command = cmd
		if a, _ := c.Explain(q); a.Decision != c.Approval {
			t.Error(cmd, a)
		}
	}
	q.Server.Runs = []c.RunEntry{{Words: []string{"tee"}, Effect: 2, Options: []string{"-a"}, Args: []string{"/srv/demo/*"}}}
	for cmd, want := range map[string]byte{"tee -a /srv/demo/note": c.Allow, "tee /srv/demo/note": c.Approval} {
		q.Command = cmd
		if a, _ := c.Explain(q); a.Decision != want {
			t.Error(cmd, a)
		}
	}
}
