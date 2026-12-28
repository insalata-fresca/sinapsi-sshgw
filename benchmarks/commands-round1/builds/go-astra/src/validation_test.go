package main

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
)

func TestStatus(t *testing.T) {
	wire, _ := hex.DecodeString("01000000010001000464656d6f000000000000000000000000010001000464656d6f")
	answer, _ := hex.DecodeString("000001000000ffff0000")
	simple := node{path: []string{"demo"}}
	q := question{nodes: []node{simple}, stages: [][]string{{"demo"}}}
	if !bytes.Equal(wire, q.body()) {
		t.Fatalf("fixture mismatch: %x", q.body())
	}
	expect(t, wire, answer)
	q.stages = nil
	expect(t, q.body(), []byte{0, 0, 0})
	q.stages = [][]string{{}}
	expect(t, q.body(), []byte{1})
	q.stages = make([][]string, 17)
	for i := range q.stages {
		q.stages[i] = []string{"demo"}
	}
	expect(t, q.body(), []byte{3})
	expect(t, append(q.body(), 0), []byte{1})
	q.nodes = append(q.nodes, simple)
	expect(t, q.body(), []byte{3})
	q.stages[16] = nil
	expect(t, q.body(), []byte{1})
	q.stages = nil
	expect(t, q.body(), []byte{4})
	q.nodes[1].effect = 4
	expect(t, q.body(), []byte{1})
	complex := demo()
	complex.stages = [][]string{{"demo", "-n5", "--mode", "fast"}, {"tool", "show"}}
	b := complex.body()
	for i := 1; i < len(b); i++ {
		expect(t, b[:i], []byte{1})
	}
	expect(t, append(b, 1), []byte{1})
	for op := 0; op < 256; op++ {
		if op != 1 {
			expect(t, []byte{byte(op), 255, 255}, []byte{2})
		}
	}
	// Huge lengths and counts: short fields still override limits.
	expect(t, []byte{1, 255, 255}, []byte{1})
	expect(t, []byte{1, 0, 1, 255, 255, 0}, []byte{1})
	expect(t, question{dirs: make([]string, 65535)}.body(), []byte{3})
	expect(t, question{stages: [][]string{make([]string, 65535)}}.body(), []byte{3})
}

func TestTables(t *testing.T) {
	test := func(n node, want byte) {
		t.Helper()
		if n.path == nil {
			n.path = []string{"v"}
		}
		result := []byte{want}
		if want == 0 {
			result = response()
		}
		expect(t, question{nodes: []node{n}}.body(), result)
	}
	file := arg{kind: 1}
	slot := func(a arg) node { return node{max: 1, slots: []arg{a}} }
	opt := func(o option) node { return node{options: []option{o}} }
	for _, n := range []node{
		{path: []string{}}, {effect: 4}, {kind: 2},
		opt(option{name: "--a", mode: 5, arg: file}), opt(option{name: "-x", effect: 4}),
		opt(option{name: "-x", flags: 64}), opt(option{name: "-x", flags: 128}),
		slot(arg{}), slot(arg{kind: 7}), slot(arg{kind: 1, flags: 2}),
		opt(option{name: "-x", mode: 1, arg: arg{kind: 6, flags: 128}}),
	} {
		test(n, 1)
	}
	for _, n := range []node{
		{min: 2, max: 1, slots: []arg{file}}, {max: 513, slots: []arg{file}},
		{max: 1}, {slots: []arg{file}}, {kind: 1, min: 1}, {kind: 1, max: 1}, {kind: 1, slots: []arg{file}},
		{kind: 1, options: []option{{name: "-x", flags: 32}}},
		{max: 2, slots: []arg{file}, options: []option{{name: "-x", flags: 32}}},
		{options: []option{{name: "-a"}, {name: "-a", effect: 1}}},
		slot(arg{kind: 3, flags: 1}), slot(arg{kind: 1, words: []string{"x"}}),
		slot(arg{kind: 5, words: []string{"yes", ""}}),
		opt(option{name: "-x", mode: 4, arg: arg{kind: 6, words: []string{"x"}}}),
	} {
		test(n, 4)
	}
	for _, w := range []string{"", "-v", "x/", "a=b", "a b", "\x00", "\x7f", "\xff"} {
		test(node{path: []string{"orphan", w}}, 4)
	}
	for _, s := range []string{"", "x", "-", "--", "---x", "-ab", "-!", "--a=", "--b/", "--a:", "--a\x00", "-.", "-_", "-\x80"} {
		test(opt(option{name: s}), 4)
	}
	for _, s := range []string{"-.a", "-_b", "-a:", "-" + strings.Repeat("a", 63)} {
		n := opt(option{name: s})
		n.flags = 4
		test(n, 4)
	}
	for _, s := range []string{"", "bin", "//", "//a", "/a/", "/a//b", "/.", "/..", "/a/./b", "/../a", "/a\x7f", "/x y", "/\x80"} {
		expect(t, question{dirs: []string{s}}.body(), []byte{4})
	}
	expect(t, question{dirs: []string{"/", "/", "/...", "/.x/x../!~"}}.body(), response())
	test(node{path: []string{"a", "!"}, kind: 1, flags: 255}, 0)
	test(node{flags: 4, max: 1, slots: []arg{{kind: 3}, {kind: 5, words: []string{"a", "a"}}},
		options: []option{{name: "-0", flags: 63}, {name: "--."}, {name: "--_-9"}, {name: "-a-._"}, {name: "-" + strings.Repeat("z", 62)}}}, 0)
}

