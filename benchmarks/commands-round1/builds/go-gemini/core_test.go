package commands

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func mustOK(t *testing.T, tbl Table, stages [][]string) []StageResult {
	t.Helper()
	resp := Process(encodeRequest(tbl, stages))
	st, entries, err := decodeResponse(resp)
	if err != nil {
		t.Fatalf("decodeResponse failed: %v", err)
	}
	if st != StatusOK {
		t.Fatalf("status=%d, want OK", st)
	}
	return entries
}

func TestArgKindsExhaustive(t *testing.T) {
	// Test all 6 kinds of IN(v, arg, node) at boundaries.
	node := Node{
		Path:  []string{"cmd"},
		Kind:  KindLeaf,
		Flags: NodeDashDash,
		Min:   1, Max: 1,
		Slots: []Arg{{Kind: ArgText}},
	}

	check := func(name string, flags uint8, arg Arg, val string, wantOK bool) {
		t.Helper()
		n := node
		n.Flags = NodeDashDash | flags
		n.Slots = []Arg{arg}
		res := mustOK(t, Table{Nodes: []Node{n}}, [][]string{{"cmd", "--", val}})[0]
		gotOK := res.Code == CodeUnderstood
		if gotOK != wantOK {
			t.Errorf("%s: val=%q gotOK=%v (code=%d), want %v", name, val, gotOK, res.Code, wantOK)
		}
		if !wantOK && (res.Class != ClassUnknown || res.Code != CodeBadArgument || res.Word != 2) {
			t.Errorf("%s: val=%q got %+v, want BAD_ARGUMENT at word 2", name, val, res)
		}
	}

	// PATH
	check("path empty", 0, Arg{Kind: ArgPath}, "", false)
	check("path dash no stdin", 0, Arg{Kind: ArgPath}, "-", false)
	check("path dash with stdin", NodeStdin, Arg{Kind: ArgPath}, "-", true)
	check("path binary non-utf8", 0, Arg{Kind: ArgPath}, "\x00\xff\xfe ", true)

	// NUMBER
	check("num empty", 0, Arg{Kind: ArgNumber}, "", false)
	check("num plus only", 0, Arg{Kind: ArgNumber}, "+", false)
	check("num minus only", 0, Arg{Kind: ArgNumber}, "-", false)
	check("num 1 digit", 0, Arg{Kind: ArgNumber}, "0", true)
	check("num +18 digits", 0, Arg{Kind: ArgNumber}, "+"+strings.Repeat("9", 18), true)
	check("num -18 digits", 0, Arg{Kind: ArgNumber}, "-"+strings.Repeat("0", 18), true)
	check("num 18 digits", 0, Arg{Kind: ArgNumber}, "123456789012345678", true)
	check("num 19 digits", 0, Arg{Kind: ArgNumber}, "1234567890123456789", false)
	check("num +19 digits", 0, Arg{Kind: ArgNumber}, "+"+strings.Repeat("1", 19), false)
	check("num double sign", 0, Arg{Kind: ArgNumber}, "++1", false)
	check("num +-1", 0, Arg{Kind: ArgNumber}, "+-1", false)
	check("num leading space", 0, Arg{Kind: ArgNumber}, " 1", false)
	check("num trailing space", 0, Arg{Kind: ArgNumber}, "1 ", false)
	check("num hex", 0, Arg{Kind: ArgNumber}, "1a", false)

	// WORD
	check("word empty list", 0, Arg{Kind: ArgWord}, "a", false)
	check("word match", 0, Arg{Kind: ArgWord, Words: []string{"a", "b\x00c"}}, "b\x00c", true)
	check("word case mismatch", 0, Arg{Kind: ArgWord, Words: []string{"yes"}}, "Yes", false)
	check("word prefix mismatch", 0, Arg{Kind: ArgWord, Words: []string{"yes"}}, "ye", false)

	// HOST
	check("host empty", 0, Arg{Kind: ArgHost}, "", false)
	check("host 1 char letter", 0, Arg{Kind: ArgHost}, "a", true)
	check("host 1 char digit", 0, Arg{Kind: ArgHost}, "9", true)
	check("host 1 char colon", 0, Arg{Kind: ArgHost}, ":", true)
	check("host ipv6 ::1", 0, Arg{Kind: ArgHost}, "::1", true)
	check("host 253 bytes", 0, Arg{Kind: ArgHost}, strings.Repeat("a", 253), true)
	check("host 254 bytes", 0, Arg{Kind: ArgHost}, strings.Repeat("a", 254), false)
	check("host start dot", 0, Arg{Kind: ArgHost}, ".a", false)
	check("host start underscore", 0, Arg{Kind: ArgHost}, "_a", false)
	check("host start dash", 0, Arg{Kind: ArgHost}, "-a", false)
	check("host inner allowed chars", 0, Arg{Kind: ArgHost}, "A0._:-z", true)
	check("host bad slash", 0, Arg{Kind: ArgHost}, "a/b", false)
	check("host bad space", 0, Arg{Kind: ArgHost}, "a b", false)
	check("host bad non-ascii", 0, Arg{Kind: ArgHost}, "a\x80", false)

	// URL
	urlArg := Arg{Kind: ArgURL, Words: []string{"https", "sftp"}}
	check("url valid", 0, urlArg, "https://example.invalid/a?b=1#c", true)
	check("url upper scheme", 0, urlArg, "HtTpS://x", true)
	check("url second scheme", 0, urlArg, "SFTP://host:22/f", true)
	check("url nested ://", 0, urlArg, "https://a/b?u=http://c", true)
	check("url missing ://", 0, urlArg, "https:/x", false)
	check("url empty r", 0, urlArg, "https://", false)
	check("url empty s", 0, urlArg, "://x", false)
	check("url unknown scheme", 0, urlArg, "http://x", false)
	check("url words uppercase never matches", 0, Arg{Kind: ArgURL, Words: []string{"HTTPS"}}, "HTTPS://x", false)
	check("url empty words", 0, Arg{Kind: ArgURL}, "https://x", false)
	for _, bad := range []byte{'{', '}', '[', ']', '\\', ' ', 0x00, 0x20, 0x7F, 0x80} {
		check(fmt.Sprintf("url bad byte 0x%02x", bad), 0, urlArg, "https://a"+string(bad)+"b", false)
	}
	check("url min/max printable 0x21 and 0x7E", 0, urlArg, "https://!~", true)

	// TEXT
	check("text empty", 0, Arg{Kind: ArgText}, "", true)
	check("text arbitrary binary", 0, Arg{Kind: ArgText}, "\x00\x01\xff", true)
}

