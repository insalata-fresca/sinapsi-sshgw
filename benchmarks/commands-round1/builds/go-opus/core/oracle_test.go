package core_test

// The oracle is a second implementation of sections 3 to 7, written straight
// from the text and in another way than the program: regular expressions for the
// grammars, panics for the stops, and lists that are searched afterwards instead
// of sums that are kept while reading.

import (
	"reflect"
	"regexp"
	"strings"
)

type stopped Entry
type short struct{}

// Reading is the result of section 4, with the part that every word plays.
type Reading struct {
	Chain   []Node
	ChainAt []int
	Used    []Option
	UsedAt  []int
	Args    []Argument
	Roles   []string // for each word: "node", "options", "value", "operand" or "--"
}

type Argument struct {
	Word, From int
	Arg        Arg
	Value      string
}

// oracle gives the status, the entries and, for a possible entry, its reading.
func oracle(body []byte) (status int, entries []Entry, readings []*Reading, table Table, stages [][]string) {
	if body[0] != 1 {
		status = UNKNOWN_OPCODE
		return
	}
	table, stages, ok := oracleDecode(body[1:])
	switch {
	case !ok:
		status = MALFORMED
	case oracleOverLimit(table, stages):
		status = LIMIT_EXCEEDED
	case oracleBadTable(table):
		status = BAD_TABLE
	default:
		for pos, words := range stages {
			e, r := oracleStage(table, words, pos)
			entries = append(entries, e)
			readings = append(readings, r)
		}
	}
	return
}

func oracleDecode(b []byte) (t Table, stages [][]string, ok bool) {
	defer func() {
		if e := recover(); e != nil {
			if _, isShort := e.(short); !isShort {
				panic(e)
			}
			ok = false
		}
	}()
	pos := 0
	fine := true
	num := func(size int) (v int) {
		for ; size > 0; size-- {
			if pos >= len(b) {
				panic(short{})
			}
			v = v*256 + int(b[pos])
			pos++
		}
		return
	}
	atMost := func(limit int) int {
		v := num(1)
		fine = fine && v <= limit
		return v
	}
	str := func() string {
		n := num(2)
		if pos+n > len(b) {
			panic(short{})
		}
		pos += n
		return string(b[pos-n : pos])
	}
	strs := func() (l []string) {
		for n := num(2); n > 0; n-- {
			l = append(l, str())
		}
		return
	}
	arg := func() (a Arg) {
		a.Kind = atMost(TEXT)
		fine = fine && a.Kind != 0
		a.Flags = atMost(1)
		a.Seps = str()
		a.Words = strs()
		return
	}
	t.VerbDirs = strs()
	for n := num(2); n > 0; n-- {
		var node Node
		node.Path = strs()
		fine = fine && len(node.Path) > 0
		node.Kind = atMost(1)
		node.Effect = atMost(3)
		node.Flags = num(1)
		node.Min = num(2)
		node.Max = num(2)
		for m := num(2); m > 0; m-- {
			node.Slots = append(node.Slots, arg())
		}
		for m := num(2); m > 0; m-- {
			var o Option
			o.Name = str()
			o.Mode = atMost(4)
			o.Effect = atMost(3)
			o.Flags = atMost(63)
			if o.Mode != 0 {
				o.Arg = arg()
			}
			node.Options = append(node.Options, o)
		}
		t.Nodes = append(t.Nodes, node)
	}
	for n := num(2); n > 0; n-- {
		stage := strs()
		fine = fine && len(stage) > 0
		stages = append(stages, stage)
	}
	return t, stages, fine && pos == len(b)
}

