package rulefile

import (
	"os"
	"strings"
	"testing"
)

func TestManual(t *testing.T) {
	data, e := os.ReadFile("../../spec/table-format.md")
	if e != nil {
		t.Fatal(e)
	}
	sample := strings.Split(string(data), "\x60\x60\x60")[1]
	for _, tc := range []struct{ old, new string }{
		{"", ""}, {"word(json plain)", "word()"}, {"use common", "use other"}, {"@demo-fields", "@unknown"}, {"slot pattern(some(a-z A-Z 0-9 chars(\"._-\")))", "slot text"}, {"leaf 0-1", "leaf 2-1"}, {"group", "leaf 0-0"}, {"--limit", "--quiet"}, {"needs(--output)", "needs(--other)"}, {"source", "other"}, {"trial", "other"},
	} {
		path := t.TempDir() + "/rules.txt"
		if err := os.WriteFile(path, []byte(strings.Replace(sample, tc.old, tc.new, 1)), 0600); err != nil {
			t.Fatal(err)
		}
		r, err := Read(path)
		if tc.old == "" {
			if err != nil || len(r.Table.Nodes) != 3 {
				t.Fatal(err)
			}
		} else if err == nil {
			t.Errorf("accepted change %q to %q", tc.old, tc.new)
		}
	}
}