func TestBadTableAllRules(t *testing.T) {
	leaf := func() Node {
		return Node{Path: []string{"ok"}, Kind: KindLeaf}
	}
	expectStatus := func(name string, tbl Table, want uint8) {
		t.Helper()
		resp := Process(encodeRequest(tbl, nil))
		if len(resp) == 0 || resp[0] != want {
			t.Errorf("%s: got status %v, want %d", name, resp, want)
		}
	}

	// Rule 1: verbDirs
	expectStatus("vd root", Table{VerbDirs: []string{"/"}}, StatusOK)
	expectStatus("vd duplicate", Table{VerbDirs: []string{"/bin", "/bin", "/"}}, StatusOK)
	expectStatus("vd triple dot & hidden", Table{VerbDirs: []string{"/.../.a/!~"}}, StatusOK)
	expectStatus("vd empty", Table{VerbDirs: []string{""}}, StatusBadTable)
	expectStatus("vd relative", Table{VerbDirs: []string{"bin"}}, StatusBadTable)
	expectStatus("vd trailing slash", Table{VerbDirs: []string{"/bin/"}}, StatusBadTable)
	expectStatus("vd double slash", Table{VerbDirs: []string{"/a//b"}}, StatusBadTable)
	expectStatus("vd //", Table{VerbDirs: []string{"//"}}, StatusBadTable)
	expectStatus("vd dot", Table{VerbDirs: []string{"/."}}, StatusBadTable)
	expectStatus("vd dotdot", Table{VerbDirs: []string{"/.."}}, StatusBadTable)
	expectStatus("vd mid dot", Table{VerbDirs: []string{"/a/./b"}}, StatusBadTable)
	expectStatus("vd mid dotdot", Table{VerbDirs: []string{"/a/../b"}}, StatusBadTable)
	expectStatus("vd space", Table{VerbDirs: []string{"/a b"}}, StatusBadTable)
	expectStatus("vd del 0x7f", Table{VerbDirs: []string{"/a\x7f"}}, StatusBadTable)
	expectStatus("vd high 0x80", Table{VerbDirs: []string{"/a\x80"}}, StatusBadTable)

	// Rule 2: node path words
	expectStatus("path empty word", Table{Nodes: []Node{{Path: []string{""}, Kind: KindLeaf}}}, StatusBadTable)
	expectStatus("path starts dash", Table{Nodes: []Node{{Path: []string{"-a"}, Kind: KindLeaf}}}, StatusBadTable)
	expectStatus("path inner dash ok", Table{Nodes: []Node{{Path: []string{"a-b"}, Kind: KindLeaf}}}, StatusOK)
	expectStatus("path slash", Table{Nodes: []Node{{Path: []string{"a/b"}, Kind: KindLeaf}}}, StatusBadTable)
	expectStatus("path equals", Table{Nodes: []Node{{Path: []string{"a=b"}, Kind: KindLeaf}}}, StatusBadTable)
	expectStatus("path space", Table{Nodes: []Node{{Path: []string{"a b"}, Kind: KindLeaf}}}, StatusBadTable)
	expectStatus("path 0x7f", Table{Nodes: []Node{{Path: []string{"a\x7f"}, Kind: KindLeaf}}}, StatusBadTable)
	expectStatus("path 0x80", Table{Nodes: []Node{{Path: []string{"a\x80"}, Kind: KindLeaf}}}, StatusBadTable)
	expectStatus("path second word bad (unreachable)", Table{Nodes: []Node{{Path: []string{"a", "-b"}, Kind: KindLeaf}}}, StatusBadTable)

	// Rule 3: duplicate nodes / duplicate options
	expectStatus("dup node", Table{Nodes: []Node{leaf(), leaf()}}, StatusBadTable)
	expectStatus("dup opt on same node", Table{Nodes: []Node{{
		Path: []string{"ok"}, Kind: KindLeaf,
		Options: []Option{{Name: "-a"}, {Name: "-a"}},
	}}}, StatusBadTable)
	expectStatus("same opt on different nodes ok", Table{Nodes: []Node{
		{Path: []string{"a"}, Kind: KindLeaf, Options: []Option{{Name: "-x"}}},
		{Path: []string{"b"}, Kind: KindLeaf, Options: []Option{{Name: "-x"}}},
	}}, StatusOK)

	// Rule 4: option name spelling
	optNode := func(flags uint8, name string) Table {
		return Table{Nodes: []Node{{
			Path: []string{"ok"}, Kind: KindLeaf, Flags: flags,
			Options: []Option{{Name: name, Mode: ModeNone}},
		}}}
	}
	expectStatus("opt empty", optNode(0, ""), StatusBadTable)
	expectStatus("opt single dash", optNode(0, "-"), StatusBadTable)
	expectStatus("opt double dash", optNode(0, "--"), StatusBadTable)
	expectStatus("opt triple dash", optNode(0, "---"), StatusBadTable)
	expectStatus("opt ---a", optNode(0, "---a"), StatusBadTable)
	expectStatus("opt --. ok", optNode(0, "--."), StatusOK)
	expectStatus("opt --_ ok", optNode(0, "--_"), StatusOK)
	expectStatus("opt --62 chars ok", optNode(0, "--"+strings.Repeat("a", 62)), StatusOK)
	expectStatus("opt -a ok", optNode(0, "-a"), StatusOK)
	expectStatus("opt -9 ok", optNode(0, "-9"), StatusOK)
	expectStatus("opt -. bad", optNode(0, "-."), StatusBadTable)
	expectStatus("opt -_ bad", optNode(0, "-_"), StatusBadTable)
	expectStatus("opt -ab bad non-wordstyle", optNode(0, "-ab"), StatusBadTable)
	expectStatus("opt -ab ok wordstyle", optNode(NodeWordStyle, "-ab"), StatusOK)
	expectStatus("opt -9._- ok wordstyle", optNode(NodeWordStyle, "-9._-"), StatusOK)
	expectStatus("opt -.a bad wordstyle", optNode(NodeWordStyle, "-.a"), StatusBadTable)
	expectStatus("opt -_a bad wordstyle", optNode(NodeWordStyle, "-_a"), StatusBadTable)
	expectStatus("opt -62 chars ok wordstyle", optNode(NodeWordStyle, "-"+strings.Repeat("a", 62)), StatusOK)
	expectStatus("opt -63 chars bad wordstyle", optNode(NodeWordStyle, "-"+strings.Repeat("a", 63)), StatusBadTable)
	expectStatus("opt --long ok wordstyle", optNode(NodeWordStyle, "--long"), StatusOK)
	expectStatus("opt no dash", optNode(NodeWordStyle, "foo"), StatusBadTable)
	expectStatus("opt bad char =", optNode(0, "--a=b"), StatusBadTable)

	// Rule 5: LEAF constraints
	expectStatus("leaf min>max", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Min: 2, Max: 1, Slots: []Arg{{Kind: ArgText}}}}}, StatusBadTable)
	expectStatus("leaf max=512 ok", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Min: 0, Max: 512, Slots: []Arg{{Kind: ArgText}}}}}, StatusOK)
	expectStatus("leaf max=513 bad", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Min: 0, Max: 513, Slots: []Arg{{Kind: ArgText}}}}}, StatusBadTable)
	expectStatus("leaf no slots max>0", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Min: 0, Max: 1}}}, StatusBadTable)
	expectStatus("leaf slots max==0", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Min: 0, Max: 0, Slots: []Arg{{Kind: ArgText}}}}}, StatusBadTable)
	expectStatus("leaf fills_first 1 slot", Table{Nodes: []Node{{
		Path: []string{"a"}, Kind: KindLeaf, Min: 0, Max: 2, Slots: []Arg{{Kind: ArgText}},
		Options: []Option{{Name: "-e", Flags: OptFillsFirst}},
	}}}, StatusBadTable)
	expectStatus("leaf fills_first 2 slots ok", Table{Nodes: []Node{{
		Path: []string{"a"}, Kind: KindLeaf, Min: 0, Max: 2, Slots: []Arg{{Kind: ArgText}, {Kind: ArgText}},
		Options: []Option{{Name: "-e", Flags: OptFillsFirst}},
	}}}, StatusOK)

	// Rule 6: GROUP constraints
	expectStatus("group min!=0", Table{Nodes: []Node{{Path: []string{"g"}, Kind: KindGroup, Min: 1}}}, StatusBadTable)
	expectStatus("group max!=0", Table{Nodes: []Node{{Path: []string{"g"}, Kind: KindGroup, Max: 1}}}, StatusBadTable)
	expectStatus("group slots", Table{Nodes: []Node{{Path: []string{"g"}, Kind: KindGroup, Slots: []Arg{{Kind: ArgText}}}}}, StatusBadTable)
	expectStatus("group fills_first", Table{Nodes: []Node{{
		Path: []string{"g"}, Kind: KindGroup,
		Options: []Option{{Name: "-e", Flags: OptFillsFirst}},
	}}}, StatusBadTable)
	expectStatus("group with leaf flags ok", Table{Nodes: []Node{{
		Path: []string{"g"}, Kind: KindGroup,
		Flags: NodeDashDash | NodeInterleave | NodeWordStyle | NodeStdin | NodePipeStdin,
	}}}, StatusOK)

	// Rule 7: Arg constraints
	argNode := func(a Arg) Table {
		return Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Min: 0, Max: 1, Slots: []Arg{a}}}}
	}
	for _, kind := range []uint8{ArgNumber, ArgWord, ArgHost, ArgURL, ArgText} {
		expectStatus(fmt.Sprintf("target on kind %d", kind), argNode(Arg{Kind: kind, Flags: ArgTarget}), StatusBadTable)
	}
	expectStatus("target on PATH ok", argNode(Arg{Kind: ArgPath, Flags: ArgTarget}), StatusOK)
	for _, kind := range []uint8{ArgPath, ArgNumber, ArgHost, ArgText} {
		expectStatus(fmt.Sprintf("words on kind %d", kind), argNode(Arg{Kind: kind, Words: []string{"x"}}), StatusBadTable)
	}
	expectStatus("empty string in words (slot)", argNode(Arg{Kind: ArgWord, Words: []string{"a", ""}}), StatusBadTable)
	expectStatus("empty string in words (url)", argNode(Arg{Kind: ArgURL, Words: []string{""}}), StatusBadTable)
	expectStatus("empty words list ok", argNode(Arg{Kind: ArgWord}), StatusOK)
	expectStatus("dup words ok", argNode(Arg{Kind: ArgWord, Words: []string{"x", "x"}}), StatusOK)
	expectStatus("orphan node ok", Table{Nodes: []Node{{Path: []string{"a", "b"}, Kind: KindLeaf}}}, StatusOK)
	expectStatus("bad opt arg on unreachable node", Table{Nodes: []Node{{
		Path: []string{"a", "b"}, Kind: KindLeaf,
		Options: []Option{{Name: "-x", Mode: ModeSeparate, Arg: Arg{Kind: ArgText, Flags: ArgTarget}}},
	}}}, StatusBadTable)
}

