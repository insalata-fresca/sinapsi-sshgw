package corev3

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestRunWire(t *testing.T) {
	good := RunEntry{Words: []string{"ab"}, Effect: 1, Options: []string{"-x"}, Args: []string{"?"}}
	s := Server{Runs: []RunEntry{good}, Uploads: []string{"*"}}
	var d codec
	d.server(&s)
	want := append(make([]byte, 9), 0, 1, 0, 1, 0, 2, 'a', 'b', 1, 0, 1, 0, 2, '-', 'x', 0, 1, 0, 1, '?', 0, 1, 0, 1, '*')
	if !bytes.Equal(d.buf, want) {
		t.Fatalf("%x", d.buf)
	}
	for _, op := range []byte{Decide, File, Upload, Parent} {
		b := unchecked(Request{Op: op, Server: s})
		got, status := DecodeRequest(b)
		if status != OK || !reflect.DeepEqual(got.Server, s) {
			t.Fatal(got.Server, status)
		}
		for i := range b {
			if Core(b[:i])[0] != Malformed {
				t.Fatal("short body", op, i)
			}
		}
	}
	for _, v := range []string{"", "\xff"} {
		for _, r := range []RunEntry{
			{Effect: 1}, {Words: []string{v}, Effect: 1},
			{Words: good.Words, Effect: 2, Options: []string{v}},
			{Words: good.Words, Effect: 1, Args: []string{v}},
		} {
			status(t, Request{Op: File, Server: Server{Runs: []RunEntry{r}}}, BadServer)
		}
		status(t, Request{Op: File, Server: Server{Uploads: []string{v}}}, BadServer)
	}
	for _, v := range []byte{0, 3, 255} {
		bad := good
		bad.Effect = v
		q := Request{Op: File, Server: Server{Runs: []RunEntry{good, bad}}}
		status(t, q, BadServer)
		q.Policy.Safe = []string{"A"}
		status(t, q, BadPolicy)
		q.Server.Uploads = many(257)
		status(t, q, LimitExceeded)
	}
	for k, want := range []byte{OK, LimitExceeded} {
		check := func(s Server) { t.Helper(); status(t, Request{Op: Decide, Server: s}, want) }
		var list []RunEntry
		for range 64 + k {
			list = append(list, good)
		}
		check(Server{Runs: list})
		check(Server{Uploads: many(256 + k)})
		check(Server{Uploads: []string{strings.Repeat("x", 256+k)}})
		for _, r := range []RunEntry{
			{Words: many(4 + k), Effect: 1},
			{Words: []string{strings.Repeat("w", 256+k)}, Effect: 2},
			{Words: good.Words, Effect: 1, Options: many(32 + k)},
			{Words: good.Words, Effect: 1, Options: []string{strings.Repeat("x", 64+k)}},
			{Words: good.Words, Effect: 1, Args: many(32 + k)},
			{Words: good.Words, Effect: 1, Args: []string{strings.Repeat("x", 256+k)}},
		} {
			check(Server{Runs: []RunEntry{r}})
		}
	}
	status(t, Request{Op: File, Server: s, Policy: Policy{Protected: many(1024), Deny: many(1024)}}, OK)
}

func TestExact(t *testing.T) {
	m := exactGlobs{}
	for _, tc := range []struct {
		g, v string
		ok   bool
	}{
		{"File", "file", false}, {"File", "File", true}, {"x", "x\n", false}, {"x\n", "x\n", true},
		{"?", "😀", false}, {"??", "😀", true}, {"*", "", true}, {"**", "a/b", true}, {"*", "a/b", false},
		{"K", "K", false}, {"**", "a\nb", false}, {"*/?", "a/b", true},
	} {
		if got := m.first([]string{tc.g}, tc.v); (got == 0) != tc.ok {
			t.Errorf("%+v: %d", tc, got)
		}
	}
}

