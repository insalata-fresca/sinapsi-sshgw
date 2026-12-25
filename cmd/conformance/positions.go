//go:build linux

package main

import (
	"bytes"
	"strings"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

// Each list gets a working context, a neutral filler and one decisive
// element. Keep the context fixed when testing the counterfactual.
type field struct {
	op     p.Op
	name   string
	limit  int
	hit    string
	encode func([]string) []byte
}

func fields() []field {
	root := []string{folder}
	read := "cat " + file
	cmd := p.CommandsQuestion{Command: read, Stages: [][]string{{"cat", file}}}
	w := p.WritesQuestion{Command: "touch " + file, Policy: p.WritePolicy{Roots: root}}
	return []field{
		{1, "protected", 256, file, func(v []string) []byte { return paths(file, p.Lists{Protected: v}) }},
		{1, "safe", 32, file, func(v []string) []byte { return paths(file, p.Lists{Safe: v, Protected: rootGlob()}) }},
		{1, "globalDeny", 256, file, func(v []string) []byte { return paths(file, p.Lists{GlobalDeny: v}) }},
		{1, "override", 255, file, func(v []string) []byte { return paths(file, p.Lists{GlobalAllowOverride: v, GlobalDeny: rootGlob()}) }},
		{1, "allow", 256, file, func(v []string) []byte { return paths(file, p.Lists{Allow: v}) }},
		{1, "deny", 256, file, func(v []string) []byte { return paths(file, p.Lists{Deny: v}) }},
		{4, "allow", 1024, file, func(v []string) []byte { q := cmd; q.Allow = v; return commands(q) }},
		{4, "deny", 1024, file, func(v []string) []byte { q := cmd; q.Deny = v; return commands(q) }},
		{5, "allow", 1024, file, func(v []string) []byte { q := w; q.Allow = v; return writes(q) }},
		{5, "deny", 1024, file, func(v []string) []byte { q := w; q.Deny = v; return writes(q) }},
		{5, "prefixes", 1024, "touch", func(v []string) []byte { q := w; q.Policy.Prefixes = v; return writes(q) }},
		{5, "tokens", 1024, "note", func(v []string) []byte { q := w; q.Policy.Tokens = v; return writes(q) }},
		{5, "units", 1024, "orchid", func(v []string) []byte {
			q := w
			q.Command = "systemctl restart orchid"
			q.Policy.Units = v
			return writes(q)
		}},
		{5, "roots", 1024, folder, func(v []string) []byte { q := w; q.Policy.Roots = v; return writes(q) }},
		{5, "site", 1024, "note", func(v []string) []byte { q := w; q.Policy.SiteWords = v; return writes(q) }},
		{6, "words", 1024, "note", func(v []string) []byte { return names(file, v) }},
		{7, "allow", 1024, file, func(v []string) []byte { return uploads(p.UploadsQuestion{Path: file, Allow: v}) }},
		{7, "deny", 1024, file, func(v []string) []byte { return uploads(p.UploadsQuestion{Path: file, Deny: v}) }},
		{7, "words", 1024, "note", func(v []string) []byte { return uploads(p.UploadsQuestion{Path: file, Words: v}) }},
		{8, "roots", 1024, folder, func(v []string) []byte { return parents(p.ParentsQuestion{File: file, Parent: folder, Roots: v}) }},
		{8, "words", 1024, "note", func(v []string) []byte {
			return parents(p.ParentsQuestion{File: file, Parent: folder, Roots: root, Words: v})
		}},
	}
}

func rootGlob() []string { return []string{folder + "/**"} }

// Include both sides of common chunk boundaries, plus short lists where
// the same entry is last. Indices are zero based.
func indices(n int) []int {
	var out []int
	for i := range n {
		if i <= 16 || i == n/2 || i == n/2-1 || i >= n-2 || i&(i-1) == 0 || (i+1)&i == 0 {
			out = append(out, i)
		}
	}
	return out
}

func (e *exam) positions() {
	ask := func(q []byte) { e.compare("positions", q) }
	for _, f := range fields() {
		if !e.selected(f.op) {
			continue
		}
		for _, n := range []int{17, f.limit} {
			v := repeat("/other", n)
			ask(f.encode(v))
			for _, i := range indices(n) {
				v[i] = f.hit
				ask(f.encode(v))
				if i > 0 {
					ask(f.encode(v[:i+1]))
				}
				v[i] = "/other"
			}
		}
	}
	for _, i := range indices(p.MaxStages) {
		// An isolated lexer refusal at any stage must survive the entire pipeline.
		parts := repeat("echo", p.MaxStages)
		parts[i] = "echo *"
		ask(words(strings.Join(parts, "|")))
		ask(verdict(strings.Join(parts, "|"), 0, nil))
		stages := repeat("echo", p.MaxStages)
		stages[i] = "orchid"
		s := strings.Join(stages, "|")
		ask(words(s))
		cl := make([]byte, p.MaxStages)
		for c := byte(1); c <= 5; c++ {
			cl[i] = c
			ask(verdict(s, 0, cl))
		}
		argv := make([][]string, len(stages))
		for j, a := range stages {
			argv[j] = []string{a}
		}
		ask(commands(p.CommandsQuestion{Command: s, Stages: argv}))
		stages[i] = "echo note"
		ask(writes(p.WritesQuestion{Command: strings.Join(stages, "|"), Policy: p.WritePolicy{SiteWords: []string{"note"}}}))
	}
	for _, i := range indices(p.MaxWords) {
		a := repeat("blue", p.MaxWords)
		a[0] = "echo"
		a[i] = "*"
		ask(words(strings.Join(a, " ")))
		ask(verdict(strings.Join(a, " "), 0, nil))
		a[i] = file
		s := strings.Join(a, " ")
		ask(words(s))
		ask(commands(p.CommandsQuestion{Command: s, Stages: [][]string{a}, Deny: []string{file}}))
		ask(writes(p.WritesQuestion{Command: s, Read: p.Allow, Policy: p.WritePolicy{Tokens: []string{"note"}}}))
		// One of the 512 words is the verb.
		if i < 511 {
			paths := repeat("/tmp/a", 511)
			paths[i] = "/tmp/b"
			ask(writes(p.WritesQuestion{Command: "touch " + strings.Join(paths, " "), Policy: p.WritePolicy{Roots: []string{"/tmp"}}}))
		}
	}
}

func (e *exam) malformed() {
	bad := func(q []byte) { e.check("malformed", "spec", q, []byte{1}) }
	for _, op := range append([]p.Op{p.OpHello}, e.ops...) {
		q := sample(op)
		for i := 1; i < len(q); i++ {
			bad(q[:i])
		}
		bad(append(q, 0))
		if op != p.OpHello {
			bad(append([]byte{byte(op), 255, 255}, q[3:]...))
		}
	}
	bad(commands(p.CommandsQuestion{Stages: [][]string{{"echo"}, {}}}))
	bad(verdict("", 2, nil))
	bad(verdict("a", 0, []byte{5, 6}))
	for _, n := range []int{5, 10, 13} {
		b := writes(p.WritesQuestion{})
		b[n] = 2
		if n == 5 {
			b[n] = 3
		}
		bad(b)
		b[n] = 255
		bad(b)
	}
	for _, offset := range []int{10, 13} {
		q := p.WritesQuestion{}
		if offset == 10 {
			q.Policy.Prefixes = []string{"x"}
		} else {
			q.Policy.Tokens = []string{"x"}
		}
		b := writes(q)
		b[offset] = 0
		bad(b)
	}
	for _, f := range fields() {
		if !e.selected(f.op) {
			continue
		}
		q := f.encode([]string{strings.Repeat("a", 4097)})
		bad(append(q, 0))
		bad(q[:len(q)-1])
		if f.name == "allow" || f.name == "deny" || f.op == 1 {
			e.check("malformed", "spec", f.encode([]string{"a", "\xff"}), []byte{4})
			e.check("malformed", "spec", f.encode([]string{"\xff", strings.Repeat("a", 4097)}), []byte{3})
		}
	}
	e.check("malformed", "spec", bytes.Repeat([]byte{255}, int(e.h.MaxFrame)), []byte{2})
}
