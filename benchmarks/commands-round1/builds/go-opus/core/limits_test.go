package core_test

// One case on each side of every border: the limits of section 7.4, the rules
// for bad tables of section 3.2, the grammars of section 3.1 and the statuses.

import (
	"fmt"
	"strings"
	"testing"

	"commands/core"
)

func fill(n int) string { return strings.Repeat("a", n) }

// names gives n different words.
func names(n int) (l []string) {
	for i := range n {
		l = append(l, fmt.Sprintf("w%d", i))
	}
	return l
}

// leaf gives a table with the node [v], changed by change.
func leaf(change func(n *Node)) Table {
	n := Node{Path: []string{"v"}}
	change(&n)
	return Table{Nodes: []Node{n}}
}

func withOption(o Option) Table {
	return leaf(func(n *Node) { n.Options = []Option{o} })
}

func withSlot(a Arg) Table {
	return leaf(func(n *Node) { n.Slots, n.Max = []Arg{a}, 1 })
}

// options gives n options in as many nodes as needed, 128 in each.
func options(n int) (t Table) {
	for i := range n {
		if i%128 == 0 {
			t.Nodes = append(t.Nodes, Node{Path: []string{fmt.Sprintf("v%d", i)}})
		}
		last := &t.Nodes[len(t.Nodes)-1]
		last.Options = append(last.Options, Option{Name: fmt.Sprintf("--o%d", i)})
	}
	return t
}

// wordLists gives a table with 2048+more strings in words, half of them in slots.
func wordLists(more int) (t Table) {
	for i := range 8 {
		words := Arg{Kind: WORD, Words: names(64)}
		t.Nodes = append(t.Nodes, Node{Path: []string{fmt.Sprintf("v%d", i)}, Max: 1, Slots: []Arg{words, words},
			Options: []Option{{Name: "--a", Mode: EITHER, Arg: words}, {Name: "--b", Mode: EITHER, Arg: words}}})
	}
	if more > 0 {
		t.Nodes = append(t.Nodes, withSlot(Arg{Kind: WORD, Words: names(more)}).Nodes...)
	}
	return t
}

func nodes(n int) (t Table) {
	for _, name := range names(n) {
		t.Nodes = append(t.Nodes, Node{Path: []string{name}})
	}
	return t
}

func stagesOf(sizes ...int) (stages [][]string) {
	for _, n := range sizes {
		stages = append(stages, append([]string{"v"}, make([]string, n-1)...))
	}
	return stages
}

func status(t *testing.T, name string, body []byte, want int) {
	t.Helper()
	got, _ := compare(t, body)
	if got != want {
		t.Errorf("%s: status %d, want %d", name, got, want)
	}
}

