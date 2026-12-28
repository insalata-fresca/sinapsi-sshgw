package main

import (
	"slices"
	"strings"
)

const group = 1
const (
	dashDash byte = 1 << iota
	interleave
	wordStyle
	stdin
	sends
	recurses
	needsSelector
	pipeStdin
)
const (
	repeatable byte = 1 << iota
	optSends
	optRecurses
	follows
	selector
	fillsFirst
)
const (
	none byte = iota
	attached
	separate
	either
	optional
)
const (
	path byte = iota + 1
	number
	word
	host
	url
	text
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
	byName              map[string]*option
}
type table struct {
	prefixes map[string]bool
	nodes    map[string]*node
}

func printable(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

func directory(s string) bool {
	if s == "/" {
		return true
	}
	if !strings.HasPrefix(s, "/") || !printable(s) {
		return false
	}
	for part := range strings.SplitSeq(s[1:], "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func digit(c byte) bool { return c >= '0' && c <= '9' }
func alnum(c byte) bool {
	return digit(c) || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
}

func nameByte(c byte) bool { return alnum(c) || c == '.' || c == '_' || c == '-' }

func optionName(s string, style bool) bool {
	if len(s) < 2 || s[0] != '-' {
		return false
	}
	if s[1] == '-' {
		s = s[2:]
		if len(s) == 0 || s[0] == '-' {
			return false
		}
	} else {
		s = s[1:]
		if !alnum(s[0]) || (!style && len(s) != 1) {
			return false
		}
	}
	if len(s) > 62 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !nameByte(s[i]) {
			return false
		}
	}
	return true
}

func (a arg) valid() bool {
	return (a.flags == 0 || a.kind == path) &&
		(len(a.words) == 0 || a.kind == word || a.kind == url) &&
		!slices.Contains(a.words, "")
}

func (n *node) valid() bool {
	for _, s := range n.path {
		if s == "" || !printable(s) || strings.ContainsAny(s, "/=") || s[0] == '-' {
			return false
		}
	}
	if n.kind == group {
		if n.min != 0 || n.max != 0 || len(n.slots) != 0 {
			return false
		}
	} else if n.min > n.max || n.max > 512 || (n.max == 0) != (len(n.slots) == 0) {
		return false
	}
	for _, a := range n.slots {
		if !a.valid() {
			return false
		}
	}
	n.byName = make(map[string]*option, len(n.options))
	for i := range n.options {
		o := &n.options[i]
		if !optionName(o.name, n.flags&wordStyle != 0) || n.byName[o.name] != nil ||
			o.flags&fillsFirst != 0 && len(n.slots) < 2 || !o.arg.valid() {
			return false
		}
		n.byName[o.name] = o
	}
	return true
}

// Keys are unambiguous because path components cannot contain a slash.
func index(dirs []string, nodes []node) (table, bool) {
	t := table{make(map[string]bool), make(map[string]*node, len(nodes))}
	for _, dir := range dirs {
		if !directory(dir) {
			return table{}, false
		}
		if dir != "/" {
			dir += "/"
		}
		t.prefixes[dir] = true
	}
	for i := range nodes {
		n := &nodes[i]
		if !n.valid() {
			return table{}, false
		}
		key := strings.Join(n.path, "/")
		if t.nodes[key] != nil {
			return table{}, false
		}
		t.nodes[key] = n
	}
	return t, true
}

func (a arg) fits(v string, n *node) bool {
	switch a.kind {
	case path:
		return v != "" && (v != "-" || n.flags&stdin != 0)
	case number:
		if len(v) > 0 && (v[0] == '+' || v[0] == '-') {
			v = v[1:]
		}
		if len(v) < 1 || len(v) > 18 {
			return false
		}
		for i := 0; i < len(v); i++ {
			if !digit(v[i]) {
				return false
			}
		}
		return true
	case word:
		return slices.Contains(a.words, v)
	case host:
		if len(v) < 1 || len(v) > 253 || (!alnum(v[0]) && v[0] != ':') {
			return false
		}
		for i := 1; i < len(v); i++ {
			if !nameByte(v[i]) && v[i] != ':' {
				return false
			}
		}
		return true
	case url:
		scheme, rest, _ := strings.Cut(v, "://")
		return rest != "" && printable(v) && !strings.ContainsAny(v, "{}[]\\") &&
			slices.Contains(a.words, strings.ToLower(scheme))
	case text:
		return true
	}
	return false
}
