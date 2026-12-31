package corev3

import (
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	Absent   = 0xffff
	Deny     = 0
	Approval = 1
	Allow    = 2
)
const (
	Read = iota
	Reversible
	Irreversible
	Forbidden
	Unknown
	Secret
)
const (
	CommandTicket = 1
	UploadTicket  = 2
)

type Ticket struct {
	Kind                     byte
	Context, Directory, Text string
	Expires                  uint64
	Used                     bool
}
type Check struct {
	Path   string
	Folder bool
	Disk   bool // protocol 4: Path is a disk operand, not the file of a write
}
type Answer struct {
	Decision, Class, Code, Detail byte
	Stage, Word, Ticket           uint16
	Checks                        []Check
	Canonical                     string
}
type StageResult struct {
	Answer
	Row   Location
	Chain []*Node
}
type evaluation struct {
	paths
	q     *Request
	nodes map[string]*Node
}

func answer(class, code byte) Answer {
	d := byte(Deny)
	if class == Read {
		d = Allow
	} else if class < Forbidden {
		d = Approval
	}
	return Answer{Decision: d, Class: class, Code: code, Stage: Absent, Word: Absent, Ticket: Absent}
}
func (x *evaluation) ticket(a Answer) Answer {
	if a.Decision != Approval {
		return a
	}
	kind, dir, text := byte(CommandTicket), x.q.Directory, x.q.Command
	if x.q.Op == Upload {
		kind, dir, text = UploadTicket, x.q.Content, x.q.Path
	}
	for i, t := range x.q.Tickets {
		if t.Kind == kind && !t.Used && x.q.Now < t.Expires && t.Context == x.q.Context && t.Directory == dir && t.Text == text {
			a.Decision = Allow
			a.Ticket = uint16(i)
			break
		}
	}
	return a
}
func (x *evaluation) other() Answer {
	q := x.q
	switch q.Op {
	case File:
		v, canonical := x.eval(q.Path)
		if utf8.ValidString(q.Path) {
			if control(q.Path) {
				return answer(Unknown, ControlCharacter)
			}
			if x.denies(q.Path) {
				return answer(Forbidden, ServerWord)
			}
		}
		if v != 0 {
			a := answer(Secret, PathRefused)
			a.Detail = v
			return a
		}
		a := answer(Read, 0)
		a.Canonical = canonical
		return a
	case Upload:
		if !x.up(q.Path) {
			return answer(Forbidden, UploadRefused)
		}
		if x.denies(q.Path) {
			return answer(Forbidden, ServerWord)
		}
		return x.approve(answer(Irreversible, 0), nil)
	case Parent:
		if !x.app(q.File, q.Server.Roots) {
			return answer(Forbidden, ParentRefused)
		}
		if x.denies(q.File) {
			return answer(Forbidden, ServerWord)
		}
		if q.Parent != q.File[:strings.LastIndexByte(q.File, '/')] {
			return answer(Forbidden, ParentRefused)
		}
		return answer(Read, 0)
	}
	return answer(Unknown, UnknownVerb)
}
func (x *evaluation) stage(words []string, pos, count int) *reading {
	r := reading{evaluation: x, words: words, count: count, seen: map[binding]bool{}, args: make([]argument, len(words))}
	r.Answer = answer(Read, 0)
	r.Stage = uint16(pos)
	for i, w := range words {
		if x.denies(w) {
			r.stop(Forbidden, ServerWord, i)
			r.Decision = Deny
			return &r
		}
	}
	for i := 1; i < len(words); i++ {
		code, deferred := x.net(words[i], x.q.Directory, slices.Contains(x.q.Server.Disks, words[i]))
		if code != 0 {
			r.stop(Secret, code, i)
			r.Decision = Deny
			return &r
		}
		if deferred {
			r.deferred = append(r.deferred, i)
		}
	}
	r.read()
	r.Decision = answer(r.Class, r.Code).Decision
	if r.Decision == Deny {
		r.Checks = nil
	}
	return &r
}

// Explain evaluates a validated question without framing. Rows refer to q.Table.
// Server and net refusals precede reading, so those stages have no row. Only a
// net refusal that was deferred for a listed disk (protocol 4) has one.
func Explain(q Request) (Answer, []StageResult) {
	x := evaluation{q: &q, paths: paths{Policy: q.Policy}}
	if q.Op != Decide {
		return x.other(), nil
	}
	if a := x.directory(); a.Code != 0 {
		return a, nil
	}
	var positions [16]int
	words, code, detail := split(q.Command, &positions)
	if code != 0 {
		a := answer(Unknown, code)
		a.Detail = detail
		return a, nil
	}
	if textLoad(words, q.Directory) > 32768 {
		return answer(Unknown, TooMuchText), nil
	}
	x.nodes = make(map[string]*Node, len(q.Table.Nodes))
	for i := range q.Table.Nodes {
		n := &q.Table.Nodes[i]
		x.nodes[strings.Join(n.Path, " ")] = n
	}
	result := answer(Read, 0)
	var write *reading
	second := uint16(Absent)
	firstSend := uint16(Absent)
	var stages []StageResult
	for i, w := range words {
		s := x.stage(w, positions[i], len(words))
		s.Stage = uint16(i)
		if s.sends && firstSend == Absent {
			firstSend = s.Stage
		}
		stages = append(stages, s.StageResult)
		switch {
		case result.Class == Secret:
			continue
		case s.Class == Secret:
			result = s.Answer
		case result.Decision == Deny:
			continue
		case s.Decision == Deny:
			result = s.Answer
		case s.Class != Read:
			if write == nil {
				write = s
				result = s.Answer
			} else if second == Absent {
				second = s.Stage
			}
		}
	}
	if result.Decision == Approval && second != Absent {
		result = answer(Forbidden, SeveralWrites)
		result.Stage = second
	} else if result.Decision == Approval && firstSend < result.Stage {
		result = answer(Forbidden, SendsBeforeWrite)
		result.Stage = firstSend
	}
	return x.approve(result, write), stages
}
