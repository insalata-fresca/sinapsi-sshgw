package core_test

// Random questions: small tables with few names, so that things collide, and
// stages that are first made to fit the table and then damaged.

import (
	"math/rand/v2"
	"strings"
)

type gen struct{ *rand.Rand }

func newGen(seed uint64) gen { return gen{rand.New(rand.NewPCG(seed, 1))} }

func (g gen) one(l ...string) string  { return l[g.IntN(len(l))] }
func (g gen) in(n int) bool           { return g.IntN(n) == 0 }
func (g gen) some(l ...string) string { return strings.Repeat(g.one(l...), g.IntN(3)) }

// flags sets each of the bits with the chance 1/n.
func (g gen) flags(bits, n int) (f int) {
	for b := range bits {
		if g.in(n) {
			f |= 1 << b
		}
	}
	return f
}

func (g gen) effect() int { return []int{0, 0, 0, 0, 0, 0, 1, 1, 1, 2, 2, 3}[g.IntN(12)] }

func (g gen) arg() (a Arg) {
	a.Kind = []int{PATH, PATH, PATH, NUMBER, WORD, HOST, URL, TEXT, TEXT}[g.IntN(9)]
	if a.Kind == PATH && !g.in(3) {
		a.Flags = TARGET
	}
	if a.Kind == WORD || a.Kind == URL {
		for range g.IntN(4) {
			a.Words = append(a.Words, g.one("on", "off", "https", "x", "HTTP", "-"))
		}
	}
	if g.in(2) {
		a.Seps = g.one("=", "@=", ":", "/", "-", ",,", "o", "\xff")
	}
	return a
}

func (g gen) table() (t Table) {
	for range g.IntN(3) {
		t.VerbDirs = append(t.VerbDirs, g.one("/", "/d", "/d/e", "/...", "/d/e/f"))
	}
	seen := map[string]bool{}
	for range 1 + g.IntN(6) {
		var n Node
		n.Path = []string{g.one("v", "w")}
		for range g.IntN(4) {
			n.Path = append(n.Path, g.one("a", "b"))
		}
		if len(t.Nodes) > 0 && g.in(2) { // a child of a group
			if p := t.Nodes[g.IntN(len(t.Nodes))]; p.Kind == GROUP && len(p.Path) < 4 {
				n.Path = append(append([]string{}, p.Path...), g.one("a", "b"))
			}
		}
		if seen[strings.Join(n.Path, " ")] {
			continue
		}
		seen[strings.Join(n.Path, " ")] = true
		n.Effect = g.effect()
		n.Flags = g.flags(4, 2) | g.flags(8, 8)
		if len(n.Path) < 4 && g.in(3) {
			n.Kind = GROUP
		} else {
			for range g.IntN(4) {
				n.Slots = append(n.Slots, g.arg())
			}
			if len(n.Slots) > 0 {
				n.Max = 1 + g.IntN(4)
				n.Min = g.IntN(min(n.Max, 2) + 1)
			}
		}
		names := map[string]bool{}
		for range g.IntN(7) {
			o := Option{Name: g.one("-a", "-b", "-c", "-d", "-1", "--a", "--ab", "--a-b", "--x"), Mode: g.IntN(5)}
			if n.Flags&WORD_STYLE != 0 && g.in(2) {
				o.Name = g.one("-ab", "-abc", "-a.b", "-x")
			}
			if names[o.Name] {
				continue
			}
			names[o.Name] = true
			if g.in(2) {
				o.Effect = g.effect()
			}
			o.Flags = g.flags(1, 2) | g.flags(5, 6)
			if len(n.Slots) >= 2 && g.in(4) {
				o.Flags |= O_FILLS_FIRST
			}
			if o.Mode != NONE {
				o.Arg = g.arg()
			}
			n.Options = append(n.Options, o)
		}
		t.Nodes = append(t.Nodes, n)
	}
	for i := 0; i < len(t.Nodes); i++ { // mostly every node gets its parent
		if p := t.Nodes[i].Path; len(p) > 1 && !seen[strings.Join(p[:len(p)-1], " ")] && !g.in(8) {
			seen[strings.Join(p[:len(p)-1], " ")] = true
			t.Nodes = append(t.Nodes, Node{Path: p[:len(p)-1], Kind: GROUP, Flags: g.flags(8, 8)})
		}
	}
	return t
}

// value gives a string that mostly fits a.
func (g gen) value(a Arg) string {
	if g.in(25) {
		return g.one("", "-", "--", "-a", "=", "x", "/", "a\x00b", "\xff\xfe", "a=b")
	}
	switch a.Kind {
	case NUMBER:
		return g.one("0", "5", "+7", "123456789012345678")
	case WORD:
		if len(a.Words) > 0 {
			return g.one(a.Words...)
		}
	case HOST:
		return g.one("h", "h.x", ":1", "0-_")
	case URL:
		if len(a.Words) > 0 {
			return g.one(a.Words...) + "://" + g.one("h", "h/a=b", "://", "@")
		}
		return "https://h"
	}
	s := g.some("a", "/", "@") + g.some("=", ":", "@=", ",") + g.some("/", "o", "\xff") + g.some("=", "-", "b")
	if g.in(25) {
		s += strings.Repeat(g.one(a.Seps+"=", ":", "/")[:1], 60+g.IntN(8)) + g.some("a")
	}
	if s == "" {
		s = g.one("p", "-")
	}
	return s
}