func TestLimitsExactBoundaries(t *testing.T) {
	expect := func(name string, tbl Table, stages [][]string, want uint8) {
		t.Helper()
		resp := Process(encodeRequest(tbl, stages))
		if len(resp) == 0 || resp[0] != want {
			t.Errorf("%s: got status %v, want %d", name, resp, want)
		}
	}

	makeStrings := func(n int, val string) []string {
		s := make([]string, n)
		for i := range s {
			s[i] = val
		}
		return s
	}

	// 1. verbDirs count: 8 vs 9
	expect("verbDirs 8", Table{VerbDirs: makeStrings(8, "/a")}, nil, StatusOK)
	expect("verbDirs 9", Table{VerbDirs: makeStrings(9, "/a")}, nil, StatusLimitExceeded)

	// 2. verbDir len: 256 vs 257
	expect("verbDir len 256", Table{VerbDirs: []string{"/" + strings.Repeat("a", 255)}}, nil, StatusOK)
	expect("verbDir len 257", Table{VerbDirs: []string{"/" + strings.Repeat("a", 256)}}, nil, StatusLimitExceeded)

	// 3. Nodes: 512 vs 513
	makeNodes := func(n int) []Node {
		nodes := make([]Node, n)
		for i := range nodes {
			nodes[i] = Node{Path: []string{fmt.Sprintf("n%d", i)}, Kind: KindLeaf}
		}
		return nodes
	}
	expect("nodes 512", Table{Nodes: makeNodes(512)}, nil, StatusOK)
	expect("nodes 513", Table{Nodes: makeNodes(513)}, nil, StatusLimitExceeded)

	// 4. Path words in one node: 4 vs 5
	expect("path words 4", Table{Nodes: []Node{{Path: []string{"a", "b", "c", "d"}, Kind: KindLeaf}}}, nil, StatusOK)
	expect("path words 5", Table{Nodes: []Node{{Path: []string{"a", "b", "c", "d", "e"}, Kind: KindLeaf}}}, nil, StatusLimitExceeded)

	// 5. Options of one node: 128 vs 129
	makeOpts := func(n int) []Option {
		opts := make([]Option, n)
		for i := range opts {
			opts[i] = Option{Name: fmt.Sprintf("--o%d", i), Mode: ModeNone}
		}
		return opts
	}
	expect("node opts 128", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Options: makeOpts(128)}}}, nil, StatusOK)
	expect("node opts 129", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Options: makeOpts(129)}}}, nil, StatusLimitExceeded)

	// 6. Total options in table: 4096 vs 4097 (32 * 128 = 4096)
	nodes32 := make([]Node, 32)
	for i := range nodes32 {
		nodes32[i] = Node{Path: []string{fmt.Sprintf("n%d", i)}, Kind: KindLeaf, Options: makeOpts(128)}
	}
	expect("total opts 4096", Table{Nodes: nodes32}, nil, StatusOK)
	nodes33 := append(append([]Node(nil), nodes32...), Node{Path: []string{"extra"}, Kind: KindLeaf, Options: makeOpts(1)})
	expect("total opts 4097", Table{Nodes: nodes33}, nil, StatusLimitExceeded)

	// 7. One word of node path: 64 vs 65
	expect("path word 64", Table{Nodes: []Node{{Path: []string{strings.Repeat("a", 64)}, Kind: KindLeaf}}}, nil, StatusOK)
	expect("path word 65", Table{Nodes: []Node{{Path: []string{strings.Repeat("a", 65)}, Kind: KindLeaf}}}, nil, StatusLimitExceeded)

	// 8. One option name: 64 vs 65
	expect("opt name 64", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Options: []Option{{Name: "--" + strings.Repeat("a", 62)}}}}}, nil, StatusOK)
	expect("opt name 65", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Options: []Option{{Name: "--" + strings.Repeat("a", 63)}}}}}, nil, StatusLimitExceeded)

	// 9. One string in words: 64 vs 65
	expect("arg word 64", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: ArgWord, Words: []string{strings.Repeat("a", 64)}}}}}}, nil, StatusOK)
	expect("arg word 65", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: ArgWord, Words: []string{strings.Repeat("a", 65)}}}}}}, nil, StatusLimitExceeded)

	// 10. Slots of a node: 4 vs 5
	slots4 := []Arg{{Kind: ArgText}, {Kind: ArgText}, {Kind: ArgText}, {Kind: ArgText}}
	expect("slots 4", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 4, Slots: slots4}}}, nil, StatusOK)
	expect("slots 5", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 5, Slots: append(slots4, Arg{Kind: ArgText})}}}, nil, StatusLimitExceeded)

	// 11. seps bytes: 4 vs 5
	expect("seps 4", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: ArgText, Seps: "abcd"}}}}}, nil, StatusOK)
	expect("seps 5", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: ArgText, Seps: "abcde"}}}}}, nil, StatusLimitExceeded)

	// 12. Strings in one words list: 64 vs 65
	expect("words list 64", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: ArgWord, Words: makeStrings(64, "x")}}}}}, nil, StatusOK)
	expect("words list 65", Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: ArgWord, Words: makeStrings(65, "x")}}}}}, nil, StatusLimitExceeded)

	// 13. Total strings in all words lists: 2048 vs 2049 (32 * 64 = 2048)
	wNodes32 := make([]Node, 32)
	for i := range wNodes32 {
		wNodes32[i] = Node{Path: []string{fmt.Sprintf("w%d", i)}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: ArgWord, Words: makeStrings(64, "x")}}}
	}
	expect("total words 2048", Table{Nodes: wNodes32}, nil, StatusOK)
	wNodes33 := append(append([]Node(nil), wNodes32...), Node{Path: []string{"extra"}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: ArgWord, Words: []string{"x"}}}})
	expect("total words 2049", Table{Nodes: wNodes33}, nil, StatusLimitExceeded)

	// 14. Stages: 16 vs 17
	stages16 := make([][]string, 16)
	for i := range stages16 {
		stages16[i] = []string{"a"}
	}
	expect("stages 16", Table{}, stages16, StatusOK)
	expect("stages 17", Table{}, append(stages16, []string{"a"}), StatusLimitExceeded)

	// 15. Total words over all stages: 512 vs 513
	expect("stage words 512", Table{}, [][]string{makeStrings(256, "a"), makeStrings(256, "a")}, StatusOK)
	expect("stage words 513", Table{}, [][]string{makeStrings(256, "a"), makeStrings(257, "a")}, StatusLimitExceeded)

	// 16. One word of a stage: 4096 vs 4097
	expect("stage word 4096", Table{}, [][]string{{strings.Repeat("a", 4096)}}, StatusOK)
	expect("stage word 4097", Table{}, [][]string{{strings.Repeat("a", 4097)}}, StatusLimitExceeded)

	// 17. Total bytes of all words of all stages: 24576 vs 24577 (6 * 4096 = 24576)
	expect("stage bytes 24576", Table{}, [][]string{makeStrings(6, strings.Repeat("a", 4096))}, StatusOK)
	expect("stage bytes 24577", Table{}, [][]string{append(makeStrings(6, strings.Repeat("a", 4096)), "a")}, StatusLimitExceeded)
}

