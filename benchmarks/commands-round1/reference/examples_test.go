package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const specFile = "commands-spec.md"

var codes = strings.Fields("UNDERSTOOD UNKNOWN_VERB VERB_DIRECTORY UNKNOWN_SUBCOMMAND MISSING_SUBCOMMAND UNKNOWN_OPTION UNEXPECTED_VALUE MISSING_VALUE VALUE_FORM OPTION_LIKE_VALUE REPEATED_OPTION DASHDASH_REFUSED OPTION_AFTER_OPERAND BAD_ARGUMENT TOO_FEW_OPERANDS TOO_MANY_OPERANDS CANDIDATE_LIMIT FORBIDDEN_EFFECT SELECTOR_MISSING SENDS_AFTER_PIPE FOLLOWS_LINKS NO_TARGET")

func block(t *testing.T, name string) []string {
	raw, err := os.ReadFile(specFile)
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(raw), "```"+name+"\n")
	if !ok {
		t.Fatal("no block ", name)
	}
	body, _, _ := strings.Cut(rest, "```")
	var out []string
	for _, line := range strings.Split(body, "\n") {
		if strings.TrimSpace(line) != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

func index(list, s string) byte {
	for i, w := range strings.Fields(list) {
		if w == s {
			return byte(i)
		}
	}
	panic("unknown name " + s)
}

func parseArg(t *testing.T, s string) arg {
	parts := regexp.MustCompile(`,?(words|seps)\(([^)]*)\)`)
	var a arg
	for _, m := range parts.FindAllStringSubmatch(s, -1) {
		if m[1] == "words" {
			a.words = strings.Split(m[2], "|")
		} else {
			a.seps = m[2]
		}
	}
	s = parts.ReplaceAllString(s, "")
	kind, rest, _ := strings.Cut(s, ",")
	a.kind = 1 + index("path number word host url text", kind)
	if rest == "target" {
		a.flags = 1
	} else if rest != "" {
		t.Fatal("argument ", s)
	}
	return a
}

func parseTable(t *testing.T) table {
	var tb table
	const nodeFlags = "dashdash interleave word_style stdin sends recurses needs_selector pipe_stdin"
	const optionFlags = "repeatable sends recurses follows selector fills_first"
	for _, line := range block(t, "table") {
		f := strings.Fields(line)
		switch {
		case f[0] == "verbdirs":
			tb.verbDirs = f[1:]
		case f[0] == "node":
			n := node{path: strings.Split(f[1], "/"), kind: index("leaf group", f[2])}
			for _, w := range f[3:] {
				key, value, ok := strings.Cut(w, "=")
				number, _ := strconv.Atoi(value)
				switch {
				case !ok:
					n.flags |= 1 << index(nodeFlags, w)
				case key == "min":
					n.min = number
				case key == "max":
					n.max = number
				case key == "effect":
					n.effect = byte(number)
				case key == "slots":
					for _, s := range strings.Split(value, ";") {
						n.slots = append(n.slots, parseArg(t, s))
					}
				}
			}
			tb.nodes = append(tb.nodes, n)
		default:
			o := option{name: f[0], mode: index("none attached separate either optional", f[1])}
			rest := f[2:]
			if o.mode != modeNone {
				o.arg = parseArg(t, rest[0])
				rest = rest[1:]
			}
			for _, w := range rest {
				if v, ok := strings.CutPrefix(w, "effect="); ok {
					o.effect = v[0] - '0'
				} else {
					o.flags |= 1 << index(optionFlags, w)
				}
			}
			last := &tb.nodes[len(tb.nodes)-1]
			last.options = append(last.options, o)
		}
	}
	return tb
}

func words(stage string) []string {
	repeat := regexp.MustCompile(`(.)\{(\d+)\}`)
	var out []string
	for _, w := range strings.Fields(stage) {
		if w == `""` {
			w = ""
		}
		w = repeat.ReplaceAllStringFunc(w, func(m string) string {
			p := repeat.FindStringSubmatch(m)
			n, _ := strconv.Atoi(p[2])
			return strings.Repeat(p[1], n)
		})
		out = append(out, w)
	}
	return out
}

func show(e entry) string {
	detail := strconv.Itoa(int(e.detail))
	if e.detail != 0 {
		detail = fmt.Sprintf("'%c'", e.detail)
	}
	word := "-"
	if e.word != noWord {
		word = strconv.Itoa(e.word)
	}
	paths := []string{}
	for _, p := range e.paths {
		s := fmt.Sprintf("%d:%d", p.word, p.offset)
		if p.recursive {
			s += "r"
		}
		paths = append(paths, s)
	}
	all := strings.Join(paths, " ")
	if all == "" {
		all = "-"
	}
	if len(paths) > 8 {
		all = fmt.Sprintf("%s to %s", paths[0], paths[len(paths)-1])
	}
	return fmt.Sprintf("%d | %s | %s | %s | %s", e.class, codes[e.code], detail, word, all)
}

func change(t *testing.T, tb table, what string) table {
	if what == "verbdirs=/" {
		tb.verbDirs = []string{"/"}
		return tb
	}
	f := strings.Fields(what)
	if f[1] == "verbdirs" {
		tb.verbDirs = nil
		return tb
	}
	var nodes []node
	hit := false
	for _, n := range tb.nodes {
		if strings.Join(n.path, "/") == f[1] {
			if len(f) == 2 {
				hit = true
				continue
			}
			var keep []option
			for _, o := range n.options {
				if o.name == f[2] {
					hit = true
				} else {
					keep = append(keep, o)
				}
			}
			n.options = keep
		}
		nodes = append(nodes, n)
	}
	if !hit {
		t.Fatal("nothing changed: ", what)
	}
	tb.nodes = nodes
	return tb
}

// A stage at pos 1 follows a harmless first stage.
func ask(t *testing.T, tb table, pos string, stage string) string {
	stages := [][]string{words(stage)}
	if pos == "1" {
		stages = [][]string{{"demo"}, words(stage)}
	}
	answer := Core(encode(tb, stages))
	if answer[0] != 0 {
		return fmt.Sprint("status ", answer[0])
	}
	return show(tb.read(stages[len(stages)-1], len(stages)-1))
}

func squeeze(s string) string { return strings.Join(strings.Fields(s), " ") }

func TestExamples(t *testing.T) {
	tb := parseTable(t)
	seen := map[string]bool{}
	rows := block(t, "examples")
	for _, line := range rows {
		f := strings.SplitN(line, "|", 3)
		want := squeeze(f[2])
		if got := ask(t, tb, strings.TrimSpace(f[0]), f[1]); got != want {
			t.Errorf("%s\n got %s", squeeze(line), got)
		}
		seen[strings.Fields(want)[2]] = true
	}
	for _, c := range codes {
		if !seen[c] {
			t.Error("no example for ", c)
		}
	}
	variants := block(t, "variants")
	for _, line := range variants {
		f := strings.SplitN(line, "|", 4)
		if got := ask(t, change(t, tb, squeeze(f[0])), strings.TrimSpace(f[1]), f[2]); got != squeeze(f[3]) {
			t.Errorf("%s\n got %s", squeeze(line), got)
		}
	}
	t.Logf("%d examples, %d variants", len(rows), len(variants))
}

func TestFrame(t *testing.T) {
	base, err := hex.DecodeString(strings.Join(strings.Fields(strings.Join(block(t, "frame"), " ")), ""))
	if err != nil {
		t.Fatal(err)
	}
	demo := func() table { return table{nodes: []node{{path: []string{"demo"}}}} }
	stage := [][]string{{"demo"}}
	if !bytes.Equal(base, encode(demo(), stage)) {
		t.Fatalf("frame: %x", encode(demo(), stage))
	}
	many := make([][]string, 17)
	for i := range many {
		many[i] = []string{"demo"}
	}
	twice := demo()
	twice.nodes = append(twice.nodes, twice.nodes[0])
	badOption := demo()
	badOption.nodes[0].options = []option{{name: "-ab"}}
	badEffect := demo()
	badEffect.nodes[0].effect = 4
	bodies := map[string][]byte{
		"none": base, "no stage": encode(demo(), nil), "op 02": append([]byte{2}, base[1:]...),
		"one more byte at the end": append(bytes.Clone(base), 0), "a stage without a word": encode(demo(), [][]string{{}}),
		"node effect 04": encode(badEffect, stage), "17 stages": encode(demo(), many), "the node twice": encode(twice, stage),
		"the node gets the option -ab, mode none": encode(badOption, stage),
		"17 stages and one more byte at the end":  append(encode(demo(), many), 0), "17 stages and the node twice": encode(twice, many),
	}
	rows := block(t, "status")
	for _, line := range rows {
		f := strings.Split(line, "|")
		body, ok := bodies[squeeze(f[0])]
		if !ok {
			t.Fatal("no body for ", f[0])
		}
		want, _ := hex.DecodeString(strings.ReplaceAll(squeeze(f[1]), " ", ""))
		if got := Core(body); !bytes.Equal(got, want) {
			t.Errorf("%s got %x", line, got)
		}
	}
	if len(rows) != len(bodies) {
		t.Error("rows and bodies differ")
	}
	for _, line := range block(t, "lengths") {
		f := strings.Split(line, "|")
		n, _ := strconv.Atoi(squeeze(f[0]))
		in := append(binary.BigEndian.AppendUint32(nil, uint32(n)), make([]byte, n)...)
		var out bytes.Buffer
		code := serve(bytes.NewReader(in), &out)
		got := "none"
		if out.Len() > 4 {
			got = fmt.Sprintf("%02x", out.Bytes()[4:])
		}
		if got != squeeze(f[1]) || strconv.Itoa(code) != squeeze(f[2]) {
			t.Errorf("%s got %s %d", line, got, code)
		}
	}
}