func oracleOverLimit(t Table, stages [][]string) bool {
	over := false
	limit := func(n, most int) { over = over || n > most }
	allOptions, allStrings, allWords, allBytes := 0, 0, 0, 0
	arg := func(a Arg) {
		limit(len(a.Seps), 4)
		limit(len(a.Words), 64)
		allStrings += len(a.Words)
		for _, w := range a.Words {
			limit(len(w), 64)
		}
	}
	limit(len(t.VerbDirs), 8)
	for _, d := range t.VerbDirs {
		limit(len(d), 256)
	}
	limit(len(t.Nodes), 512)
	for _, n := range t.Nodes {
		limit(len(n.Path), 4)
		for _, w := range n.Path {
			limit(len(w), 64)
		}
		limit(len(n.Slots), 4)
		for _, a := range n.Slots {
			arg(a)
		}
		limit(len(n.Options), 128)
		allOptions += len(n.Options)
		for _, o := range n.Options {
			limit(len(o.Name), 64)
			arg(o.Arg)
		}
	}
	limit(len(stages), 16)
	for _, s := range stages {
		allWords += len(s)
		for _, w := range s {
			limit(len(w), 4096)
			allBytes += len(w)
		}
	}
	limit(allOptions, 4096)
	limit(allStrings, 2048)
	limit(allWords, 512)
	limit(allBytes, 24576)
	return over
}

var (
	dirRE       = regexp.MustCompile(`\A(/|(/[!-.0-~]+)+)\z`)
	dotPartRE   = regexp.MustCompile(`/\.\.?(/|\z)`)
	pathWordRE  = regexp.MustCompile(`\A[!-,.0-<>-~][!-.0-<>-~]*\z`)
	plainNameRE = regexp.MustCompile(`\A(--[A-Za-z0-9._][A-Za-z0-9._-]{0,61}|-[A-Za-z0-9])\z`)
	styleNameRE = regexp.MustCompile(`\A--?[A-Za-z0-9][A-Za-z0-9._-]{0,61}\z`)
	numberRE    = regexp.MustCompile(`\A[+-]?[0-9]{1,18}\z`)
	hostRE      = regexp.MustCompile(`\A[A-Za-z0-9:][A-Za-z0-9._:-]{0,252}\z`)
	urlRE       = regexp.MustCompile(`\A[!-Z^-z|~]+\z`)
)

func oracleBadTable(t Table) bool {
	for _, d := range t.VerbDirs {
		if !dirRE.MatchString(d) || dotPartRE.MatchString(d) {
			return true
		}
	}
	paths := map[string]bool{}
	for _, n := range t.Nodes {
		for _, w := range n.Path {
			if !pathWordRE.MatchString(w) {
				return true
			}
		}
		key := strings.Join(n.Path, " ")
		if paths[key] {
			return true
		}
		paths[key] = true

		fills := false
		names := map[string]bool{}
		args := append([]Arg{}, n.Slots...)
		for _, o := range n.Options {
			good := plainNameRE.MatchString(o.Name) || n.Flags&WORD_STYLE != 0 && styleNameRE.MatchString(o.Name)
			if !good || names[o.Name] {
				return true
			}
			names[o.Name] = true
			fills = fills || o.Flags&O_FILLS_FIRST != 0
			if o.Mode != NONE {
				args = append(args, o.Arg)
			}
		}
		for _, a := range args {
			if a.Flags == TARGET && a.Kind != PATH || len(a.Words) > 0 && a.Kind != WORD && a.Kind != URL {
				return true
			}
			for _, w := range a.Words {
				if w == "" {
					return true
				}
			}
		}
		if n.Kind == GROUP {
			if n.Min != 0 || n.Max != 0 || len(n.Slots) != 0 || fills {
				return true
			}
			continue
		}
		if n.Min > n.Max || n.Max > 512 || len(n.Slots) == 0 && n.Max != 0 || len(n.Slots) != 0 && n.Max == 0 ||
			fills && len(n.Slots) < 2 {
			return true
		}
	}
	return false
}

func oracleIn(v string, a Arg, n Node) bool {
	oneOf := func(s string) bool {
		for _, w := range a.Words {
			if w == s {
				return true
			}
		}
		return false
	}
	switch a.Kind {
	case PATH:
		if v == "-" {
			return n.Flags&STDIN != 0
		}
		return v != ""
	case NUMBER:
		return numberRE.MatchString(v)
	case WORD:
		return oneOf(v)
	case HOST:
		return hostRE.MatchString(v)
	case URL:
		at := strings.Index(v, "://")
		if at < 0 || at+3 == len(v) || !urlRE.MatchString(v) {
			return false
		}
		return oneOf(strings.ToLower(v[:at])) // ASCII only, because of urlRE
	}
	return true
}