func TestMalformedAndPrecedence(t *testing.T) {
	// Empty body
	if got := Process(nil); !bytes.Equal(got, []byte{StatusMalformed}) {
		t.Fatalf("empty body: got %x, want 01", got)
	}

	// Unknown opcode ignores garbage/malformed rest
	for _, op := range []byte{0x00, 0x02, 0x7F, 0xFF} {
		if got := Process([]byte{op}); !bytes.Equal(got, []byte{StatusUnknownOpcode}) {
			t.Fatalf("op 0x%02x (1 byte): got %x, want 02", op, got)
		}
		if got := Process([]byte{op, 0xFF, 0xFF}); !bytes.Equal(got, []byte{StatusUnknownOpcode}) {
			t.Fatalf("op 0x%02x (garbage): got %x, want 02", op, got)
		}
	}

	// Byte-by-byte truncation of a rich request must ALWAYS yield StatusMalformed
	rich := encodeRequest(specTable(), [][]string{{"demo", "--mode=fast", "/a"}, {"scan", "-r", "p", "d"}})
	for cut := 1; cut < len(rich); cut++ {
		got := Process(rich[:cut])
		if !bytes.Equal(got, []byte{StatusMalformed}) {
			t.Fatalf("truncation at %d/%d: got %x, want 01", cut, len(rich), got)
		}
	}

	// Trailing bytes
	if got := Process(append(append([]byte(nil), rich...), 0x42)); !bytes.Equal(got, []byte{StatusMalformed}) {
		t.Fatalf("trailing byte: got %x, want 01", got)
	}

	// Malformed enum / reserved bits / zero counts
	checkMalformed := func(name string, req []byte) {
		t.Helper()
		if got := Process(req); !bytes.Equal(got, []byte{StatusMalformed}) {
			t.Errorf("%s: got %x, want 01", name, got)
		}
	}

	checkMalformed("node path 0 words", encodeRequest(Table{Nodes: []Node{{Path: nil, Kind: KindLeaf}}}, nil))
	checkMalformed("node kind 2", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: 2}}}, nil))
	checkMalformed("node effect 4", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Effect: 4}}}, nil))
	checkMalformed("opt mode 5", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Options: []Option{{Name: "-a", Mode: 5}}}}}, nil))
	checkMalformed("opt effect 4", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Options: []Option{{Name: "-a", Effect: 4}}}}}, nil))
	checkMalformed("opt flag bit 6", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Options: []Option{{Name: "-a", Flags: 0x40}}}}}, nil))
	checkMalformed("opt flag bit 7", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Options: []Option{{Name: "-a", Flags: 0x80}}}}}, nil))
	checkMalformed("slot arg kind 0", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: 0}}}}}, nil))
	checkMalformed("slot arg kind 7", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: 7}}}}}, nil))
	checkMalformed("slot arg flag bit 1", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Max: 1, Slots: []Arg{{Kind: ArgPath, Flags: 0x02}}}}}, nil))
	checkMalformed("opt arg kind 0", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Options: []Option{{Name: "-a", Mode: ModeSeparate, Arg: Arg{Kind: 0}}}}}}, nil))
	checkMalformed("opt arg flag bit 7", encodeRequest(Table{Nodes: []Node{{Path: []string{"a"}, Kind: KindLeaf, Options: []Option{{Name: "-a", Mode: ModeSeparate, Arg: Arg{Kind: ArgPath, Flags: 0x80}}}}}}, nil))
	checkMalformed("stage 0 words", encodeRequest(Table{}, [][]string{{}}))

	// Limit exceeded earlier + malformed later -> MALFORMED wins!
	limitPlusMalformed := encodeRequest(
		Table{VerbDirs: []string{"/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h", "/i"}}, // 9 > 8
		[][]string{{}}, // 0 words -> malformed!
	)
	checkMalformed("limitExceeded + malformed stage", limitPlusMalformed)

	// Huge count that doesn't overflow memory + malformed at end
	var huge []byte
	huge = append(huge, OpAnalyze)
	huge = binary.BigEndian.AppendUint16(huge, 0) // verbDirs
	huge = binary.BigEndian.AppendUint16(huge, 0) // nodes
	huge = binary.BigEndian.AppendUint16(huge, 1) // 1 stage
	huge = binary.BigEndian.AppendUint16(huge, 1000)
	for i := 0; i < 1000; i++ {
		huge = binary.BigEndian.AppendUint16(huge, 0)
	}
	huge = append(huge, 0x99) // trailing extra byte
	checkMalformed("1000 stage words + trailing byte", huge)
}