func TestLimits(t *testing.T) {
	// For each independent limit check the last legal size, first illegal
	// size, then an over-limit request with a structural error at the end.
	for _, over := range []int{0, 1} {
		check := func(q question) {
			t.Helper()
			b := q.body()
			if over == 0 {
				if got := core(b); got[0] != 0 {
					t.Fatalf("unexpected %x on boundary %x", got, b[:min(len(b), 60)])
				}
			} else {
				expect(t, b, []byte{3})
				expect(t, b[:len(b)-1], []byte{1})
				expect(t, append(b, 0), []byte{1})
			}
		}
		many := func(n int, s string) []string {
			a := make([]string, n)
			for i := range a {
				a[i] = s
			}
			return a
		}
		check(question{dirs: many(8+over, "/")})
		check(question{dirs: []string{"/" + strings.Repeat("x", 255+over)}})
		nodes := make([]node, 512+over)
		for i := range nodes {
			nodes[i].path = []string{fmt.Sprint(i)}
		}
		check(question{nodes: nodes})
		one := func(n node) {
			t.Helper()
			if n.path == nil {
				n.path = []string{"a"}
			}
			check(question{nodes: []node{n}})
		}
		one(node{path: many(4+over, "a")})
		one(node{path: []string{strings.Repeat("a", 64+over)}})
		one(node{options: []option{{name: "--" + strings.Repeat("a", 62+over)}}})
		slots := make([]arg, 4+over)
		for i := range slots {
			slots[i].kind = 6
		}
		one(node{max: 512, slots: slots})
		for _, a := range []arg{
			{kind: 6, seps: strings.Repeat("x", 4+over)},
			{kind: 3, words: many(64+over, "x")},
			{kind: 5, words: []string{strings.Repeat("x", 64+over)}},
		} {
			one(node{max: 1, slots: []arg{a}})
		}
		opts := make([]option, 128+over)
		for i := range opts {
			opts[i].name = fmt.Sprintf("--%d", i)
		}
		one(node{options: opts})
		for i := 0; i < 32; i++ {
			nodes[i].options = opts[:128]
		}
		nodes[32].options = opts[:over]
		check(question{nodes: nodes[:33]})
		for i := 0; i < 33; i++ {
			count := 64
			if i == 32 {
				count = over
			}
			nodes[i].options = []option{{name: "-x", mode: 4, arg: arg{kind: 3, words: many(count, "a")}}}
		}
		check(question{nodes: nodes[:33]})
		stages := make([][]string, 16+over)
		for i := range stages {
			stages[i] = []string{""}
		}
		check(question{stages: stages})
		check(question{stages: [][]string{many(256, ""), many(256+over, "")}})
		check(question{stages: [][]string{{strings.Repeat("a", 4096+over)}}})
		check(question{stages: [][]string{many(6, strings.Repeat("a", 4096)), {strings.Repeat("x", over)}}})
	}
}

// Simultaneously hit the maximum request and response frame body sizes.
// Reuse a non-repeatable option across all 16 stages.
func TestFullFrame(t *testing.T) {
	q := question{}
	for i := 0; i < 32; i++ {
		n := node{path: []string{fmt.Sprint(i)}, max: 1, slots: []arg{{kind: 1, seps: "@"}}}
		for j := 0; j < 128; j++ {
			n.options = append(n.options, option{name: fmt.Sprintf("--%062d", j)})
		}
		q.nodes = append(q.nodes, n)
	}
	q.nodes[0].options[0] = option{name: "--read", effect: 1}
	var entries []entry
	for i := 0; i < 16; i++ {
		q.stages = append(q.stages, []string{"0", "--read", strings.Repeat("x", i) + strings.Repeat("@", 63) + "y"})
		e := success(1, candidate{2, 0, 0})
		for j := 1; j <= 63; j++ {
			e.paths = append(e.paths, candidate{2, i + j, 0})
		}
		entries = append(entries, e)
	}
	excess := len(q.body()) - 262144
	for i := 1; excess > 0; i++ {
		o := &q.nodes[i/128].options[i%128]
		trim := min(excess, 59)
		o.name = "--" + o.name[2+trim:]
		excess -= trim
	}
	body, want := q.body(), response(entries...)
	if len(body) != 262144 || len(want) != 5235 {
		t.Fatal(len(body), len(want))
	}
	expect(t, body, want)
	var out bytes.Buffer
	if serve(bytes.NewReader(frame(body)), &out) != 0 || !bytes.Equal(out.Bytes(), frame(want)) {
		t.Fatal("maximum frame")
	}
}