func TestLimits(t *testing.T) {
	v := [][]string{{"v"}}
	noTable := Table{}
	for _, c := range []struct {
		name     string
		at, over []byte
	}{
		{"verbDirs", encode(Table{VerbDirs: strings.Split(strings.Repeat("/d ", 8)[:23], " ")}, v),
			encode(Table{VerbDirs: strings.Split(strings.Repeat("/d ", 9)[:26], " ")}, v)},
		{"verbDirs bytes", encode(Table{VerbDirs: []string{"/" + fill(255)}}, v), encode(Table{VerbDirs: []string{"/" + fill(256)}}, v)},
		{"nodes", encode(nodes(512), v), encode(nodes(513), v)},
		{"path words", encode(leaf(func(n *Node) { n.Path = names(4) }), v), encode(leaf(func(n *Node) { n.Path = names(5) }), v)},
		{"path bytes", encode(leaf(func(n *Node) { n.Path = []string{fill(64)} }), v),
			encode(leaf(func(n *Node) { n.Path = []string{fill(65)} }), v)},
		{"options of a node", encode(options(128), v), encode(leaf(func(n *Node) {
			n.Options = append(options(128).Nodes[0].Options, Option{Name: "--x"})
		}), v)},
		{"options of the table", encode(options(4096), v), encode(options(4097), v)},
		{"option name", encode(withOption(Option{Name: "--" + fill(62)}), v), encode(withOption(Option{Name: "--" + fill(63)}), v)},
		{"slots", encode(leaf(func(n *Node) { n.Slots, n.Max = []Arg{{Kind: 6}, {Kind: 6}, {Kind: 6}, {Kind: 6}}, 1 }), v),
			encode(leaf(func(n *Node) { n.Slots, n.Max = []Arg{{Kind: 6}, {Kind: 6}, {Kind: 6}, {Kind: 6}, {Kind: 6}}, 1 }), v)},
		{"seps of a slot", encode(withSlot(Arg{Kind: TEXT, Seps: "::::"}), v), encode(withSlot(Arg{Kind: TEXT, Seps: ":::::"}), v)},
		{"seps of an option", encode(withOption(Option{Name: "-a", Mode: EITHER, Arg: Arg{Kind: TEXT, Seps: "::::"}}), v),
			encode(withOption(Option{Name: "-a", Mode: EITHER, Arg: Arg{Kind: TEXT, Seps: ":::::"}}), v)},
		{"words of a slot", encode(withSlot(Arg{Kind: WORD, Words: names(64)}), v), encode(withSlot(Arg{Kind: WORD, Words: names(65)}), v)},
		{"words of an option", encode(withOption(Option{Name: "-a", Mode: EITHER, Arg: Arg{Kind: URL, Words: names(64)}}), v),
			encode(withOption(Option{Name: "-a", Mode: EITHER, Arg: Arg{Kind: URL, Words: names(65)}}), v)},
		{"bytes of words", encode(withSlot(Arg{Kind: WORD, Words: []string{fill(64)}}), v),
			encode(withSlot(Arg{Kind: WORD, Words: []string{fill(65)}}), v)},
		{"all words", encode(wordLists(0), v), encode(wordLists(1), v)},
		{"stages", encode(noTable, stagesOfOne(16)), encode(noTable, stagesOfOne(17))},
		{"words of all stages", encode(noTable, stagesOf(500, 12)), encode(noTable, stagesOf(500, 13))},
		{"bytes of a word", encode(noTable, [][]string{{"v", fill(4096)}}), encode(noTable, [][]string{{"v", fill(4097)}})},
		{"bytes of all words", encode(noTable, [][]string{{fill(4096), fill(4096), fill(4096)}, {fill(4096), fill(4096), fill(4096)}}),
			encode(noTable, [][]string{{fill(4096), fill(4096), fill(4096)}, {fill(4096), fill(4096), fill(4096), "a"}})},
	} {
		status(t, c.name+" at the limit", c.at, OK)
		status(t, c.name+" over the limit", c.over, LIMIT_EXCEEDED)
		status(t, c.name+" over the limit and a byte more", append(c.over, 0), MALFORMED)
	}
}

func stagesOfOne(n int) (stages [][]string) {
	for range n {
		stages = append(stages, []string{"v"})
	}
	return stages
}

