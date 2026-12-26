package corev3

import (
	"strings"
	"testing"
)

func TestPartBoundaries(t *testing.T) {
	if parts, _ := Cut("show 'a\\';show"); len(parts) != 2 {
		t.Error("backslash inside single quotes hid a separator", parts)
	}
	q := demo()
	for _, tc := range []struct {
		command string
		code    byte
		stage   uint16
	}{
		{"show 'a\\';other", BadArgument, 0},
		{"show ; ", NoStage, Absent},
		{strings.Repeat("show;", 14) + "show|show -s", SendsAfterPipe, 15},
	} {
		q.Command = tc.command
		if a := round(t, q); a.Code != tc.code || a.Detail != 0 || a.Stage != tc.stage {
			t.Errorf("%q: %+v", tc.command, a.Answer)
		}
	}
	if len(q.Table.RowsFor("show|walk").Nodes) != 2 {
		t.Error("missing rows for a verb after a pipe")
	}
}

func TestOptionRaisesEffect(t *testing.T) {
	q := demo()
	q.Table.Nodes[3].Options = []Option{{Name: "-z", Effect: 2}}
	q.Command = "put -z /srv/demo/a"
	q.Server.Runs = []RunEntry{{Words: []string{"put"}, Effect: 1, Options: []string{"-z"}, Args: []string{"**"}}}
	if a := round(t, q); a.Decision != Approval || a.Class != Irreversible {
		t.Fatal(a.Answer)
	}
}

func TestGroupVerbAndLiteralSlots(t *testing.T) {
	for _, n := range []Node{
		{Path: []string{"exec"}, Kind: Group, Flags: Bare},
		{Path: []string{"say"}, Flags: Literal, Max: 2, Slots: []Arg{{Kind: Text}, {Kind: Path}}},
	} {
		status(t, Request{Op: Decide, Command: "x", Table: Table{Nodes: []Node{n}}}, BadTable)
	}
}

func TestCheckRunsOptionOrder(t *testing.T) {
	text := Arg{Kind: Text}
	n := leaf("fill", text, text)
	n.Effect = 1
	n.Options = []Option{{Name: "-f", Flags: FillsFirst}, {Name: "-v", Mode: Separate, Arg: text}, {Name: "-n"}}
	table := Table{Nodes: []Node{n}}
	for _, tc := range []struct {
		options []string
		valid   bool
	}{
		{[]string{"-f", "-n"}, true}, {[]string{"-n", "-f"}, true},
		{[]string{"-f", "-v"}, false}, {[]string{"-v", "-f"}, false},
	} {
		err := CheckRuns(table, []RunEntry{{Words: n.Path, Effect: 1, Options: tc.options}})
		if (err == nil) != tc.valid {
			t.Errorf("%v: want valid=%t, got %v", tc.options, tc.valid, err)
		}
	}
}
