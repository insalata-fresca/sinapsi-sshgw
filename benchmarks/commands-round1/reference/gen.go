package main

import (
	"math/rand/v2"
	"strings"
)

// generator makes question bodies from a seed: mostly valid ones with words
// that fit the table, some with a bad table, a limit or a broken encoding.
type generator struct{ r *rand.Rand }

func newGenerator(seed uint64) *generator {
	return &generator{rand.New(rand.NewPCG(seed, 0x5367c0de))}
}

func (g *generator) chance(percent int) bool { return g.r.IntN(100) < percent }
func pick[T any](g *generator, l []T) T      { return l[g.r.IntN(len(l))] }

var labels = strings.Fields("demo scan walk tool show send set get list a b c x1 data-set v.2 A_b")
var shortNames = strings.Fields("-a -b -c -n -r -x -0 -Z")
var longNames = strings.Fields("--alpha --alpha-two --mode --color --from --head --push --x --a.b --no_way")
var styledNames = strings.Fields("-name -type -maxdepth -a -print0 -x.y --long")
var wordLists = strings.Fields("on off fast slow https http never auto a = x@y")
var values = []string{"", "-", "a", "/demo/a", "on", "off", "fast", "https://h.invalid/a", "HTTP://h/x", "https://", "http://{a}", "5", "-5", "+7",
	"123456789012345678", "1234567890123456789", "k=/v", "a@b=c", "@@", "h.invalid", "::1", ".h", "h/1", "\x00", "\xff\xfe", "--", "---", "-ab", "--alpha", "--mode=fast", "a b", "\n", "://x", "x://y"}

func (g *generator) arg() arg {
	a := arg{kind: byte(1 + g.r.IntN(6))}
	if a.kind == kindPath && g.chance(50) {
		a.flags = 1
	}
	if g.chance(30) {
		a.seps = pick(g, []string{"@", "=", "@=", ":/", "\x00", "a", ",@=:"})
	}
	if a.kind == kindWord || a.kind == kindURL {
		for range g.r.IntN(4) {
			a.words = append(a.words, pick(g, wordLists))
		}
	}
	return a
}

func (g *generator) table() table {
	var t table
	for range g.r.IntN(3) {
		t.verbDirs = append(t.verbDirs, pick(g, []string{"/", "/bin", "/demo/bin", "/a/b/c"}))
	}
	add := func(path []string, kind byte) {
		n := node{path: path, kind: kind, flags: byte(g.r.Uint32())}
		if g.chance(40) {
			n.flags &= dashDash | interleave | wordStyle | stdinDash
		}
		if g.chance(30) {
			n.effect = byte(g.r.IntN(4))
		}
		if kind == leafKind {
			for range g.r.IntN(5) {
				n.slots = append(n.slots, g.arg())
			}
			if len(n.slots) > 0 {
				n.max = 1 + g.r.IntN(5)
				n.min = g.r.IntN(min(n.max, 3) + 1)
			}
		}
		names := map[string]bool{}
		for range g.r.IntN(8) {
			list := longNames
			if n.flags&wordStyle != 0 {
				list = styledNames
			} else if g.chance(60) {
				list = shortNames
			}
			name := pick(g, list)
			if names[name] {
				continue
			}
			names[name] = true
			o := option{name: name, mode: byte(g.r.IntN(5)), flags: byte(g.r.IntN(64)) & byte(g.r.IntN(64))}
			if n.kind == groupKind || len(n.slots) < 2 {
				o.flags &^= fillsFirst
			}
			if g.chance(25) {
				o.effect = byte(g.r.IntN(4))
			}
			if o.mode != modeNone {
				o.arg = g.arg()
			}
			n.options = append(n.options, o)
		}
		t.nodes = append(t.nodes, n)
	}
	seen := map[string]bool{}
	for range 1 + g.r.IntN(4) {
		verb := pick(g, labels)
		if seen[verb] {
			continue
		}
		seen[verb] = true
		if g.chance(65) {
			add([]string{verb}, leafKind)
			continue
		}
		add([]string{verb}, groupKind)
		for range 1 + g.r.IntN(3) {
			sub := pick(g, labels)
			if seen[verb+"/"+sub] {
				continue
			}
			seen[verb+"/"+sub] = true
			kind := byte(leafKind)
			if g.chance(15) {
				kind = groupKind
			}
			add([]string{verb, sub}, kind)
			if kind == groupKind {
				add([]string{verb, sub, pick(g, labels)}, leafKind)
			}
		}
	}
	return t
}

