package core_test

// Every example of section 9, read from a copy of its text.

import (
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"commands/core"
)

// block gives the lines of a fenced block of section 9 without comments.
func block(t testing.TB, name string) (lines []string) {
	text, err := os.ReadFile("testdata/examples.md")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(text), "```"+name+"\n")
	if !ok {
		t.Fatalf("no block %s", name)
	}
	body, _, _ := strings.Cut(rest, "```")
	for _, line := range strings.Split(strings.TrimSpace(body), "\n") {
		if !strings.HasPrefix(line, "#") {
			lines = append(lines, line)
		}
	}
	return lines
}

var nodeFlagNames = map[string]int{"dashdash": DASHDASH, "interleave": INTERLEAVE, "word_style": WORD_STYLE, "stdin": STDIN,
	"sends": SENDS, "recurses": RECURSES, "needs_selector": NEEDS_SELECTOR, "pipe_stdin": PIPE_STDIN}
var optionFlagNames = map[string]int{"repeatable": REPEATABLE, "sends": O_SENDS, "recurses": O_RECURSES, "follows": O_FOLLOWS,
	"selector": O_SELECTOR, "fills_first": O_FILLS_FIRST}
var modeNames = map[string]int{"none": NONE, "attached": ATTACHED, "separate": SEPARATE, "either": EITHER, "optional": OPTIONAL}
var argNames = map[string]int{"path": PATH, "number": NUMBER, "word": WORD, "host": HOST, "url": URL, "text": TEXT}

func lookup(names map[string]int, word string) int {
	v, ok := names[word]
	if !ok {
		panic("example table: " + word)
	}
	return v
}

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		panic(err)
	}
	return n
}

func parseArg(s string) (a Arg) {
	for i, part := range strings.Split(s, ",") {
		inner := strings.TrimSuffix(part[strings.Index(part, "(")+1:], ")")
		switch {
		case i == 0:
			a.Kind = lookup(argNames, part)
		case part == "target":
			a.Flags = TARGET
		case strings.HasPrefix(part, "seps("):
			a.Seps = inner
		case strings.HasPrefix(part, "words("):
			a.Words = strings.Split(inner, "|")
		default:
			panic(part)
		}
	}
	return a
}

func exampleTable(tb testing.TB) (t Table) {
	for _, line := range block(tb, "table") {
		f := strings.Fields(line)
		switch {
		case f[0] == "verbdirs":
			t.VerbDirs = f[1:]
		case f[0] == "node":
			n := Node{Path: strings.Split(f[1], "/")}
			if f[2] == "group" {
				n.Kind = GROUP
			}
			for _, word := range f[3:] {
				key, value, _ := strings.Cut(word, "=")
				switch key {
				case "min":
					n.Min = number(value)
				case "max":
					n.Max = number(value)
				case "effect":
					n.Effect = number(value)
				case "slots":
					for _, s := range strings.Split(value, ";") {
						n.Slots = append(n.Slots, parseArg(s))
					}
				default:
					n.Flags |= lookup(nodeFlagNames, word)
				}
			}
			t.Nodes = append(t.Nodes, n)
		default:
			o := Option{Name: f[0], Mode: lookup(modeNames, f[1])}
			f = f[2:]
			if o.Mode != NONE {
				o.Arg = parseArg(f[0])
				f = f[1:]
			}
			for _, word := range f {
				if value, ok := strings.CutPrefix(word, "effect="); ok {
					o.Effect = number(value)
				} else {
					o.Flags |= lookup(optionFlagNames, word)
				}
			}
			n := &t.Nodes[len(t.Nodes)-1]
			n.Options = append(n.Options, o)
		}
	}
	return t
}

var repeatRE = regexp.MustCompile(`(.)\{([0-9]+)\}`)

func parseStage(s string) (words []string) {
	for _, w := range strings.Fields(s) {
		if w == `""` {
			w = ""
		}
		words = append(words, repeatRE.ReplaceAllStringFunc(w, func(m string) string {
			return strings.Repeat(m[:1], number(m[2:len(m)-1]))
		}))
	}
	return words
}

func parsePath(s string) Path {
	s, recursive := strings.CutSuffix(s, "r")
	word, offset, _ := strings.Cut(s, ":")
	p := Path{Word: number(word), Offset: number(offset)}
	if recursive {
		p.Flags = 1
	}
	return p
}

