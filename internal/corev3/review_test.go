package corev3

import (
	"reflect"
	"strings"
	"testing"
)

func TestReviewCases(t *testing.T) {
	q := demo()
	check := func(cmd string, code byte, word uint16) {
		t.Helper()
		q.Command = cmd
		if r := round(t, q); r.Code != code || r.Word != word {
			t.Fatalf("%.80q: got %+v, want %d at %d", cmd, r.Answer, code, word)
		}
	}
	check(strings.Repeat("a ", 200)+"|"+strings.Repeat("b ", 57), TooManyWords, Absent)
	check("get hidden/../file", NetRefused, 1)
	q.Directory = "/read"
	check("walk area", WalkRefused, 1)
	q.Directory = ""
	n := leaf("demo2", Arg{Kind: Number}, Arg{Kind: Text})
	n.Options = []Option{{Name: "-f", Flags: FillsFirst}, {Name: "-a", Mode: Optional, Arg: Arg{Kind: Text}, Needs: "-f", Plain: []string{"x"}}, {Name: "-x", Effect: 3}, {Name: "-y", Effect: 3}}
	q.Table.Nodes = append(q.Table.Nodes, n)
	check("demo2 -f a b c", TooManyOperands, 3)
	check("demo2 -a 1", NeedsOption, Absent)
	check("demo2 -x -y 1", ForbiddenEffect, 1)
	q.Table.Nodes[1].Flags = Sends
	check("show | demo sub", SendsAfterPipe, Absent)
	q.Table.Nodes = append(q.Table.Nodes, leaf("remote", Arg{Kind: Host}), leaf("unit", Arg{Kind: Listed}))
	check("remote ::FFFF:1", BadArgument, 1)
	check("unit demo.service", BadArgument, 1)
	q.Command = "put /srv/demo/a | put /srv/demo/b"
	if a := round(t, q); a.Code != SeveralWrites || a.Decision != Deny || len(a.Checks) != 0 {
		t.Fatal("Q4", a)
	}
	q.Server.Only = true
	q.Server.Writes = [][]string{{"demo", "sub", "extra"}}
	check("demo sub", WriteNotListed, Absent)
}

func TestReadingPromises(t *testing.T) {
	q := demo()
	for _, cmd := range []string{"show bad", "show -b bad", "show --num=bad", "show -cbad"} {
		q.Command = cmd
		if a := round(t, q); a.Code != BadArgument {
			t.Fatal("P1", cmd, a)
		}
	}
	for parent := byte(0); parent < 4; parent++ {
		for child := byte(0); child < 4; child++ {
			for flag := byte(0); flag < 4; flag++ {
				q.Table.Nodes[1].Effect = parent
				q.Table.Nodes[2].Effect = child
				q.Table.Nodes[1].Options = []Option{{Name: "-v", Effect: flag}}
				for _, used := range []bool{true, false} {
					q.Command = "demo sub"
					want := max(parent, child)
					if used {
						q.Command = "demo -v sub"
						want = max(want, flag)
					}
					if a := round(t, q); a.Class != want || ((want == Forbidden) != (a.Code == ForbiddenEffect)) {
						t.Fatal("P2", parent, child, flag, used, a)
					}
				}
			}
		}
	}
	q = demo()
	for _, tc := range []struct {
		dir, cmd string
		allow    []string
		code     byte
	}{
		{"/other", "get f", []string{"/read/**"}, PathRefused},
		{"", "get f", []string{"/read/**"}, PathRelative},
		{"", "walk /other/f", nil, WalkRefused},
		{"/read", "walk f", nil, WalkRefused},
		{"", "walk /read/f", nil, Understood},
		{"", "walk -f /read/f", nil, FollowsLinks},
		{"", "show | walk", nil, Understood},
		{"", "walk", nil, NoTarget},
	} {
		q.Directory = tc.dir
		q.Command = tc.cmd
		q.Policy.Allow = tc.allow
		if a := round(t, q); a.Code != tc.code {
			t.Fatal("P3/P6", tc.cmd, a)
		}
	}
	q = demo()
	q.Command = "show | demo sub"
	for _, parent := range []bool{true, false} {
		q.Table.Nodes[1].Flags = 0
		q.Table.Nodes[1].Options = nil
		if parent {
			q.Table.Nodes[1].Flags = Sends
		} else {
			q.Table.Nodes[1].Options = []Option{{Name: "-s", Flags: OptSends}}
			q.Command = "show | demo -s sub"
		}
		if a := round(t, q); a.Code != SendsAfterPipe || a.Stage != 1 {
			t.Fatal("P5", a)
		}
	}
}

func TestProjectionPromises(t *testing.T) {
	full := demo()
	host := leaf("host", Arg{Kind: Host, Words: []string{"@", "+"}})
	url := leaf("url", Arg{Kind: URL, Words: []string{"http", "https"}})
	full.Table.Nodes = append(full.Table.Nodes, host, url)
	small := full
	small.Table.Nodes = []Node{full.Table.Nodes[0], full.Table.Nodes[1], leaf("host", Arg{Kind: Host, Words: []string{"@"}}), leaf("url", Arg{Kind: URL, Words: []string{"http"}})}
	for _, cmd := range []string{"host @demo.invalid", "host +demo.invalid", "host demo.invalid", "url http://demo.invalid", "url https://demo.invalid", "demo sub", "show", "show | host +demo.invalid"} {
		small.Command = cmd
		full.Command = cmd
		a, b := round(t, small), round(t, full)
		if b.Decision == Deny || a.Class != Unknown && !reflect.DeepEqual(a.Answer, b.Answer) {
			t.Fatal("P4", cmd, a, b)
		}
	}
	small.Table.Nodes = small.Table.Nodes[:1]
	for _, cmd := range []string{"show | demo sub", "demo sub | /bin/show", "show | other | show", "show | show"} {
		small.Command = cmd
		full.Command = cmd
		_, a := Explain(small)
		_, b := Explain(full)
		words, _, _ := Words(cmd)
		if len(a) != len(words) || len(b) != len(words) {
			t.Fatal("P4a stage count")
		}
		for i, w := range words {
			if strings.HasSuffix(w[0], "show") {
				if !reflect.DeepEqual(a[i].Answer, b[i].Answer) {
					t.Fatal("P4a retained", cmd, i)
				}
			} else if a[i].Class < Forbidden || a[i].Decision != Deny {
				t.Fatal("P4a removed", cmd, i)
			}
		}
	}
}

