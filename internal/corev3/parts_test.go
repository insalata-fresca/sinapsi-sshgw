package corev3

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestParts(t *testing.T) {
	parts, odd := Cut("a ';' \"b&&c\";d&&e")
	if odd != 0 || !reflect.DeepEqual(parts, []string{"a ';' \"b&&c\"", "d", "e"}) {
		t.Fatal(parts, odd)
	}
	for _, tc := range []struct {
		cmd          string
		code, detail byte
		stage        uint16
	}{
		{"show;show&&show", 0, 0, Absent},
		{"show;show -s", 0, 0, Absent},
		{"show|show;show -s|show -s", SendsAfterPipe, 0, 3},
		{"show&&walk", NoTarget, 0, 1},
		{"show;show|walk -f", 0, 0, Absent},
		{"show;other;show /hidden/x", NetRefused, 0, 2},
		{"show;show #", SplitError, 7, Absent},
		{"show; ;'", NoStage, 0, Absent},
		{"show;;show", NoStage, 0, Absent},
		{"show&&", NoStage, 0, Absent},
		{"show #;show &>/dev/null", SplitError, 3, Absent},
		{"show &>/dev/null", SplitError, 3, Absent},
		{"show >/dev/null 2>&1", 0, 0, Absent},
		{"show 'a;&>&&';show", BadArgument, 0, 0},
		{"show \"a\\\";b\";show", SplitError, 1, Absent},
		{"show||show", SplitError, 5, Absent},
		{"show\nshow", ControlCharacter, 0, Absent},
		{strings.Repeat("show;", 15) + "show", 0, 0, Absent},
		{strings.Repeat("show;", 16) + "show", TooManyWords, 0, Absent},
		{strings.Repeat("show;", 16) + "#", SplitError, 7, Absent},
		{"show" + strings.Repeat(" 1", 254) + ";show", TooManyOperands, 0, 0},
		{"show" + strings.Repeat(" 1", 255) + ";show", TooManyWords, 0, Absent},
	} {
		q := demo()
		q.Command = tc.cmd
		if a := round(t, q); a.Code != tc.code || a.Detail != tc.detail || a.Stage != tc.stage {
			t.Errorf("%.40q: %+v", tc.cmd, a.Answer)
		}
	}
	q := demo()
	q.Command = "show /hidden/" + strings.Repeat("x=", 64) + "x"
	if a := round(t, q); a.Code != NetLimit {
		t.Fatal(a)
	}
	q.Command = "show /hidden/x " + strings.Repeat("x=", 64) + "x"
	if a := round(t, q); a.Code != NetRefused || a.Word != 1 {
		t.Fatal(a)
	}
	part := "show " + strings.Repeat("x=", 7) + strings.Repeat("x", 2200)
	q.Command = part + ";" + part
	if a := round(t, q); a.Code != TooMuchText {
		t.Fatal(a)
	}
	q.Directory = "relative"
	if a := round(t, q); a.Code != BadDirectory {
		t.Fatal(a)
	}
	q.Directory = ""
	q.Command += " " + strings.Repeat("x ", 255)
	if a := round(t, q); a.Code != TooManyWords {
		t.Fatal(a)
	}
}

func TestCutRedirections(t *testing.T) {
	for _, tc := range []struct {
		cmd               string
		odd, code, detail byte
	}{
		{"show 2>/dev/null", 0, 0, 0},
		{"show 12>/dev/null", 6, SplitError, 6},
		{"show 000>>/dev/null", 6, SplitError, 6},
		{"show 12>&1", 6, SplitError, 6},
		{"show '12' >/dev/null", 0, 0, 0},
		{"show \"12\">/dev/null", 0, SplitError, 6}, // Lex rejects the quoted token.
		{"show '12>/dev/null'", 0, BadArgument, 0},
		{"show \"12>\"", 0, BadArgument, 0},
		{"show 12'>'", 0, BadArgument, 0},
		{"show １２>/dev/null", 0, SplitError, 6},
		{"show 12>/dev/null &>/dev/null", 6, SplitError, 6},
		{"show &>/dev/null 12>/dev/null", 3, SplitError, 3},
		{"show #;show 12>/dev/null", 6, SplitError, 6},
		{"show;show && show 12>/dev/null", 6, SplitError, 6},
		{"show 12>/dev/null;show&&show &>/dev/null", 6, SplitError, 6},
		{"show &>/dev/null;show&&show 12>/dev/null", 3, SplitError, 3},
	} {
		parts, odd := Cut(tc.cmd)
		if odd != tc.odd || len(parts) != 1+strings.Count(tc.cmd, ";")+strings.Count(tc.cmd, "&&") {
			t.Errorf("%q: Cut returned %q, %d", tc.cmd, parts, odd)
		}
		q := demo()
		q.Command = tc.cmd
		a := round(t, q)
		if a.Code != tc.code || a.Detail != tc.detail || tc.code == SplitError &&
			(a.Class != Unknown || a.Decision != Deny || a.Stage != Absent || a.Word != Absent) {
			t.Errorf("%q: %+v", tc.cmd, a.Answer)
		}
	}
}