// parseEntry reads the columns class, code, detail, word, paths.
func parseEntry(col []string) string {
	e := Entry{Class: number(col[0]), Word: NOWORD, Code: -1}
	for i, name := range codeNames {
		if name == col[1] {
			e.Code = i
		}
	}
	if col[2][0] == '\'' {
		e.Detail = int(col[2][1])
	} else {
		e.Detail = number(col[2])
	}
	if col[3] != "-" {
		e.Word = number(col[3])
	}
	if from, to, ok := strings.Cut(col[4], " to "); ok {
		for p := parsePath(from); p.Offset <= parsePath(to).Offset; p.Offset++ {
			e.Paths = append(e.Paths, p)
		}
	} else if col[4] != "-" {
		for _, p := range strings.Fields(col[4]) {
			e.Paths = append(e.Paths, parsePath(p))
		}
	}
	return e.String()
}

func columns(line string) (col []string) {
	for _, c := range strings.Split(line, " | ") {
		col = append(col, strings.TrimSpace(c))
	}
	return col
}

func checkExample(t *testing.T, table Table, col []string) {
	t.Helper()
	stages := [][]string{parseStage(col[1])}
	if col[0] == "1" {
		stages = [][]string{{"demo"}, stages[0]}
	}
	got := ask(t, table, stages...)
	if got, want := got[len(got)-1].String(), parseEntry(col[2:]); got != want {
		t.Errorf("%s | %s\n got %s\nwant %s", col[0], col[1], got, want)
	}
}

func TestExamples(t *testing.T) {
	lines := block(t, "examples")
	if len(lines) != 128 {
		t.Errorf("%d examples", len(lines))
	}
	for _, line := range lines {
		checkExample(t, exampleTable(t), columns(line))
	}
}

func TestVariants(t *testing.T) {
	lines := block(t, "variants")
	if len(lines) != 10 {
		t.Errorf("%d variants", len(lines))
	}
	for _, line := range lines {
		col := columns(line)
		table := exampleTable(t)
		changed := false
		f := strings.Fields(col[0])
		switch {
		case f[0] == "verbdirs=/":
			table.VerbDirs, changed = []string{"/"}, true
		case f[1] == "verbdirs":
			table.VerbDirs, changed = nil, true
		default:
			for i := range table.Nodes {
				n := &table.Nodes[i]
				if strings.Join(n.Path, "/") != f[1] {
					continue
				}
				if len(f) == 2 {
					table.Nodes = append(table.Nodes[:i:i], table.Nodes[i+1:]...)
					changed = true
					break
				}
				for j := range n.Options {
					if n.Options[j].Name == f[2] {
						n.Options = append(n.Options[:j:j], n.Options[j+1:]...)
						changed = true
						break
					}
				}
			}
		}
		if !changed {
			t.Fatalf("change not understood: %s", col[0])
		}
		checkExample(t, table, col[1:])
	}
}

func TestFrameAndStatuses(t *testing.T) {
	base := Table{Nodes: []Node{{Path: []string{"demo"}}}}
	one := [][]string{{"demo"}}
	var many [][]string
	for range 17 {
		many = append(many, one[0])
	}
	frame, err := hex.DecodeString(strings.Join(strings.Fields(strings.Join(block(t, "frame"), "")), ""))
	if err != nil {
		t.Fatal(err)
	}
	if body := encode(base, one); string(body) != string(frame) {
		t.Fatalf("the encoder of the tests is wrong: % x", body)
	}
	twice := Table{Nodes: append(base.Nodes, base.Nodes...)}
	bodies := map[string][]byte{
		"none":                     frame,
		"no stage":                 encode(base, nil),
		"op 02":                    append([]byte{2}, frame[1:]...),
		"one more byte at the end": append(encode(base, one), 0),
		"a stage without a word":   encode(base, [][]string{{}}),
		"node effect 04":           encode(Table{Nodes: []Node{{Path: []string{"demo"}, Effect: 4}}}, one),
		"17 stages":                encode(base, many),
		"the node twice":           encode(twice, one),
		"the node gets the option -ab, mode none": encode(Table{Nodes: []Node{{Path: []string{"demo"}, Options: []Option{{Name: "-ab"}}}}}, one),
		"17 stages and one more byte at the end":  append(encode(base, many), 0),
		"17 stages and the node twice":            encode(twice, many),
	}
	lines := block(t, "status")
	if len(lines) != len(bodies) {
		t.Errorf("%d rows", len(lines))
	}
	for _, line := range lines {
		col := columns(line)
		want := strings.ToLower(strings.ReplaceAll(col[1], " ", ""))
		if got := fmt.Sprintf("%x", core.Answer(bodies[col[0]])); bodies[col[0]] == nil || got != want {
			t.Errorf("%s: got %s, want %s", col[0], got, want)
		}
	}
}
