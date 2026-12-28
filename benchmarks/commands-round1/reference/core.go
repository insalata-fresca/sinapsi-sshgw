// Reference for commands-spec.md. Written by the Lead from the text. It is
// not shown to the blind builders.
package main

import (
	"bytes"
	"encoding/binary"
	"strings"
)

const maxFrame = 262144

const (
	leafKind = iota
	groupKind
)

const (
	dashDash = 1 << iota
	interleave
	wordStyle
	stdinDash
	nodeSends
	nodeRecurses
	needsSelector
	pipeStdin
)

const (
	repeatable = 1 << iota
	optSends
	optRecurses
	follows
	selector
	fillsFirst
)

const (
	modeNone = iota
	modeAttached
	modeSeparate
	modeEither
	modeOptional
)

const (
	kindPath = 1 + iota
	kindNumber
	kindWord
	kindHost
	kindURL
	kindText
)

type arg struct {
	kind, flags byte
	seps        string
	words       []string
}
type option struct {
	name                string
	mode, effect, flags byte
	arg                 arg
}
type node struct {
	path                []string
	kind, effect, flags byte
	min, max            int
	slots               []arg
	options             []option
}
type table struct {
	verbDirs []string
	nodes    []node
}
type pathRef struct {
	word, offset int
	recursive    bool
}
type entry struct {
	class, code, detail byte
	word                int
	paths               []pathRef
}

const noWord = 0xFFFF

type decoder struct {
	b   []byte
	bad bool
	big bool
}

func (d *decoder) take(n int) []byte {
	if d.bad || n > len(d.b) {
		d.bad = true
		return nil
	}
	out := d.b[:n]
	d.b = d.b[n:]
	return out
}
func (d *decoder) u8(max byte) byte {
	b := d.take(1)
	if b == nil {
		return 0
	}
	if b[0] > max {
		d.bad = true
	}
	return b[0]
}
func (d *decoder) u16() int {
	b := d.take(2)
	if b == nil {
		return 0
	}
	return int(binary.BigEndian.Uint16(b))
}
func (d *decoder) str(limit int) string {
	n := d.u16()
	b := d.take(n)
	if n > limit {
		d.big = true
	}
	return string(b)
}
func (d *decoder) strs(count, limit int) []string {
	n := d.u16()
	if n > count {
		d.big = true
	}
	var out []string
	for i := 0; i < n && !d.bad; i++ {
		out = append(out, d.str(limit))
	}
	return out
}

func (d *decoder) arg(listed *int) arg {
	a := arg{kind: d.u8(kindText), flags: d.u8(1)}
	if a.kind == 0 {
		d.bad = true
	}
	a.seps = d.str(4)
	a.words = d.strs(64, 64)
	*listed += len(a.words)
	return a
}

func decode(b []byte) (t table, stages [][]string, d *decoder) {
	d = &decoder{b: b}
	listed, options := 0, 0
	t.verbDirs = d.strs(8, 256)
	n := d.u16()
	if n > 512 {
		d.big = true
	}
	for i := 0; i < n && !d.bad; i++ {
		var nd node
		nd.path = d.strs(4, 64)
		if len(nd.path) == 0 {
			d.bad = true
		}
		nd.kind, nd.effect, nd.flags = d.u8(1), d.u8(3), d.u8(255)
		nd.min, nd.max = d.u16(), d.u16()
		m := d.u16()
		if m > 4 {
			d.big = true
		}
		for j := 0; j < m && !d.bad; j++ {
			nd.slots = append(nd.slots, d.arg(&listed))
		}
		m = d.u16()
		options += m
		if m > 128 || options > 4096 {
			d.big = true
		}
		for j := 0; j < m && !d.bad; j++ {
			o := option{name: d.str(64), mode: d.u8(4), effect: d.u8(3), flags: d.u8(63)}
			if o.mode != modeNone {
				o.arg = d.arg(&listed)
			}
			nd.options = append(nd.options, o)
		}
		t.nodes = append(t.nodes, nd)
	}
	if listed > 2048 {
		d.big = true
	}
	n = d.u16()
	if n > 16 {
		d.big = true
	}
	words, size := 0, 0
	for i := 0; i < n && !d.bad; i++ {
		s := d.strs(512, 4096)
		if len(s) == 0 {
			d.bad = true
		}
		words += len(s)
		for _, w := range s {
			size += len(w)
		}
		stages = append(stages, s)
	}
	if words > 512 || size > 24576 {
		d.big = true
	}
	if len(d.b) != 0 {
		d.bad = true
	}
	return t, stages, d
}