func TestSubtleEdgeCases(t *testing.T) {
	// 1. Null byte in stage verb/subcommand must NOT spoof multi-word node path!
	tbl := Table{
		Nodes: []Node{
			{Path: []string{"a"}, Kind: KindGroup},
			{Path: []string{"a", "b"}, Kind: KindGroup},
			{Path: []string{"a", "b", "c"}, Kind: KindLeaf},
		},
	}
	res := mustOK(t, tbl, [][]string{
		{"a\x00b\x00c"},
		{"a", "b\x00c"},
		{"a", "b", "c"},
	})
	if res[0].Code != CodeUnknownVerb || res[0].Word != 0 {
		t.Errorf("null byte verb spoof: got %+v", res[0])
	}
	if res[1].Code != CodeUnknownSubcommand || res[1].Word != 1 {
		t.Errorf("null byte subcommand spoof: got %+v", res[1])
	}
	if res[2].Code != CodeUnderstood {
		t.Errorf("valid 3-level chain: got %+v", res[2])
	}

	// 2. Depth-4 GROUP receiving a 5th word must return UNKNOWN_SUBCOMMAND without panicking.
	tblDepth4 := Table{
		Nodes: []Node{
			{Path: []string{"a"}, Kind: KindGroup},
			{Path: []string{"a", "b"}, Kind: KindGroup},
			{Path: []string{"a", "b", "c"}, Kind: KindGroup},
			{Path: []string{"a", "b", "c", "d"}, Kind: KindGroup},
		},
	}
	res4 := mustOK(t, tblDepth4, [][]string{
		{"a", "b", "c", "d", "e"},
		{"a", "b", "c", "d"},
	})
	if res4[0].Code != CodeUnknownSubcommand || res4[0].Word != 4 {
		t.Errorf("depth-4 group extra word: got %+v", res4[0])
	}
	if res4[1].Code != CodeMissingSubcommand || res4[1].Word != WordNone {
		t.Errorf("depth-4 group missing sub: got %+v", res4[1])
	}

	// 3. Same option name on GROUP and child LEAF does not collide as REPEATED_OPTION.
	// Also test GROUP carrying NEEDS_SELECTOR, SENDS, RECURSES, effect, and PIPE_STDIN (which must NOT count on group!).
	tblGroup := Table{
		Nodes: []Node{
			{
				Path:   []string{"g"},
				Kind:   KindGroup,
				Effect: ClassReversible,
				Flags:  NodeDashDash | NodePipeStdin | NodeNeedsSelector,
				Options: []Option{
					{Name: "-v", Mode: ModeNone},
					{Name: "--sel", Mode: ModeNone, Flags: OptSelector},
					{Name: "--rec", Mode: ModeNone, Flags: OptRecurses},
					{Name: "--fol", Mode: ModeNone, Flags: OptFollows},
					{Name: "--bad", Mode: ModeNone, Effect: ClassForbidden},
				},
			},
			{
				Path:  []string{"g", "sub"},
				Kind:  KindLeaf,
				Min:   0, Max: 2,
				Slots: []Arg{{Kind: ArgPath, Flags: ArgTarget, Seps: "@"}},
				Options: []Option{
					{Name: "-v", Mode: ModeNone},
					{Name: "--subbad", Mode: ModeNone, Effect: ClassForbidden},
				},
			},
		},
	}
	// Group has PIPE_STDIN, leaf does NOT: pos=1 with --rec and no target -> NO_TARGET!
	resG := mustOK(t, tblGroup, [][]string{
		{"g", "-v", "--sel", "sub", "-v"},
		{"g", "--sel", "--rec", "sub"},
		{"g", "--bad", "sub", "--subbad"},
		{"g", "--sel", "--rec", "sub", "a@b"},
		{"g", "--sel", "--fol", "sub"}, // follows without recurses -> OK!
	})
	if resG[0].Class != ClassReversible || resG[0].Code != CodeUnderstood {
		t.Errorf("group effect + shared -v: got %+v", resG[0])
	}
	if resG[1].Class != ClassForbidden || resG[1].Code != CodeNoTarget {
		t.Errorf("group PIPE_STDIN must not count for leaf: got %+v", resG[1])
	}
	if resG[2].Class != ClassForbidden || resG[2].Code != CodeForbiddenEffect || resG[2].Word != 1 {
		t.Errorf("earliest forbidden word across group+leaf: got %+v", resG[2])
	}
	// Target with seps: ONLY first candidate gets RECURSIVE, sep candidate does NOT!
	wantPaths := []PathEntry{{Word: 4, Offset: 0, Flags: PathRecursive}, {Word: 4, Offset: 2, Flags: 0}}
	if resG[3].Code != CodeUnderstood || !reflect.DeepEqual(resG[3].Paths, wantPaths) {
		t.Errorf("target with seps recursive flag: got %+v, want paths %+v", resG[3], wantPaths)
	}
	if resG[4].Code != CodeUnderstood {
		t.Errorf("follows without recurses should pass: got %+v", resG[4])
	}

	// 4. Section 5 exact check precedence: Effect > Selector > Sending > Walks (Follows > NoTarget)
	tblPrec := Table{
		Nodes: []Node{{
			Path:  []string{"p"},
			Kind:  KindLeaf,
			Flags: NodeNeedsSelector | NodeSends | NodeRecurses,
			Min:   0, Max: 1,
			Slots: []Arg{{Kind: ArgPath, Flags: ArgTarget}},
			Options: []Option{
				{Name: "--sel", Mode: ModeNone, Flags: OptSelector},
				{Name: "--fol", Mode: ModeNone, Flags: OptFollows},
				{Name: "--forb", Mode: ModeNone, Effect: ClassForbidden},
				{Name: "--many", Mode: ModeAttached, Arg: Arg{Kind: ArgText, Seps: "@"}},
			},
		}},
	}
	resP := mustOK(t, tblPrec, [][]string{
		{"p"},
		{"p", "--forb", "--fol"},                                     // pos=1: all 4 fail -> FORBIDDEN_EFFECT
		{"p", "--fol"},                                               // pos=2: selector+send+follows+notarget -> SELECTOR_MISSING
		{"p", "--sel", "--fol"},                                      // pos=3: send+follows+notarget -> SENDS_AFTER_PIPE
		{"p", "--forb", "--many=" + strings.Repeat("@", 65) + "x"},   // pos=4: CANDIDATE_LIMIT beats FORBIDDEN_EFFECT
	})
	if resP[1].Code != CodeForbiddenEffect || resP[1].Word != 1 {
		t.Errorf("prec 1: got %+v", resP[1])
	}
	if resP[2].Code != CodeSelectorMissing {
		t.Errorf("prec 2: got %+v", resP[2])
	}
	if resP[3].Code != CodeSendsAfterPipe {
		t.Errorf("prec 3: got %+v", resP[3])
	}
	if resP[4].Class != ClassUnknown || resP[4].Code != CodeCandidateLimit {
		t.Errorf("prec 4 (candidate limit before checks): got %+v", resP[4])
	}

	// 5. Option value as TARGET + non-ASCII cluster byte detail + duplicate seps + FILLS_FIRST TOO_MANY_OPERANDS word index
	tblMisc := Table{
		Nodes: []Node{
			{
				Path:  []string{"m"},
				Kind:  KindLeaf,
				Flags: NodeRecurses | NodeStdin,
				Min:   1, Max: 2,
				Slots: []Arg{{Kind: ArgText}, {Kind: ArgText, Seps: "@@"}},
				Options: []Option{
					{Name: "-t", Mode: ModeOptional, Arg: Arg{Kind: ArgPath, Flags: ArgTarget}},
					{Name: "-a", Mode: ModeAttached, Arg: Arg{Kind: ArgPath, Flags: ArgTarget}},
					{Name: "-f", Mode: ModeNone, Flags: OptFillsFirst},
				},
			},
			{
				Path:  []string{"ws"},
				Kind:  KindLeaf,
				Flags: NodeWordStyle,
				Options: []Option{
					{Name: "-a", Mode: ModeNone},
				},
			},
		},
	}
	resM := mustOK(t, tblMisc, [][]string{
		{"m", "-t/dir", "x", "a@b"},     // option target satisfies recurses + dup seps yields single candidate
		{"m", "-t", "x"},                // optional cluster opt with empty rest -> no value -> NO_TARGET
		{"m", "-a", "x"},                // attached cluster opt with empty rest -> MISSING_VALUE
		{"m", "-\xff"},                  // non-ASCII byte in cluster -> UNKNOWN_OPTION detail 0xFF
		{"m", "-f", "x", "y"},           // s=1, k=2, max=2 -> k+s=3 > 2 -> TOO_MANY_OPERANDS at ops[2-1] = ops[1] = word 3
		{"m", "-t", "-", "x"},           // optional takes no value so "-" is operand 0, "x" is operand 1 -> NO_TARGET
		{"m", "-t-", "x"},               // target value is "-" -> NOT a target -> NO_TARGET
		{"ws", "-a=1"},                  // word_style -a=1 on NONE -> UNEXPECTED_VALUE
		{"m", "-t=x", "y"},              // cluster mode optional with '=' -> VALUE_FORM
	})
	wantM0 := []PathEntry{{Word: 1, Offset: 2, Flags: PathRecursive}, {Word: 3, Offset: 2, Flags: 0}}
	if resM[0].Code != CodeUnderstood || !reflect.DeepEqual(resM[0].Paths, wantM0) {
		t.Errorf("m[0]: got %+v, want paths %+v", resM[0], wantM0)
	}
	if resM[1].Code != CodeNoTarget {
		t.Errorf("m[1]: got %+v", resM[1])
	}
	if resM[2].Code != CodeMissingValue || resM[2].Word != 1 {
		t.Errorf("m[2]: got %+v", resM[2])
	}
	if resM[3].Code != CodeUnknownOption || resM[3].Detail != 0xFF || resM[3].Word != 1 {
		t.Errorf("m[3]: got %+v", resM[3])
	}
	if resM[4].Code != CodeTooManyOperands || resM[4].Word != 3 {
		t.Errorf("m[4]: got %+v", resM[4])
	}
	if resM[5].Code != CodeNoTarget {
		t.Errorf("m[5]: got %+v", resM[5])
	}
	if resM[6].Code != CodeNoTarget {
		t.Errorf("m[6]: got %+v", resM[6])
	}
	if resM[7].Code != CodeUnexpectedValue || resM[7].Word != 1 {
		t.Errorf("m[7]: got %+v", resM[7])
	}
	if resM[8].Code != CodeValueForm || resM[8].Word != 1 {
		t.Errorf("m[8]: got %+v", resM[8])
	}
}

