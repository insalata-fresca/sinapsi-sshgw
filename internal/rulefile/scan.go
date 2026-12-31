package rulefile

import (
	"encoding/json"
	"fmt"
	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"strconv"
	"strings"
)

type lexeme struct {
	value  string
	quoted bool
}
type line struct {
	items     []lexeme
	err       error
	parser    *parser
	defining  *definition
	commented bool
}

func (l *line) fail(s string) {
	if l.err == nil {
		l.err = fmt.Errorf("%s", s)
	}
}
func (l *line) scan(s string, comments bool) {
	depth := 0
	for s != "" {
		s = strings.TrimLeft(s, " ")
		if s == "" {
			break
		}
		// A comment after a text argument is free prose, not JSON or rule syntax.
		if comments && depth == 0 && s[0] == '#' {
			l.items = append(l.items, lexeme{value: "#"})
			if strings.TrimSpace(s[1:]) != "" {
				l.items = append(l.items, lexeme{value: s[1:], quoted: true})
			}
			return
		}
		var item lexeme
		switch s[0] {
		case '(', ')':
			if s[0] == '(' {
				depth++
			} else {
				depth--
			}
			item.value = s[:1]
			s = s[1:]
		case '"':
			d := json.NewDecoder(strings.NewReader(s))
			if d.Decode(&item.value) != nil {
				l.fail("invalid JSON string")
				return
			}
			item.quoted = true
			s = s[d.InputOffset():]
			if s != "" && !strings.ContainsRune(" ()", rune(s[0])) {
				l.fail("missing token separator")
				return
			}
		default:
			i := strings.IndexAny(s, " ()\"")
			if i < 0 {
				i = len(s)
			}
			item.value = s[:i]
			s = s[i:]
			if strings.HasPrefix(s, "\"") {
				l.fail("quote inside token")
				return
			}
		}
		if !c.Printable(item.value, 32) {
			l.fail("non-printable token")
			return
		}
		l.items = append(l.items, item)
		if depth < 0 {
			l.fail("unexpected )")
			return
		}
	}
	if depth != 0 {
		l.fail("missing )")
	}
}
func (l *line) more() bool { return len(l.items) > 0 && l.err == nil }
func (l *line) take() lexeme {
	if !l.more() {
		l.fail("missing token")
		return lexeme{}
	}
	item := l.items[0]
	l.items = l.items[1:]
	return item
}
func (l *line) eat(v string) bool {
	if l.more() && l.items[0] == (lexeme{v, false}) {
		l.take()
		return true
	}
	return false
}
func (l *line) require(v string) {
	if !l.eat(v) {
		l.fail("expected " + v)
	}
}
func (l *line) atom() string {
	item := l.take()
	if !item.quoted {
		s := item.value
		switch {
		case s == "(" || s == ")":
			l.fail("expected literal")
		case s == "a-z" || s == "A-Z" || s == "0-9",
			strings.HasPrefix(s, "@") && len(s) > 1, strings.HasPrefix(s, "#"):
			l.fail("quote literal " + s)
		}
	}
	return item.value
}
func (l *line) name() string {
	s := l.atom()
	if s == "" {
		l.fail("empty name")
	}
	return s
}
func (l *line) choice(names string) byte {
	for i, s := range strings.Fields(names) {
		if l.eat(s) {
			return byte(i)
		}
	}
	l.fail("expected one of " + names)
	return 0
}
func (l *line) words() []string {
	if l.more() {
		item := l.items[0]
		if !item.quoted && strings.HasPrefix(item.value, "@") && len(item.value) > 1 {
			l.take()
			n := item.value[1:]
			d := l.parser.lists[n]
			if d == nil {
				l.fail("undefined list " + n)
				return nil
			}
			if d != l.defining {
				d.used = true
			}
			return d.words
		}
	}
	return []string{l.atom()}
}
func (l *line) list() []string {
	l.require("(")
	var out []string
	for l.more() && !l.eat(")") {
		out = append(out, l.words()...)
		if !l.more() {
			l.fail("missing )")
		}
	}
	if len(out) == 0 {
		l.fail("empty list")
	}
	return out
}
func (l *line) single() string { l.require("("); s := l.atom(); l.require(")"); return s }
func (l *line) part(repeat byte) c.Part {
	p := c.Part{Repeat: repeat}
	for l.more() && !l.eat(")") {
		switch {
		case l.eat("a-z"):
			p.Class |= c.Lower
		case l.eat("A-Z"):
			p.Class |= c.Upper
		case l.eat("0-9"):
			p.Class |= c.Digit
		case l.eat("chars"):
			p.Chars += l.single()
		case l.eat("lead"):
			if p.Lead != "" {
				l.fail("duplicate lead")
			}
			p.Lead = l.single()
			if len(p.Lead) != 1 {
				l.fail("lead needs one byte")
			}
		default:
			p.Words = append(p.Words, l.words()...)
		}
		if !l.more() {
			l.fail("missing )")
		}
	}
	return p
}
func (l *line) arg() c.Arg {
	if l.eat("list") {
		return l.suffix(l.shortList())
	}
	kinds := "path number word host url text pattern listed"
	if l.parser.v4 {
		kinds += " disk range"
	}
	a := c.Arg{Kind: l.choice(kinds+" list") + 1}
	switch a.Kind {
	case c.Path:
		if l.eat("(") {
			for l.more() && !l.eat(")") {
				a.Flags |= 1 << l.choice("target write folder")
				if !l.more() {
					l.fail("missing )")
				}
			}
		}
	case c.Host:
		if !l.more() || l.items[0] != (lexeme{"(", false}) {
			break
		}
		fallthrough
	case c.Word, c.URL:
		a.Words = l.list()
	case c.Pattern:
		l.require("(")
		for l.more() && !l.eat(")") {
			r := l.choice("once maybe any some")
			l.require("(")
			a.Parts = append(a.Parts, l.part(r))
			if !l.more() {
				l.fail("missing )")
			}
		}
	case c.Listed:
		l.require("(")
		l.require("units")
		l.require(")")
	case c.Range:
		l.require("(")
		a.RangeSep = l.separator()
		a.Step = l.positive(64)
		l.require(")")
	}
	return l.suffix(a)
}

