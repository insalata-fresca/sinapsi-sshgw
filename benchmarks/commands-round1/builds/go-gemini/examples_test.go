package commands

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"
)

func specTable() Table {
	return Table{
		VerbDirs: []string{"/demo/bin"},
		Nodes: []Node{
			{
				Path:  []string{"demo"},
				Kind:  KindLeaf,
				Flags: NodeDashDash | NodeInterleave | NodeStdin,
				Min:   0, Max: 3,
				Slots: []Arg{{Kind: ArgPath}},
				Options: []Option{
					{Name: "-a", Mode: ModeNone},
					{Name: "-b", Mode: ModeNone, Flags: OptRepeatable},
					{Name: "-n", Mode: ModeEither, Arg: Arg{Kind: ArgNumber}},
					{Name: "-x", Mode: ModeSeparate, Arg: Arg{Kind: ArgText}},
					{Name: "--alpha", Mode: ModeNone},
					{Name: "--alpha-two", Mode: ModeNone},
					{Name: "--mode", Mode: ModeEither, Arg: Arg{Kind: ArgWord, Words: []string{"fast", "slow"}}},
					{Name: "--color", Mode: ModeOptional, Arg: Arg{Kind: ArgWord, Words: []string{"never", "auto"}}},
					{Name: "--from", Mode: ModeAttached, Arg: Arg{Kind: ArgPath}},
					{Name: "--head", Mode: ModeEither, Arg: Arg{Kind: ArgText, Seps: "@="}},
					{Name: "--push", Mode: ModeNone, Flags: OptSends},
					{Name: "--save", Mode: ModeSeparate, Effect: ClassReversible, Arg: Arg{Kind: ArgPath}},
					{Name: "--wipe", Mode: ModeNone, Effect: ClassIrreversible},
					{Name: "--unsafe", Mode: ModeNone, Effect: ClassForbidden},
				},
			},
			{
				Path:  []string{"scan"},
				Kind:  KindLeaf,
				Flags: NodeInterleave | NodeStdin | NodePipeStdin,
				Min:   1, Max: 512,
				Slots: []Arg{
					{Kind: ArgText},
					{Kind: ArgPath, Flags: ArgTarget},
				},
				Options: []Option{
					{Name: "-r", Mode: ModeNone, Flags: OptRecurses},
					{Name: "-R", Mode: ModeNone, Flags: OptRecurses | OptFollows},
					{Name: "-e", Mode: ModeEither, Flags: OptRepeatable | OptFillsFirst, Arg: Arg{Kind: ArgText}},
				},
			},
			{
				Path:  []string{"walk"},
				Kind:  KindLeaf,
				Flags: NodeInterleave | NodeWordStyle | NodeRecurses,
				Min:   0, Max: 16,
				Slots: []Arg{{Kind: ArgPath, Flags: ArgTarget}},
				Options: []Option{
					{Name: "-a", Mode: ModeNone},
					{Name: "-b", Mode: ModeNone},
					{Name: "-name", Mode: ModeSeparate, Flags: OptRepeatable, Arg: Arg{Kind: ArgText}},
					{Name: "-follow", Mode: ModeNone, Flags: OptFollows},
					{Name: "-purge", Mode: ModeNone, Effect: ClassIrreversible},
				},
			},
			{
				Path: []string{"tool"},
				Kind: KindGroup,
				Options: []Option{
					{Name: "-C", Mode: ModeSeparate, Arg: Arg{Kind: ArgPath}},
					{Name: "--quiet", Mode: ModeNone},
				},
			},
			{
				Path:  []string{"tool", "show"},
				Kind:  KindLeaf,
				Flags: NodeNeedsSelector,
				Min:   0, Max: 1,
				Slots: []Arg{{Kind: ArgText}},
				Options: []Option{
					{Name: "--brief", Mode: ModeNone, Flags: OptSelector},
					{Name: "--long", Mode: ModeNone},
				},
			},
			{
				Path:  []string{"tool", "send"},
				Kind:  KindLeaf,
				Flags: NodeSends,
				Min:   1, Max: 1,
				Slots: []Arg{{Kind: ArgHost}},
			},
			{
				Path:   []string{"tool", "set"},
				Kind:   KindLeaf,
				Effect: ClassReversible,
				Min:    1, Max: 2,
				Slots: []Arg{
					{Kind: ArgWord, Words: []string{"on", "off"}},
					{Kind: ArgPath},
				},
			},
			{
				Path:   []string{"tool", "drop"},
				Kind:   KindLeaf,
				Effect: ClassForbidden,
				Min:    0, Max: 0,
			},
			{
				Path:  []string{"get"},
				Kind:  KindLeaf,
				Min:   1, Max: 1,
				Slots: []Arg{{Kind: ArgURL, Words: []string{"https"}}},
			},
		},
	}
}

