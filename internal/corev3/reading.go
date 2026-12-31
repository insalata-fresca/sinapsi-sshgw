package corev3

import (
	"slices"
	"strings"
)

type binding struct {
	node *Node
	opt  *Option
}
type argument struct {
	row  Location
	v    string
	kind Arg

	operand bool
}
type use struct {
	node        *Node
	opt         *Option
	word, value int
}
type reading struct {
	*evaluation
	StageResult
	effectRow, sendRow, selectorRow, recurseRow, followRow Location
	words                                                  []string
	count                                                  int
	node                                                   *Node
	uses                                                   []use
	seen                                                   map[binding]bool
	args                                                   []argument
	effect                                                 byte
	effectWord                                             int
	deferred                                               []int // words that need a DISK argument
	sends, recurse, needs, selector, follows, fill         bool
}

func (r *reading) stop(class, code byte, word int) {
	r.Class = class
	r.Code = code
	r.Word = uint16(word)
}
func (r *reading) unknown(code byte, word int) { r.stop(Unknown, code, word) }
func (r *reading) raise(effect byte, i int) {
	if effect > r.effect {
		r.effect = effect
		r.effectWord = i
		r.effectRow = r.node.Row
	}
}
func (r *reading) enter(n *Node, i int) {
	r.node = n
	r.Chain = append(r.Chain, n)
	r.Row = n.Row
	r.raise(n.Effect, i)
	if !r.sends && n.Flags&Sends != 0 {
		r.sendRow = n.Row
	}
	if !r.needs && n.Flags&NeedsSelector != 0 {
		r.selectorRow = n.Row
	}
	if !r.recurse && n.Flags&Recurses != 0 {
		r.recurseRow = n.Row
	}
	r.sends = r.sends || n.Flags&Sends != 0
	r.recurse = r.recurse || n.Flags&Recurses != 0
	r.needs = r.needs || n.Flags&NeedsSelector != 0
}
func option(n *Node, name string) *Option {
	for i := range n.Options {
		if n.Options[i].Name == name {
			return &n.Options[i]
		}
	}
	return nil
}
func (r *reading) options(i int) int {
	w := r.words[i]
	long := strings.HasPrefix(w, "--") || r.node.Flags&WordStyle != 0
	for j := 1; j < len(w); j++ {
		name, value, attached := "-"+w[j:j+1], "", false
		if long {
			name, value, attached = strings.Cut(w, "=")
		}
		o := option(r.node, name)
		if o == nil {
			r.unknown(UnknownOption, i)
			if !long {
				r.Detail = w[j]
			}
			return i + 1
		}
		if r.seen[binding{r.node, o}] && o.Flags&Repeatable == 0 {
			r.unknown(RepeatedOption, i)
			return i + 1
		}
		r.seen[binding{r.node, o}] = true
		r.raise(o.Effect, i)
		if !r.sends && o.Flags&OptSends != 0 {
			r.sendRow = r.node.Row
		}
		if !r.follows && o.Flags&Follows != 0 {
			r.followRow = r.node.Row
		}
		if !r.recurse && o.Flags&OptRecurses != 0 {
			r.recurseRow = r.node.Row
		}
		r.sends = r.sends || o.Flags&OptSends != 0
		r.recurse = r.recurse || o.Flags&OptRecurses != 0
		r.follows = r.follows || o.Flags&Follows != 0
		r.selector = r.selector || o.Flags&Selector != 0
		r.fill = r.fill || o.Flags&FillsFirst != 0
		u := use{r.node, o, i, -1}
		if o.Mode == None {
			if attached {
				r.unknown(UnexpectedValue, i)
				return i + 1
			}
			r.uses = append(r.uses, u)
			if long {
				return i + 1
			}
			continue
		}
		if !long {
			value = w[j+1:]
			attached = value != ""
		}
		if attached {
			if o.Mode == Separate || !long && value[0] == '=' {
				r.unknown(ValueForm, i)
				return i + 1
			}
		} else {
			switch o.Mode {
			case Optional:
				r.uses = append(r.uses, u)
				return i + 1
			case Attached:
				r.unknown(MissingValue, i)
				return i + 1
			}
			if i+1 == len(r.words) {
				r.unknown(MissingValue, i)
				return i + 1
			}
			i++
			value = r.words[i]
			if len(value) >= 2 && value[0] == '-' && o.Arg.Flags&Dash == 0 {
				r.unknown(OptionLikeValue, i)
				return i + 1
			}
		}
		// A disk is always a whole word, never the end of one.
		if attached && o.Arg.Kind == Disk || !r.fits(value, o.Arg, r.node) {
			r.unknown(BadArgument, i)
			return i + 1
		}
		u.value = i
		r.uses = append(r.uses, u)
		r.args[i] = argument{row: r.node.Row, v: value, kind: o.Arg}
		return i + 1
	}
	return i + 1
}
func (r *reading) read() {
	verb := r.words[0]
	if i := strings.LastIndexByte(verb, '/'); i >= 0 {
		d := verb[:max(i, 1)]
		if i == 1 || !slices.Contains(r.q.Table.VerbDirs, d) {
			r.unknown(VerbDirectory, 0)
			return
		}
		verb = verb[i+1:]
	}
	n := r.nodes[verb]
	if n == nil || len(n.Path) != 1 {
		r.unknown(UnknownVerb, 0)
		return
	}
	r.enter(n, 0)
	ended := false
	var ops []int
	for i := 1; i < len(r.words); {
		w := r.words[i]
		if r.node.Flags&Literal == 0 && !ended && len(w) >= 2 && w[0] == '-' {
			if len(ops) > 0 && r.node.Flags&Interleave == 0 {
				r.unknown(OptionAfterOperand, i)
				return
			}
			if w == "--" {
				if r.node.Kind == Group || r.node.Flags&DashDash == 0 {
					r.unknown(DashdashRefused, i)
					return
				}
				ended = true
				i++
				continue
			}
			i = r.options(i)
			if r.Code != 0 {
				return
			}
			continue
		}
		if r.node.Kind == Group {
			child := r.nodes[strings.Join(r.node.Path, " ")+" "+w]
			if child == nil || len(child.Path) != len(r.node.Path)+1 {
				r.unknown(UnknownSubcommand, i)
				return
			}
			r.enter(child, i)
		} else {
			ops = append(ops, i)
		}
		i++
	}
	leaf := r.node
	if leaf.Kind == Group && leaf.Flags&Bare == 0 {
		r.unknown(MissingSubcommand, Absent)
		return
	}
	shift := 0
	if r.fill {
		shift = 1
	}
	if len(ops)+shift < int(leaf.Min) {
		r.unknown(TooFewOperands, Absent)
		return
	}
	if len(ops)+shift > int(leaf.Max) {
		r.unknown(TooManyOperands, ops[int(leaf.Max)-shift])
		return
	}
	for j, i := range ops {
		a := leaf.Slots[min(j+shift, len(leaf.Slots)-1)]
		if !r.fits(r.words[i], a, leaf) {
			r.unknown(BadArgument, i)
			return
		}
		r.args[i] = argument{row: leaf.Row, v: r.words[i], kind: a, operand: true}
	}
	for _, i := range r.deferred {
		if r.args[i].kind.Kind != Disk {
			r.stop(Secret, NetRefused, i)
			return
		}
	}
	for _, u := range r.uses {
		if u.opt.Needs != "" && !(u.value >= 0 && slices.Contains(u.opt.Plain, r.args[u.value].v)) && !r.seen[binding{u.node, option(u.node, u.opt.Needs)}] {
			r.unknown(NeedsOption, Absent)
			r.Row = u.node.Row
			return
		}
	}
	for _, u := range r.uses {
		if u.opt.Excludes != "" && r.seen[binding{u.node, option(u.node, u.opt.Excludes)}] {
			r.unknown(ExcludedOption, Absent)
			r.Row = u.node.Row
			return
		}
	}
	r.checks()
}
func (r *reading) checks() {
	switch {
	case r.effect == 3:
		r.Row = r.effectRow
		r.stop(Forbidden, ForbiddenEffect, r.effectWord)
	case r.needs && !r.selector:
		r.Row = r.selectorRow
		r.stop(Forbidden, SelectorMissing, Absent)
	case r.Stage > 0 && r.sends:
		r.Row = r.sendRow
		r.stop(Forbidden, SendsAfterPipe, Absent)
	default:
		if r.recurse {
			target := slices.ContainsFunc(r.args, func(a argument) bool { return a.kind.Flags&Target != 0 && a.v != "-" })
			if target || r.node.Flags&PipeStdin == 0 || r.Stage == 0 {
				if r.follows {
					r.Row = r.followRow
					r.stop(Forbidden, FollowsLinks, Absent)
					return
				}
				if !target {
					r.Row = r.recurseRow
					r.stop(Forbidden, NoTarget, Absent)
					return
				}
			}
		}
		if !r.sameKeys() {
			return
		}
		r.server()
		if r.Code == 0 && r.effect > 0 {
			r.Row = r.effectRow
		}
	}
}
