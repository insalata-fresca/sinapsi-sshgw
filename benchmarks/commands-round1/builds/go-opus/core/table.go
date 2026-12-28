package core

import (
	"slices"
	"strings"
)

// table is what the question says about the tools (section 3).
type table struct {
	verbDirs []string
	nodes    []node
}

type node struct {
	path     []string // [verb] or [verb, sub, ...]
	kind     uint8
	effect   class
	flags    uint8
	min, max int // number of operands
	slots    []arg
	options  []option
}

type option struct {
	name   string // with its dash or dashes
	mode   uint8
	effect class
	flags  uint8
	arg    arg // zero, and so valid, when mode is modeNone
}

type arg struct {
	kind  uint8
	flags uint8
	seps  string
	words []string
}

const (
	kindLeaf  = 0
	kindGroup = 1
)

const (
	nodeDashDash = 1 << iota
	nodeInterleave
	nodeWordStyle
	nodeStdin
	nodeSends
	nodeRecurses
	nodeNeedsSelector
	nodePipeStdin
)

const (
	modeNone     = 0
	modeAttached = 1
	modeSeparate = 2
	modeEither   = 3
	modeOptional = 4
)

const (
	optionRepeatable = 1 << iota
	optionSends
	optionRecurses
	optionFollows
	optionSelector
	optionFillsFirst
	optionFlagsMask = 1<<iota - 1
)

const (
	argPath   = 1
	argNumber = 2
	argWord   = 3
	argHost   = 4
	argURL    = 5
	argText   = 6
)

const (
	argTarget    = 1 << 0
	argFlagsMask = argTarget
)

const maxOperands = 512

func (n *node) has(flag uint8) bool   { return n.flags&flag != 0 }
func (o *option) has(flag uint8) bool { return o.flags&flag != 0 }

// find gives the node with exactly this path, or nil.
func (t *table) find(path []string) *node {
	for i := range t.nodes {
		if slices.Equal(t.nodes[i].path, path) {
			return &t.nodes[i]
		}
	}
	return nil
}

// find gives the option with exactly this name, or nil.
func (n *node) find(name string) *option {
	for i := range n.options {
		if n.options[i].name == name {
			return &n.options[i]
		}
	}
	return nil
}

// valid says whether the table is not bad (section 3.2).
func (t *table) valid() bool {
	for _, dir := range t.verbDirs {
		if !validVerbDir(dir) {
			return false
		}
	}
	for i := range t.nodes {
		n := &t.nodes[i]
		// find gives the first node with this path: another one is a duplicate.
		if !n.valid() || t.find(n.path) != n {
			return false
		}
	}
	return true
}

func validVerbDir(dir string) bool {
	if dir == "/" {
		return true
	}
	parts, rooted := strings.CutPrefix(dir, "/")
	if !rooted || !all(dir, isVisible) {
		return false
	}
	for part := range strings.SplitSeq(parts, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

func (n *node) valid() bool {
	for _, w := range n.path {
		if w == "" || w[0] == '-' || strings.ContainsAny(w, "/=") || !all(w, isVisible) {
			return false
		}
	}
	for i := range n.slots {
		if !n.slots[i].valid() {
			return false
		}
	}
	fillsFirst := false
	for i := range n.options {
		o := &n.options[i]
		if !validName(o.name, n.has(nodeWordStyle)) || n.find(o.name) != o || !o.arg.valid() {
			return false
		}
		fillsFirst = fillsFirst || o.has(optionFillsFirst)
	}
	if n.kind == kindGroup {
		return n.min == 0 && n.max == 0 && len(n.slots) == 0 && !fillsFirst
	}
	return n.min <= n.max && n.max <= maxOperands &&
		(len(n.slots) == 0) == (n.max == 0) &&
		(!fillsFirst || len(n.slots) >= 2)
}

func validName(name string, wordStyle bool) bool {
	if long, ok := strings.CutPrefix(name, "--"); ok {
		return isNameTail(long) && long[0] != '-'
	}
	short, ok := strings.CutPrefix(name, "-")
	return ok && isNameTail(short) && isAlnum(short[0]) && (wordStyle || len(short) == 1)
}

// isNameTail says whether s can follow the dashes of an option name.
func isNameTail(s string) bool {
	return len(s) >= 1 && len(s) <= 62 && all(s, func(c byte) bool {
		return isAlnum(c) || c == '.' || c == '_' || c == '-'
	})
}

func (a *arg) valid() bool {
	if a.flags&argTarget != 0 && a.kind != argPath {
		return false
	}
	if len(a.words) > 0 && a.kind != argWord && a.kind != argURL {
		return false
	}
	return !slices.Contains(a.words, "")
}

// fits is IN(v, arg, node) of section 3.1.
func (a *arg) fits(v string, n *node) bool {
	switch a.kind {
	case argPath:
		return v != "" && (v != "-" || n.has(nodeStdin))
	case argNumber:
		if v != "" && (v[0] == '+' || v[0] == '-') {
			v = v[1:]
		}
		return len(v) >= 1 && len(v) <= 18 && all(v, isDigit)
	case argWord:
		return slices.Contains(a.words, v)
	case argHost:
		return len(v) >= 1 && len(v) <= 253 && all(v, isHostByte) && (isAlnum(v[0]) || v[0] == ':')
	case argURL:
		scheme, rest, ok := strings.Cut(v, "://")
		return ok && rest != "" && all(v, isURLByte) && slices.Contains(a.words, lower(scheme))
	default: // argText
		return true
	}
}

func all(s string, ok func(byte) bool) bool {
	for i := range len(s) {
		if !ok(s[i]) {
			return false
		}
	}
	return true
}

func isDigit(c byte) bool    { return '0' <= c && c <= '9' }
func isAlnum(c byte) bool    { return 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || isDigit(c) }
func isVisible(c byte) bool  { return 0x21 <= c && c <= 0x7E }
func isHostByte(c byte) bool { return isAlnum(c) || strings.IndexByte("._:-", c) >= 0 }
func isURLByte(c byte) bool  { return isVisible(c) && strings.IndexByte(`{}[]\`, c) < 0 }

// lower changes A-Z to a-z and no other byte.
func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if 'A' <= c && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}