func TestTables(t *testing.T) {
	text, path := Arg{Kind: TEXT}, Arg{Kind: PATH}
	check := func(name string, table Table, want int) {
		t.Helper()
		status(t, name, encode(table, [][]string{{"v"}}), want)
		if want == BAD_TABLE { // also for a node that is not reached, and without stages
			table.Nodes = append([]Node{{Path: []string{"other"}}}, table.Nodes...)
			status(t, name, encode(table, nil), want)
		}
	}
	// 1
	for dir, want := range map[string]int{"/": OK, "/a": OK, "/a/b": OK, "/...": OK, "/.a/b..": OK, "/!~": OK, "": BAD_TABLE, "a": BAD_TABLE,
		"//": BAD_TABLE, "/a/": BAD_TABLE, "/a//b": BAD_TABLE, "//a": BAD_TABLE, "/.": BAD_TABLE, "/..": BAD_TABLE, "/a/./b": BAD_TABLE,
		"/a/..": BAD_TABLE, "/a b": BAD_TABLE, "/a\x7F": BAD_TABLE, "/a\x80": BAD_TABLE, "a/b": BAD_TABLE, "/a\x00": BAD_TABLE} {
		check("verbDirs "+dir, Table{VerbDirs: []string{"/x", dir}}, want)
	}
	check("the same verbDirs", Table{VerbDirs: []string{"/x", "/x"}}, OK)
	// 2
	for word, want := range map[string]int{"a": OK, "a-": OK, "!~": OK, ".": OK, "": BAD_TABLE, "a b": BAD_TABLE, " ": BAD_TABLE, "a\x7F": BAD_TABLE,
		"a/b": BAD_TABLE, "a=": BAD_TABLE, "-a": BAD_TABLE, "-": BAD_TABLE, "\xE9": BAD_TABLE} {
		check("path word "+word, Table{Nodes: []Node{{Path: []string{word}}}}, want)
		check("second path word "+word, Table{Nodes: []Node{{Path: []string{"v", word}}}}, want)
	}
	// 3
	check("different paths", Table{Nodes: []Node{{Path: []string{"v"}}, {Path: []string{"v", "v"}}, {Path: []string{"w"}}}}, OK)
	check("the same path", Table{Nodes: []Node{{Path: []string{"v", "a"}}, {Path: []string{"w"}}, {Path: []string{"v", "a"}, Kind: GROUP}}}, BAD_TABLE)
	check("different options", leaf(func(n *Node) { n.Options = []Option{{Name: "-a"}, {Name: "--a"}, {Name: "-A"}} }), OK)
	check("the same option", leaf(func(n *Node) { n.Options = []Option{{Name: "-a"}, {Name: "-b"}, {Name: "-a", Effect: 1}} }), BAD_TABLE)
	check("the same option of two nodes", Table{Nodes: []Node{{Path: []string{"v"}, Options: []Option{{Name: "-a"}}},
		{Path: []string{"w"}, Options: []Option{{Name: "-a"}}}}}, OK)
	// 4: names that are good on every node, only with WORD_STYLE, and never
	for name, want := range map[string][2]int{
		"--a": {OK, OK}, "--.a": {OK, OK}, "--_": {OK, OK}, "--A-9._-": {OK, OK}, "-a": {OK, OK}, "-Z": {OK, OK}, "-0": {OK, OK},
		"-ab": {BAD_TABLE, OK}, "-a-": {BAD_TABLE, OK}, "-9.": {BAD_TABLE, OK}, "-" + fill(62): {BAD_TABLE, OK},
		"-" + fill(63): {BAD_TABLE, BAD_TABLE}, "": {BAD_TABLE, BAD_TABLE}, "-": {BAD_TABLE, BAD_TABLE}, "--": {BAD_TABLE, BAD_TABLE},
		"---": {BAD_TABLE, BAD_TABLE}, "---a": {BAD_TABLE, BAD_TABLE}, "-.": {BAD_TABLE, BAD_TABLE}, "-_a": {BAD_TABLE, BAD_TABLE},
		"--a=": {BAD_TABLE, BAD_TABLE}, "--a b": {BAD_TABLE, BAD_TABLE}, "a": {BAD_TABLE, BAD_TABLE}, "ab": {BAD_TABLE, BAD_TABLE},
		"--\xE9": {BAD_TABLE, BAD_TABLE}, "-\xE9": {BAD_TABLE, BAD_TABLE}, "+a": {BAD_TABLE, BAD_TABLE}, "-a/": {BAD_TABLE, BAD_TABLE}} {
		check("option "+name, withOption(Option{Name: name}), want[0])
		check("option of a WORD_STYLE node "+name, leaf(func(n *Node) { n.Flags, n.Options = WORD_STYLE, []Option{{Name: name}} }), want[1])
	}
	// 5 and 6
	fills := []Option{{Name: "-f", Flags: O_FILLS_FIRST}}
	for _, c := range []struct {
		kind, min, max int
		slots          []Arg
		options        []Option
		want           int
	}{
		{LEAF, 0, 0, nil, nil, OK},
		{LEAF, 1, 1, []Arg{text}, nil, OK},
		{LEAF, 512, 512, []Arg{text}, nil, OK},
		{LEAF, 2, 1, []Arg{text}, nil, BAD_TABLE},
		{LEAF, 1, 0, nil, nil, BAD_TABLE},
		{LEAF, 0, 513, []Arg{text}, nil, BAD_TABLE},
		{LEAF, 0, 65535, []Arg{text}, nil, BAD_TABLE},
		{LEAF, 0, 1, nil, nil, BAD_TABLE},
		{LEAF, 0, 0, []Arg{text}, nil, BAD_TABLE},
		{LEAF, 0, 0, nil, fills, BAD_TABLE},
		{LEAF, 0, 1, []Arg{text}, fills, BAD_TABLE},
		{LEAF, 0, 1, []Arg{text, path}, fills, OK},
		{GROUP, 0, 0, nil, nil, OK},
		{GROUP, 0, 1, nil, nil, BAD_TABLE},
		{GROUP, 1, 0, nil, nil, BAD_TABLE},
		{GROUP, 1, 1, []Arg{text}, nil, BAD_TABLE},
		{GROUP, 0, 0, []Arg{text}, nil, BAD_TABLE},
		{GROUP, 0, 0, nil, fills, BAD_TABLE},
		{GROUP, 0, 0, []Arg{text, text}, fills, BAD_TABLE},
	} {
		check(fmt.Sprintf("%+v", c), Table{Nodes: []Node{{Path: []string{"v"}, Kind: c.kind, Min: c.min, Max: c.max,
			Slots: c.slots, Options: c.options}}}, c.want)
	}
	check("a GROUP with every flag", leaf(func(n *Node) { n.Kind, n.Flags = GROUP, 255 }), OK)
	// 7, for slots and for options
	for kind := PATH; kind <= TEXT; kind++ {
		for _, a := range []Arg{{Kind: kind}, {Kind: kind, Flags: TARGET}, {Kind: kind, Words: []string{"a", "a"}}, {Kind: kind, Words: []string{"a", ""}}} {
			want := OK
			if a.Flags == TARGET && kind != PATH || len(a.Words) > 0 && (kind != WORD && kind != URL || a.Words[1] == "") {
				want = BAD_TABLE
			}
			check(fmt.Sprintf("slot %+v", a), withSlot(a), want)
			check(fmt.Sprintf("option value %+v", a), withOption(Option{Name: "-a", Mode: OPTIONAL, Arg: a}), want)
		}
	}
}

