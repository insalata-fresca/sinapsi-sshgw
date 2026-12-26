//go:build linux

package main

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The promises of section 10 that can be seen from outside. The program is compared with
// itself, and each of its answers with the one of the Go core.
func (e *exam) promises(n int, day uint64) {
	for i, seed := range []uint64{day, e.seed} {
		m := newMaker(seed, 2, e.real)
		for range (n + i) / 2 {
			kind := m.IntN(5)
			q, _ := m.question()
			for tries := 0; tries < 200 && kind == 3 && !severalParts(q); tries++ {
				q, _ = m.question()
			}
			if q.Op != opDecide {
				continue
			}
			if m.one(2) {
				q.Tickets, q.Server.Runs = nil, nil
			}
			first, body, ok := e.self("Q7", q)
			if !ok {
				continue
			}
			again, bodyAgain, ok := e.self("Q7", q)
			if ok && !bytes.Equal(body, bodyAgain) {
				e.broke("Q7", "the same question twice", q, first, again)
			}
			if first.Status != stOK {
				continue
			}
			switch kind {
			case 0:
				e.smallerTable(m, q, first)
			case 1:
				e.oneText(m, q, first)
			case 2:
				e.narrower(m, q, first)
			case 3:
				e.partsAlone(q, first)
			case 4:
				e.someRows(m, q, first)
			}
		}
	}
}

// severalParts looks for a command that is worth taking apart. The Go core only helps to choose it.
func severalParts(q question) bool {
	if q.Op != opDecide || !strings.ContainsAny(q.Command, ";&") {
		return false
	}
	r, err := readAnswer(q.Op, reference(q.body()))
	return err == nil && possible(r)
}

func possible(r result) bool { return r.Status == stOK && r.Answer.Decision != dDENY }

func (e *exam) self(promise string, q question) (result, []byte, bool) {
	body := q.body()
	if len(body) > maxFrame {
		return result{}, nil, false
	}
	e.Questions["promise "+promise]++
	b, err := e.answer(e.c, body, false)
	var r result
	broken := err != nil
	if err == nil {
		if r, err = readAnswer(q.Op, b); err == nil && r.Status == stOK && r.ID != q.ID {
			err = errors.New("the answer names another table")
		}
	}
	if err != nil {
		e.differ(difference{Kind: "promise", Section: "10 " + promise, Question: showQuestion(body), Want: "a well formed answer", Got: err.Error(), Body: body})
		if broken {
			e.again()
		}
		return r, nil, false
	}
	// The promises say how two answers belong together. That each one is right is asked beside it.
	x := item{"promise", "10 " + promise, "", body, reference(body)}
	if !bytes.Equal(b, x.want) {
		e.wrong(x, b, nil)
	}
	return r, b, true
}

func (e *exam) broke(promise, note string, q question, was, is result) {
	show := func(r result) string {
		if r.Status != stOK {
			return "status " + nameOf(statusNames, r.Status)
		}
		return fmt.Sprintf("%s %s %s stage=%s", nameOf(decisionNames, r.Answer.Decision), nameOf(classNames, r.Answer.Class), codeName(r.Answer.Code), at(r.Answer.Stage))
	}
	body := q.body()
	e.differ(difference{Kind: "promise", Section: "10 " + promise, Note: note, Question: showQuestion(body), Want: "in line with the first answer: " + show(was), Got: show(is), Body: body})
}

func same(a, b result) bool { return a.Answer == b.Answer && slices.Equal(a.Checks, b.Checks) }

// P4: what a smaller table understands, a bigger one answers in the same way.
func (e *exam) smallerTable(m *maker, q question, big result) {
	small := q
	small.Table = m.smaller(q.Table)
	r, _, ok := e.self("P4", small)
	if ok && r.Status == stOK && (possible(r) || r.Answer.Class != cUNKNOWN && r.Answer.Stage == 0 && !strings.ContainsAny(q.Command, ";|&")) && !same(r, big) {
		e.broke("P4", "with rows, options or words left out", small, big, r)
	}
}

func (m *maker) smaller(t table) table {
	t.VerbDirs, t.Nodes = m.without(t.VerbDirs), slices.Clone(t.Nodes)
	if len(t.Nodes) > 0 && m.one(3) {
		i := m.IntN(len(t.Nodes))
		t.Nodes = slices.Delete(t.Nodes, i, i+1)
	}
	small := func(a arg) arg {
		a.Words, a.Parts = m.without(a.Words), slices.Clone(a.Parts)
		for i := range a.Parts {
			a.Parts[i].Words = m.without(a.Parts[i].Words)
		}
		return a
	}
	for i := range t.Nodes {
		n := &t.Nodes[i]
		n.Slots, n.Options = slices.Clone(n.Slots), slices.Clone(n.Options)
		if len(n.Options) > 0 && m.one(3) {
			j := m.IntN(len(n.Options))
			n.Options = slices.Delete(n.Options, j, j+1)
		}
		for j := range n.Slots {
			n.Slots[j] = small(n.Slots[j])
		}
		for j := range n.Options {
			n.Options[j].Arg = small(n.Options[j].Arg)
		}
	}
	return t
}

func (m *maker) without(l []string) []string {
	if len(l) == 0 || !m.one(3) {
		return l
	}
	i := m.IntN(len(l))
	return slices.Delete(slices.Clone(l), i, i+1)
}

