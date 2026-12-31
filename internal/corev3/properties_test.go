package corev3

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestTableProperties(t *testing.T) {
	q := demo()
	read := leaf("view", Arg{Kind: Word, Words: []string{"one", "two"}}, Arg{Kind: Path, Flags: Target})
	read.Flags = Interleave | DashDash | Stdin | WordStyle
	read.Options = []Option{{Name: "-first", Mode: Separate, Arg: read.Slots[0], Flags: FillsFirst}, {Name: "-num", Mode: Optional, Arg: Arg{Kind: Number, Flags: Dash}, Flags: Repeatable}}
	q.Table.Nodes = append(q.Table.Nodes, read, Node{Path: []string{"bare"}, Kind: Group, Flags: Bare})
	for _, a := range []struct {
		name, v string
		kind    byte
		words   []string
	}{
		{"host", "demo.invalid", Host, nil}, {"url", "https://demo.invalid", URL, []string{"https"}}, {"text", "abc", Text, nil}, {"unit", "demo.service", Listed, nil},
	} {
		n := leaf(a.name, Arg{Kind: a.kind, Words: a.words})
		if a.kind == Host || a.kind == URL {
			n.Flags = Sends
		}
		q.Table.Nodes = append(q.Table.Nodes, n)
	}
	q.Server.Units = []string{"demo.service"}
	n := leaf("pat", Arg{Kind: Pattern, Parts: []Part{{Repeat: Some, Words: []string{"a", "ab", "abc"}}}})
	q.Table.Nodes = append(q.Table.Nodes, n)
	for _, cmd := range []string{"bare", "demo sub", "show -w", "show -c1", "show -ac2", "show -a", "view one -", "view -first one -- -x", "view one -num=-1 -num", "host demo.invalid", "url https://demo.invalid", "text abc", "unit demo.service", "pat abab", "pat abc", "walk /read/a", "put /srv/demo/f", "pick -j"} {
		q.Command = cmd
		a, st := Explain(q)
		if a.Decision == Deny || len(st) != 1 {
			t.Fatalf("%q %+v", cmd, a)
		}
		// P1 and P2. Perturb each name, and compare against the generated effect.
		want := byte(Read)
		if cmd == "demo sub" {
			want = 2
		} else if cmd == "show -w" || strings.HasPrefix(cmd, "put ") {
			want = 1
		}
		if a.Class != want {
			t.Fatal("P2", cmd)
		}
		for _, s := range []string{"other " + cmd, strings.Fields(cmd)[0] + " --other", "demo oth"} {
			r := q
			r.Command = s
			if round(t, r).Decision != Deny {
				t.Fatal("P1", s)
			}
		}
		// P4 and P4a. Project by verb, then take out individual declarations.
		small := q
		small.Table.Nodes = nil
		verb := strings.Fields(cmd)[0]
		for _, n := range q.Table.Nodes {
			if n.Path[0] == verb {
				small.Table.Nodes = append(small.Table.Nodes, n)
			}
		}
		if !reflect.DeepEqual(a, round(t, small).Answer) {
			t.Fatal("P4a", cmd)
		}
		small.Table.VerbDirs = nil
		for i, n := range small.Table.Nodes {
			n.Options = slices.DeleteFunc(slices.Clone(n.Options), func(o Option) bool { return o.Name == "--all" })
			if n.Path[0] == "pat" {
				n.Slots = slices.Clone(n.Slots)
				n.Slots[0].Parts = slices.Clone(n.Slots[0].Parts)
				n.Slots[0].Parts[0].Words = []string{"a", "ab"}
			}
			if n.Path[0] == "view" {
				n.Slots = slices.Clone(n.Slots)
				n.Slots[0].Words = []string{"one"}
			}
			small.Table.Nodes[i] = n
		}
		b := round(t, small).Answer
		if b.Class != Unknown && !reflect.DeepEqual(a, b) {
			t.Fatal("P4", cmd)
		}
		small.Table.Nodes = nil
		if round(t, small).Decision != Deny {
			t.Fatal("P4a missing", cmd)
		}
	}
	for _, cmd := range []string{"get /other", "walk /other", "walk -f /read/a", "show | show -s", "show | host demo.invalid", "walk", "walk relative", "put /other"} {
		q.Command = cmd
		q.Policy.Allow = []string{"/read/**"}
		if round(t, q).Decision != Deny {
			t.Fatal("P3/P5/P6", cmd)
		}
	}
}
func TestQuestionProperties(t *testing.T) {
	for _, prefix := range []string{"", "a=", "v:", "x@", "-a", "-abcde", "-abcdef", "--x"} {
		q := demo()
		q.Command = "show " + prefix + "/hidden/f"
		if round(t, q).Code != NetRefused {
			t.Fatal("Q1", prefix)
		}
	}
	for _, cmd := range []string{"show -w", "put /srv/demo/a /srv/demo/a | show", "show | demo sub"} {
		q := demo()
		q.Context = "c"
		q.Now = 7
		q.Command = cmd
		a := round(t, q)
		if a.Decision != Approval || a.Ticket != Absent {
			t.Fatal("Q2", cmd)
		}
		if strings.HasPrefix(cmd, "put") && !reflect.DeepEqual(a.Checks, []Check{{Path: "/srv/demo/a", Folder: true}, {Path: "/srv/demo/a", Folder: true}}) {
			t.Fatal("Q4", a)
		}
		if strings.HasSuffix(cmd, "demo sub") && (a.Stage != 1 || a.Class != 2) {
			t.Fatal("write stage and effect")
		}
		ticket := Ticket{Kind: 1, Text: cmd, Context: q.Context, Expires: 8}
		for i := 0; i < 6; i++ {
			bad := ticket
			switch i {
			case 0:
				bad.Used = true
			case 1:
				bad.Expires = 7
			case 2:
				bad.Text += " "
			case 3:
				bad.Directory = "/x"
			case 4:
				bad.Context += "x"
			case 5:
				bad.Kind = 2
			}
			q.Tickets = append(q.Tickets, bad)
			if round(t, q).Decision != Approval {
				t.Fatal("Q3", i)
			}
		}
		q.Tickets = append(q.Tickets, ticket, ticket)
		if b := round(t, q); b.Decision != Allow || b.Ticket != 6 || !reflect.DeepEqual(b.Checks, a.Checks) {
			t.Fatal("Q2/Q4", b)
		}
		for _, bad := range []string{"other", "stop", "get /hidden/a"} {
			for _, s := range []string{cmd + " | " + bad, bad + " | " + cmd} {
				r := q
				r.Command = s
				b := round(t, r)
				if b.Decision != Deny || len(b.Checks) > 0 || b.Ticket != Absent {
					t.Fatal("Q6", s)
				}
			}
		}
	}
	q := demo()
	q.Op = Upload
	q.Path = "/srv/demo/a"
	q.Content = "body"
	q.Tickets = []Ticket{{Kind: 2, Text: q.Path, Directory: q.Content, Expires: 1}}
	if round(t, q).Decision != Allow {
		t.Fatal("upload")
	}
	q.Content += "x"
	if round(t, q).Decision != Approval {
		t.Fatal("upload content")
	}
	q = demo()
	q.Command = "other | stop | get /hidden/x"
	if a := round(t, q); a.Class != Secret || a.Stage != 2 {
		t.Fatal(a)
	}
	q.Command = "stop | other"
	if a := round(t, q); a.Class != Forbidden || a.Stage != 0 {
		t.Fatal(a)
	}
}
func TestNarrowing(t *testing.T) {
	for _, s := range []string{"show", "other", "walk /read/f", "put /srv/demo/f", "get /hidden/f", "get relative", "get /read/f", "get /srv/demo/f"} {
		for i := 0; i < 8; i++ {
			q := demo()
			q.Command = s
			if i&1 != 0 {
				q.Policy.Allow = []string{"/read/**", "/srv/demo/**"}
			}
			if i&2 != 0 {
				q.Server.Only = true
				q.Server.Writes = [][]string{{"put"}}
			}
			if i&4 != 0 {
				q.Policy.Deny = []string{"/read/**"}
			}
			a := round(t, q)
			for j := 0; j < 12; j++ {
				r := q
				all := []string{"**"}
				switch j {
				case 0:
					r.Server.Words = []string{"show", "avoid", "42"}
				case 1:
					r.Policy.Deny = all
				case 2:
					r.Policy.GlobalDeny = all
				case 3:
					r.Policy.Protected = all
				case 4:
					r.Policy.NoWrite = all
				case 5:
					r.Policy.NoUpload = all
				case 6:
					r.Server.Roots = nil
				case 7:
					r.Server.Only = true
					r.Server.Writes = nil
				case 8:
					r.Policy.Walk = nil
				case 9:
					r.Policy.Writable = nil
				case 10:
					if len(r.Policy.Allow) > 1 {
						r.Policy.Allow = r.Policy.Allow[:1]
					}
				case 11:
					r.Policy.UnitDeny = all
					r.Server.Units = nil
				}
				if b := round(t, r); a.Decision == Deny && b.Decision != Deny {
					t.Fatal("Q5", s, i, j)
				}
			}
		}
	}
}
