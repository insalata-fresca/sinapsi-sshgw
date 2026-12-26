package rulefile

import (
	"crypto/sha256"
	"os"
	"strings"
	"testing"

	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

func sourceFile(t *testing.T, data string) string {
	t.Helper()
	path := t.TempDir() + "/table.txt"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckAllExamples(t *testing.T) {
	data := "tool demo\nsource manual\ntrial none: example\nrow demo : leaf 0-0\nopt -a either number selector dash\npass demo -z\nrefuse demo\n"
	r, err := Read(sourceFile(t, data))
	if err == nil || len(r.Table.Nodes) != 0 {
		t.Fatal("bad input must not return usable rules")
	}
	for _, msg := range []string{":5: dash must", ":6: pass refused: UNKNOWN_OPTION at stage 0 word 1", ":7: invalid refuse: UNDERSTOOD"} {
		if !strings.Contains(err.Error(), msg) {
			t.Errorf("missing %q in %v", msg, err)
		}
	}
}

func TestRuleSources(t *testing.T) {
	a := "words fields NAME SIZE\nblock common\nopt -q none\nend\n"
	b := "tool demo\nsource manual\ntrial none: demo\nrow demo : leaf 0-0\nuse common\nopt -p either list(, @fields)\nopt -a either text # literal \" in prose (é\npass demo -pNAME,SIZE\nrefuse demo -pOTHER\n"
	r, err := Read(sourceFile(t, a), sourceFile(t, b))
	if err != nil {
		t.Fatal(err)
	}
	if r.TableID != sha256.Sum256([]byte(a+b)) {
		t.Fatal("input hash")
	}
	body, status := c.TableBody(r.TableID, r.Table)
	if status != c.OK || c.Core(body)[0] != c.OK {
		t.Fatal("table wire")
	}
	for _, edit := range []struct{ from, to string }{
		{"# literal \" in prose (é", ""}, {"# literal \" in prose (é", "# "}, {"list(, @fields)", "path("},
		{"-pNAME,SIZE", "-pNAME,OTHER"}, {"refuse demo -pOTHER", "refuse other"},
	} {
		if _, err := Read(sourceFile(t, a+strings.Replace(b, edit.from, edit.to, 1))); err == nil {
			t.Errorf("accepted %q", edit.to)
		}
	}
}

func TestRawExampleBytes(t *testing.T) {
	p := parser{current: &row{}}
	p.statement("pass   demo 'x'  ")
	if got := p.current.examples[0].command; got != "  demo 'x'  " {
		t.Fatalf("lost bytes: %q", got)
	}
}