func TestRunCoverage(t *testing.T) {
	q := demo()
	q.Table.Nodes[1].Options = []Option{{Name: "-p"}}
	n := &q.Table.Nodes[2]
	n.Max = 2
	n.Slots = []Arg{{Kind: Text}}
	n.Options = []Option{{Name: "-p", Flags: Repeatable}, {Name: "-a", Mode: Either, Arg: Arg{Kind: Text}}, {Name: "--val", Mode: Optional, Arg: Arg{Kind: Text}}}
	good := RunEntry{Words: n.Path, Effect: 2, Options: []string{"-a", "--val", "-p"}, Args: []string{"A", "v*", "-"}}
	for _, tc := range []struct {
		cmd  string
		want byte
	}{
		{"demo sub", 0}, {"demo sub -p", 0}, {"demo sub -aA -", 0},
		{"demo sub -pa A --val=v2 - -", RunsUnasked}, {"demo sub -aA --val=v2 -", 0},
		{"demo sub -p -aA --val=v2 -", RunsUnasked}, {"demo sub -pp -aA --val=v2 -", RunsUnasked},
		{"demo sub -p -aA --val=v2", 0}, {"demo sub -p -aA --val=v2 - x", 0},
		{"demo sub -p -aA --val=v/x -", 0}, {"demo sub -p -aa --val=v2 -", 0},
		{"demo sub -p --val=v2 -aA -", 0}, {"demo -p sub -aA --val=v2 -", 0},
		{"demo sub -p --val -aA v2 -", RunsUnasked},
		{"demo -p sub -p -aA --val=v2 -", 0},
	} {
		q.Command = tc.cmd
		q.Server.Runs = []RunEntry{{Words: []string{"demo"}, Effect: 2}, {Words: n.Path, Effect: 1}, good, good}
		a := round(t, q)
		if a.Code != tc.want || a.Class != 2 || a.Ticket != Absent || a.Word != Absent || a.Stage != 0 ||
			tc.want == 0 && a.Decision != Approval || tc.want != 0 && (a.Decision != Allow || a.Detail != 2) {
			t.Errorf("%s %+v", tc.cmd, a)
		}
	}
	q.Server.Runs = []RunEntry{{Words: n.Path, Effect: 2, Options: []string{"--val", "--val"}}}
	for cmd, want := range map[string]byte{"demo sub --val": Allow, "demo sub --val=": Approval, "demo sub -p": Approval, "demo sub -": Approval} {
		q.Command = cmd
		if a := round(t, q); a.Decision != want {
			t.Error(cmd, a)
		}
	}
	q.Server.Runs[0].Args = []string{"*"}
	q.Command = "demo sub --val="
	if a := round(t, q); a.Code != RunsUnasked {
		t.Fatal(a)
	}
}

func TestWriteVerdict(t *testing.T) {
	if CodeName(0x4b) != "SEVERAL_WRITES" || CodeName(0x4c) != "RUNS_UNASKED" || CodeName(0x4d) != "SENDS_BEFORE_WRITE" {
		t.Fatal("codes")
	}
	q := demo()
	entry := RunEntry{Words: []string{"put"}, Effect: 1, Args: []string{"/srv/demo/*"}}
	q.Server.Runs = []RunEntry{entry}
	for _, tc := range []struct {
		cmd   string
		code  byte
		stage uint16
	}{
		{"show;put /srv/demo/x&&show", 0x4c, 1},
		{"show -w|demo sub", 0x4b, 1},
		{"put /srv/demo/x;show;demo sub;show -w", 0x4b, 2},
		{"demo sub;show -w;other", UnknownVerb, 2},
		{"other;demo sub;show -w;get /hidden/x", NetRefused, 3},
		{"show -w;demo sub;get /hidden/x", NetRefused, 2},
		{"show -s | put /srv/demo/x", 0x4d, 0},
		{"show;show -s && show -s;put /srv/demo/x", 0x4d, 1},
		{"show -s;demo sub;show -w", 0x4b, 2},
		{"show -s;demo sub;other", UnknownVerb, 2},
		{"put /srv/demo/x;show -s", 0x4c, 0},
	} {
		q.Command = tc.cmd
		q.Tickets = nil
		if tc.code != RunsUnasked {
			q.Tickets = []Ticket{{Kind: CommandTicket, Text: tc.cmd, Expires: 1}}
		}
		a := round(t, q)
		if a.Code != tc.code || a.Stage != tc.stage || a.Ticket != Absent {
			t.Fatal(tc.cmd, a)
		}
		if (tc.code == SeveralWrites || tc.code == SendsBeforeWrite) && (a.Class != Forbidden || a.Decision != Deny || a.Word != Absent || a.Detail != 0 || len(a.Checks) != 0) {
			t.Fatal(a)
		}
		if tc.code == RunsUnasked && (a.Class != Reversible || !reflect.DeepEqual(a.Checks, []Check{{Path: "/srv/demo/x", Folder: true}})) {
			t.Fatal(a)
		}
	}
	q.Command = "show;put /srv/demo/x"
	q.Directory = "/demo"
	if a := round(t, q); a.Code != WriteInDirectory {
		t.Fatal(a)
	}
	q.Directory = ""
	q.Tickets = []Ticket{{Kind: 1, Text: q.Command, Expires: 1}}
	if a := round(t, q); a.Code != 0 || a.Ticket != 0 || len(a.Checks) != 1 {
		t.Fatal(a)
	}
	q.Server.Only = true
	if a := round(t, q); a.Code != WriteNotListed {
		t.Fatal(a)
	}
	q.Server.Only = false
	q.Tickets = nil
	q.Server.Runs = make([]RunEntry, 64)
	for i := range q.Server.Runs {
		q.Server.Runs[i] = RunEntry{Words: []string{"other"}, Effect: 2}
	}
	q.Server.Runs[63] = entry
	if a := round(t, q); a.Detail != 63 || a.Code != RunsUnasked {
		t.Fatal(a)
	}
}

