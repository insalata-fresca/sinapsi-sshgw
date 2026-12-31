package corev3

import (
	"reflect"
	"strings"
	"testing"
)

func TestChain(t *testing.T) {
	common := []Option{{Name: "-a"}, {Name: "-b", Needs: "-a"}}
	parent := Node{Path: []string{"demo"}, Kind: Group, Row: Location{"demo", 1}, Options: common}
	child := Node{Path: []string{"demo", "sub"}, Row: Location{"demo", 2}, Options: common}
	q := Request{Op: Decide, Table: Table{Nodes: []Node{parent, child}}}
	check := func(s string, code byte, line int) {
		t.Helper()
		q.Command = s
		a, st := Explain(q)
		if a.Code != code || len(st) != 1 || st[0].Row.Line != line {
			t.Fatalf("%q got %+v %+v", s, a, st)
		}
		round(t, q)
	}
	check("demo -a sub -a", 0, 2)
	check("demo -b sub -a", NeedsOption, 1)
	check("demo -a sub -b", NeedsOption, 2)
	q.Table.Nodes[0].Effect = 3
	check("demo sub", ForbiddenEffect, 1)
	q.Table.Nodes[0].Effect = 1
	check("demo sub", Understood, 1)
	q.Table.Nodes[0].Effect = 0
	q.Table.Nodes[0].Flags = NeedsSelector
	check("demo sub", SelectorMissing, 1)
}
func TestTargets(t *testing.T) {
	q := demo()
	n := leaf("copy", Arg{Kind: Path, Flags: Target}, Arg{Kind: Path, Flags: Target | Write})
	n.Min = 2
	n.Effect = 1
	n.Options = []Option{{Name: "-r", Flags: OptRecurses}, {Name: "-o", Mode: Either, Arg: Arg{Kind: Path, Flags: Write | Folder}, Effect: 2}}
	q.Table.Nodes = append(q.Table.Nodes, n)
	q.Policy.WriteWalk = []string{"/srv/demo/**"}
	q.Command = "copy -ro/srv/demo/d /read/f /srv/demo/f"
	r := round(t, q)
	if r.Class != 2 || !reflect.DeepEqual(r.Checks, []Check{{Path: "/srv/demo/d", Folder: true}, {Path: "/srv/demo/f"}}) {
		t.Fatal(r)
	}
	q.Policy.Walk = []string{"**"}
	q.Policy.WriteWalk = nil
	if r := round(t, q); r.Code != WalkRefused || r.Word != 3 {
		t.Fatal(r)
	}
	q.Policy.Walk = nil
	q.Policy.WriteWalk = []string{"**"}
	if r := round(t, q); r.Code != WalkRefused || r.Word != 2 {
		t.Fatal(r)
	}
}
func TestBoundaries(t *testing.T) {
	for i := 0; i <= 1; i++ {
		q := demo()
		q.Command = "get " + strings.Repeat("a=", 63+i) + "a"
		if r := round(t, q); (r.Code == NetLimit) != (i == 1) {
			t.Fatal(r)
		}
		u := strings.Repeat("a", 128+i)
		q.Server.Units = []string{u}
		x := evaluation{q: &q}
		if x.fits(u, Arg{Kind: Listed}, &Node{}) != (i == 0) {
			t.Fatal("unit length")
		}
		if x.up("/"+strings.Repeat("x", 4095+i)) != (i == 0) {
			t.Fatal("up length")
		}
	}
	for w, want := range map[string][]string{"a://b": {"a://b"}, "a:///b": {"a:///b", "///b"}, "-abc/f": {"-abc/f", "bc/f", "c/f", "/f"}, "@": {"@"}, "a=": {"a="}} {
		if !reflect.DeepEqual(candidates(w), want) {
			t.Errorf("%q: %q", w, candidates(w))
		}
	}
}