// TestMalformedFields sets each checked field to its last good and first bad value.
func TestMalformedFields(t *testing.T) {
	v := [][]string{{"v"}}
	for name, c := range map[string]struct {
		table Table
		want  int
	}{
		"kind 2":          {leaf(func(n *Node) { n.Kind = 2 }), MALFORMED},
		"effect 3":        {leaf(func(n *Node) { n.Effect = 3 }), OK},
		"effect 4":        {leaf(func(n *Node) { n.Effect = 4 }), MALFORMED},
		"node flags 255":  {leaf(func(n *Node) { n.Flags = 255 }), OK},
		"no path":         {leaf(func(n *Node) { n.Path = nil }), MALFORMED},
		"mode 5":          {withOption(Option{Name: "-a", Mode: 5, Arg: Arg{Kind: TEXT}}), MALFORMED},
		"option effect 3": {withOption(Option{Name: "-a", Effect: 3}), OK},
		"option effect 4": {withOption(Option{Name: "-a", Effect: 4}), MALFORMED},
		"option flags 31": {withOption(Option{Name: "-a", Flags: 31}), OK},
		"option flag 64":  {withOption(Option{Name: "-a", Flags: 64}), MALFORMED},
		"option flag 128": {withOption(Option{Name: "-a", Flags: 128}), MALFORMED},
		"arg kind 0":      {withSlot(Arg{Kind: 0}), MALFORMED},
		"arg kind 7":      {withSlot(Arg{Kind: 7}), MALFORMED},
		"arg flags 2":     {withSlot(Arg{Kind: PATH, Flags: 2}), MALFORMED},
		"arg flags 128":   {withSlot(Arg{Kind: PATH, Flags: 128}), MALFORMED},
	} {
		status(t, name, encode(c.table, v), c.want)
	}
	status(t, "only the op", []byte{1}, MALFORMED)
	if got := core.Answer(nil); string(got) != "\x01" { // not a valid frame, but no panic either
		t.Errorf("no body: % x", got)
	}
	status(t, "op 0", []byte{0}, UNKNOWN_OPCODE)
	status(t, "op 255", []byte{255, 1, 2}, UNKNOWN_OPCODE)
	status(t, "malformed before a bad table", append(encode(nodesTwice(), v), 0), MALFORMED)
}