func oracleNode(t Table, path []string) (Node, bool) {
	for _, n := range t.Nodes {
		if reflect.DeepEqual(n.Path, path) {
			return n, true
		}
	}
	return Node{}, false
}

func oracleStage(t Table, words []string, pos int) (e Entry, r *Reading) {
	defer func() {
		if p := recover(); p != nil {
			s, isStop := p.(stopped)
			if !isStop {
				panic(p)
			}
			e, r = Entry(s), nil
		}
	}()
	r = oracleRead(t, words)
	return oracleCheck(r, words, pos), r
}

func stop(code, word int) { panic(stopped{Class: 4, Code: code, Word: word}) }

func oracleRead(t Table, words []string) *Reading {
	r := &Reading{Roles: make([]string, len(words))}

	// 4.1
	parts := strings.Split(words[0], "/")
	name := parts[len(parts)-1]
	if len(parts) > 1 {
		found := false
		for _, d := range t.VerbDirs {
			if d == "/" {
				found = found || words[0] == "/"+name
			} else {
				found = found || words[0] == d+"/"+name
			}
		}
		if !found {
			stop(2, 0)
		}
	}
	key := []string{name}
	node, ok := oracleNode(t, key)
	if !ok {
		stop(1, 0)
	}
	enter := func(at int) {
		r.Chain = append(r.Chain, node)
		r.ChainAt = append(r.ChainAt, at)
		r.Roles[at] = "node"
	}
	enter(0)

	// 4.2
	var ops []int
	usedHere := map[string]bool{}
	ended := false
	i := 1
	use := func(name string, detail int) Option {
		for _, o := range node.Options {
			if o.Name == name {
				if usedHere[name] && o.Flags&REPEATABLE == 0 {
					stop(10, i)
				}
				usedHere[name] = true
				r.Used = append(r.Used, o)
				r.UsedAt = append(r.UsedAt, i)
				return o
			}
		}
		panic(stopped{Class: 4, Code: 5, Detail: detail, Word: i})
	}
	value := func(o Option, at, from int) {
		v := words[at][from:]
		if !oracleIn(v, o.Arg, node) {
			stop(13, at)
		}
		if at != i {
			r.Roles[at] = "value"
		}
		r.Args = append(r.Args, Argument{at, from, o.Arg, v})
	}
	separate := func(o Option) int {
		if i+1 == len(words) {
			stop(7, i)
		}
		if v := words[i+1]; len(v) > 1 && strings.HasPrefix(v, "-") {
			stop(9, i+1)
		}
		value(o, i+1, 0)
		return i + 2
	}
	long := func(w string) int {
		eq := strings.Index(w, "=")
		if eq < 0 {
			o := use(w, 0)
			if o.Mode == ATTACHED {
				stop(7, i)
			}
			if o.Mode == SEPARATE || o.Mode == EITHER {
				return separate(o)
			}
			return i + 1
		}
		o := use(w[:eq], 0)
		if o.Mode == NONE {
			stop(6, i)
		}
		if o.Mode == SEPARATE {
			stop(8, i)
		}
		value(o, i, eq+1)
		return i + 1
	}
	cluster := func(w string) int {
		for j := 1; j < len(w); j++ {
			o := use(string([]byte{'-', w[j]}), int(w[j]))
			if o.Mode == NONE {
				continue
			}
			if j+1 < len(w) {
				if o.Mode == SEPARATE || w[j+1] == '=' {
					stop(8, i)
				}
				value(o, i, j+1)
				return i + 1
			}
			if o.Mode == ATTACHED {
				stop(7, i)
			}
			if o.Mode != OPTIONAL {
				return separate(o)
			}
		}
		return i + 1
	}
	for i < len(words) {
		w := words[i]
		if !ended && w == "--" {
			if len(ops) > 0 && node.Flags&INTERLEAVE == 0 {
				stop(12, i)
			}
			if node.Kind == GROUP || node.Flags&DASHDASH == 0 {
				stop(11, i)
			}
			ended = true
			r.Roles[i] = "--"
			i++
		} else if !ended && len(w) >= 2 && w[0] == '-' {
			if len(ops) > 0 && node.Flags&INTERLEAVE == 0 {
				stop(12, i)
			}
			r.Roles[i] = "options"
			if w[1] == '-' || node.Flags&WORD_STYLE != 0 {
				i = long(w)
			} else {
				i = cluster(w)
			}
		} else if node.Kind == GROUP {
			key = append(key, w)
			if node, ok = oracleNode(t, key); !ok {
				stop(3, i)
			}
			usedHere = map[string]bool{}
			enter(i)
			i++
		} else {
			ops = append(ops, i)
			r.Roles[i] = "operand"
			i++
		}
	}
	if node.Kind == GROUP {
		stop(4, NOWORD)
	}

	// 4.4
	s := 0
	for _, o := range r.Used {
		if o.Flags&O_FILLS_FIRST != 0 {
			s = 1
		}
	}
	if len(ops)+s < node.Min {
		stop(14, NOWORD)
	}
	if len(ops)+s > node.Max {
		stop(15, ops[node.Max-s])
	}
	slots := append([]Arg{}, node.Slots...)
	for len(slots) < len(ops)+s {
		slots = append(slots, slots[len(slots)-1])
	}
	for x, op := range ops {
		if !oracleIn(words[op], slots[x+s], node) {
			stop(13, op)
		}
		r.Args = append(r.Args, Argument{op, 0, slots[x+s], words[op]})
	}
	// word order
	byWord := make([]*Argument, len(words))
	for k := range r.Args {
		byWord[r.Args[k].Word] = &r.Args[k]
	}
	var sorted []Argument
	for _, a := range byWord {
		if a != nil {
			sorted = append(sorted, *a)
		}
	}
	r.Args = sorted
	return r
}

