// Package rulefile reads a set of ordered table sources.
package rulefile

import (
	"crypto/sha256"
	"errors"
	"fmt"
	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Rules struct {
	Table   c.Table
	Policy  c.Policy
	TableID [32]byte
}
type definition struct {
	at      c.Location
	used    bool
	words   []string
	options []c.Option
}
type example struct {
	at      c.Location
	pass    bool
	command string
}
type row struct {
	c.Node
	aliases  [][]string
	examples []example
}
type tool struct {
	at            c.Location
	source, trial bool
	rows          int
}
type parser struct {
	Rules
	v4             bool // the forms of protocol 4 are allowed
	at             c.Location
	problems       []error
	lists, blocks  map[string]*definition
	tools          map[string]*tool
	verb, previous string
	block          *definition
	current        *row
	rows           []*row
	dirs           []c.Location
}

func (p *parser) bad(at c.Location, msg string) {
	p.problems = append(p.problems, fmt.Errorf("%s:%d: %s", at.File, at.Line, msg))
}

// Read retains protocol 3 for the standalone conformance exam.
func Read(files ...string) (Rules, error) { return readFiles(false, files) }

func Read4(files ...string) (Rules, error) { return readFiles(true, files) }

func readFiles(v4 bool, files []string) (Rules, error) {
	p := parser{v4: v4, lists: map[string]*definition{}, blocks: map[string]*definition{}, tools: map[string]*tool{}}
	if len(files) == 0 {
		return Rules{}, errors.New("no input files")
	}
	// SPEC: hash the exact input bytes in argument order, with no implicit newline.
	h := sha256.New()
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return Rules{}, err
		}
		h.Write(data)
		lines := strings.Split(string(data), "\n")
		if len(lines) == 1 || lines[len(lines)-1] != "" {
			p.bad(c.Location{File: f, Line: len(lines)}, "missing final line feed")
		} else {
			lines = lines[:len(lines)-1]
		}
		for i, s := range lines {
			p.at = c.Location{File: f, Line: i + 1}
			if !utf8.ValidString(s) || strings.ContainsFunc(s, forbiddenRune) {
				p.bad(p.at, "invalid text or control character")
				p.previous = ""
				continue
			}
			p.statement(strings.TrimLeft(s, " "))
		}
	}
	copy(p.TableID[:], h.Sum(nil))
	p.finish()
	// Unrelated format errors must not hide failing examples. Explain takes
	// validated nodes. Omit only structurally invalid rows for diagnostics.
	if p.Policy.Valid() && c.PolicyStatus(p.Policy) == c.OK {
		p.examples()
	}
	if len(p.problems) > 0 {
		return Rules{}, errors.Join(p.problems...)
	}
	return p.Rules, nil
}
func forbiddenRune(r rune) bool {
	return unicode.IsControl(r) || r == 0x061c || r == 0x200e || r == 0x200f ||
		r >= 0x2028 && r <= 0x202e || r >= 0x2066 && r <= 0x2069
}

