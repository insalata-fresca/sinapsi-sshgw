// Package corev3 implements the stateless version 3 decision protocol and the
// messages of version 4, which share its types. See protocol4.go.
package corev3

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	MaxFrame = 262144
	Leaf     = 0
	Group    = 1
)
const (
	DashDash = 1 << iota
	Interleave
	WordStyle
	Stdin
	Sends
	Recurses
	NeedsSelector
	PipeStdin
	Bare
	Literal
	DiskCheck // protocol 4
)
const (
	None = iota
	Attached
	Separate
	Either
	Optional
)
const (
	Repeatable = 1 << iota
	OptSends
	OptRecurses
	Follows
	Selector
	FillsFirst
)
const (
	Path = 1 + iota
	Number
	Word
	Host
	URL
	Text
	Pattern
	Listed
	Disk  // protocol 4
	Range // protocol 4
)
const (
	Target = 1 << iota
	Write
	Folder
	Dash
)
const (
	Once = iota
	Maybe
	Any
	Some
)
const (
	Lower = 1 << iota
	Upper
	Digit
)

type Location struct {
	File string
	Line int
}
type Table struct {
	VerbDirs []string
	Nodes    []Node
}
type Node struct {
	Path            []string
	Kind, Effect    byte
	Flags, Min, Max uint16
	Slots           []Arg
	Options         []Option
	Row             Location // omitted on the wire
}
type Option struct {
	Name                string
	Mode, Effect, Flags byte
	Needs               string
	Plain               []string
	Excludes            string // protocol 4
	Arg                 Arg
}
type Arg struct {
	Kind, Flags byte
	Words       []string
	Parts       []Part

	// Protocol 4. A zero separator means that the argument has no key or range.
	KeySep   byte
	KeyMax   uint16
	RangeSep byte
	Step     uint64
}
type Part struct {
	Repeat byte
	Lead   string
	Words  []string
	Class  byte
	Chars  string
}
type Policy struct {
	Protected, Safe, GlobalDeny, GlobalAllowOverride, Allow, Deny, Walk, Writable, NoWrite, WriteWalk, NoUpload, UnitDeny []string
}

