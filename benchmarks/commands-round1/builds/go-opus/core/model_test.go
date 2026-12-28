package core_test

// The tests see the core only through core.Answer. This file has their own
// model of a question, its encoder and a decoder for answers. Nothing here is
// shared with the program.

import (
	"encoding/binary"
	"fmt"
	"strings"
	"testing"

	"commands/core"
)

type Table struct {
	VerbDirs []string
	Nodes    []Node
}

type Node struct {
	Path                []string
	Kind, Effect, Flags int
	Min, Max            int
	Slots               []Arg
	Options             []Option
}

type Option struct {
	Name                string
	Mode, Effect, Flags int
	Arg                 Arg
}

type Arg struct {
	Kind, Flags int
	Seps        string
	Words       []string
}

type Entry struct {
	Class, Code, Detail, Word int
	Paths                     []Path
}

type Path struct{ Word, Offset, Flags int }

// Field values of section 7.2.
const (
	LEAF, GROUP = 0, 1

	DASHDASH, INTERLEAVE, WORD_STYLE, STDIN       = 1, 2, 4, 8
	SENDS, RECURSES, NEEDS_SELECTOR, PIPE_STDIN   = 16, 32, 64, 128
	NONE, ATTACHED, SEPARATE, EITHER, OPTIONAL    = 0, 1, 2, 3, 4
	REPEATABLE, O_SENDS, O_RECURSES, O_FOLLOWS    = 1, 2, 4, 8
	O_SELECTOR, O_FILLS_FIRST                     = 16, 32
	PATH, NUMBER, WORD, HOST, URL, TEXT           = 1, 2, 3, 4, 5, 6
	TARGET                                        = 1
	OK, MALFORMED, UNKNOWN_OPCODE, LIMIT_EXCEEDED = 0, 1, 2, 3
	BAD_TABLE                                     = 4
	NOWORD                                        = 0xFFFF
	POSSIBLE_MAX, CLASS_FORBIDDEN, CLASS_UNKNOWN  = 2, 3, 4
)

var codeNames = []string{
	"UNDERSTOOD", "UNKNOWN_VERB", "VERB_DIRECTORY", "UNKNOWN_SUBCOMMAND", "MISSING_SUBCOMMAND",
	"UNKNOWN_OPTION", "UNEXPECTED_VALUE", "MISSING_VALUE", "VALUE_FORM", "OPTION_LIKE_VALUE",
	"REPEATED_OPTION", "DASHDASH_REFUSED", "OPTION_AFTER_OPERAND", "BAD_ARGUMENT", "TOO_FEW_OPERANDS",
	"TOO_MANY_OPERANDS", "CANDIDATE_LIMIT", "FORBIDDEN_EFFECT", "SELECTOR_MISSING", "SENDS_AFTER_PIPE",
	"FOLLOWS_LINKS", "NO_TARGET",
}

type encoder []byte

func (e *encoder) u8(n int)  { *e = append(*e, byte(n)) }
func (e *encoder) u16(n int) { *e = binary.BigEndian.AppendUint16(*e, uint16(n)) }
func (e *encoder) str(s string) {
	e.u16(len(s))
	*e = append(*e, s...)
}
func (e *encoder) strs(l []string) {
	e.u16(len(l))
	for _, s := range l {
		e.str(s)
	}
}
func (e *encoder) arg(a Arg) {
	e.u8(a.Kind)
	e.u8(a.Flags)
	e.str(a.Seps)
	e.strs(a.Words)
}

func encode(t Table, stages [][]string) []byte {
	e := &encoder{1}
	e.strs(t.VerbDirs)
	e.u16(len(t.Nodes))
	for _, n := range t.Nodes {
		e.strs(n.Path)
		e.u8(n.Kind)
		e.u8(n.Effect)
		e.u8(n.Flags)
		e.u16(n.Min)
		e.u16(n.Max)
		e.u16(len(n.Slots))
		for _, a := range n.Slots {
			e.arg(a)
		}
		e.u16(len(n.Options))
		for _, o := range n.Options {
			e.str(o.Name)
			e.u8(o.Mode)
			e.u8(o.Effect)
			e.u8(o.Flags)
			if o.Mode != NONE {
				e.arg(o.Arg)
			}
		}
	}
	e.u16(len(stages))
	for _, s := range stages {
		e.strs(s)
	}
	return *e
}

// decodeResponse reads a response strictly: the exact shape and nothing after it.
func decodeResponse(b []byte) (status int, entries []Entry, err error) {
	defer func() {
		if recover() != nil {
			err = fmt.Errorf("short response % x", b)
		}
	}()
	u8 := func() int { v := b[0]; b = b[1:]; return int(v) }
	u16 := func() int { return u8()<<8 | u8() }
	status = u8()
	if status == OK {
		for n := u16(); n > 0; n-- {
			e := Entry{Class: u8(), Code: u8(), Detail: u8(), Word: u16()}
			for m := u16(); m > 0; m-- {
				e.Paths = append(e.Paths, Path{u16(), u16(), u8()})
			}
			entries = append(entries, e)
		}
	}
	if len(b) != 0 || status > BAD_TABLE {
		err = fmt.Errorf("status %d, %d bytes too many", status, len(b))
	}
	return status, entries, err
}

// ask gives the entries of a request that must have the status OK.
func ask(t testing.TB, table Table, stages ...[]string) []Entry {
	t.Helper()
	status, entries, err := decodeResponse(core.Answer(encode(table, stages)))
	if err != nil || status != OK || len(entries) != len(stages) {
		t.Fatalf("status %d, %d entries for %d stages, %v\n%+v\n%q", status, len(entries), len(stages), err, table, stages)
	}
	return entries
}

func (e Entry) String() string {
	s := fmt.Sprintf("%d %s %d %d", e.Class, codeNames[e.Code], e.Detail, e.Word)
	for _, p := range e.Paths {
		s += fmt.Sprintf(" %d:%d", p.Word, p.Offset) + strings.Repeat("r", p.Flags)
	}
	return s
}