func pe(word, offset uint16) PathEntry {
	return PathEntry{Word: word, Offset: offset}
}

func per(word, offset uint16) PathEntry {
	return PathEntry{Word: word, Offset: offset, Flags: PathRecursive}
}

func rangePE(word, from, to uint16) []PathEntry {
	var out []PathEntry
	for o := from; o <= to; o++ {
		out = append(out, PathEntry{Word: word, Offset: o})
	}
	return out
}

func splitStage(s string) []string {
	parts := strings.Split(s, " ")
	for i, p := range parts {
		if p == `""` {
			parts[i] = ""
		}
	}
	return parts
}

func TestSpecSection9_2(t *testing.T) {
	tbl := specTable()

	type tc struct {
		pos    int
		stage  []string
		class  uint8
		code   uint8
		detail uint8
		word   uint16
		paths  []PathEntry
	}

	at64 := "--head=" + strings.Repeat("@", 64) + "x"
	at65 := "--head=" + strings.Repeat("@", 65) + "x"

	cases := []tc{
		// the verb
		{0, splitStage("demo"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("/demo/bin/demo"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("/demo/bin//demo"), 4, CodeVerbDirectory, 0, 0, nil},
		{0, splitStage("/demo/other/demo"), 4, CodeVerbDirectory, 0, 0, nil},
		{0, splitStage("./demo"), 4, CodeVerbDirectory, 0, 0, nil},
		{0, splitStage("/demo"), 4, CodeVerbDirectory, 0, 0, nil},
		{0, splitStage("/demo/bin/"), 4, CodeUnknownVerb, 0, 0, nil},
		{0, splitStage("Demo"), 4, CodeUnknownVerb, 0, 0, nil},
		{0, splitStage("dem"), 4, CodeUnknownVerb, 0, 0, nil},
		{0, []string{""}, 4, CodeUnknownVerb, 0, 0, nil},
		{0, splitStage("tool/show"), 4, CodeVerbDirectory, 0, 0, nil},
		// clusters
		{0, splitStage("demo -ab"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo -bb -b"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo -abq"), 4, CodeUnknownOption, 'q', 1, nil},
		{0, splitStage("demo -aa"), 4, CodeRepeatedOption, 0, 1, nil},
		{0, splitStage("demo -a -a"), 4, CodeRepeatedOption, 0, 2, nil},
		{0, splitStage("demo -n5"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo -an5"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo -an 5"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo -n=5"), 4, CodeValueForm, 0, 1, nil},
		{0, splitStage("demo -na"), 4, CodeBadArgument, 0, 1, nil},
		{0, splitStage("demo -n x"), 4, CodeBadArgument, 0, 2, nil},
		{0, splitStage("demo -n"), 4, CodeMissingValue, 0, 1, nil},
		{0, splitStage("demo -n -a"), 4, CodeOptionLikeValue, 0, 2, nil},
		{0, splitStage("demo -n -5"), 4, CodeOptionLikeValue, 0, 2, nil},
		{0, splitStage("demo -n-5"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo -n -"), 4, CodeBadArgument, 0, 2, nil},
		{0, splitStage("demo -a=1"), 4, CodeUnknownOption, '=', 1, nil},
		{0, splitStage("demo -x v"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage(`demo -x ""`), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo -xv"), 4, CodeValueForm, 0, 1, nil},
		// long options
		{0, splitStage("demo --alpha"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo --alph"), 4, CodeUnknownOption, 0, 1, nil},
		{0, splitStage("demo --alpha-t"), 4, CodeUnknownOption, 0, 1, nil},
		{0, splitStage("demo --ALPHA"), 4, CodeUnknownOption, 0, 1, nil},
		{0, splitStage("demo --alpha=1"), 4, CodeUnexpectedValue, 0, 1, nil},
		{0, splitStage("demo --mode=fast"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo --mode fast"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo --mode=Fast"), 4, CodeBadArgument, 0, 1, nil},
		{0, splitStage("demo --mode="), 4, CodeBadArgument, 0, 1, nil},
		{0, splitStage("demo --mode"), 4, CodeMissingValue, 0, 1, nil},
		{0, splitStage("demo --color"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo --color=never"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo --color never"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(2, 0)}},
		{0, splitStage("demo --from /demo/a"), 4, CodeMissingValue, 0, 1, nil},
		{0, splitStage("demo --save=/demo/a"), 4, CodeValueForm, 0, 1, nil},
		// operands, two dashes and standard input
		{0, splitStage("demo /demo/a"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(1, 0)}},
		{0, splitStage("demo a b c"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(1, 0), pe(2, 0), pe(3, 0)}},
		{0, splitStage("demo a b c d"), 4, CodeTooManyOperands, 0, 4, nil},
		{0, splitStage("demo a -b c"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(1, 0), pe(3, 0)}},
		{0, splitStage("demo -- -a"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(2, 0)}},
		{0, splitStage("demo -- --"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(2, 0)}},
		{0, splitStage("demo a -- b"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(1, 0), pe(3, 0)}},
		{0, splitStage("demo -"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo - a"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(2, 0)}},
		{0, splitStage(`demo ""`), 4, CodeBadArgument, 0, 1, nil},
		{0, splitStage("get -- https://h.invalid/a"), 4, CodeDashDashRefused, 0, 1, nil},
		// paths inside words
		{0, splitStage("demo --from=/demo/a"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(1, 7)}},
		{0, splitStage("demo --from=-"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo --head=/demo/a"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo --head=@/demo/a"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(1, 8)}},
		{0, splitStage("demo --head k=@/demo/a"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(2, 2), pe(2, 3)}},
		{0, splitStage("demo --head=a@"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, []string{"demo", at64}, 0, CodeUnderstood, 0, WordNone, rangePE(1, 8, 71)},
		{0, []string{"demo", at65}, 4, CodeCandidateLimit, 0, WordNone, nil},
		{0, splitStage("demo b --head @a c"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(1, 0), pe(3, 1), pe(4, 0)}},
		// effects
		{0, splitStage("demo --save /demo/a"), 1, CodeUnderstood, 0, WordNone, []PathEntry{pe(2, 0)}},
		{0, splitStage("demo --wipe"), 2, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("demo --wipe --save x -a"), 2, CodeUnderstood, 0, WordNone, []PathEntry{pe(3, 0)}},
		{0, splitStage("demo --unsafe"), 3, CodeForbiddenEffect, 0, 1, nil},
		{0, splitStage("demo --wipe --unsafe"), 3, CodeForbiddenEffect, 0, 2, nil},
		{0, splitStage("demo --unsafe --nope"), 4, CodeUnknownOption, 0, 2, nil},
		{0, splitStage("demo -- --wipe"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(2, 0)}},
		{0, splitStage("tool set on"), 1, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("tool set off /demo/a"), 1, CodeUnderstood, 0, WordNone, []PathEntry{pe(3, 0)}},
		{0, splitStage("tool set up"), 4, CodeBadArgument, 0, 2, nil},
		{0, splitStage("tool drop"), 3, CodeForbiddenEffect, 0, 1, nil},
		{0, splitStage("tool drop x"), 4, CodeTooManyOperands, 0, 2, nil},
		{0, splitStage("walk /demo/log -purge"), 2, CodeUnderstood, 0, WordNone, []PathEntry{per(1, 0)}},
		// groups and selectors
		{0, splitStage("tool"), 4, CodeMissingSubcommand, 0, WordNone, nil},
		{0, splitStage("tool --quiet"), 4, CodeMissingSubcommand, 0, WordNone, nil},
		{0, splitStage("tool nope"), 4, CodeUnknownSubcommand, 0, 1, nil},
		{0, splitStage("tool - show"), 4, CodeUnknownSubcommand, 0, 1, nil},
		{0, splitStage("tool -- show"), 4, CodeDashDashRefused, 0, 1, nil},
		{0, splitStage("tool -C /demo/a show --brief"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(2, 0)}},
		{0, splitStage("tool -C - show --brief"), 4, CodeBadArgument, 0, 2, nil},
		{0, splitStage("tool show --brief -C /demo/a"), 4, CodeUnknownOption, 'C', 3, nil},
		{0, splitStage("tool show"), 3, CodeSelectorMissing, 0, WordNone, nil},
		{0, splitStage("tool show --long"), 3, CodeSelectorMissing, 0, WordNone, nil},
		{0, splitStage("tool show x --brief"), 4, CodeOptionAfterOperand, 0, 3, nil},
		{0, splitStage("tool show x --"), 4, CodeOptionAfterOperand, 0, 3, nil},
		// sending
		{0, splitStage("tool send h.invalid"), 0, CodeUnderstood, 0, WordNone, nil},
		{1, splitStage("tool send h.invalid"), 3, CodeSendsAfterPipe, 0, WordNone, nil},
		{0, splitStage("demo --push"), 0, CodeUnderstood, 0, WordNone, nil},
		{1, splitStage("demo --push"), 3, CodeSendsAfterPipe, 0, WordNone, nil},
		{1, splitStage("demo --push --unsafe"), 3, CodeForbiddenEffect, 0, 2, nil},
		{1, splitStage("demo"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("tool send h/1"), 4, CodeBadArgument, 0, 2, nil},
		{0, splitStage("tool send -h"), 4, CodeUnknownOption, 'h', 2, nil},
		{0, splitStage("tool send .h"), 4, CodeBadArgument, 0, 2, nil},
		// walks and options that fill the first slot
		{0, splitStage("scan pat /demo/a"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(2, 0)}},
		{0, splitStage("scan -r pat /demo/log"), 0, CodeUnderstood, 0, WordNone, []PathEntry{per(3, 0)}},
		{0, splitStage("scan -r pat a b"), 0, CodeUnderstood, 0, WordNone, []PathEntry{per(3, 0), per(4, 0)}},
		{0, splitStage("scan -r pat"), 3, CodeNoTarget, 0, WordNone, nil},
		{1, splitStage("scan -r pat"), 0, CodeUnderstood, 0, WordNone, nil},
		{1, splitStage("scan -R pat"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("scan -R pat"), 3, CodeFollowsLinks, 0, WordNone, nil},
		{1, splitStage("scan -R pat a"), 3, CodeFollowsLinks, 0, WordNone, nil},
		{0, splitStage("scan -r pat -"), 3, CodeNoTarget, 0, WordNone, nil},
		{0, splitStage("scan -e pat a"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(3, 0)}},
		{0, splitStage("scan -epat -e q a -r"), 0, CodeUnderstood, 0, WordNone, []PathEntry{per(4, 0)}},
		{0, splitStage("scan a -e pat"), 0, CodeUnderstood, 0, WordNone, []PathEntry{pe(1, 0)}},
		{0, splitStage("scan -e pat"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("scan"), 4, CodeTooFewOperands, 0, WordNone, nil},
		// options of whole words
		{0, splitStage("walk a -name x"), 0, CodeUnderstood, 0, WordNone, []PathEntry{per(1, 0)}},
		{0, splitStage("walk a -name x -name y -a -b"), 0, CodeUnderstood, 0, WordNone, []PathEntry{per(1, 0)}},
		{0, splitStage("walk a -nam x"), 4, CodeUnknownOption, 0, 2, nil},
		{0, splitStage("walk a -ab"), 4, CodeUnknownOption, 0, 2, nil},
		{0, splitStage("walk a -name=x"), 4, CodeValueForm, 0, 2, nil},
		{0, splitStage("walk a -follow"), 3, CodeFollowsLinks, 0, WordNone, nil},
		{0, splitStage("walk"), 3, CodeNoTarget, 0, WordNone, nil},
		// hosts and addresses
		{0, splitStage("get https://h.invalid/a"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("get HTTPS://h.invalid/a"), 0, CodeUnderstood, 0, WordNone, nil},
		{0, splitStage("get https://"), 4, CodeBadArgument, 0, 1, nil},
		{0, splitStage("get h.invalid"), 4, CodeBadArgument, 0, 1, nil},
		{0, splitStage("get other://h.invalid/"), 4, CodeBadArgument, 0, 1, nil},
		{0, splitStage("get https://h.invalid/{a}"), 4, CodeBadArgument, 0, 1, nil},
		{0, splitStage("get https://a.invalid https://b.invalid"), 4, CodeTooManyOperands, 0, 2, nil},
	}

	for idx, c := range cases {
		var stages [][]string
		if c.pos == 1 {
			stages = [][]string{{"demo"}, c.stage}
		} else {
			stages = [][]string{c.stage}
		}
		resp := Process(encodeRequest(tbl, stages))
		status, entries, err := decodeResponse(resp)
		if err != nil {
			t.Fatalf("case %d (%v): decode error: %v", idx, c.stage, err)
		}
		if status != StatusOK {
			t.Fatalf("case %d (%v): status=%d, want OK", idx, c.stage, status)
		}
		got := entries[c.pos]
		want := StageResult{
			Class:  c.class,
			Code:   c.code,
			Detail: c.detail,
			Word:   c.word,
			Paths:  c.paths,
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("case %d (pos=%d stage=%q):\n got:  %+v\n want: %+v", idx, c.pos, c.stage, got, want)
		}
	}
}

func TestSpecSection9_3(t *testing.T) {
	base := specTable()

	removeNode := func(tbl Table, path ...string) Table {
		c := cloneTable(tbl)
		var out []Node
		for _, n := range c.Nodes {
			if !reflect.DeepEqual(n.Path, path) {
				out = append(out, n)
			}
		}
		c.Nodes = out
		return c
	}

	removeOpt := func(tbl Table, nodeName, optName string) Table {
		c := cloneTable(tbl)
		for i := range c.Nodes {
			if len(c.Nodes[i].Path) == 1 && c.Nodes[i].Path[0] == nodeName {
				var opts []Option
				for _, o := range c.Nodes[i].Options {
					if o.Name != optName {
						opts = append(opts, o)
					}
				}
				c.Nodes[i].Options = opts
			}
		}
		return c
	}

	withRootVerbDir := cloneTable(base)
	withRootVerbDir.VerbDirs = []string{"/"}

	noVerbDirs := cloneTable(base)
	noVerbDirs.VerbDirs = nil

	cases := []struct {
		name  string
		tbl   Table
		stage []string
		want  StageResult
	}{
		{"verbdirs=/ /demo", withRootVerbDir, splitStage("/demo"), StageResult{0, CodeUnderstood, 0, WordNone, nil}},
		{"verbdirs=/ //demo", withRootVerbDir, splitStage("//demo"), StageResult{4, CodeVerbDirectory, 0, 0, nil}},
		{"verbdirs=/ demo", withRootVerbDir, splitStage("demo"), StageResult{0, CodeUnderstood, 0, WordNone, nil}},
		{"verbdirs=/ /demo/bin/demo", withRootVerbDir, splitStage("/demo/bin/demo"), StageResult{4, CodeVerbDirectory, 0, 0, nil}},
		{"remove verbdirs /demo/bin", noVerbDirs, splitStage("/demo/bin/demo"), StageResult{4, CodeVerbDirectory, 0, 0, nil}},
		{"remove --alpha-two -> --alpha-t", removeOpt(base, "demo", "--alpha-two"), splitStage("demo --alpha-t"), StageResult{4, CodeUnknownOption, 0, 1, nil}},
		{"remove --alpha-two -> --alpha", removeOpt(base, "demo", "--alpha-two"), splitStage("demo --alpha"), StageResult{0, CodeUnderstood, 0, WordNone, nil}},
		{"remove -n -> -an5", removeOpt(base, "demo", "-n"), splitStage("demo -an5"), StageResult{4, CodeUnknownOption, 'n', 1, nil}},
		{"remove tool/show", removeNode(base, "tool", "show"), splitStage("tool show --brief"), StageResult{4, CodeUnknownSubcommand, 0, 1, nil}},
		{"remove tool", removeNode(base, "tool"), splitStage("tool show --brief"), StageResult{4, CodeUnknownVerb, 0, 0, nil}},
	}

	for _, c := range cases {
		resp := Process(encodeRequest(c.tbl, [][]string{c.stage}))
		status, entries, err := decodeResponse(resp)
		if err != nil || status != StatusOK {
			t.Fatalf("%s: status=%d err=%v", c.name, status, err)
		}
		if !reflect.DeepEqual(entries[0], c.want) {
			t.Errorf("%s:\n got:  %+v\n want: %+v", c.name, entries[0], c.want)
		}
	}
}

func TestSpecSection9_4(t *testing.T) {
	mustHex := func(s string) []byte {
		s = strings.NewReplacer(" ", "", "\n", "", "\t", "").Replace(s)
		b, err := hex.DecodeString(s)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}

	baseReq := mustHex(`
		01 0000 0001
		0001 0004 64656d6f 00 00 00 0000 0000 0000 0000
		0001 0001 0004 64656d6f
	`)

	demoNode := Node{Path: []string{"demo"}, Kind: KindLeaf}
	if !bytes.Equal(baseReq, encodeRequest(Table{Nodes: []Node{demoNode}}, [][]string{{"demo"}})) {
		t.Fatalf("encoder mismatch with spec 9.4 frame")
	}

	stages17 := make([][]string, 17)
	for i := range stages17 {
		stages17[i] = []string{"demo"}
	}

	// Build each variant
	reqNoStage := encodeRequest(Table{Nodes: []Node{demoNode}}, nil)

	reqOp02 := append([]byte(nil), baseReq...)
	reqOp02[0] = 0x02

	reqExtraByte := append(append([]byte(nil), baseReq...), 0x00)

	reqEmptyStage := encodeRequest(Table{Nodes: []Node{demoNode}}, [][]string{{}})

	reqEffect04 := encodeRequest(Table{Nodes: []Node{{Path: []string{"demo"}, Kind: KindLeaf, Effect: 4}}}, [][]string{{"demo"}})

	req17Stages := encodeRequest(Table{Nodes: []Node{demoNode}}, stages17)

	reqDupNode := encodeRequest(Table{Nodes: []Node{demoNode, demoNode}}, [][]string{{"demo"}})

	reqBadOpt := encodeRequest(Table{Nodes: []Node{{
		Path:    []string{"demo"},
		Kind:    KindLeaf,
		Options: []Option{{Name: "-ab", Mode: ModeNone}},
	}}}, [][]string{{"demo"}})

	req17Extra := append(append([]byte(nil), req17Stages...), 0x00)

	req17Dup := encodeRequest(Table{Nodes: []Node{demoNode, demoNode}}, stages17)

	cases := []struct {
		name string
		req  []byte
		want []byte
	}{
		{"none", baseReq, mustHex("00 0001 00 00 00 FFFF 0000")},
		{"no stage", reqNoStage, mustHex("00 0000")},
		{"op 02", reqOp02, mustHex("02")},
		{"one more byte", reqExtraByte, mustHex("01")},
		{"empty stage", reqEmptyStage, mustHex("01")},
		{"node effect 04", reqEffect04, mustHex("01")},
		{"17 stages", req17Stages, mustHex("03")},
		{"node twice", reqDupNode, mustHex("04")},
		{"opt -ab", reqBadOpt, mustHex("04")},
		{"17 stages + extra byte", req17Extra, mustHex("01")},
		{"17 stages + node twice", req17Dup, mustHex("03")},
	}

	for _, c := range cases {
		got := Process(c.req)
		if !bytes.Equal(got, c.want) {
			t.Errorf("%s: got %x, want %x", c.name, got, c.want)
		}
	}
}

func TestSpecSection9_5(t *testing.T) {
	cases := []struct {
		length   uint32
		wantExit int
		wantResp []byte
	}{
		{0, 2, nil},
		{65537, 0, frameBytes([]byte{StatusUnknownOpcode})},
		{262144, 0, frameBytes([]byte{StatusUnknownOpcode})},
		{262145, 2, nil},
	}

	for _, c := range cases {
		var in bytes.Buffer
		var lenBuf [4]byte
		binary.BigEndian.PutUint32(lenBuf[:], c.length)
		in.Write(lenBuf[:])
		if c.length <= MaxFrameLen {
			in.Write(make([]byte, c.length))
		} else {
			in.Write(make([]byte, c.length))
		}

		var out bytes.Buffer
		code := Run(&in, &out)
		if code != c.wantExit {
			t.Errorf("length=%d: exit=%d, want %d", c.length, code, c.wantExit)
		}
		if !bytes.Equal(out.Bytes(), c.wantResp) {
			t.Errorf("length=%d: out=%x, want %x", c.length, out.Bytes(), c.wantResp)
		}
	}
}
