package main

import (
	"fmt"
	"strings"
)

// edges makes hand-written questions for places that made questions reach
// rarely or never. Each value stands at a limit and one step beside it.
func edges(yield func([]byte) bool) {
	leaf := func(name string, slots []arg, options ...option) node {
		n := node{path: []string{name}, slots: slots, options: options, flags: dashDash | interleave}
		if len(slots) > 0 {
			n.max = 4
		}
		return n
	}
	text := []arg{{kind: kindText}}
	demo := [][]string{{"demo"}}
	ask := func(t table, stages ...[]string) bool { return yield(encode(t, stages)) }

	// Sums over the whole table and over all stages.
	for _, extra := range []int{-1, 0, 1} {
		lists := table{nodes: []node{leaf("demo", nil)}}
		for i := range 32 {
			lists.nodes = append(lists.nodes, leaf(fmt.Sprint("n", i), []arg{{kind: kindWord, words: repeat("w", 64)}}))
		}
		last := &lists.nodes[32].slots[0]
		if extra < 0 {
			last.words = last.words[1:]
		} else if extra > 0 {
			lists.nodes = append(lists.nodes, leaf("more", []arg{{kind: kindURL, words: repeat("w", extra)}}))
		}
		if !ask(lists, demo...) {
			return
		}
		options := table{nodes: []node{leaf("demo", nil)}}
		for i := range 33 {
			count := 128
			if i == 32 {
				count = extra + 1
			} else if i == 31 {
				count = 127
			}
			var o []option
			for j := range count {
				o = append(o, option{name: fmt.Sprint("--o", j)})
			}
			options.nodes = append(options.nodes, leaf(fmt.Sprint("n", i), nil, o...))
		}
		if !ask(options, demo...) {
			return
		}
		few := table{nodes: []node{leaf("demo", []arg{{kind: kindText}})}}
		few.nodes[0].max = 512
		if !ask(few, repeat("demo", 200), repeat("demo", 312+extra)) || !ask(few, repeat("demo", 512+extra)) {
			return
		}
		if !ask(few, append(repeat(strings.Repeat("b", 4096), 5), strings.Repeat("c", 4096+extra)), []string{"demo", "x"}) {
			return
		}
	}
	// Option names, every byte in first and second place.
	for c := range 256 {
		b := string([]byte{byte(c)})
		for _, name := range []string{"-" + b, "--" + b, "--a" + b, "-" + b + "a", "-a" + b, b + "-a"} {
			for _, flags := range []byte{0, wordStyle} {
				n := leaf("demo", nil, option{name: name})
				n.flags = flags
				if !ask(table{nodes: []node{n}}, []string{"demo", name}, []string{"demo"}) {
					return
				}
			}
		}
		// Node words and verb folders.
		if !ask(table{nodes: []node{leaf("d"+b, nil)}}, []string{"d" + b}) || !ask(table{nodes: []node{leaf(b+"d", nil)}}, []string{b + "d"}) ||
			!ask(table{verbDirs: []string{"/a" + b + "c"}, nodes: []node{leaf("demo", nil)}}, []string{"/a" + b + "c/demo"}, []string{"demo"}) {
			return
		}
		// Values of each kind with this byte in several places.
		var values [][]string
		for _, v := range []string{b, "1" + b, b + "1", "h" + b + "h", b + "://h", "a" + b + "://h", "a://" + b, "a://h" + b, "a:/" + b + "/h"} {
			values = append(values, []string{"demo", "--", v})
		}
		for kind := byte(kindPath); kind <= kindText; kind++ {
			a := arg{kind: kind}
			if kind == kindWord || kind == kindURL {
				a.words = []string{"a", strings.ToLower(b), b + "x"}
				if b == "" {
					a.words = []string{"a"}
				}
			}
			n := leaf("demo", []arg{a})
			if !ask(table{nodes: []node{n}}, values...) {
				return
			}
			n.flags |= stdinDash
			n.slots[0].seps = b
			if !ask(table{nodes: []node{n}}, values...) {
				return
			}
		}
	}
	for _, n := range []int{61, 62, 63, 64} {
		for _, flags := range []byte{0, wordStyle} {
			for _, dash := range []string{"-", "--"} {
				d := leaf("demo", nil, option{name: dash + strings.Repeat("o", n)})
				d.flags = flags
				if !ask(table{nodes: []node{d}}, []string{"demo", dash + strings.Repeat("o", n)}) {
					return
				}
			}
		}
	}
	// Numbers and hosts around their limits.
	var numbers, hosts [][]string
	for n := range 21 {
		for _, sign := range []string{"", "+", "-", "++"} {
			numbers = append(numbers, []string{"demo", "--", sign + strings.Repeat("7", n)})
		}
	}
	for _, n := range []int{0, 1, 252, 253, 254, 255, 256} {
		hosts = append(hosts, []string{"demo", strings.Repeat("h", n)}, []string{"demo", ":" + strings.Repeat("0", n)})
	}
	for len(numbers) > 0 {
		k := min(16, len(numbers))
		if !ask(table{nodes: []node{leaf("demo", []arg{{kind: kindNumber}})}}, numbers[:k]...) {
			return
		}
		numbers = numbers[k:]
	}
	if !ask(table{nodes: []node{leaf("demo", []arg{{kind: kindHost}})}}, hosts...) {
		return
	}
	// Every flag combination of a group and its leaf, with a walk, at two
	// positions.
	for flags := range 256 {
		group := node{path: []string{"tool"}, kind: groupKind, flags: byte(flags), options: []option{{name: "-g"}, {name: "-w", flags: optRecurses}, {name: "-f", flags: follows}, {name: "-s", flags: selector}}}
		for _, own := range []byte{0, interleave | dashDash, stdinDash, pipeStdin, needsSelector, nodeRecurses, nodeSends} {
			show := node{path: []string{"tool", "show"}, flags: own | interleave, max: 3, slots: []arg{{kind: kindPath, flags: 1, seps: "@"}},
				options: []option{{name: "-g"}, {name: "-w", flags: optRecurses}, {name: "-f", flags: follows}, {name: "-s", flags: selector}, {name: "--to", mode: modeEither, arg: arg{kind: kindPath, flags: 1, seps: "="}}}}
			stages := [][]string{{"tool", "-g", "show", "-g"}, {"tool", "show"}, {"tool", "show", "-w"}, {"tool", "-w", "show", "a@b"}, {"tool", "show", "-w", "-"},
				{"tool", "show", "-ws", "--to=a=b=c"}, {"tool", "show", "-w", "--to", "-", "x"}, {"tool", "-f", "show", "-w", "x"}, {"tool", "-s", "show", "x", "--", "-w"}, {"tool", "show", "x", "-w", "y@z"}, {"tool", "show", "-wq"}}
			if !ask(table{nodes: []node{group, show}}, stages...) || !ask(table{nodes: []node{group, show}}, stages[1]) || !ask(table{nodes: []node{group, show}}, stages[4]) {
				return
			}
		}
	}
	_ = text
}