func (p *parser) statement(s string) {
	prev := p.previous
	p.previous = ""
	if s == "" || s[0] == '#' {
		return
	}
	op, rest, _ := strings.Cut(s, " ")
	bad := func(msg string) { p.bad(p.at, msg) }
	if p.block != nil && op != "opt" && op != "end" {
		bad("expected opt or end")
		return
	}
	switch op {
	case "source", "trial":
		t := p.tools[p.verb]
		rest = strings.TrimLeft(rest, " ")
		if t == nil || strings.TrimSpace(rest) == "" {
			bad("missing tool or description")
			return
		}
		if op == "source" {
			if p.current == nil {
				t.source = true
			}
		} else {
			if strings.HasPrefix(rest, "none") && (!strings.HasPrefix(rest, "none:") || strings.TrimSpace(rest[5:]) == "") {
				bad("trial needs none: and a reason")
			}
			t.trial = true
		}
		return
	case "pass", "refuse":
		if p.current == nil || strings.Trim(rest, " ;|&") == "" || !c.Printable(rest, 32) {
			bad("expected a row and a printable command")
			return
		}
		p.current.examples = append(p.current.examples, example{p.at, op == "pass", rest})
		return
	}
	l := line{parser: p}
	l.scan(rest, op == "opt" || op == "slot")
	if l.err != nil {
		bad(l.err.Error())
		return
	}
	switch op {
	case "words", "block":
		n := l.name()
		if p.blocks[n] != nil || p.lists[n] != nil && (op != "words" || prev != n) {
			l.fail("duplicate definition " + n)
			break
		}
		d := &definition{at: p.at}
		if op == "block" {
			p.block = d
			p.blocks[n] = d
			break
		}
		if prev == n && p.lists[n] != nil {
			d = p.lists[n]
		}
		l.defining = d
		if !l.more() {
			l.fail("empty list")
		}
		for l.more() {
			d.words = append(d.words, l.words()...)
			if len(d.words) > 128 {
				l.fail("too many words")
			}
		}
		p.lists[n] = d
		p.previous = n
	case "end":
		if p.block == nil {
			l.fail("unexpected end")
		}
		p.block = nil
	case "verbdirs":
		if !l.more() {
			l.fail("missing verb directory")
		}
		for l.more() {
			p.Table.VerbDirs = append(p.Table.VerbDirs, l.atom())
			p.dirs = append(p.dirs, p.at)
		}
	case "policy":
		i := l.choice("protected safe globalDeny globalAllowOverride allow deny walk writable noWrite writeWalk noUpload unitDeny")
		list := p.Policy.Lists()[i]
		copies := i < 3 && i != 1 && l.eat("copies")
		if !l.more() {
			l.fail("missing pattern")
		}
		for l.more() {
			glob := l.atom()
			if copies && (glob == "" || strings.HasSuffix(glob, "*") || strings.HasSuffix(glob, "/")) {
				l.fail("copies needs a pattern that ends with the end of a name")
			}
			if i == 0 && !strings.HasPrefix(glob, "/") && !strings.HasPrefix(glob, "*") {
				l.fail("protected glob must start with / or *")
			}
			if l.err == nil {
				*list = append(*list, glob)
				// People and tools name a copy after the file: site.pem~, site.pem.bak, site.pem-old, site.pem_1.
				for _, sign := range []string{"~", ".", "-", "_"} {
					if copies {
						*list = append(*list, glob+sign+"*")
					}
				}
			}
		}
		if !p.Policy.Valid() {
			l.fail("invalid policy entry")
		}
	case "tool":
		n := l.name()
		if p.tools[n] != nil {
			l.fail("duplicate tool")
			break
		}
		p.verb = n
		p.tools[n] = &tool{at: p.at}
		p.current = nil
	case "row":
		if p.tools[p.verb] == nil {
			l.fail("missing tool")
			break
		}
		r := &row{}
		r.Row = p.at
		for l.more() && !l.eat(":") {
			r.Path = append(r.Path, l.atom())
		}
		if len(r.Path) == 0 || r.Path[0] != p.verb {
			l.fail("row must start with current verb")
			break
		}
		switch l.choice("leaf group bare") {
		case 0:
			lo, hi, _ := strings.Cut(l.atom(), "-")
			a, e := strconv.ParseUint(lo, 10, 16)
			b, f := strconv.ParseUint(hi, 10, 16)
			if e != nil || f != nil {
				l.fail("expected min-max")
			}
			r.Min = uint16(a)
			r.Max = uint16(b)
		case 1:
			r.Kind = c.Group
		case 2:
			r.Kind = c.Group
			r.Flags = c.Bare
		}
		for l.more() {
			if !l.effect(&r.Effect) {
				if l.eat("literal") {
					r.Flags |= c.Literal
				} else if p.v4 && l.eat("disk-check") {
					r.Flags |= c.DiskCheck
				} else {
					r.Flags |= 1 << l.choice("dashdash interleave wordstyle stdin sends recurses needs-selector pipe-stdin")
				}
			}
		}
		p.current = r
		p.rows = append(p.rows, r)
		p.tools[p.verb].rows++
	case "opt", "slot", "use", "also":
		r := p.current
		if r == nil && p.block == nil {
			l.fail("missing row")
			break
		}
		switch op {
		case "also":
			var path []string
			for l.more() {
				path = append(path, l.atom())
			}
			if len(path) == 0 {
				l.fail("empty alias")
			} else {
				r.aliases = append(r.aliases, path)
			}
		case "use":
			if r.Flags&c.Literal != 0 {
				l.fail("literal excludes use")
				break
			}
			d := p.blocks[l.name()]
			if d == nil {
				l.fail("unknown block")
				break
			}
			d.used = true
			r.Options = append(r.Options, d.options...)
		case "slot":
			a := l.arg()
			if a.Kind == c.Text {
				l.comment()
			}
			r.Slots = append(r.Slots, a)
		case "opt":
			opts := l.option()
			if p.block != nil {
				p.block.options = append(p.block.options, opts...)
			} else {
				r.Options = append(r.Options, opts...)
			}
		}
	default:
		l.fail("unknown statement " + op)
	}
	if l.more() {
		l.fail("unexpected token " + l.items[0].value)
	}
	if l.err != nil {
		bad(l.err.Error())
	}
}
func (l *line) comment() {
	l.require("#")
	l.commented = true
	if !l.more() {
		l.fail("text needs a comment")
	}
	l.items = nil
}