func nodesTwice() Table {
	t := nodes(1)
	t.Nodes = append(t.Nodes, t.Nodes...)
	return t
}

// TestLargeBodies: counts that promise more than the body holds, and the
// largest bodies, end quickly and without a panic.
func TestLargeBodies(t *testing.T) {
	for _, b := range []byte{0, 1, 0xFF} {
		body := []byte(strings.Repeat(string([]byte{b}), 262144))
		body[0] = 1
		compare(t, body)
	}
	// 65535 empty verbDirs, then stages with as many empty words as fit
	body := []byte{1, 0xFF, 0xFF}
	body = append(body, make([]byte, 2*65535+2)...)
	body = append(body, 0, 1, 0xFF, 0xFF)
	body = append(body, make([]byte, 262144-len(body))...)
	compare(t, body)
	status(t, "many words", append([]byte{1, 0, 0, 0, 0, 0, 1, 0xFF, 0xFF}, make([]byte, 2*65535)...), LIMIT_EXCEEDED)
}

// TestArguments checks IN of section 3.1 through the value of an operand.
func TestArguments(t *testing.T) {
	type cases map[string]bool
	https := Arg{Kind: URL, Words: []string{"https", "Up", "x"}}
	allURL, noURL := "", "{}[]\\ \x7F\x00\x80\xFF"
	for c := byte('!'); c <= '~'; c++ {
		if !strings.Contains(noURL, string(c)) {
			allURL += string(c)
		}
	}
	urls := cases{"https://a": true, "HttpS://a": true, "https://": false, "https:/a": false, "://a": false, "up://a": false, "Up://a": false,
		"https://://": true, "http://a": false, "": false, "x://" + allURL: true, "xx://x://a": false, "https": false}
	for _, c := range []byte(noURL) {
		urls["https://a"+string([]byte{c})] = false
	}
	hosts := cases{"a": true, "Z.0_-:": true, ":": true, "9": true, "": false, ".a": false, "_a": false, "a/b": false, "a@b": false, "a[": false,
		"a`": false, "a\x80": false, fill(253): true, fill(254): false}
	numbers := cases{"0": true, "+1": true, "-1": true, "007": true, "": false, "+": false, "+-1": false, "1+": false, "1a": false, "1 ": false,
		"\xD9\xA1": false, "1/": false, "1:": false, strings.Repeat("9", 18): true, "-" + strings.Repeat("9", 18): true, strings.Repeat("9", 19): false}
	for _, c := range []struct {
		arg   Arg
		flags int
		cases cases
	}{
		{Arg{Kind: PATH}, 0, cases{"a": true, "": false, "-": false, "--": true, "-a": true, "\x00": true}},
		{Arg{Kind: PATH}, STDIN, cases{"a": true, "": false, "-": true}},
		{Arg{Kind: NUMBER}, STDIN, numbers},
		{Arg{Kind: WORD, Words: []string{"a", "Bc", "-"}}, 0, cases{"a": true, "Bc": true, "-": true, "A": false, "bc": false, "": false, "ab": false}},
		{Arg{Kind: WORD}, 0, cases{"a": false, "": false}},
		{Arg{Kind: HOST}, 0, hosts},
		{https, 0, urls},
		{Arg{Kind: TEXT}, 0, cases{"": true, "\x00\xFF": true, "-": true}},
	} {
		table := leaf(func(n *Node) { n.Flags, n.Slots, n.Min, n.Max = c.flags|DASHDASH, []Arg{c.arg}, 1, 1 })
		for v, fits := range c.cases {
			body := encode(table, [][]string{{"v", "--", v}})
			_, entries := compare(t, body)
			if want := map[bool]int{true: 0, false: 13}[fits]; entries[0].Code != want {
				t.Errorf("%+v %q: %v", c.arg, v, entries[0])
			}
		}
	}
}

