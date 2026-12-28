package main

import (
	"strings"
	"testing"
)

func TestArguments(t *testing.T) {
	for _, tc := range []struct {
		spec    arg
		yes, no []string
	}{
		{arg{kind: 1}, []string{"--", "\x00", "\xff"}, []string{"", "-"}},
		{arg{kind: 2}, []string{"0", "+0", "-0", "123456789012345678", "-123456789012345678"},
			[]string{"", "+", "-", "1 ", "++2", "1.0", "1234567890123456789", "\xff", "３"}},
		{arg{kind: 3, words: []string{"A", "\xff\x00"}}, []string{"A", "\xff\x00"}, []string{"", "a", "\xff", "AA"}},
		{arg{kind: 3}, nil, []string{"", "a"}},
		{arg{kind: 4}, []string{"a", ":", "::1", "0_.-A:z", strings.Repeat("X", 253)},
			[]string{"", "-a", "_", "a@", "a\x00", "a\xff", "a b", strings.Repeat("X", 254)}},
		{arg{kind: 5, words: []string{"x", "Y", "a+1"}}, []string{"X://~", "x://x://y", "A+1://!"},
			[]string{"x", "x://", "x://[", "x://]", "x://}", "x://{", "x://\\", "x:// ", "x://\xff", "x://\x7f", "Y://z", "y://z", "q://x://z"}},
		{arg{kind: 6}, []string{"", "-", "\xff\x00"}, nil},
	} {
		q := question{nodes: []node{{path: []string{"v"}, flags: 1, min: 1, max: 1, slots: []arg{tc.spec}}}}
		for _, s := range tc.yes {
			want := success(0)
			if tc.spec.kind == 1 {
				want = success(0, candidate{2, 0, 0})
			}
			q.check(t, []string{"v", "--", s}, want)
		}
		for _, s := range tc.no {
			q.check(t, []string{"v", "--", s}, rejection(13, 2))
		}
	}
}

func TestChain(t *testing.T) {
	file := arg{kind: 1, flags: 1, seps: "@@"}
	q := question{nodes: []node{
		{path: []string{"a"}, kind: 1, flags: 255 &^ 16, options: []option{{name: "-x", mode: 3, arg: file, flags: 16}}},
		{path: []string{"a", "b"}, kind: 1, effect: 1, options: []option{{name: "-x", effect: 2}}},
		{path: []string{"a", "b", "c"}, kind: 1},
		{path: []string{"a", "b", "c", "d"}, max: 2, slots: []arg{file}, options: []option{{name: "-x", mode: 4, arg: file}, {name: "-f", flags: 8}}},
	}}
	q.check(t, strings.Fields("a -x=A@b b -x c d -xC@d E@f"), success(2,
		candidate{1, 3, 1}, candidate{1, 5, 0}, candidate{6, 2, 1}, candidate{6, 4, 0}, candidate{7, 0, 1}, candidate{7, 2, 0}))
	q.check(t, strings.Fields("a b/c d"), rejection(3, 1))
	q.check(t, strings.Fields("a b c d x"), rejection(18, 65535))
	q.check(t, strings.Fields("a -x - b c d -"), rejection(13, 6))
	q.check(t, strings.Fields("a -x - b c d --"), rejection(11, 6))
	q.check(t, strings.Fields("a -x - b c d x -f"), rejection(12, 7))
	q.check(t, strings.Fields("a -x - b c d -x"), rejection(21, 65535))
	q.check(t, strings.Fields("a -x - b c d -x=abc"), rejection(8, 6))
	q.check(t, strings.Fields("a -x - b c d -fx"), rejection(20, 65535))
	q.check(t, strings.Fields("a -x - b c d -x abc"), success(1, candidate{7, 0, 1}))
	q.nodes = append(q.nodes, node{path: []string{"z"}})
	q.stages = [][]string{{"z"}}
	q.check(t, strings.Fields("a -x - b c d"), rejection(21, 65535))
	q.nodes[1].flags = 16
	q.check(t, strings.Fields("a -x - b c d"), rejection(19, 65535))
	q.nodes[0].options[0].effect = 3
	q.nodes[1].effect = 3
	q.check(t, strings.Fields("a -x - b c d"), rejection(17, 1))
	q.nodes[0].effect = 3
	q.check(t, strings.Fields("a -x - b c d"), rejection(17, 0))
	q.check(t, strings.Fields("a -x - b c d -q"), entry{4, 5, 'q', 6, nil})
}

func TestOrderAndBytes(t *testing.T) {
	q := question{nodes: []node{{path: []string{"v"}, max: 2, flags: 2,
		slots: []arg{{kind: 2}, {kind: 1, seps: "\x00\xff", flags: 1}},
		options: []option{
			{name: "-a", flags: 32}, {name: "-b", flags: 32}, {name: "-o", mode: 1, arg: arg{kind: 1, seps: "\x80"}},
			{name: "--bad", effect: 3}, {name: "--n", mode: 3, arg: arg{kind: 2}},
			{name: "--s", mode: 4, arg: arg{kind: 6, seps: "="}},
		}}}}
	q.check(t, []string{"v", "a\x00\xffb", "-abo\x80X"}, success(0, candidate{1, 0, 0}, candidate{1, 2, 0}, candidate{1, 3, 0}, candidate{2, 4, 0}, candidate{2, 5, 0}))
	q.check(t, []string{"v", "--s==a=b="}, success(0, candidate{1, 5, 0}, candidate{1, 7, 0}))
	q.check(t, []string{"v", "--s="}, success(0))
	q.check(t, []string{"v", "-a\xff"}, entry{4, 5, 255, 1, nil})
	q.check(t, []string{"v", "-o"}, rejection(7, 1))
	q.check(t, []string{"v", "-o", "x"}, rejection(7, 1))
	q.check(t, []string{"v", "--n=2", "--n"}, rejection(10, 2))
	q.check(t, []string{"v", "--bad", "--bad=x"}, rejection(10, 2))
	q.check(t, []string{"v", "bad", "--n=bad"}, rejection(13, 2))
	q.check(t, []string{"v", "bad", "--n", "--"}, rejection(9, 3))
	q.check(t, []string{"v", "bad", "x", "-a"}, rejection(15, 2))
	q.check(t, []string{"v", "--bad", "-a", strings.Repeat("\x00", 65)}, rejection(16, 65535))
	q.check(t, []string{"v", "--bad", "-a", strings.Repeat("\x00", 64)}, rejection(17, 1))
	q.nodes[0].min = 2
	q.check(t, []string{"v", "bad"}, rejection(14, 65535))
	q.nodes[0].min = 1
	q.nodes[0].max = 1
	q.check(t, []string{"v", "-a"}, success(0))
	q.check(t, []string{"v", "x", "-a"}, rejection(15, 1))
}

func TestWideIndexes(t *testing.T) {
	q := question{nodes: []node{{path: []string{"v"}, max: 512, slots: []arg{{kind: 6, seps: ":"}}}}}
	s := make([]string, 512)
	s[0] = "v"
	s[511] = strings.Repeat("x", 4094) + ":y"
	q.check(t, s, success(0, candidate{511, 4095, 0}))
	s[511] = "--"
	q.check(t, s, rejection(12, 511))
	q.nodes[0].slots[0] = arg{kind: 1}
	for i := 1; i < 66; i++ {
		s[i] = "x"
	}
	q.check(t, s[:66], rejection(16, 65535))
	q.check(t, s[:67], rejection(13, 66))
}