func TestCutTilde(t *testing.T) {
	n := leaf("say", Arg{Kind: Text})
	n.Min = 0
	q := Request{Op: Decide, Table: Table{Nodes: []Node{n}}}
	for _, tc := range []struct {
		cmd         string
		odd, detail byte
	}{
		{":~", 11, 11},
		{"say :~", 11, 11},
		{"say a=b:~/x", 11, 11},
		{"say x:~suffix", 11, 11},
		{"say ':'~", 0, 0},
		{"say :'~'", 0, 0},
		{"say :\\~", 0, 8},
		{"say \":~\"", 0, 0},
		{"say '~':~", 11, 11},
		{"say ~", 0, 11},
		{"say x=~", 0, 11},
		{"say &>/dev/null ; say :~", 3, 3},
		{"say 12>/dev/null && say :~", 6, 6},
		{"say :~; say &>/dev/null", 11, 11},
		{"say :~ && say 12>/dev/null", 11, 11},
		{"say # ; say :~", 11, 11},
		{"say; say && say x:~", 11, 11},
	} {
		if _, odd := Cut(tc.cmd); odd != tc.odd {
			t.Errorf("%q: Cut detail %d, want %d", tc.cmd, odd, tc.odd)
		}
		q.Command = tc.cmd
		a := round(t, q)
		if tc.detail == 0 {
			if a.Decision != Allow {
				t.Errorf("%q: %+v", tc.cmd, a.Answer)
			}
		} else if a.Code != SplitError || a.Detail != tc.detail || a.Decision != Deny ||
			a.Class != Unknown || a.Stage != Absent || a.Word != Absent {
			t.Errorf("%q: %+v", tc.cmd, a.Answer)
		}
	}
}

func TestTildeInRunEntry(t *testing.T) {
	n := leaf("mark", Arg{Kind: Text})
	n.Effect = 1
	q := Request{Op: Decide, Table: Table{Nodes: []Node{n}}}
	q.Server.Runs = []RunEntry{{Words: n.Path, Effect: 1, Args: []string{"a=b:~/x"}}}
	if err := CheckRuns(q.Table, q.Server.Runs); err != nil {
		t.Fatal(err)
	}
	q.Command = "mark 'a=b:~/x'"
	if a := round(t, q); a.Code != RunsUnasked || a.Decision != Allow {
		t.Fatal(a)
	}
	q.Command = "mark a=b:~/x"
	if a := round(t, q); a.Code != SplitError || a.Detail != 0x0B || a.Decision != Deny {
		t.Fatal(a)
	}
}

func TestLiteralAndShellWords(t *testing.T) {
	n := leaf("say", Arg{Kind: Text})
	n.Flags = Literal
	q := Request{Op: Decide, Command: "say -- --x", Table: Table{Nodes: []Node{n}}}
	if Literal != 512 || round(t, q).Decision != Allow {
		t.Fatal("literal operands")
	}
	q.Command = "say -- --x x"
	if a := round(t, q); a.Code != TooManyOperands {
		t.Fatal(a)
	}
	q.Command = "say --"
	if a := round(t, q); a.Decision != Allow {
		t.Fatal(a)
	}
	q.Policy.Protected = []string{"/p/**"}
	q.Command = "say --x=/p/x"
	if a := round(t, q); a.Code != NetRefused {
		t.Fatal(a)
	}
	for _, bad := range []Node{
		{Path: []string{"g"}, Kind: Group, Flags: Literal},
		{Path: []string{"g"}, Flags: Literal, Options: []Option{{Name: "-a"}}},
		{Path: []string{"g"}, Flags: Literal, Max: 1, Slots: []Arg{{Kind: Number}}},
	} {
		q.Table.Nodes = []Node{bad}
		status(t, q, BadTable)
	}
	data, err := os.ReadFile("../../spec/core-v3.md")
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(data), "12. The first word of a node path")
	if !ok {
		t.Fatal("missing rule 12")
	}
	lines, _, _ := strings.Cut(section, "\n\n")
	fields := strings.Split(lines, "\x60")
	var verbs []string
	for i := 1; i < len(fields); i += 2 {
		verbs = append(verbs, fields[i])
		q.Table.Nodes = []Node{leaf(fields[i])}
		status(t, q, BadTable)
	}
	if !reflect.DeepEqual(verbs, shellWords) {
		t.Fatal("reserved words differ from section 6.3")
	}
	q.Table.Nodes = []Node{{Path: []string{"demo", "cd"}}}
	status(t, q, OK)
}