func (g *generator) value(a arg) string {
	if g.chance(20) {
		return pick(g, values)
	}
	switch a.kind {
	case kindPath:
		return pick(g, []string{"a", "/demo/a", "-", "x@/y=z", "a@"})
	case kindNumber:
		return pick(g, []string{"0", "5", "+7", "123456789012345678"})
	case kindWord:
		if len(a.words) > 0 {
			return pick(g, a.words)
		}
	case kindHost:
		return pick(g, []string{"h.invalid", "::1", "h", strings.Repeat("h", 253), strings.Repeat("h", 254)})
	case kindURL:
		if len(a.words) > 0 {
			return pick(g, []string{"", "", "X"}) + pick(g, a.words) + "://h/a@b=c"
		}
	}
	return pick(g, []string{"text", "", "k=@/v", "@=@="})
}

// stage walks the table and spells mostly what it allows.
func (g *generator) stage(t table) []string {
	n := &t.nodes[g.r.IntN(len(t.nodes))]
	verb := n.path[0]
	if g.chance(12) {
		verb = pick(g, []string{"/", "/bin/", "/demo/bin/", "//", "./", "/a/b/c/", ""}) + verb
	}
	if g.chance(3) {
		verb = pick(g, values)
	}
	out := []string{verb}
	node := t.find(n.path[0])
	if node == nil {
		return out
	}
	rest := n.path[1:]
	for step := 0; step < 10 && len(out) < 14; step++ {
		switch {
		case len(node.options) > 0 && g.chance(55):
			o := pick(g, node.options)
			w := o.name
			v := g.value(o.arg)
			short := len(w) == 2 && node.flags&wordStyle == 0
			if short && g.chance(30) {
				w += pick(g, node.options).name[1:]
			}
			switch {
			case o.mode == modeNone && !short && g.chance(6):
				out = append(out, w+"="+v)
			case o.mode == modeNone:
				out = append(out, w)
			case o.mode == modeSeparate, o.mode == modeEither && g.chance(50), g.chance(5):
				out = append(out, w, v)
			case o.mode == modeOptional && g.chance(40):
				out = append(out, w)
			case short:
				out = append(out, w+v)
			default:
				out = append(out, w+"="+v)
			}
		case node.kind == groupKind && len(rest) > 0:
			next := t.find(append(append([]string{}, node.path...), rest[0])...)
			out = append(out, rest[0])
			rest = rest[1:]
			if next == nil {
				return out
			}
			node = next
		case g.chance(6):
			out = append(out, pick(g, []string{"--", "-", "--nope", "-q", "nope", "--alph"}))
		case node.kind == leafKind && len(node.slots) > 0 && g.chance(70):
			out = append(out, g.value(pick(g, node.slots)))
		case g.chance(40):
			return out
		}
	}
	return out
}

func (g *generator) smaller(t table) table {
	var out table
	for _, d := range t.verbDirs {
		if g.chance(80) {
			out.verbDirs = append(out.verbDirs, d)
		}
	}
	trim := func(a arg) arg {
		var keep []string
		for _, w := range a.words {
			if g.chance(80) {
				keep = append(keep, w)
			}
		}
		a.words = keep
		return a
	}
	for _, n := range t.nodes {
		if g.chance(10) {
			continue
		}
		var options []option
		for _, o := range n.options {
			if g.chance(80) {
				o.arg = trim(o.arg)
				options = append(options, o)
			}
		}
		n.options = options
		slots := make([]arg, len(n.slots))
		for i, s := range n.slots {
			slots[i] = trim(s)
		}
		n.slots = slots
		out.nodes = append(out.nodes, n)
	}
	return out
}

func (g *generator) spoil(t *table) {
	n := &t.nodes[g.r.IntN(len(t.nodes))]
	switch g.r.IntN(12) {
	case 0:
		t.nodes = append(t.nodes, *n)
	case 1:
		n.path = []string{pick(g, []string{"", "a b", "-a", "a/b", "a=b", "\x7f", "a\x80"})}
	case 2:
		n.options = append(append([]option{}, n.options...), option{name: pick(g, []string{"-ab", "--", "---a", "-", "a", "--a b", "-_", "--" + strings.Repeat("a", 62), "--" + strings.Repeat("a", 61) + "/", "-\xff"})})
	case 3:
		if len(n.options) > 0 {
			n.options = append(append([]option{}, n.options...), n.options[0])
		}
	case 4:
		n.min = n.max + 1
	case 5:
		n.max = pick(g, []int{0, 512, 513, 65535})
	case 6:
		n.slots = nil
	case 7:
		n.kind ^= 1
	case 8:
		n.slots = []arg{{kind: kindText, flags: 1}}
		n.max = 1
	case 9:
		n.slots = []arg{{kind: pick(g, []byte{kindText, kindWord}), words: []string{pick(g, []string{"", "a"})}}}
		n.max = 1
	case 10:
		t.verbDirs = append(append([]string{}, t.verbDirs...), pick(g, []string{"", "/a/", "a", "/a//b", "/..", "/.", "/a b", "//", "/a/../b", "/..."}))
	case 11:
		n.options = append(append([]option{}, n.options...), option{name: "--fill", flags: fillsFirst})
	}
}

