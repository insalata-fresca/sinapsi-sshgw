package corev3

import (
	"reflect"
	"strings"
	"testing"
)

func TestNetPositions(t *testing.T) {
	q := demo()
	for _, tc := range []struct {
		s    string
		code byte
	}{
		{"-abcdefhidden/a", NetRefused}, {"-abcdefghidden/a", Understood}, {"x=../hidden/f", NetRefused}, {"x:./hidden/f", NetRefused}, {"x@hidden/f", NetRefused},
	} {

		if code, _ := (&paths{Policy: q.Policy}).net(tc.s, "", false); code != tc.code {
			t.Fatalf("%q code %d", tc.s, code)
		}
	}
	q.Directory = "/box"
	q.Policy.Protected = []string{"/box/area/**"}
	q.Command = "get area/f"
	if r := round(t, q); r.Code != NetRefused {
		t.Fatal(r)
	}
	q.Command = "get /box/area/file avoid"
	if r := round(t, q); r.Code != ServerWord || r.Word != 2 {
		t.Fatal(r)
	}
}
func TestPolicyExceptionsAndWrites(t *testing.T) {
	q := demo()
	q.Op = Upload
	q.Path = "/srv/demo/f"
	if a := round(t, q); a.Decision != Approval {
		t.Fatal(a)
	}
	for _, p := range []Policy{
		{NoUpload: []string{q.Path}},
		{GlobalDeny: []string{q.Path}, GlobalAllowOverride: []string{q.Path}},
		{Deny: []string{q.Path}, GlobalAllowOverride: []string{q.Path}},
		{Protected: []string{q.Path}, Safe: []string{q.Path}},
	} {
		r := q
		r.Policy = p
		if a := round(t, r); a.Code != UploadRefused {
			t.Fatal(a)
		}
		r.Op = File
		if a := round(t, r); a.Decision != Allow {
			t.Fatal(a)
		}
	}
	q.Op = Decide
	q.Command = "put /srv/demo/f"
	q.Policy.NoWrite = []string{"/srv/demo/f"}
	if a := round(t, q); a.Code != WriteRefused {
		t.Fatal(a)
	}
	q.Policy.NoWrite = nil
	q.Server.Roots = []string{"/srv/dem"}
	if a := round(t, q); a.Code != WriteRefused {
		t.Fatal(a)
	}
	q = demo()
	q.Command = "demo sub"
	q.Server.Only = true
	q.Server.Writes = [][]string{{"demo"}}
	if a := round(t, q); a.Decision != Approval {
		t.Fatal(a)
	}
	q.Server.Writes = [][]string{{"dem"}}
	if a := round(t, q); a.Code != WriteNotListed {
		t.Fatal(a)
	}
}
func TestArgumentEdges(t *testing.T) {
	q := demo()
	q.Table.Nodes[0].Options[2].Arg.Flags = Dash
	q.Command = "show -b -3"
	if a := round(t, q); a.Code != Understood {
		t.Fatal(a)
	}
	q.Command = "show -c2 bad"
	if a := round(t, q); a.Code != BadArgument || a.Word != 2 {
		t.Fatal(a)
	}
	q.Command = "show -c2 -a"
	if a := round(t, q); a.Code != Understood {
		t.Fatal(a)
	}
	q.Command = "show -c2"
	if a := round(t, q); a.Code != NeedsOption || a.Word != Absent {
		t.Fatal(a)
	}
	q.Command = "show -z"
	if a := round(t, q); a.Code != UnknownOption || a.Detail != 'z' {
		t.Fatal(a)
	}
	q.Command = "show |"
	if a := round(t, q); a.Detail != 10 {
		t.Fatal(a)
	}
	q.Command = "get 1000000420"
	if a := round(t, q); a.Decision != Allow {
		t.Fatal(a)
	}
	q.Command = "get x999x00042"
	if a := round(t, q); a.Code != ServerWord {
		t.Fatal(a)
	}
	q.Command = "get é"
	if a := round(t, q); a.Code != ServerWord {
		t.Fatal(a)
	}
	q.Server.Units = []string{"test.service"}
	q.Table.Nodes = append(q.Table.Nodes, leaf("unit", Arg{Kind: Listed}))
	q.Command = "unit test.service"
	if a := round(t, q); a.Decision != Allow {
		t.Fatal(a)
	}
	q.Policy.UnitDeny = []string{"TEST"}
	if a := round(t, q); a.Code != BadArgument {
		t.Fatal(a)
	}
	if !hostname("192.0.2.255") || hostname("192.0.2.256") {
		t.Fatal("decimal address bound")
	}
}
func TestFirstSecret(t *testing.T) {
	q := demo()
	q.Command = "get /hidden/a | other | get /hidden/b"
	a := round(t, q)
	if a.Stage != 0 || a.Word != 1 || a.Class != Secret {
		t.Fatal(a)
	}
}
func TestPropertyP4Generated(t *testing.T) {
	// All nonempty subsets of a vocabulary with overlapping cuts.
	vocab := []string{"a", "ab", "b", "ba"}
	for mask := 1; mask < 16; mask++ {
		var subset []string
		for i, v := range vocab {
			if mask&(1<<i) != 0 {
				subset = append(subset, v)
			}
		}
		for rep := byte(Once); rep <= Some; rep++ {
			mk := func(words []string) Request {
				n := leaf("match", Arg{Kind: Pattern, Parts: []Part{{Repeat: rep, Words: words}, {Repeat: Maybe, Words: []string{"b"}}}})
				return Request{Op: Decide, Table: Table{Nodes: []Node{n}}}
			}
			small, big := mk(subset), mk(vocab)
			for _, s := range []string{"", "a", "b", "bb", "ab", "ba", "aab", "abc", "abab", "bababa"} {
				small.Command = "match '" + s + "'"
				big.Command = small.Command
				a, _ := Explain(small)
				b, _ := Explain(big)
				if a.Class != Unknown && !reflect.DeepEqual(a, b) {
					t.Fatalf("mask %d repeat %d value %q: %+v vs %+v", mask, rep, s, a, b)
				}
			}
		}
	}
}
func TestNamesAndTableDetails(t *testing.T) {
	base := func(n Node) Request { return Request{Op: TableOp, Table: Table{Nodes: []Node{n}}} }
	for _, s := range []string{"", "/a/", "/a//b", "/./x", "/a b", "relative"} {
		status(t, Request{Op: TableOp, Table: Table{VerbDirs: []string{s}}}, BadTable)
	}
	for _, s := range []string{"", "a=b", "/a", "a b", "-a"} {
		status(t, base(leaf(s)), BadTable)
	}
	for _, s := range []string{"-", "--", "---x", "-ab", "-!", "-."} {
		n := leaf("x")
		n.Options = []Option{{Name: s}}
		status(t, base(n), BadTable)
	}
	for _, a := range []Arg{
		{Kind: Host, Words: []string{""}}, {Kind: Number, Words: []string{"x"}}, {Kind: Text, Parts: []Part{{Class: Lower}}},
		{Kind: Pattern, Parts: []Part{{Words: []string{""}}}}, {Kind: Pattern, Parts: []Part{{Chars: "\x7f"}}}, {Kind: Pattern, Parts: []Part{{Lead: "\x1f", Class: Upper}}},
	} {
		status(t, base(leaf("x", a)), BadTable)
	}
	for _, o := range []Option{
		{Name: "-a", Needs: "-b"}, {Name: "-a", Mode: Separate, Arg: Arg{Kind: Path, Flags: Write}}, {Name: "-a", Plain: []string{"a"}, Mode: Either, Arg: Arg{Kind: Text}},
	} {
		n := leaf("x")
		n.Effect = 1
		n.Options = []Option{o}
		status(t, base(n), BadTable)
	}
	n := leaf("x")
	n.Kind = Group
	n.Options = []Option{{Name: "-a", Flags: FillsFirst}}
	status(t, base(n), BadTable)
	n.Options = nil
	n.Flags = 511
	status(t, base(n), OK)
	n = leaf("x", Arg{Kind: Word}, Arg{Kind: URL})
	n.Path = []string{"absent", "x"}
	n.Flags = WordStyle
	n.Options = []Option{{Name: "-" + strings.Repeat("a", 62)}}
	status(t, base(n), OK)
	n.Options[0].Name += "b"
	status(t, base(n), BadTable)
}