// P4a: only the rows of the verbs in the command, or all rows.
func (e *exam) someRows(m *maker, q question, r result) {
	more := q
	more.Table.Nodes = slices.Clone(q.Table.Nodes)
	at := m.IntN(len(more.Table.Nodes) + 1)
	more.Table.Nodes = slices.Insert(more.Table.Nodes, at, leaf("unused-1", 0, 1, 0, args(text)), leaf("unused-2 x", 0, 0, 0, nil).eff(2))
	if n, _, ok := e.self("P4a", more); ok && !strings.Contains(q.Command, "unused") && !(n.Status == stOK && same(n, r)) {
		e.broke("P4a", "with rows for other tools", more, r, n)
	}
}

// Q3: a ticket is for one text, one folder and one context.
func (e *exam) oneText(m *maker, q question, r result) {
	if r.Answer.Decision != dAPPROVAL || q.Now == 1<<64-1 {
		return
	}
	q.Tickets = []ticket{{1, q.Context, q.Directory, q.Command, q.Now + 1, 0}}
	n, _, ok := e.self("Q3", q)
	if !ok {
		return
	}
	if n.Answer.Decision != dALLOW || n.Answer.Ticket != 0 || n.Answer.Class != r.Answer.Class {
		e.broke("Q3", "with a ticket that fits", q, r, n)
	}
	other := func(note string, o question) {
		if o.Context == q.Context && o.Directory == q.Directory && o.Command == q.Command && o.Now == q.Now && o.Tickets[0] == q.Tickets[0] {
			return
		}
		if x, _, ok := e.self("Q3", o); ok && x.Status == stOK && x.Answer.Ticket != none {
			e.broke("Q3", note, o, r, x)
		}
	}
	o := q
	o.Command = m.change(q.Command)
	other("a ticket for another command", o)
	o = q
	o.Command += " "
	other("a ticket for another command", o)
	o = q
	o.Directory = pick(m, []string{"", "/a", "/srv"})
	other("a ticket for another folder", o)
	o = q
	o.Context += "x"
	other("a ticket for another context", o)
	o = q
	o.Now++
	other("a ticket that has expired", o)
	o = q
	o.Tickets = []ticket{q.Tickets[0]}
	o.Tickets[0].Used = 1
	other("a used ticket", o)
}

// Q5: a server with narrower lists refuses at least as much.
func (e *exam) narrower(m *maker, q question, r result) {
	narrow := q
	drop := func(l []string) []string {
		if len(l) == 0 {
			return l
		}
		i := m.IntN(len(l))
		return slices.Delete(slices.Clone(l), i, i+1)
	}
	glob := func() string { return m.globFor(m.path(q)) }
	switch m.IntN(5) {
	case 0:
		i := pick(m, []int{pDENY, pPROTECTED, pGLOBALDENY, pNOWRITE, pNOUPLOAD, pUNITDENY})
		narrow.Policy[i] = plus(q.Policy[i], glob())
	case 1:
		i := pick(m, []int{pWRITABLE, pWALK, pWRITEWALK, pSAFE, pOVERRIDE})
		narrow.Policy[i] = drop(q.Policy[i])
	case 2:
		if len(q.Policy[pALLOW]) > 1 {
			narrow.Policy[pALLOW] = drop(q.Policy[pALLOW])
		}
		narrow.Server.Words = plus(q.Server.Words, pick(m, []string{"1", "a", "srv", "731"}))
	case 3:
		narrow.Server.Units, narrow.Server.Roots = drop(q.Server.Units), drop(q.Server.Roots)
	case 4:
		if q.Server.Only == 0 {
			narrow.Server.Only = 1
			break
		}
		if len(q.Server.Writes) > 0 {
			i := m.IntN(len(q.Server.Writes))
			narrow.Server.Writes = slices.Delete(slices.Clone(q.Server.Writes), i, i+1)
		}
	}
	if n, _, ok := e.self("Q5", narrow); ok && possible(n) && !possible(r) {
		e.broke("Q5", "with narrower lists", narrow, r, n)
	}
	// Entries that run without asking never change a refusal.
	free := q
	free.Server.Runs = nil
	n, _, ok := e.self("Q5", free)
	if ok && (possible(n) != possible(r) || n.Answer.Decision == dALLOW && r.Answer.Decision == dAPPROVAL) {
		e.broke("Q5", "without the entries that run unasked", free, r, n)
	}
}

// Q8: a command is possible only if each part alone is, and one stage writes at most.
func (e *exam) partsAlone(q question, r result) {
	parts := cut(q.Command)
	if len(parts) < 2 || !possible(r) {
		return
	}
	writes := 0
	for _, p := range parts {
		alone := q
		alone.Command = p
		n, _, ok := e.self("Q8", alone)
		if !ok {
			return
		}
		if !possible(n) {
			e.broke("Q8", "a part alone", alone, r, n)
			return
		}
		if n.Answer.Class > 0 {
			writes++
		}
	}
	if writes > 1 {
		e.broke("Q8", fmt.Sprintf("%d parts write", writes), q, r, r)
	}
}

// cut splits a command that is known to be well formed into its parts.
func cut(c string) (l []string) {
	quote, from := byte(0), 0
	for i := 0; i < len(c); i++ {
		b := c[i]
		switch {
		case quote == '"' && b == '\\':
			i++
		case quote != 0:
			if b == quote {
				quote = 0
			}
		case b == '\'' || b == '"':
			quote = b
		case b == ';':
			l, from = append(l, c[from:i]), i+1
		case strings.HasPrefix(c[i:], "&&"):
			l, from = append(l, c[from:i]), i+2
			i++
		}
	}
	return append(l, c[from:])
}