func visible(s string) bool {
	for i := range len(s) {
		if s[i] < 0x21 || s[i] > 0x7E {
			return false
		}
	}
	return true
}
func alnum(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func (a arg) valid() bool {
	if a.flags&1 != 0 && a.kind != kindPath || len(a.words) > 0 && a.kind != kindWord && a.kind != kindURL {
		return false
	}
	for _, w := range a.words {
		if w == "" {
			return false
		}
	}
	return true
}

func optionName(s string, wordStyled bool) bool {
	body := ""
	switch {
	case strings.HasPrefix(s, "--"):
		body = s[2:]
		if body == "" || body[0] == '-' {
			return false
		}
	case len(s) == 2 && s[0] == '-':
		return alnum(s[1])
	case wordStyled && len(s) > 2 && s[0] == '-':
		body = s[1:]
		if !alnum(body[0]) {
			return false
		}
	default:
		return false
	}
	if len(body) > 62 {
		return false
	}
	for i := range len(body) {
		if !alnum(body[i]) && strings.IndexByte("._-", body[i]) < 0 {
			return false
		}
	}
	return true
}

func (t table) valid() bool {
	for _, d := range t.verbDirs {
		if d == "/" {
			continue
		}
		if d == "" || d[0] != '/' || !visible(d) {
			return false
		}
		for _, part := range strings.Split(d[1:], "/") {
			if part == "" || part == "." || part == ".." {
				return false
			}
		}
	}
	paths := map[string]bool{}
	for _, n := range t.nodes {
		for _, w := range n.path {
			if w == "" || !visible(w) || strings.ContainsAny(w, "/=") || w[0] == '-' {
				return false
			}
		}
		key := strings.Join(n.path, "/")
		if paths[key] {
			return false
		}
		paths[key] = true
		names := map[string]bool{}
		fills := false
		for _, o := range n.options {
			if names[o.name] || !optionName(o.name, n.flags&wordStyle != 0) || o.mode != modeNone && !o.arg.valid() {
				return false
			}
			names[o.name] = true
			fills = fills || o.flags&fillsFirst != 0
		}
		for _, s := range n.slots {
			if !s.valid() {
				return false
			}
		}
		if n.kind == leafKind {
			if n.min > n.max || n.max > 512 || (len(n.slots) == 0) != (n.max == 0) || fills && len(n.slots) < 2 {
				return false
			}
		} else if n.min != 0 || n.max != 0 || len(n.slots) != 0 || fills {
			return false
		}
	}
	return true
}

func in(v string, a arg, n *node) bool {
	switch a.kind {
	case kindPath:
		return v != "" && (v != "-" || n.flags&stdinDash != 0)
	case kindNumber:
		if v != "" && (v[0] == '+' || v[0] == '-') {
			v = v[1:]
		}
		if len(v) < 1 || len(v) > 18 {
			return false
		}
		for i := range len(v) {
			if v[i] < '0' || v[i] > '9' {
				return false
			}
		}
		return true
	case kindWord:
		return has(a.words, v)
	case kindHost:
		if len(v) < 1 || len(v) > 253 || !alnum(v[0]) && v[0] != ':' {
			return false
		}
		for i := range len(v) {
			if !alnum(v[i]) && strings.IndexByte("._:-", v[i]) < 0 {
				return false
			}
		}
		return true
	case kindURL:
		s, r, ok := strings.Cut(v, "://")
		if !ok || r == "" || !visible(v) || strings.ContainsAny(v, "{}[]\\") {
			return false
		}
		lower := []byte(s)
		for i, c := range lower {
			if c >= 'A' && c <= 'Z' {
				lower[i] = c + 32
			}
		}
		return has(a.words, string(lower))
	}
	return true
}

func has(list []string, s string) bool {
	for _, w := range list {
		if w == s {
			return true
		}
	}
	return false
}

func (t table) find(path ...string) *node {
	for i := range t.nodes {
		if len(t.nodes[i].path) == len(path) {
			same := true
			for j := range path {
				same = same && t.nodes[i].path[j] == path[j]
			}
			if same {
				return &t.nodes[i]
			}
		}
	}
	return nil
}

type argument struct {
	word, start int
	value       string
	arg         arg
}

func stop(class, code byte, word int) entry { return entry{class: class, code: code, word: word} }

func (t table) read(w []string, pos int) entry {
	unknown := func(code byte, word int) entry { return stop(4, code, word) }
	name := w[0]
	if slash := strings.LastIndexByte(name, '/'); slash >= 0 {
		dir := name[:slash]
		name = name[slash+1:]
		found := false
		for _, d := range t.verbDirs {
			found = found || d != "/" && d == dir || d == "/" && dir == ""
		}
		if !found {
			return unknown(0x02, 0)
		}
	}
	nd := t.find(name)
	if nd == nil {
		return unknown(0x01, 0)
	}
	type step struct {
		word          int
		effect, flags byte
		isOption      bool
	}
	steps := []step{{0, nd.effect, nd.flags, false}}
	var args []argument
	type operand struct {
		word  int
		value string
	}
	var ops []operand
	used := map[string]bool{}
	ended := false
	take := func(o *option, word, start int, v string) bool {
		if !in(v, o.arg, nd) {
			return false
		}
		args = append(args, argument{word, start, v, o.arg})
		return true
	}
	for i := 1; i < len(w); {
		s := w[i]
		dash := !ended && len(s) >= 2 && s[0] == '-'
		if dash && len(ops) > 0 && nd.flags&interleave == 0 {
			return unknown(0x0C, i)
		}
		switch {
		case dash && s == "--":
			if nd.kind == groupKind || nd.flags&dashDash == 0 {
				return unknown(0x0B, i)
			}
			ended = true
			i++
		case dash:
			var chosen *option
			attached, start := false, 0
			mark := func(o *option) bool {
				if used[o.name] && o.flags&repeatable == 0 {
					return false
				}
				used[o.name] = true
				steps = append(steps, step{i, o.effect, o.flags, true})
				return true
			}
			lookup := func(name string) *option {
				for k := range nd.options {
					if nd.options[k].name == name {
						return &nd.options[k]
					}
				}
				return nil
			}
			if s[1] == '-' || nd.flags&wordStyle != 0 {
				label, _, eq := strings.Cut(s, "=")
				if chosen = lookup(label); chosen == nil {
					return unknown(0x05, i)
				}
				if !mark(chosen) {
					return unknown(0x0A, i)
				}
				if eq {
					if chosen.mode == modeNone {
						return unknown(0x06, i)
					}
					if chosen.mode == modeSeparate {
						return unknown(0x08, i)
					}
					attached, start = true, len(label)+1
				}
			} else {
				for j := 1; j < len(s); j++ {
					if chosen = lookup("-" + s[j:j+1]); chosen == nil {
						return entry{class: 4, code: 0x05, detail: s[j], word: i}
					}
					if !mark(chosen) {
						return unknown(0x0A, i)
					}
					if chosen.mode == modeNone {
						continue
					}
					if j+1 < len(s) {
						if chosen.mode == modeSeparate || s[j+1] == '=' {
							return unknown(0x08, i)
						}
						attached, start = true, j+1
					}
					break
				}
			}
			switch {
			case attached:
				if !take(chosen, i, start, s[start:]) {
					return unknown(0x0D, i)
				}
				i++
			case chosen.mode == modeNone || chosen.mode == modeOptional:
				i++
			case chosen.mode == modeAttached || i+1 == len(w):
				return unknown(0x07, i)
			default:
				v := w[i+1]
				if len(v) >= 2 && v[0] == '-' {
					return unknown(0x09, i+1)
				}
				if !take(chosen, i+1, 0, v) {
					return unknown(0x0D, i+1)
				}
				i += 2
			}
		case nd.kind == groupKind:
			next := t.find(append(append([]string{}, nd.path...), s)...)
			if next == nil {
				return unknown(0x03, i)
			}
			nd = next
			used = map[string]bool{}
			steps = append(steps, step{i, nd.effect, nd.flags, false})
			i++
		default:
			ops = append(ops, operand{i, s})
			i++
		}
	}
	if nd.kind == groupKind {
		return unknown(0x04, noWord)
	}
	shift := 0
	for _, s := range steps {
		if s.isOption && s.flags&fillsFirst != 0 {
			shift = 1
		}
	}
	if len(ops)+shift < nd.min {
		return unknown(0x0E, noWord)
	}
	if len(ops)+shift > nd.max {
		return unknown(0x0F, ops[nd.max-shift].word)
	}
	for x, o := range ops {
		slot := nd.slots[min(x+shift, len(nd.slots)-1)]
		if !in(o.value, slot, nd) {
			return unknown(0x0D, o.word)
		}
		args = append(args, argument{o.word, 0, o.value, slot})
	}
	// Word order.
	for i := 1; i < len(args); i++ {
		for j := i; j > 0 && args[j].word < args[j-1].word; j-- {
			args[j], args[j-1] = args[j-1], args[j]
		}
	}
	recurses, sends, selects, needs, followed, effect := false, false, false, false, false, byte(0)
	forbidden := -1
	for _, s := range steps {
		if s.effect == 3 && forbidden < 0 {
			forbidden = s.word
		}
		effect = max(effect, s.effect)
		if s.isOption {
			recurses = recurses || s.flags&optRecurses != 0
			sends = sends || s.flags&optSends != 0
			selects = selects || s.flags&selector != 0
			followed = followed || s.flags&follows != 0
		} else {
			recurses = recurses || s.flags&nodeRecurses != 0
			sends = sends || s.flags&nodeSends != 0
			needs = needs || s.flags&needsSelector != 0
		}
	}
	var paths []pathRef
	targets := 0
	for _, a := range args {
		first := len(paths)
		if a.arg.kind == kindPath && a.value != "-" {
			paths = append(paths, pathRef{a.word, a.start, false})
			if a.arg.flags&1 != 0 {
				targets++
				paths[first].recursive = recurses
			}
		}
		for i := 0; i+1 < len(a.value); i++ {
			if strings.IndexByte(a.arg.seps, a.value[i]) >= 0 {
				paths = append(paths, pathRef{a.word, a.start + i + 1, false})
			}
		}
	}
	switch {
	case len(paths) > 64:
		return unknown(0x10, noWord)
	case forbidden >= 0:
		return stop(3, 0x11, forbidden)
	case needs && !selects:
		return stop(3, 0x12, noWord)
	case pos > 0 && sends:
		return stop(3, 0x13, noWord)
	case recurses && !(targets == 0 && nd.flags&pipeStdin != 0 && pos > 0):
		if followed {
			return stop(3, 0x14, noWord)
		}
		if targets == 0 {
			return stop(3, 0x15, noWord)
		}
	}
	return entry{effect, 0, 0, noWord, paths}
}

// Core maps one request body to one response body.
func Core(body []byte) []byte {
	if len(body) == 0 || body[0] != 1 {
		return []byte{2}
	}
	t, stages, d := decode(body[1:])
	switch {
	case d.bad:
		return []byte{1}
	case d.big:
		return []byte{3}
	case !t.valid():
		return []byte{4}
	}
	var out bytes.Buffer
	u16 := func(v int) { out.Write([]byte{byte(v >> 8), byte(v)}) }
	out.WriteByte(0)
	u16(len(stages))
	for pos, s := range stages {
		e := t.read(s, pos)
		out.Write([]byte{e.class, e.code, e.detail})
		u16(e.word)
		u16(len(e.paths))
		for _, p := range e.paths {
			u16(p.word)
			u16(p.offset)
			if p.recursive {
				out.WriteByte(1)
			} else {
				out.WriteByte(0)
			}
		}
	}
	return out.Bytes()
}