func repeat[T any](v T, n int) []T {
	out := make([]T, n)
	for i := range out {
		out[i] = v
	}
	return out
}

func (g *generator) edge(t *table, stages *[][]string) {
	n := &t.nodes[g.r.IntN(len(t.nodes))]
	extra := g.r.IntN(2) // at the limit or one above it
	switch g.r.IntN(14) {
	case 0:
		*stages = repeat([]string{"demo"}, 16+extra)
	case 1:
		*stages = [][]string{repeat("demo", 512+extra)}
	case 2:
		*stages = [][]string{{"demo", strings.Repeat("a", 4096+extra)}}
	case 3:
		*stages = [][]string{append(repeat(strings.Repeat("b", 4096), 6), strings.Repeat("c", extra))}
	case 4:
		t.verbDirs = repeat("/bin", 8+extra)
	case 5:
		t.verbDirs = []string{"/" + strings.Repeat("d", 255+extra)}
	case 6:
		n.path = repeat("p", 4+extra)
	case 7:
		n.path = []string{strings.Repeat("v", 64+extra)}
	case 8:
		n.slots, n.kind, n.min, n.max = repeat(arg{kind: kindText}, 4+extra), leafKind, 0, 9
	case 9:
		n.options = append(append([]option{}, n.options...), option{name: "--seps", mode: modeEither, arg: arg{kind: kindText, seps: strings.Repeat("@", 4+extra)}})
	case 10:
		n.options = append(append([]option{}, n.options...), option{name: "--words", mode: modeEither, arg: arg{kind: kindWord, words: repeat("w", 64+extra)}})
	case 11:
		var many []option
		for i := range 128 + extra {
			many = append(many, option{name: "--o" + string(rune('a'+i/26)) + string(rune('a'+i%26))})
		}
		n.options = many
	case 12:
		last := *n
		last.path, last.options, last.kind, last.min, last.max, last.slots = nil, nil, groupKind, 0, 0, nil
		for i := len(t.nodes); i < 512+extra; i++ {
			c := last
			c.path = []string{"n" + string(rune('a'+i/676)) + string(rune('a'+i/26%26)) + string(rune('a'+i%26))}
			t.nodes = append(t.nodes, c)
		}
	case 13:
		n.options = append(append([]option{}, n.options...), option{name: "--word", mode: modeEither, arg: arg{kind: kindWord, words: []string{strings.Repeat("w", 64+extra)}}})
	}
}

// body returns one request body.
func (g *generator) body() []byte {
	t := g.table()
	var stages [][]string
	for pos := range 1 + g.r.IntN(4) {
		s := g.stage(t)
		// Half of the stages should be understood, or most answers would
		// only test the first refusal.
		if g.chance(60) {
			for range 40 {
				if t.read(s, pos).class < 4 {
					break
				}
				s = g.stage(t)
			}
		}
		stages = append(stages, s)
	}
	if g.chance(1) {
		stages = nil
	}
	if g.chance(5) {
		g.spoil(&t)
	}
	if g.chance(5) {
		g.edge(&t, &stages)
	}
	if g.chance(1) {
		n := &t.nodes[0]
		n.kind, n.min, n.max, n.flags = leafKind, 0, 9, n.flags&^(nodeRecurses|nodeSends|needsSelector)
		n.effect, n.options = 0, nil
		n.slots = []arg{{kind: kindText, seps: "@"}}
		stages = [][]string{{n.path[0], strings.Repeat("@", 60+g.r.IntN(10)) + "x"}}
	}
	b := encode(t, stages)
	switch {
	case g.chance(2):
		return b[:g.r.IntN(len(b)-1)+1]
	case g.chance(2):
		return append(b, byte(g.r.Uint32()))
	case g.chance(4):
		for range 1 + g.r.IntN(3) {
			b[g.r.IntN(len(b))] = byte(g.r.Uint32())
		}
	case g.chance(1):
		b = make([]byte, 1+g.r.IntN(400))
		for i := range b {
			b[i] = byte(g.r.Uint32())
		}
		if g.chance(70) {
			b[0] = 1
		}
	}
	return b
}