func TestRunArgumentOrder(t *testing.T) {
	text := Arg{Kind: Text}
	n := leaf("apply", text, text)
	n.Flags = Interleave
	n.Effect = 1
	n.Options = []Option{{Name: "-a", Mode: Either, Arg: text, Flags: Repeatable}, {Name: "-f", Flags: FillsFirst}}
	q := Request{Op: Decide, Table: Table{Nodes: []Node{n}}}
	q.Server.Runs = []RunEntry{{Words: n.Path, Effect: 1, Options: []string{"-a"}, Args: []string{"one", "two", "three"}},
		{Words: n.Path, Effect: 1, Options: []string{"-f"}}}
	for cmd, want := range map[string]byte{
		"apply one -atwo -a three": Allow,
		"apply -aone two -athree":  Allow,
		"apply -aone -atwo three":  Allow,
		"apply -atwo one -athree":  Approval,
		"apply -f":                 Allow,
		"apply -f one":             Approval,
	} {
		q.Command = cmd
		if a := round(t, q); a.Decision != want {
			t.Errorf("%s: %+v", cmd, a)
		}
	}
}

func TestUploads(t *testing.T) {
	q := Request{Op: Upload, Path: "/demo/A", Content: "data"}
	q.Server.Uploads = many(256)
	q.Server.Uploads[1] = "/demo/a"
	q.Server.Uploads[255] = "/demo/?"
	if a := round(t, q); a.Decision != Approval {
		t.Fatal("no root", a)
	}
	q.Server.Roots = []string{"/demo"}
	if a := round(t, q); a.Decision != Approval {
		t.Fatal("no writable", a)
	}
	q.Policy.Writable = []string{"/demo/*"}
	a := round(t, q)
	if a.Code != RunsUnasked || a.Decision != Allow || a.Detail != 255 || a.Class != 2 || a.Stage != Absent || a.Ticket != Absent {
		t.Fatal(a)
	}
	q.Server.Uploads[2] = "**"
	if a := round(t, q); a.Detail != 2 {
		t.Fatal(a)
	}
	q.Policy.NoWrite = []string{"**"}
	if a := round(t, q); a.Decision != Approval {
		t.Fatal(a)
	}
	q.Tickets = []Ticket{{Kind: UploadTicket, Text: q.Path, Directory: q.Content, Expires: 1}}
	if a := round(t, q); a.Code != 0 || a.Ticket != 0 {
		t.Fatal(a)
	}
	q.Server.Words = []string{"demo"}
	if a := round(t, q); a.Code != ServerWord {
		t.Fatal(a)
	}
	q.Policy.NoUpload = []string{"**"}
	if a := round(t, q); a.Code != UploadRefused {
		t.Fatal(a)
	}
}