func (r *Reading) nodeFlag(f int) bool {
	for _, n := range r.Chain {
		if n.Flags&f != 0 {
			return true
		}
	}
	return false
}

func (r *Reading) optionFlag(f int) bool {
	for _, o := range r.Used {
		if o.Flags&f != 0 {
			return true
		}
	}
	return false
}

func (r *Reading) recurses() bool { return r.nodeFlag(RECURSES) || r.optionFlag(O_RECURSES) }

func (r *Reading) targets() (targets []Argument) {
	for _, a := range r.Args {
		if a.Arg.Flags == TARGET && a.Value != "-" {
			targets = append(targets, a)
		}
	}
	return
}

func oracleCheck(r *Reading, words []string, pos int) Entry {
	paths := []Path{}
	for _, a := range r.Args {
		if a.Arg.Kind == PATH && a.Value != "-" {
			f := 0
			if a.Arg.Flags == TARGET && r.recurses() {
				f = 1
			}
			paths = append(paths, Path{a.Word, a.From, f})
		}
		for i := 0; i+1 < len(a.Value); i++ {
			if strings.Contains(a.Arg.Seps, a.Value[i:i+1]) {
				paths = append(paths, Path{a.Word, a.From + i + 1, 0})
			}
		}
	}
	if len(paths) > 64 {
		stop(16, NOWORD)
	}
	refuse := func(code, word int) { panic(stopped{Class: 3, Code: code, Word: word}) }

	worst, at := 0, NOWORD
	for i, n := range r.Chain {
		worst = max(worst, n.Effect)
		if n.Effect == 3 {
			at = min(at, r.ChainAt[i])
		}
	}
	for i, o := range r.Used {
		worst = max(worst, o.Effect)
		if o.Effect == 3 {
			at = min(at, r.UsedAt[i])
		}
	}
	if worst == 3 {
		refuse(17, at)
	}
	if r.nodeFlag(NEEDS_SELECTOR) && !r.optionFlag(O_SELECTOR) {
		refuse(18, NOWORD)
	}
	if pos > 0 && (r.nodeFlag(SENDS) || r.optionFlag(O_SENDS)) {
		refuse(19, NOWORD)
	}
	if r.recurses() {
		none := len(r.targets()) == 0
		leaf := r.Chain[len(r.Chain)-1]
		if !(none && leaf.Flags&PIPE_STDIN != 0 && pos > 0) {
			if r.optionFlag(O_FOLLOWS) {
				refuse(20, NOWORD)
			}
			if none {
				refuse(21, NOWORD)
			}
		}
	}
	return Entry{Class: worst, Word: NOWORD, Paths: paths}
}