func (g gen) optionWords(n Node) []string {
	o := n.Options[g.IntN(len(n.Options))]
	name := o.Name
	if len(name) == 2 && n.Flags&WORD_STYLE == 0 && g.in(2) { // put it into a cluster
		var before string
		for range 1 + g.IntN(3) {
			if p := n.Options[g.IntN(len(n.Options))]; len(p.Name) == 2 && p.Mode == NONE {
				before += p.Name[1:]
			}
		}
		name = "-" + before + name[1:]
	}
	short := !strings.HasPrefix(name, "--") && n.Flags&WORD_STYLE == 0
	attach := func() []string {
		if short && !g.in(12) {
			return []string{name + g.value(o.Arg)}
		}
		return []string{name + "=" + g.value(o.Arg)}
	}
	mode := o.Mode
	if g.in(15) {
		mode = g.IntN(5)
	}
	switch {
	case mode == NONE || mode == OPTIONAL && g.in(2):
		return []string{name}
	case mode == ATTACHED || mode == OPTIONAL || mode == EITHER && g.in(2):
		return attach()
	}
	return []string{name, g.value(o.Arg)}
}

func (g gen) stage(t Table) (words []string) {
	if len(t.Nodes) == 0 {
		return []string{"v"}
	}
	target := t.Nodes[g.IntN(len(t.Nodes))]
	verb := target.Path[0]
	if g.in(8) {
		verb = g.one(append(t.VerbDirs, "/d", "/", "", ".")...) + "/" + verb
		if g.in(2) {
			verb = strings.Replace(verb, "//", "/", 1)
		}
	}
	words = []string{verb}
	for depth := 1; depth <= len(target.Path); depth++ {
		for _, n := range t.Nodes { // the options of the node at this depth
			if strings.Join(n.Path, " ") != strings.Join(target.Path[:depth], " ") || len(n.Options) == 0 {
				continue
			}
			for range g.IntN(3) {
				words = append(words, g.optionWords(n)...)
			}
		}
		if depth < len(target.Path) {
			words = append(words, target.Path[depth])
		}
	}
	if len(target.Slots) > 0 {
		count := target.Min + g.IntN(target.Max-target.Min+1)
		if g.in(15) {
			count = g.IntN(target.Max + 3)
		}
		shift := g.IntN(2)
		for x := range count {
			if g.in(8) && target.Flags&DASHDASH != 0 {
				words = append(words, "--")
			}
			if g.in(5) && len(target.Options) > 0 {
				words = append(words, g.optionWords(target)...)
			}
			words = append(words, g.value(target.Slots[min(x+shift, len(target.Slots)-1)]))
		}
	}
	if g.in(6) {
		g.damage(&words)
	}
	return words
}

func (g gen) damage(words *[]string) {
	w := *words
	i := g.IntN(len(w))
	switch g.IntN(5) {
	case 0: // drop a word
		if len(w) > 1 {
			w = append(w[:i], w[i+1:]...)
		}
	case 1: // insert a word
		w = append(w[:i+1], append([]string{g.one("--", "-", "", "a", "v", "-a", "-ab", "--a", "--ab=x", "-=", "a\x00b")}, w[i+1:]...)...)
	case 2: // repeat a word
		w = append(w[:i+1], w[i:]...)
	case 3: // exchange two words
		j := g.IntN(len(w))
		w[i], w[j] = w[j], w[i]
	case 4: // change a byte
		if b := []byte(w[i]); len(b) > 0 {
			b[g.IntN(len(b))] = "-=/a1A\x00\xff"[g.IntN(8)]
			w[i] = string(b)
		}
	}
	*words = w
}

func (g gen) stages(t Table) (stages [][]string) {
	for range 1 + g.IntN(4) {
		stages = append(stages, g.stage(t))
	}
	return stages
}

// smaller removes some nodes, options, words and verbDirs entries (P4).
func (g gen) smaller(t Table) (s Table) {
	odds := 2 + g.IntN(12)
	keep := func(l []string) (kept []string) {
		for _, w := range l {
			if !g.in(odds) {
				kept = append(kept, w)
			}
		}
		return kept
	}
	arg := func(a Arg) Arg {
		a.Words = keep(a.Words)
		return a
	}
	s.VerbDirs = keep(t.VerbDirs)
	for _, n := range t.Nodes {
		if g.in(odds) {
			continue
		}
		slots, options := n.Slots, n.Options
		n.Slots, n.Options = nil, nil
		for _, a := range slots {
			n.Slots = append(n.Slots, arg(a))
		}
		for _, o := range options {
			if !g.in(odds) {
				o.Arg = arg(o.Arg)
				n.Options = append(n.Options, o)
			}
		}
		s.Nodes = append(s.Nodes, n)
	}
	return s
}
