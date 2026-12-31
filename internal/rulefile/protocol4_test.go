package rulefile

import (
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"

	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// read4 reads one file with the forms of protocol 4, which Read refuses.
func read4(data string) (c.Table, error) {
	p := parser{v4: true, lists: map[string]*definition{}, blocks: map[string]*definition{}, tools: map[string]*tool{}}
	for i, s := range strings.Split(strings.TrimSuffix(data, "\n"), "\n") {
		p.at = c.Location{File: "rules", Line: i + 1}
		p.statement(strings.TrimLeft(s, " "))
	}
	p.finish()
	p.examples()
	return p.Table, errors.Join(p.problems...)
}

// The row in the specification is the one that the vectors use.
func TestPartitionRow(t *testing.T) {
	text, err := os.ReadFile("../../spec/core-v4.md")
	if err != nil {
		t.Fatal(err)
	}
	_, row, ok := strings.Cut(string(text), "```text\nrow sgdisk")
	row, _, _ = strings.Cut(row, "```")
	if !ok {
		t.Fatal("no row in the specification")
	}
	data := "tool sgdisk\nsource manual\ntrial none: example\nrow sgdisk" + row + `
pass sgdisk --print /dev/disk/by-id/example-disk-a
pass sgdisk --new=1:2048:4095 --typecode=1:BF01 /dev/disk/by-id/example-disk-a
refuse sgdisk --new=1:2048:4095 --typecode=2:BF01 /dev/disk/by-id/example-disk-a
refuse sgdisk --print /dev/disk/by-id/example-disk-b
`
	table, err := read4(data)
	if err != nil {
		t.Fatal(err)
	}
	digits := c.Part{Repeat: c.Maybe, Class: c.Digit}
	want := c.Node{
		Path: []string{"sgdisk"}, Min: 1, Max: 1, Flags: c.NeedsSelector | c.DiskCheck, Slots: []c.Arg{{Kind: c.Disk}},
		Options: []c.Option{
			{Name: "--print", Flags: c.Selector, Excludes: "--delete"},
			{Name: "--delete", Mode: c.Attached, Flags: c.Selector, Effect: 2, Excludes: "--new",
				Arg: c.Arg{Kind: c.Pattern, Parts: []c.Part{{Chars: "123456789"}, digits, digits}}},
			{Name: "--new", Mode: c.Attached, Flags: c.Selector, Effect: 2, Needs: "--typecode", Excludes: "--print",
				Arg: c.Arg{Kind: c.Range, KeySep: ':', KeyMax: 999, RangeSep: ':', Step: 2048}},
			{Name: "--typecode", Mode: c.Attached, Needs: "--new",
				Arg: c.Arg{Kind: c.Word, Words: []string{"BF01", "EF00", "EF02"}, KeySep: ':', KeyMax: 999}},
		},
	}
	want.Row = table.Nodes[0].Row
	if len(table.Nodes) != 1 || !reflect.DeepEqual(table.Nodes[0], want) {
		t.Fatalf("got  %+v\nwant %+v", table.Nodes, want)
	}
	body, st := c.TableBody4([32]byte{1}, table)
	if q, decoded := c.DecodeRequest4(body); st != c.OK || decoded != c.OK || len(q.Table.Nodes) != 1 {
		t.Fatal("table on the wire", st, decoded)
	}
	if _, err := Read(sourceFile(t, data)); err == nil {
		t.Fatal("a protocol 3 rule file took the forms of protocol 4")
	}
}

func TestArguments4(t *testing.T) {
	base := toolHeader + demoRow
	for text, want := range map[string]c.Arg{
		"disk":                         {Kind: c.Disk},
		"disk dash":                    {Kind: c.Disk, Flags: c.Dash},
		"range(, 1)":                   {Kind: c.Range, RangeSep: ',', Step: 1},
		"range(\"-\" 999999999999999)": {Kind: c.Range, RangeSep: '-', Step: 999_999_999_999_999},
		"range(\"(\" 8) key(\")\")":    {Kind: c.Range, RangeSep: '(', Step: 8, KeySep: ')'},
		"number key(:)":                {Kind: c.Number, KeySep: ':'},
		"number key(: 65535) dash":     {Kind: c.Number, KeySep: ':', KeyMax: 65535, Flags: c.Dash},
		"text key(=) # shown":          {Kind: c.Text, KeySep: '='},
		"list(, a b) key(:)": {Kind: c.Pattern, KeySep: ':',
			Parts: []c.Part{{Words: []string{"a", "b"}}, {Repeat: c.Any, Lead: ",", Words: []string{"a", "b"}}}},
	} {
		table, err := read4(base + "opt -a either " + text + "\n")
		if err != nil {
			t.Errorf("%s: %v", text, err)
		} else if got := table.Nodes[0].Options[0].Arg; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", text, got)
		}
		expectProblem(t, base+"opt -a either "+text+"\n", ":7: ")
	}
	for _, tc := range []struct{ line, reason string }{
		{"opt -a either range", "expected ("},
		{"opt -a either range()", "expected literal"},
		{"opt -a either range(:)", "expected literal"},
		{"opt -a either range(:: 1)", "one byte separator"},
		{"opt -a either range(\"\" 1)", "one byte separator"},
		{"opt -a either range(: 0)", "positive number"},
		{"opt -a either range(: 08)", "positive number"},
		{"opt -a either range(: +8)", "positive number"},
		{"opt -a either range(: 18446744073709551616)", "positive number"},
		{"opt -a either range(: 1000000000000000)", "step of 1 to 15 digits"},
		{"opt -a either range(: 1 2)", "expected )"},
		{"opt -a either range(x 1)", "punctuation"},
		{"opt -a either number key", "expected ("},
		{"opt -a either number key()", "expected literal"},
		{"opt -a either number key(: 0)", "positive number"},
		{"opt -a either number key(: 65536)", "positive number"},
		{"opt -a either number key(: 1 2)", "expected )"},
		{"opt -a either number key(1)", "not punctuation"},
		{"opt -a either number key(:) key(:)", "expected one of"},
		{"opt -a either number dash key(:)", "expected one of"},
		{"opt -a either path key(:)", "has no key"},
		{"opt -a either disk key(:)", "has no key"},
		{"opt -a none excludes()", "expected literal"},
		{"opt -a none excludes(\"\")", "empty excludes"},
		{"opt -a none excludes(-a)", "invalid excludes"},
		{"opt -a none excludes(-b)", "invalid excludes"},
		{"opt -a -b none excludes(-a) excludes(-b)", "duplicate excludes"},
	} {
		if _, err := read4(base + tc.line + "\n"); err == nil || !strings.Contains(err.Error(), tc.reason) {
			t.Errorf("%s: want %q, got %v", tc.line, tc.reason, err)
		}
	}
	for _, shape := range []string{"group disk-check", "leaf 0-1 disk-check\nslot disk", "leaf 1-1 disk-check\nslot number", "leaf 0-0 disk-check"} {
		_, err := read4(toolHeader + "row demo : " + shape + "\npass demo\nrefuse demo\n")
		if err == nil || !strings.Contains(err.Error(), "disk-check needs") {
			t.Errorf("%s: %v", shape, err)
		}
	}
}

// Words that protocol 4 adds are unknown to a protocol 3 rule file, as before.
func TestProtocol3KeepsItsGrammar(t *testing.T) {
	base := toolHeader + demoRow
	const kinds = "expected one of path number word host url text pattern listed list"
	const flags = "expected one of repeat sends recurses follows selector fills-first"
	expectProblem(t, base+"opt -a either disk\n", kinds)
	expectProblem(t, base+"opt -a either range(: 1)\n", kinds)
	expectProblem(t, base+"opt -a either number key(:)\n", flags)
	expectProblem(t, base+"opt -a none excludes(-a)\n", flags)
	expectProblem(t, toolHeader+"row demo : leaf 0-0 disk-check\npass demo\nrefuse demo -z\n",
		"expected one of dashdash interleave wordstyle stdin sends recurses needs-selector pipe-stdin")
}