func TestMutationKillers(t *testing.T) {
	// 1. 64 vs 65 pure PATH operands (no seps) tests CANDIDATE_LIMIT on the ArgPath branch.
	tbl64 := Table{Nodes: []Node{{
		Path: []string{"p"}, Kind: KindLeaf, Min: 0, Max: 100,
		Slots: []Arg{{Kind: ArgPath}},
	}}}
	st64 := append([]string{"p"}, strings.Split(strings.TrimSpace(strings.Repeat("a ", 64)), " ")...)
	st65 := append([]string{"p"}, strings.Split(strings.TrimSpace(strings.Repeat("a ", 65)), " ")...)
	r64 := mustOK(t, tbl64, [][]string{st64, st65})
	if r64[0].Code != CodeUnderstood || len(r64[0].Paths) != 64 {
		t.Errorf("64 PATH operands: got code=%d paths=%d", r64[0].Code, len(r64[0].Paths))
	}
	if r64[1].Class != ClassUnknown || r64[1].Code != CodeCandidateLimit || r64[1].Word != WordNone {
		t.Errorf("65 PATH operands: got %+v", r64[1])
	}

	// 2. Option name bad chars after prefix on long and WORD_STYLE nodes, plus path word "!~"
	checkStatus := func(name string, tbl Table, want uint8) {
		t.Helper()
		resp := Process(encodeRequest(tbl, nil))
		if len(resp) == 0 || resp[0] != want {
			t.Errorf("%s: got %x, want status %d", name, resp, want)
		}
	}
	checkStatus("path word !~ ok", Table{Nodes: []Node{{Path: []string{"!~"}, Kind: KindLeaf}}}, StatusOK)
	checkStatus("word_style opt bad char /", Table{Nodes: []Node{{
		Path: []string{"w"}, Kind: KindLeaf, Flags: NodeWordStyle,
		Options: []Option{{Name: "-a/b"}},
	}}}, StatusBadTable)
	checkStatus("word_style opt bad char =", Table{Nodes: []Node{{
		Path: []string{"w"}, Kind: KindLeaf, Flags: NodeWordStyle,
		Options: []Option{{Name: "-a=b"}},
	}}}, StatusBadTable)
	checkStatus("long opt bad char /", Table{Nodes: []Node{{
		Path: []string{"w"}, Kind: KindLeaf,
		Options: []Option{{Name: "--a/b"}},
	}}}, StatusBadTable)
	checkStatus("option arg limits beat bad table (seps>4)", Table{Nodes: []Node{{
		Path: []string{"w"}, Kind: KindLeaf,
		Options: []Option{{Name: "-a", Mode: ModeSeparate, Arg: Arg{Kind: ArgText, Flags: ArgTarget, Seps: "12345"}}},
	}}}, StatusLimitExceeded)
	checkStatus("option arg limits (word len>64)", Table{Nodes: []Node{{
		Path: []string{"w"}, Kind: KindLeaf,
		Options: []Option{{Name: "-a", Mode: ModeSeparate, Arg: Arg{Kind: ArgWord, Words: []string{strings.Repeat("x", 65)}}}},
	}}}, StatusLimitExceeded)
	checkStatus("option arg bad empty word", Table{Nodes: []Node{{
		Path: []string{"w"}, Kind: KindLeaf,
		Options: []Option{{Name: "-a", Mode: ModeSeparate, Arg: Arg{Kind: ArgWord, Words: []string{""}}}},
	}}}, StatusBadTable)
	checkStatus("option arg words on PATH", Table{Nodes: []Node{{
		Path: []string{"w"}, Kind: KindLeaf,
		Options: []Option{{Name: "-a", Mode: ModeSeparate, Arg: Arg{Kind: ArgPath, Words: []string{"x"}}}},
	}}}, StatusBadTable)
	checkStatus("verbDir len 257 bad format -> LIMIT_EXCEEDED beats BAD_TABLE",
		Table{VerbDirs: []string{strings.Repeat("x", 257)}}, StatusLimitExceeded)

	// 3. Verb directory edge cases: "/", "//", "/a" without "/", multiple verbDirs
	tblVD := Table{
		VerbDirs: []string{"/a", "/b", "/"},
		Nodes:    []Node{{Path: []string{"x"}, Kind: KindLeaf}},
	}
	rVD := mustOK(t, tblVD, [][]string{
		{"/"},
		{"//"},
		{"/a/x"},
		{"/b/x"},
		{"/x"},
		{"//x"},
	})
	if rVD[0].Code != CodeUnknownVerb || rVD[0].Word != 0 {
		t.Errorf("verb '/': got %+v", rVD[0])
	}
	if rVD[1].Code != CodeVerbDirectory || rVD[1].Word != 0 {
		t.Errorf("verb '//': got %+v", rVD[1])
	}
	if rVD[2].Code != CodeUnderstood || rVD[3].Code != CodeUnderstood || rVD[4].Code != CodeUnderstood {
		t.Errorf("valid verbDirs: got %+v %+v %+v", rVD[2], rVD[3], rVD[4])
	}
	if rVD[5].Code != CodeVerbDirectory || rVD[5].Word != 0 {
		t.Errorf("verb '//x': got %+v", rVD[5])
	}
	tblVDNoRoot := Table{
		VerbDirs: []string{"/a"},
		Nodes:    []Node{{Path: []string{"a"}, Kind: KindLeaf}},
	}
	rNoRoot := mustOK(t, tblVDNoRoot, [][]string{{"/a"}})
	if rNoRoot[0].Code != CodeVerbDirectory || rNoRoot[0].Word != 0 {
		t.Errorf("verb '/a' without '/': got %+v", rNoRoot[0])
	}

	// 4. STDIN flag ownership: group option checks group.STDIN, leaf operand checks leaf.STDIN
	tblStdin := Table{
		Nodes: []Node{
			{
				Path: []string{"g1"}, Kind: KindGroup, Flags: NodeStdin | NodeDashDash,
				Options: []Option{{Name: "-p", Mode: ModeSeparate, Arg: Arg{Kind: ArgPath}}},
			},
			{
				Path: []string{"g1", "sub"}, Kind: KindLeaf, Min: 0, Max: 1,
				Slots: []Arg{{Kind: ArgPath}},
			},
			{
				Path: []string{"g2"}, Kind: KindGroup,
				Options: []Option{{Name: "-p", Mode: ModeSeparate, Arg: Arg{Kind: ArgPath}}},
			},
			{
				Path: []string{"g2", "sub"}, Kind: KindLeaf, Flags: NodeStdin, Min: 0, Max: 1,
				Slots: []Arg{{Kind: ArgPath}},
			},
		},
	}
	rSt := mustOK(t, tblStdin, [][]string{
		{"g1", "-p", "-", "sub"},          // group has STDIN -> OK
		{"g1", "sub", "-"},                // leaf lacks STDIN -> BAD_ARGUMENT at 2
		{"g1", "--", "sub"},               // group with NodeDashDash -> still DASHDASH_REFUSED at 1
		{"g2", "-p", "-", "sub"},          // group lacks STDIN -> BAD_ARGUMENT at 2
		{"g2", "sub", "-"},                // leaf has STDIN -> OK
	})
	if rSt[0].Code != CodeUnderstood || len(rSt[0].Paths) != 0 {
		t.Errorf("g1 -p - sub: got %+v", rSt[0])
	}
	if rSt[1].Code != CodeBadArgument || rSt[1].Word != 2 {
		t.Errorf("g1 sub -: got %+v", rSt[1])
	}
	if rSt[2].Code != CodeDashDashRefused || rSt[2].Word != 1 {
		t.Errorf("g1 -- sub: got %+v", rSt[2])
	}
	if rSt[3].Code != CodeBadArgument || rSt[3].Word != 2 {
		t.Errorf("g2 -p - sub: got %+v", rSt[3])
	}
	if rSt[4].Code != CodeUnderstood || len(rSt[4].Paths) != 0 {
		t.Errorf("g2 sub -: got %+v", rSt[4])
	}

	// 5. All option modes in cluster/long/word_style + offsets + FILLS_FIRST with 3 slots + non-ASCII seps
	tblModes := Table{
		Nodes: []Node{{
			Path: []string{"c"}, Kind: KindLeaf, Flags: NodeDashDash | NodeStdin,
			Min: 1, Max: 4,
			Slots: []Arg{
				{Kind: ArgNumber},
				{Kind: ArgWord, Words: []string{"ok"}},
				{Kind: ArgPath, Seps: "/"},
			},
			Options: []Option{
				{Name: "-a", Mode: ModeNone},
				{Name: "-p", Mode: ModeAttached, Arg: Arg{Kind: ArgPath}},
				{Name: "-s", Mode: ModeSeparate, Arg: Arg{Kind: ArgPath}},
				{Name: "-e", Mode: ModeEither, Arg: Arg{Kind: ArgText, Seps: "\xff"}},
				{Name: "-o", Mode: ModeOptional, Arg: Arg{Kind: ArgText}},
				{Name: "-f", Mode: ModeNone, Flags: OptRepeatable | OptFillsFirst},
				{Name: "--opt", Mode: ModeOptional, Arg: Arg{Kind: ArgText}},
				{Name: "--att", Mode: ModeAttached, Arg: Arg{Kind: ArgText}},
				{Name: "--forb", Mode: ModeSeparate, Effect: ClassForbidden, Arg: Arg{Kind: ArgText}},
			},
		}},
	}
	rM := mustOK(t, tblModes, [][]string{
		{"c", "-ap/x", "-s", "-", "-ea\xffb", "-o", "--opt=", "--att=", "1", "ok", "/d/e/"},
		{"c", "-f", "-f", "ok", "p1", "p2"},
		{"c", "-e", "--", "1"},
		{"c", "1", "-a"},                   // lacks INTERLEAVE -> OPTION_AFTER_OPERAND at 2
		{"c", "1", "--"},                   // lacks INTERLEAVE -> OPTION_AFTER_OPERAND at 2 (beats DASHDASH)
		{"c", "--forb", "val", "1"},        // FORBIDDEN_EFFECT at word 1 (option word, NOT value word 2!)
		{"c", "1", "bad", "alsobad"},       // left-to-right BAD_ARGUMENT at word 2
	})
	wantPaths0 := []PathEntry{
		{Word: 1, Offset: 3},  // -ap/x -> /x at offset 3
		{Word: 4, Offset: 4},  // -ea\xffb -> b at offset 4
		{Word: 10, Offset: 0}, // /d/e/ -> /d/e/
		{Word: 10, Offset: 1}, // /d/e/ -> d/e/
		{Word: 10, Offset: 3}, // /d/e/ -> e/ (trailing / does NOT emit offset 5)
	}
	if rM[0].Code != CodeUnderstood || !reflect.DeepEqual(rM[0].Paths, wantPaths0) {
		t.Errorf("modes[0]: got %+v, want paths %+v", rM[0], wantPaths0)
	}
	wantPaths1 := []PathEntry{{Word: 4, Offset: 0}, {Word: 5, Offset: 0}}
	if rM[1].Code != CodeUnderstood || !reflect.DeepEqual(rM[1].Paths, wantPaths1) {
		t.Errorf("modes[1] fills_first 3 slots: got %+v, want paths %+v", rM[1], wantPaths1)
	}
	if rM[2].Code != CodeOptionLikeValue || rM[2].Word != 2 {
		t.Errorf("modes[2] -e --: got %+v", rM[2])
	}
	if rM[3].Code != CodeOptionAfterOperand || rM[3].Word != 2 {
		t.Errorf("modes[3] opt after op: got %+v", rM[3])
	}
	if rM[4].Code != CodeOptionAfterOperand || rM[4].Word != 2 {
		t.Errorf("modes[4] -- after op: got %+v", rM[4])
	}
	if rM[5].Class != ClassForbidden || rM[5].Code != CodeForbiddenEffect || rM[5].Word != 1 {
		t.Errorf("modes[5] forbidden separate opt word: got %+v", rM[5])
	}
	if rM[6].Code != CodeBadArgument || rM[6].Word != 2 {
		t.Errorf("modes[6] left-to-right operand check: got %+v", rM[6])
	}

	// 6. PIPE_STDIN + target="-" at pos=1 with FOLLOWS -> passes because "-" is NOT a target!
	tblPipe := Table{Nodes: []Node{{
		Path: []string{"s"}, Kind: KindLeaf, Flags: NodeStdin | NodePipeStdin | NodeRecurses,
		Min: 0, Max: 2,
		Slots:   []Arg{{Kind: ArgPath, Flags: ArgTarget}},
		Options: []Option{{Name: "-L", Mode: ModeNone, Flags: OptFollows}},
	}}}
	rPipe := mustOK(t, tblPipe, [][]string{
		{"s", "-L", "-"}, // pos=0: FOLLOWS_LINKS
		{"s", "-L", "-"}, // pos=1: target is "-" -> no target + PIPE_STDIN + pos>0 -> passes!
	})
	if rPipe[0].Code != CodeFollowsLinks {
		t.Errorf("pipe[0]: got %+v", rPipe[0])
	}
	if rPipe[1].Code != CodeUnderstood || len(rPipe[1].Paths) != 0 {
		t.Errorf("pipe[1]: got %+v", rPipe[1])
	}

	// 7. Verb node itself with effect=3 -> FORBIDDEN_EFFECT at word 0 even if option at word 1 also has effect=3
	tblVerbForb := Table{Nodes: []Node{{
		Path: []string{"bad"}, Kind: KindLeaf, Effect: ClassForbidden,
		Options: []Option{{Name: "-x", Mode: ModeNone, Effect: ClassForbidden}},
	}}}
	rVF := mustOK(t, tblVerbForb, [][]string{{"bad", "-x"}})
	if rVF[0].Class != ClassForbidden || rVF[0].Code != CodeForbiddenEffect || rVF[0].Word != 0 {
		t.Errorf("verb forbidden word 0: got %+v", rVF[0])
	}
}