// shortList reads what follows list, the short form of a pattern.
func (l *line) shortList() c.Arg {
	l.require("(")
	sep := l.atom()
	p := l.part(c.Once)
	if len(sep) != 1 || p.Lead != "" {
		l.fail("list needs a one byte separator and no lead")
	}
	q := p
	q.Repeat = c.Any
	q.Lead = sep
	return c.Arg{Kind: c.Pattern, Parts: []c.Part{p, q}}
}

// separator takes any single byte. Table.Problems checks that it is punctuation.
func (l *line) separator() byte {
	s := l.atom()
	if len(s) != 1 {
		l.fail("expected a one byte separator")
		return 0
	}
	return s[0]
}
func (l *line) positive(bits int) uint64 {
	s := l.atom()
	n, err := strconv.ParseUint(s, 10, bits)
	if err != nil || n == 0 || s[0] == '0' {
		l.fail("expected a positive number without leading zeros, at most " + strconv.Itoa(bits) + " bits")
	}
	return n
}

// suffix reads what may follow every argument.
func (l *line) suffix(a c.Arg) c.Arg {
	if l.parser.v4 && l.eat("key") {
		l.require("(")
		a.KeySep = l.separator()
		if !l.eat(")") {
			a.KeyMax = uint16(l.positive(16))
			l.require(")")
		}
	}
	if l.eat("dash") {
		a.Flags |= c.Dash
	}
	return a
}
func (l *line) effect(v *byte) bool {
	for i, s := range []string{"effect=1", "effect=2", "effect=3"} {
		if l.eat(s) {
			if *v != 0 {
				l.fail("duplicate effect")
			}
			*v = byte(i + 1)
			return true
		}
	}
	return false
}
func (l *line) option() []c.Option {
	var names []string
	for l.more() && strings.HasPrefix(l.items[0].value, "-") {
		names = append(names, l.atom())
	}
	if len(names) == 0 {
		l.fail("expected option name")
	}
	o := c.Option{Mode: l.choice("none attached separate either optional")}
	if o.Mode != c.None {
		o.Arg = l.arg()
	}
	for l.more() {
		switch {
		case l.effect(&o.Effect):
		case l.eat("needs"):
			if o.Needs != "" {
				l.fail("duplicate needs")
			}
			o.Needs = l.single()
			if o.Needs == "" {
				l.fail("empty needs")
			}
		case l.parser.v4 && l.eat("excludes"):
			if o.Excludes != "" {
				l.fail("duplicate excludes")
			}
			o.Excludes = l.single()
			if o.Excludes == "" {
				l.fail("empty excludes")
			}
		case l.eat("plain"):
			o.Plain = append(o.Plain, l.list()...)
		case o.Arg.Kind == c.Text && l.items[0] == (lexeme{value: "#"}):
			l.comment()
		case l.eat("dash"):
			l.fail("dash must immediately follow the argument, before option flags")
		default:
			o.Flags |= 1 << l.choice("repeat sends recurses follows selector fills-first")
		}
	}
	if o.Arg.Kind == c.Text && !l.commented {
		l.fail("text needs a comment")
	}
	var out []c.Option
	for _, n := range names {
		o.Name = n
		out = append(out, o)
	}
	return out
}
