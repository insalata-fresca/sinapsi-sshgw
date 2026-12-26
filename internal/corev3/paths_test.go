package corev3

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestLower(t *testing.T) {
	b, err := os.ReadFile("../../docs/rattle-stage1-unicode15-lower.tsv")
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(b)) != "9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf" {
		t.Fatal("lower table checksum", err)
	}
	var got strings.Builder
	for r := rune(0); r <= 65535; r++ {
		if r >= 0xd800 && r <= 0xdfff {
			continue
		}
		if v := []rune(fold(string(r)))[0]; v != r {
			fmt.Fprintf(&got, "%04X\t%04X\n", r, v)
		}
	}
	if got.String() != string(b) || fold("\U00010400") != "\U00010400" {
		t.Fatal("lower table differs")
	}
}
func TestGlobs(t *testing.T) {
	for _, tc := range []struct {
		g, s string
		ok   bool
	}{
		{"/demo/**", "/demo/a\nb", false}, {"/demo/*", "/demo/a\nb", true}, {"/demo/**", "/demo/a\n", true}, {"/demo/**", "/demo/a\n\n", false},
		{"/demo/*", "/demo/", true}, {"**/x", "/x", true}, {"/demo/?", "/demo/😀", false}, {"/demo/??", "/demo/😀", true},
		{"**/*.key", "/demo/a.Key", true}, {"/i", "/İ", false}, {"/DEMO/A", "/demo/a", true}, {"", "", true}, {"", "\n", true},
		{"***", "/\nX", true}, {"****", "/\nX", false}, {"?", "/", false}, {"?", "\n", true},
	} {
		for i := 0; i <= 193; i++ {
			prefix := strings.Repeat("a", i)
			if compile(prefix+tc.g).match(key(prefix+tc.s)) != tc.ok {
				t.Fatalf("%d %q %q", i, tc.g, tc.s)
			}
		}
	}
	if !compile(strings.Repeat("?", 256)).match(key(strings.Repeat("z", 256))) {
		t.Fatal("256")
	}
}
func TestPathExamples(t *testing.T) {
	clean := paths{Policy: Policy{Protected: []string{"/p/**"}}}
	if d, c := clean.eval("/a/../p/x"); d != 5 || c != "/p/x" {
		t.Errorf("protected clean path got %d %q", d, c)
	}
	p := paths{Policy: Policy{Protected: []string{"/demo/dev/**", "**/.demo-keys/**"}, Safe: []string{"/demo/dev/null"}, GlobalDeny: []string{"**/secrets/**"}, GlobalAllowOverride: []string{"**/app/**/*.conf"}, Deny: []string{"/demo/private/**"}}}
	for _, tc := range []struct {
		v string
		d byte
		c string
	}{
		{"/demo/dev/null", 0, "/demo/dev/null"}, {"/DEMO/DEV/NULL", 0, "/DEMO/DEV/NULL"}, {"/demo/dev/null/", 5, "/demo/dev/null"}, {"/demo/dev/./null", 5, "/demo/dev/null"}, {"/demo/dev/null\n", 5, "/demo/dev/null\n"},
		{"/demo/x/../.demo-keys/../ok", 5, "/demo/ok"}, {"/demo/secrets/token.txt", 8, "/demo/secrets/token.txt"}, {"/demo/secrets/app/a/b.conf", 0, "/demo/secrets/app/a/b.conf"},
		{"/a//b/./c/", 0, "/a/b/c"}, {"/a/..", 0, "/"}, {"/..", 4, ""}, {"demo", 1, ""}, {"\xff", 1, ""}, {"/x\xff", 2, ""}, {"/a]", 3, ""},
	} {
		d, c := p.eval(tc.v)
		if d != tc.d || c != tc.c {
			t.Errorf("%q got %d %q", tc.v, d, c)
		}
	}
	p.Allow = []string{"/demo/**"}
	for s, want := range map[string]byte{"/demo/secrets/token.txt": 0, "/demo/private/x": 7, "/other": 6, "/demo/dev/tty": 5} {
		if d, _ := p.eval(s); d != want {
			t.Errorf("%q got %d", s, d)
		}
	}
}
