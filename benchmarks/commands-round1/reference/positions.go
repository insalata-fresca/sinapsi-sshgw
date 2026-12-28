package main

import (
	"fmt"
	"strings"
)

// spots lists the positions in a list of n entries where the deciding entry
// stands: the first sixteen, the middle and the last three.
func spots(n int) []int {
	var out []int
	for p := range n {
		if p < 16 || p == n/2 || p >= n-3 {
			out = append(out, p)
		}
	}
	return out
}

func sizes(limit int, more ...int) []int {
	var out []int
	for n := 1; n <= min(16, limit); n++ {
		out = append(out, n)
	}
	for _, n := range append(more, limit-1, limit) {
		if n > 16 && n <= limit {
			out = append(out, n)
		}
	}
	return out
}

func with(list []string, p int, s string) []string {
	out := append([]string{}, list...)
	out[p] = s
	return out
}

func numbered(prefix string, n int) []string {
	var out []string
	for i := range n {
		out = append(out, fmt.Sprintf("%s%03d", prefix, i))
	}
	return out
}

// positions makes questions in which exactly one entry of a list decides, at
// each early position, in the middle and at the end.
func positions(yield func([]byte) bool) {
	go_on := true
	ask := func(t table, stages ...[]string) {
		if go_on {
			go_on = yield(encode(t, stages))
		}
	}
	leaf := func(name string, n node) node {
		n.path = []string{name}
		if len(n.slots) > 0 && n.max == 0 {
			n.max = 512
		}
		return n
	}
	path := []arg{{kind: kindPath}}
	target := []arg{{kind: kindPath, flags: 1}}
	text := []arg{{kind: kindText}}
	calm := leaf("calm", node{slots: text})

	// Stages: one stage differs from its harmless neighbours.
	others := []node{
		{effect: 1}, {effect: 2}, {effect: 3}, {flags: nodeSends}, {flags: nodeRecurses}, {flags: nodeRecurses | pipeStdin},
		{flags: needsSelector}, {min: 1, max: 2, slots: path}, {flags: nodeRecurses | pipeStdin, slots: target}, {kind: groupKind},
	}
	for _, n := range sizes(16) {
		for p := range n {
			for _, o := range others {
				t := table{nodes: []node{calm, leaf("odd", o)}}
				stages := make([][]string, n)
				for i := range stages {
					stages[i] = []string{"calm", "x"}
				}
				for _, s := range [][]string{{"odd"}, {"odd", "/x"}, {"odd", "-"}, {"none"}, {"calm", "-x"}, {"/no/calm"}} {
					stages[p] = s
					ask(t, stages...)
				}
			}
		}
	}

	// Nodes: the table entry that decides stands at each place.
	for _, n := range sizes(512, 64, 65, 128, 129, 255, 256, 257) {
		for _, p := range spots(n) {
			names := numbered("n", n)
			var t table
			for i, name := range names {
				nd := leaf(name, node{})
				if i == p {
					nd.effect = 2
				}
				t.nodes = append(t.nodes, nd)
			}
			ask(t, []string{names[p]}, []string{names[(p+1)%n]}, []string{names[p] + "x"})
			broken := table{nodes: append([]node{}, t.nodes...)}
			broken.nodes[p].path = []string{"a=b"}
			ask(broken, []string{names[(p+1)%n]})
			broken.nodes[p].path = []string{names[(p+1)%n]}
			ask(broken, []string{names[(p+1)%n]})
			broken.nodes[p] = leaf(names[p], node{min: 1})
			ask(broken, []string{names[(p+1)%n]})
		}
	}

	// Options: in the table at each place, and in the command at each place.
	for _, n := range sizes(128, 32, 33, 64, 65) {
		names := numbered("--o", n)
		for _, p := range spots(n) {
			for _, odd := range []option{{effect: 1}, {effect: 3}, {flags: optSends}, {flags: optRecurses}, {flags: selector}, {mode: modeSeparate, arg: arg{kind: kindNumber}}, {mode: modeEither, arg: arg{kind: kindPath}}} {
				var options []option
				for i, name := range names {
					o := option{name: name}
					if i == p {
						o = odd
						o.name = name
					}
					options = append(options, o)
				}
				base := leaf("demo", node{options: options, slots: target, flags: interleave | needsSelector})
				if odd.flags&selector == 0 {
					base.flags = interleave
				}
				t := table{nodes: []node{calm, base}}
				ask(t, []string{"calm"}, []string{"demo", names[p]}, []string{"demo", names[(p+1)%n]}, append([]string{"demo"}, names...))
				ask(t, append([]string{"demo", "/x"}, names...), append(append([]string{"demo"}, names...), "/x"))
				ask(t, append(append([]string{"demo"}, names...), names[p]), append(append([]string{"demo"}, names...), "--other"))
			}
			bad := leaf("demo", node{})
			for i, name := range names {
				if i == p {
					name = "--a b"
				}
				bad.options = append(bad.options, option{name: name})
			}
			ask(table{nodes: []node{calm, bad}}, []string{"calm"})
		}
	}

	// Short options in one word.
	letters := "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	for _, n := range []int{1, 2, 3, 5, 8, 13, 16, 17, 31, 32, 33, 61, 62} {
		for _, p := range spots(n) {
			for _, odd := range []option{{effect: 2}, {effect: 3}, {flags: optSends}, {mode: modeEither, arg: arg{kind: kindNumber}}, {mode: modeAttached, arg: arg{kind: kindPath}}, {name: "-"}} {
				var options []option
				for i := range n {
					o := option{name: "-" + letters[i:i+1]}
					if i == p {
						if odd.name != "" {
							continue
						}
						o = odd
						o.name = "-" + letters[i:i+1]
					}
					options = append(options, o)
				}
				t := table{nodes: []node{calm, leaf("demo", node{options: options})}}
				ask(t, []string{"calm"}, []string{"demo", "-" + letters[:n]}, []string{"demo", "-" + letters[:n] + letters[p:p+1]})
			}
		}
	}

	// Operands: one of many doesn't fit, or is the only path.
	for _, n := range sizes(500, 63, 64, 65, 128, 255, 256, 257) {
		for _, p := range spots(n) {
			same := repeat("7", n)
			t := table{nodes: []node{leaf("number", node{slots: []arg{{kind: kindNumber}}}), leaf("word", node{slots: []arg{{kind: kindWord, words: []string{"7"}}}}), leaf("sep", node{slots: []arg{{kind: kindText, seps: "@"}}}),
				leaf("path", node{slots: path})}}
			for _, v := range []string{"x", "", "7@/a", "-", "77"} {
				for _, tool := range []string{"number", "word", "sep"} {
					ask(t, append([]string{tool}, with(same, p, v)...))
				}
			}
			if n <= 65 {
				ask(t, append([]string{"path"}, with(same, p, "")...), append([]string{"path"}, numbered("/p", n)...))
				t.nodes[3].flags = stdinDash
				ask(t, append([]string{"path"}, with(same, p, "-")...))
			}
		}
	}

	// Slots.
	for n := 1; n <= 4; n++ {
		for p := range n {
			for shift := range 2 {
				slots := make([]arg, n)
				for i := range slots {
					slots[i] = arg{kind: kindText}
				}
				slots[p] = arg{kind: kindPath, flags: 1}
				nd := leaf("demo", node{slots: slots, flags: nodeRecurses | interleave, options: []option{{name: "-e", flags: fillsFirst, mode: modeEither, arg: arg{kind: kindText}}}})
				if n < 2 {
					nd.options = nil
				}
				for k := range 7 {
					w := append([]string{"demo"}, numbered("/s", k)...)
					if shift == 1 && n > 1 {
						w = append(w, "-ex")
					}
					ask(table{nodes: []node{calm, nd}}, []string{"calm"}, w)
				}
			}
		}
	}

	// Lists of allowed words and folders.
	for _, n := range sizes(64, 32, 33) {
		words := numbered("w", n)
		for _, p := range spots(n) {
			for _, kind := range []byte{kindWord, kindURL} {
				a := arg{kind: kind, words: words}
				tail := ""
				if kind == kindURL {
					tail = "://h"
				}
				t := table{nodes: []node{leaf("demo", node{slots: []arg{a}, options: []option{{name: "--v", mode: modeEither, arg: a}}})}}
				ask(t, []string{"demo", words[p] + tail}, []string{"demo", words[p] + "x" + tail}, []string{"demo", words[p][:3] + tail}, []string{"demo", "--v=" + words[p] + tail}, []string{"demo", "--v", words[p] + tail})
				t.nodes[0].slots[0].words = with(words, p, "")
				ask(t, []string{"demo"})
			}
		}
	}
	for n := 1; n <= 8; n++ {
		dirs := numbered("/d", n)
		for p := range n {
			ask(table{verbDirs: dirs, nodes: []node{calm}}, []string{dirs[p] + "/calm"}, []string{dirs[p] + "/x/calm"}, []string{"/calm"}, []string{dirs[p][1:] + "/calm"})
			ask(table{verbDirs: with(dirs, p, "/"), nodes: []node{calm}}, []string{dirs[p] + "/calm"}, []string{"/calm"}, []string{"calm"})
			ask(table{verbDirs: with(dirs, p, "/a/../b"), nodes: []node{calm}}, []string{"calm"})
		}
	}

	// Depth: the property sits on one level of the walk.
	for depth := 1; depth <= 4; depth++ {
		full := []string{"a", "b", "c", "d"}[:depth]
		for p := range depth {
			for _, odd := range []node{{effect: 1}, {effect: 3}, {flags: nodeSends}, {flags: nodeRecurses}, {flags: needsSelector}, {flags: pipeStdin | nodeRecurses}, {flags: wordStyle}, {flags: stdinDash}} {
				for _, o := range []option{{name: "-o"}, {name: "-o", effect: 2}, {name: "-o", effect: 3}, {name: "-o", flags: selector}, {name: "-o", flags: optRecurses}, {name: "-o", flags: follows | optRecurses}, {name: "-o", flags: repeatable}} {
					var t table
					t.nodes = append(t.nodes, calm)
					for i := range depth {
						nd := node{kind: groupKind}
						if i == p {
							nd = odd
							nd.kind = groupKind
							nd.options = []option{o}
						}
						if i == depth-1 {
							nd.kind, nd.slots, nd.max = leafKind, target, 3
						}
						nd.path = append([]string{}, full[:i+1]...)
						t.nodes = append(t.nodes, nd)
					}
					for at := range depth {
						w := append(append(append([]string{}, full[:at+1]...), "-o"), full[at+1:]...)
						ask(t, w, append(append([]string{}, w...), "/x"), append(append([]string{}, w...), "-"), append(append(append([]string{}, full[:at+1]...), "-o", "-o"), full[at+1:]...))
					}
				}
			}
		}
	}

	// Strings that differ in one byte at each place.
	for _, kind := range []string{"node", "sub", "option", "word", "url", "dir"} {
		limit := map[string]int{"node": 64, "sub": 64, "option": 64, "word": 64, "url": 64, "dir": 256}[kind]
		for _, n := range sizes(limit, 31, 32, 33, 127, 128, 129) {
			if n < 4 {
				continue
			}
			for p := 3; p < n; p++ {
				if p >= 20 && p != n/2 && p < n-3 {
					continue
				}
				good := strings.Repeat("k", n)
				change := func(s string) string { return s[:p] + "m" + s[p+1:] }
				var t table
				var words func(s string) []string
				switch kind {
				case "node":
					t.nodes = []node{leaf(good, node{}), leaf(change(good), node{effect: 2})}
					words = func(s string) []string { return []string{s} }
				case "sub":
					t.nodes = []node{{path: []string{"g"}, kind: groupKind}, {path: []string{"g", good}, effect: 1}}
					words = func(s string) []string { return []string{"g", s} }
				case "option":
					good = "--" + good[2:]
					t.nodes = []node{leaf("demo", node{options: []option{{name: good}, {name: change(good), effect: 3}}})}
					words = func(s string) []string { return []string{"demo", s} }
				case "word", "url":
					k, tail := byte(kindWord), ""
					if kind == "url" {
						k, tail = kindURL, "://h"
					}
					t.nodes = []node{leaf("demo", node{slots: []arg{{kind: k, words: []string{good}}}})}
					words = func(s string) []string { return []string{"demo", s + tail} }
				case "dir":
					good = "/" + good[1:]
					t.verbDirs, t.nodes = []string{good}, []node{calm}
					words = func(s string) []string { return []string{s + "/calm"} }
				}
				ask(t, words(good), words(change(good)), words(good[:p]), words(good+"k"))
			}
		}
	}

	// One odd byte or separator at each place of a value.
	for _, n := range sizes(253, 17, 18, 63, 64, 65, 127, 128, 129) {
		for _, p := range spots(n) {
			for _, v := range []struct {
				kind byte
				fill string
				odd  []string
				head string
			}{{kindHost, "h", []string{"/", " ", "\x80", ":"}, ""}, {kindNumber, "7", []string{"x", "-", "\x00"}, ""}, {kindURL, "u", []string{"{", " ", "\\", "\x7f"}, "s://"}, {kindText, "t", []string{"@", ":", ",", "+"}, ""}, {kindPath, "/", []string{"@", ",", "\x00"}, ""}} {
				a := arg{kind: v.kind, seps: "@:,+"}
				if v.kind == kindURL {
					a.words = []string{"s"}
				}
				t := table{nodes: []node{leaf("demo", node{slots: []arg{a}, options: []option{{name: "--v", mode: modeEither, arg: a}, {name: "-v", mode: modeEither, arg: a}}})}}
				fill := strings.Repeat(v.fill, n)
				for _, odd := range v.odd {
					s := v.head + fill[:p] + odd + fill[p+1:]
					ask(t, []string{"demo", s}, []string{"demo", "--v=" + s}, []string{"demo", "-v" + s}, []string{"demo", v.head + fill})
				}
			}
		}
	}
	for _, p := range []int{255, 256, 257, 1000, 4000, 4090, 4094, 4095} {
		s := strings.Repeat("t", 4096)
		ask(table{nodes: []node{leaf("demo", node{slots: []arg{{kind: kindText, seps: "@"}}})}}, []string{"demo", s[:p] + "@" + s[p+1:]}, []string{"demo", s})
	}
	for n := 1; n <= 4; n++ {
		for p := range n {
			for _, c := range "@:,+" {
				ask(table{nodes: []node{leaf("demo", node{slots: []arg{{kind: kindText, seps: "@:,+"[:n]}}})}}, []string{"demo", "a" + string(c) + "b", "@:,+"[p:p+1] + "c"})
			}
		}
	}
}