func (p *Policy) Lists() []*[]string {
	return []*[]string{&p.Protected, &p.Safe, &p.GlobalDeny, &p.GlobalAllowOverride, &p.Allow, &p.Deny, &p.Walk, &p.Writable, &p.NoWrite, &p.WriteWalk, &p.NoUpload, &p.UnitDeny}
}
func Printable(s string, lo byte) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < lo || s[i] > 126 {
			return false
		}
	}
	return true
}
func (p Policy) Valid() bool {
	for _, list := range p.Lists() {
		for _, s := range *list {
			if !utf8.ValidString(s) {
				return false
			}
		}
	}
	for _, s := range p.Safe {
		if !Printable(s, 32) || strings.ToLower(s) != s {
			return false
		}
	}
	return true
}
func digit(b byte) bool  { return b >= '0' && b <= '9' }
func letter(b byte) bool { return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' }
func optionName(s string, style bool) bool {
	if !strings.HasPrefix(s, "-") {
		return false
	}
	s = s[1:]
	if strings.HasPrefix(s, "-") {
		s = s[1:]
		if strings.HasPrefix(s, "-") {
			return false
		}
	} else if len(s) == 0 || !letter(s[0]) && !digit(s[0]) || !style && len(s) != 1 {
		return false
	}
	if len(s) < 1 || len(s) > 62 {
		return false
	}
	for i := range s {
		if !letter(s[i]) && !digit(s[i]) && !strings.ContainsRune("._-", rune(s[i])) {
			return false
		}
	}
	return true
}
func (a Arg) problem(stdin bool, effect byte) string {
	if a.Flags&Write != 0 && (stdin || effect == 0) {
		return "write needs an effect and excludes stdin"
	}
	if a.Kind != Path && a.Flags&(Target|Write|Folder) != 0 || a.Flags&Folder != 0 && a.Flags&Write == 0 {
		return "invalid path flags"
	}
	if len(a.Words) > 0 && a.Kind != Word && a.Kind != Host && a.Kind != URL {
		return "unexpected words"
	}
	for _, s := range a.Words {
		if s == "" {
			return "empty argument word"
		}
	}
	if (a.Kind == Pattern) != (len(a.Parts) > 0) {
		return "only patterns have parts and need at least one"
	}
	for _, part := range a.Parts {
		if len(part.Words) == 0 && part.Class == 0 && part.Chars == "" || !Printable(part.Lead+part.Chars, 32) {
			return "invalid pattern part"
		}
		for _, s := range part.Words {
			if s == "" {
				return "empty pattern word"
			}
		}
	}
	return a.problem4()
}
func ValidDir(d string) bool {
	if d == "/" {
		return true
	}
	if !strings.HasPrefix(d, "/") || !Printable(d, 33) {
		return false
	}
	for _, s := range strings.Split(d[1:], "/") {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	return true
}

var shellWords = strings.Fields("! { } [[ ]] case coproc do done elif else esac fi for function if in select then time until while " +
	". alias bg bind break builtin cd chdir compgen complete compopt continue declare dirs disown enable eval exec exit export " +
	"fc fg getopts hash history let local logout mapfile popd pushd read readarray readonly return set shift shopt source suspend trap typeset ulimit umask unalias unset")

// Problems checks section 6.3 separately from wire limits.
func (t Table) Problems(report func(int, string)) {
	for i, d := range t.VerbDirs {
		if !ValidDir(d) {
			report(-1-i, "invalid verb directory")
		}
	}
	seen := map[string]bool{}
	for i, n := range t.Nodes {
		bad := func(s string) { report(i, s) }
		if len(n.Path) > 0 && slices.Contains(shellWords, n.Path[0]) {
			bad("reserved shell verb")
		}
		if n.Flags&Literal != 0 && (n.Kind == Group || len(n.Options) != 0 ||
			slices.ContainsFunc(n.Slots, func(a Arg) bool { return a.Kind != Text })) {
			bad("literal needs a leaf with text slots and no options")
		}
		for _, s := range n.Path {
			if s == "" || !Printable(s, 33) || strings.ContainsAny(s, "/=") || s[0] == '-' {
				bad("invalid node path")
			}
		}
		pathName := strings.Join(n.Path, " ")
		if seen[pathName] {
			bad("duplicate path " + pathName)
		}
		seen[pathName] = true
		if n.Kind == Group {
			if n.Min != 0 || n.Max != 0 || len(n.Slots) > 0 {
				bad("group with operands")
			}
		} else if n.Flags&Bare != 0 || n.Min > n.Max || n.Max > 512 || (n.Max == 0) != (len(n.Slots) == 0) {
			bad("invalid leaf bounds, slots or flags")
		}
		if n.Flags&DiskCheck != 0 && !n.oneDisk() {
			bad("disk-check needs a leaf with one disk operand")
		}
		for j, a := range n.Slots {
			if s := a.problem(n.Flags&Stdin != 0, n.Effect); s != "" {
				bad(fmt.Sprintf("slot %d: %s", j, s))
			}
		}
		names := map[string]bool{}
		for _, o := range n.Options {
			if !optionName(o.Name, n.Flags&WordStyle != 0) {
				bad("invalid option " + o.Name)
			}
			if names[o.Name] {
				bad("duplicate option " + o.Name)
			}
			names[o.Name] = true
			if o.Flags&FillsFirst != 0 && (n.Kind == Group || len(n.Slots) < 2) {
				bad(o.Name + " needs two slots")
			}
			if o.Mode != None {
				if s := o.Arg.problem(n.Flags&Stdin != 0, o.Effect); s != "" {
					bad(o.Name + ": " + s)
				}
			}
		}
		for _, o := range n.Options {
			if o.Needs != "" && (!names[o.Needs] || o.Needs == o.Name) || len(o.Plain) > 0 && (o.Needs == "" || o.Mode == None) {
				bad(o.Name + ": invalid needs or plain")
			}
			if o.Excludes != "" && (!names[o.Excludes] || o.Excludes == o.Name) {
				bad(o.Name + ": invalid excludes")
			}
		}
	}
}
