package corev3

import (
	"os"
	"strings"
	"testing"
	"time"
)

// This fixture uses only the public, unquoted policy lines.
func costQuestions(t testing.TB) [][]byte {
	t.Helper()
	data, err := os.ReadFile("../../rules/table/00-policy.txt")
	if err != nil {
		t.Fatal(err)
	}
	var p Policy
	names := strings.Fields("protected safe globalDeny globalAllowOverride allow deny walk writable noWrite writeWalk noUpload unitDeny")
	lists := map[string]*[]string{}
	for i, list := range p.Lists() {
		lists[names[i]] = list
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		if !strings.HasPrefix(line, "policy ") {
			continue
		}
		f := strings.Fields(line)
		if len(f) < 3 || lists[f[1]] == nil || strings.Contains(line, "\"") {
			t.Fatal("unexpected policy syntax")
		}
		a := lists[f[1]]
		*a = append(*a, f[2:]...)
	}
	n := leaf("demo", Arg{Kind: Text})
	n.Max = 255
	q := Request{Op: Decide, Policy: p, Table: Table{Nodes: []Node{n}}}
	var out [][]byte
	for _, tc := range []struct{ dir, cmd string }{
		{"/srv/demo", "demo list ordinary.txt"},
		{"/srv/demo", "demo " + longWord("A") + " " + longWord("B")},
		{"/" + strings.Repeat("D", 999), "demo" + strings.Repeat(" a", 32)},
	} {
		q.Directory = tc.dir
		q.Command = tc.cmd
		body, err := EncodeRequest(q)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, body)
	}
	return out
}
func longWord(c string) string { return c + "=" + strings.Repeat(c, 3998) }
func BenchmarkCost(b *testing.B) {
	for i, body := range costQuestions(b) {
		b.Run([]string{"ordinary", "two_long", "long_directory"}[i], func(b *testing.B) {
			for j := 0; j < b.N; j++ {
				a := Core(body)
				if len(a) < 34 || a[0] != OK || a[33] != Allow {
					b.Fatalf("unexpected response %x", a)
				}
			}
		})
	}
}

func TestLongWordCost(t *testing.T) {
	body := costQuestions(t)[1]
	q, status := DecodeRequest(body)
	words, code, _ := Words(q.Command)
	if status != OK || code != Understood || len(words) != 1 || len(words[0]) != 3 {
		t.Fatal("invalid fixture")
	}
	for _, w := range words[0][1:] {
		if len(w) != 4000 || len(candidates(w)) != 2 {
			t.Fatal("fixture size")
		}
	}
	start := time.Now()
	answer := Core(body)
	elapsed := time.Since(start)
	r, err := DecodeResponse(Decide, answer)
	if err != nil || r.Status != OK || r.Decision != Allow {
		t.Fatal(r, err)
	}
	// Allow headroom for shared runners and instrumentation.
	t.Logf("two long words took %v", elapsed)
	if !RaceEnabledForTest && elapsed > 2*time.Second {
		t.Fatalf("two long words took %v", elapsed)
	}
}