// TestEveryByte puts each byte into every place that has a set of bytes.
func TestEveryByte(t *testing.T) {
	for c := range 256 {
		b := string([]byte{byte(c)})
		for _, word := range []string{b, "a" + b, "a" + b + "a"} {
			v := [][]string{{"v", word}}
			tables := []Table{{VerbDirs: []string{"/" + word}}, {Nodes: []Node{{Path: []string{word}}}}}
			for _, flags := range []int{0, WORD_STYLE} {
				for _, name := range []string{"-" + word, "--" + word} {
					tables = append(tables, leaf(func(n *Node) { n.Flags, n.Options = flags, []Option{{Name: name}} }))
				}
			}
			for _, a := range []Arg{{Kind: NUMBER}, {Kind: HOST}, {Kind: TEXT, Seps: b}, {Kind: WORD, Words: []string{word}}} {
				tables = append(tables, withSlot(a))
			}
			for _, table := range tables {
				compare(t, encode(table, v))
			}
			numbers := [][]string{{"v", "1" + b}, {"v", b + "1"}}
			compare(t, encode(withSlot(Arg{Kind: NUMBER}), numbers))
			// a scheme changes only A-Z, and the words of the table not at all
			for shift := -32; shift <= 32; shift += 32 {
				if s := c + shift; s >= 0 && s < 256 {
					url := Arg{Kind: URL, Words: []string{string([]byte{byte(s)})}}
					compare(t, encode(withSlot(url), [][]string{{"v", b + "://" + b}, {"v", b + "://h"}}))
				}
			}
		}
	}
}

// TestNames checks that a word never matches a node or an option in part.
func TestNames(t *testing.T) {
	table := Table{Nodes: []Node{{Path: []string{"v"}, Kind: GROUP}, {Path: []string{"v", "a"}, Kind: GROUP}, {Path: []string{"v", "a", "b"}},
		{Path: []string{"w", "a"}}}}
	for stage, want := range map[string]int{"v a b": 0, "v": 4, "v a": 4, "v a/b": 3, "v a\x00b": 3, "v  a": 3, "v a b c": 15, "v b": 3, "w": 1,
		"w a": 1, "v\x00a b": 1, "V a b": 1, "v A b": 3, "v ab": 3} {
		if e := ask(t, table, strings.Split(stage, " "))[0]; e.Code != want {
			t.Errorf("%q: %v", stage, e)
		}
		compare(t, encode(table, [][]string{strings.Split(stage, " ")}))
	}
}

// TestLongestOffsets checks numbers that need both bytes of a u16.
func TestLongestOffsets(t *testing.T) {
	table := leaf(func(n *Node) { n.Slots, n.Max = []Arg{{Kind: TEXT, Seps: "="}}, 512 })
	words := append([]string{"v"}, strings.Split(strings.Repeat("x ", 510)+fill(4094)+"=a", " ")...)
	if got := ask(t, table, words)[0].String(); got != "0 UNDERSTOOD 0 65535 511:4095" {
		t.Error(got)
	}
	words[511] = strings.Repeat("a", 4095) + "="
	if got := ask(t, table, words)[0].String(); got != "0 UNDERSTOOD 0 65535" {
		t.Error(got)
	}
	table.Nodes[0].Max = 510
	if got := ask(t, table, words)[0].String(); got != "4 TOO_MANY_OPERANDS 0 511" {
		t.Error(got)
	}
}

func BenchmarkAnswer(b *testing.B) {
	body := encode(exampleTable(b), [][]string{{"demo", "-ab", "--save", "/demo/a", "x"}, {"scan", "-r", "pat"}, {"tool", "set", "on"}})
	largest := encode(options(4096), stagesOf(512))
	for name, body := range map[string][]byte{"example": body, "largest": largest} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				core.Answer(body)
			}
		})
	}
}