func TestNetAndNarrowingPromises(t *testing.T) {
	q := demo()
	n := leaf("words", Arg{Kind: Text})
	n.Max = 4
	q.Table.Nodes = append(q.Table.Nodes, n)
	q.Directory = "/box"
	q.Policy.Protected = []string{"/box/x", "/hidden/**"}
	for i := 1; i <= 4; i++ {
		for _, v := range []string{"x", "name=x", "name@/hidden/item", "../hidden/item"} {
			q.Command = "show | words" + strings.Repeat(" ok", i-1) + " " + v
			if a := round(t, q); a.Code != NetRefused || a.Stage != 1 || int(a.Word) != i {
				t.Fatal("Q1", q.Command, a)
			}
		}
	}
	q = demo()
	pair := func(cmd string, code byte, change func(*Request)) {
		t.Helper()
		base := q
		base.Command = cmd
		if a := round(t, base); a.Decision == Deny {
			t.Fatal("Q5 initial", cmd, a)
		}
		change(&base)
		if a := round(t, base); a.Code != code || a.Decision != Deny {
			t.Fatal("Q5 narrowed", cmd, a)
		}
		// A further independent restriction cannot make this command possible again.
		base.Server.Words = append(base.Server.Words, "extra")
		if a := round(t, base); a.Decision != Deny {
			t.Fatal("Q5", cmd, a)
		}
	}
	q.Policy.Safe = []string{"/hidden/x"}
	pair("get /hidden/x", NetRefused, func(r *Request) { r.Policy.Safe = nil })
	q.Policy.GlobalDeny = []string{"/other"}
	q.Policy.GlobalAllowOverride = []string{"/other"}
	pair("get /other", NetRefused, func(r *Request) { r.Policy.GlobalAllowOverride = nil })
	n = leaf("write", Arg{Kind: Path, Flags: Write | Target})
	n.Effect = 1
	n.Flags = Recurses
	q.Table.Nodes = append(q.Table.Nodes, n, leaf("unit", Arg{Kind: Listed}))
	q.Policy.WriteWalk = []string{"/srv/demo/**"}
	pair("write /srv/demo/d", WalkRefused, func(r *Request) { r.Policy.WriteWalk = nil })
	q.Server.Units = []string{"demo.service"}
	pair("unit demo.service", BadArgument, func(r *Request) { r.Server.Units = nil })
	pair("unit demo.service", BadArgument, func(r *Request) { r.Policy.UnitDeny = []string{"demo"} })
}

func TestDraft8Names(t *testing.T) {
	for _, tc := range []struct {
		glob, dir, word string
		code            byte
	}{
		{"/demo", "", "demo", Understood},
		{"/demo", "", "name=demo", Understood},
		{"/demo", "", "./demo", NetRefused},
		{"/demo", "", "/demo", NetRefused},
		{"/~/demo", "", "demo", NetRefused},
		{"**/demo", "", "demo", NetRefused},
		{"/work/demo", "/work", "demo", NetRefused},
		{"/demo", "/work", "demo", Understood},
		{"/demo", "/", "demo", NetRefused},
		{"/demo/part", "", "../demo/part", NetRefused},
	} {
		q := demo()
		q.Policy.Protected = []string{tc.glob}
		q.Directory = tc.dir
		q.Command = "get " + tc.word
		if r := round(t, q); r.Code != tc.code {
			t.Errorf("%+v: %+v", tc, r.Answer)
		}
	}
}

func TestDraft8Walk(t *testing.T) {
	for _, write := range []bool{false, true} {
		q := demo()
		n := leaf("visit", Arg{Kind: Path, Flags: Target})
		n.Flags = Recurses
		q.Policy.Walk = []string{"/srv/**"}
		q.Policy.WriteWalk = q.Policy.Walk
		if write {
			n.Slots[0].Flags |= Write
			n.Effect = 1
		}
		q.Table.Nodes = append(q.Table.Nodes, n)
		for _, tc := range []struct {
			path string
			code byte
		}{
			{"/srv/demo/sub/../x", WalkRefused}, {"/srv/demo/sub/..", WalkRefused},
			{"/srv/demo/..x", Understood}, {"/srv/demo/x..", Understood}, {"/srv/demo/...", Understood},
			{"/../srv/demo", NetRefused},
		} {
			q.Command = "visit " + tc.path
			if a := round(t, q); a.Code != tc.code {
				t.Errorf("write %v %s: %+v", write, tc.path, a.Answer)
			}
		}
		q.Command = "get /srv/demo/sub/../x"
		if a := round(t, q); a.Decision != Allow {
			t.Fatal("nonrecursive", a)
		}
	}
}
