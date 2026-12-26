//go:build linux

package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// This file writes and reads the messages of section 11 of the specification.
// It shares no code with a core, so a mistake in a core can't hide here.

const maxFrame = 262144

const (
	opHello  = 0x10
	opTable  = 0x20
	opDecide = 0x21
	opFile   = 0x22
	opUpload = 0x23
	opParent = 0x24
)

const (
	stOK, stMalformed, stOpcode, stLimit, stTable, stPolicy, stServer = 0, 1, 2, 3, 4, 5, 6
)

const none = 0xFFFF

// Node flags, option flags and argument flags, from bit 0 upwards (section 11.2).
const (
	nDASHDASH = 1 << iota
	nINTERLEAVE
	nWORDSTYLE
	nSTDIN
	nSENDS
	nRECURSES
	nSELECTOR
	nPIPE
	nBARE
	nLITERAL
)

const (
	oREPEAT = 1 << iota
	oSENDS
	oRECURSES
	oFOLLOWS
	oSELECTOR
	oFIRST
)

const (
	aTARGET = 1 << iota
	aWRITE
	aFOLDER
	aDASH
)

const (
	mNONE, mATTACHED, mSEPARATE, mEITHER, mOPTIONAL              = 0, 1, 2, 3, 4
	kPATH, kNUMBER, kWORD, kHOST, kURL, kTEXT, kPATTERN, kLISTED = 1, 2, 3, 4, 5, 6, 7, 8
	rONCE, rMAYBE, rANY, rSOME                                   = 0, 1, 2, 3
	cLOWER, cUPPER, cDIGIT                                       = 1, 2, 4
)

// The lists of the policy, in the order of the message.
const (
	pPROTECTED = iota
	pSAFE
	pGLOBALDENY
	pOVERRIDE
	pALLOW
	pDENY
	pWALK
	pWRITABLE
	pNOWRITE
	pWRITEWALK
	pNOUPLOAD
	pUNITDENY
	pLISTS
)

type (
	table struct {
		VerbDirs []string `json:",omitempty"`
		Nodes    []node
	}
	node struct {
		Path            []string
		Kind, Effect    byte
		Flags, Min, Max uint16
		Slots           []arg    `json:",omitempty"`
		Options         []option `json:",omitempty"`
	}
	option struct {
		Name                string
		Mode, Effect, Flags byte
		Needs               string   `json:",omitempty"`
		Plain               []string `json:",omitempty"`
		Arg                 arg
	}
	arg struct {
		Kind, Flags byte
		Words       []string `json:",omitempty"`
		Parts       []part   `json:",omitempty"`
	}
	part struct {
		Repeat byte
		Lead   string
		Words  []string
		Class  byte
		Bytes  string
	}
	policy [pLISTS][]string
	server struct {
		Words, Units, Roots []string
		Only                byte
		Writes              [][]string
		Runs                []entry
		Uploads             []string
	}
	entry struct {
		Words   []string
		Effect  byte
		Options []string
		Args    []string
	}
	ticket struct {
		Kind                     byte
		Context, Directory, Text string
		Expires                  uint64
		Used                     byte
	}
	// A question holds the fields of every operation. Op says which of them count.
	// For file, upload and parent, Command is the path or the file, and
	// Directory is the content of an upload or the parent.
	question struct {
		Op        byte
		ID        [32]byte
		Table     table
		Policy    policy
		Server    server
		Context   string
		Now       uint64
		Tickets   []ticket
		Directory string
		Command   string
	}
	answer struct {
		Decision, Class, Code, Detail byte
		Stage, Word, Ticket           uint16
	}
	check struct {
		Path   string
		Folder byte
	}
)

type writer []byte

func (w *writer) u8(v byte)    { *w = append(*w, v) }
func (w *writer) u16(v int)    { *w = binary.BigEndian.AppendUint16(*w, uint16(v)) }
func (w *writer) str(s string) { w.u16(len(s)); *w = append(*w, s...) }
func (w *writer) list(l []string) {
	w.u16(len(l))
	for _, s := range l {
		w.str(s)
	}
}

func (w *writer) arg(a arg) {
	w.u8(a.Kind)
	w.u8(a.Flags)
	w.list(a.Words)
	w.u16(len(a.Parts))
	for _, p := range a.Parts {
		w.u8(p.Repeat)
		w.str(p.Lead)
		w.list(p.Words)
		w.u8(p.Class)
		w.str(p.Bytes)
	}
}

func (w *writer) table(t table) {
	w.list(t.VerbDirs)
	w.u16(len(t.Nodes))
	for _, n := range t.Nodes {
		w.list(n.Path)
		w.u8(n.Kind)
		w.u8(n.Effect)
		w.u16(int(n.Flags))
		w.u16(int(n.Min))
		w.u16(int(n.Max))
		w.u16(len(n.Slots))
		for _, a := range n.Slots {
			w.arg(a)
		}
		w.u16(len(n.Options))
		for _, o := range n.Options {
			w.str(o.Name)
			w.u8(o.Mode)
			w.u8(o.Effect)
			w.u8(o.Flags)
			w.str(o.Needs)
			w.list(o.Plain)
			if o.Mode != mNONE {
				w.arg(o.Arg)
			}
		}
	}
}

func (w *writer) policy(p policy) {
	for _, l := range p {
		w.list(l)
	}
}

func (w *writer) server(s server) {
	w.list(s.Words)
	w.list(s.Units)
	w.list(s.Roots)
	w.u8(s.Only)
	w.u16(len(s.Writes))
	for _, l := range s.Writes {
		w.list(l)
	}
	w.u16(len(s.Runs))
	for _, r := range s.Runs {
		w.list(r.Words)
		w.u8(r.Effect)
		w.list(r.Options)
		w.list(r.Args)
	}
	w.list(s.Uploads)
}

func (w *writer) tickets(l []ticket) {
	w.u16(len(l))
	for _, t := range l {
		w.u8(t.Kind)
		w.str(t.Context)
		w.str(t.Directory)
		w.str(t.Text)
		*w = binary.BigEndian.AppendUint64(*w, t.Expires)
		w.u8(t.Used)
	}
}

func (q question) body() []byte {
	w := writer{q.Op}
	if q.Op == opHello {
		w.u16(int(q.Now))
		return append(w, q.ID[:]...)
	}
	w = append(w, q.ID[:]...)
	if q.Op == opTable || q.Op == opDecide {
		w.table(q.Table)
	}
	if q.Op == opTable {
		return w
	}
	w.policy(q.Policy)
	w.server(q.Server)
	if q.Op == opDecide || q.Op == opUpload {
		w.str(q.Context)
		w = binary.BigEndian.AppendUint64(w, q.Now)
		w.tickets(q.Tickets)
	}
	first, second := q.Command, q.Directory
	if q.Op == opDecide {
		first, second = second, first
	}
	w.str(first)
	if q.Op != opFile {
		w.str(second)
	}
	return w
}

func status(s byte) []byte { return []byte{s} }

func answerBody(id [32]byte, a answer, checks []check, withChecks bool) []byte {
	w := writer(append([]byte{stOK}, id[:]...))
	w = append(w, a.Decision, a.Class, a.Code, a.Detail)
	w.u16(int(a.Stage))
	w.u16(int(a.Word))
	w.u16(int(a.Ticket))
	if withChecks {
		w.u16(len(checks))
		for _, c := range checks {
			w.str(c.Path)
			w.u8(c.Folder)
		}
	}
	return w
}

func fileBody(id [32]byte, a answer, canonical string) []byte {
	w := writer(answerBody(id, a, nil, false))
	w.str(canonical)
	return w
}

func tableBody(id [32]byte, nodes int) []byte {
	w := writer(append([]byte{stOK}, id[:]...))
	w.u16(nodes)
	return w
}

// A reader for answers and for the readable form of a question.
type reader struct {
	b   []byte
	bad bool
}

func (r *reader) take(n int) []byte {
	if n > len(r.b) {
		r.bad, r.b = true, nil
		return make([]byte, n)
	}
	v := r.b[:n]
	r.b = r.b[n:]
	return v
}
func (r *reader) u8() byte    { return r.take(1)[0] }
func (r *reader) u16() int    { return int(binary.BigEndian.Uint16(r.take(2))) }
func (r *reader) u64() uint64 { return binary.BigEndian.Uint64(r.take(8)) }
func (r *reader) str() string { return string(r.take(r.u16())) }

func many[T any](r *reader, f func() T) []T {
	var l []T
	for n := r.u16(); n > 0 && !r.bad; n-- {
		l = append(l, f())
	}
	return l
}
func (r *reader) list() []string { return many(r, r.str) }

func (r *reader) arg() arg {
	return arg{r.u8(), r.u8(), r.list(), many(r, func() part {
		return part{r.u8(), r.str(), r.list(), r.u8(), r.str()}
	})}
}

func (r *reader) table() table {
	return table{r.list(), many(r, func() node {
		n := node{Path: r.list(), Kind: r.u8(), Effect: r.u8(), Flags: uint16(r.u16()), Min: uint16(r.u16()), Max: uint16(r.u16())}
		n.Slots = many(r, r.arg)
		n.Options = many(r, func() option {
			o := option{Name: r.str(), Mode: r.u8(), Effect: r.u8(), Flags: r.u8(), Needs: r.str(), Plain: r.list()}
			if o.Mode != mNONE {
				o.Arg = r.arg()
			}
			return o
		})
		return n
	})}
}

func (r *reader) policy() (p policy) {
	for i := range p {
		p[i] = r.list()
	}
	return
}

func (r *reader) server() server {
	return server{Words: r.list(), Units: r.list(), Roots: r.list(), Only: r.u8(), Writes: many(r, r.list),
		Runs:    many(r, func() entry { return entry{r.list(), r.u8(), r.list(), r.list()} }),
		Uploads: r.list()}
}

func (r *reader) tickets() []ticket {
	return many(r, func() ticket { return ticket{r.u8(), r.str(), r.str(), r.str(), r.u64(), r.u8()} })
}

// readQuestion reads a well formed question. It doesn't check ranges.
func readQuestion(b []byte) (q question, err error) {
	r := &reader{b: b}
	q.Op = r.u8()
	switch q.Op {
	case opHello:
		q.Now = uint64(r.u16())
		copy(q.ID[:], r.take(32))
	case opTable, opDecide, opFile, opUpload, opParent:
		copy(q.ID[:], r.take(32))
		if q.Op == opTable || q.Op == opDecide {
			q.Table = r.table()
		}
		if q.Op == opTable {
			break
		}
		q.Policy, q.Server = r.policy(), r.server()
		if q.Op == opDecide || q.Op == opUpload {
			q.Context, q.Now, q.Tickets = r.str(), r.u64(), r.tickets()
		}
		q.Command = r.str()
		if q.Op != opFile {
			q.Directory = r.str()
		}
		if q.Op == opDecide {
			q.Command, q.Directory = q.Directory, q.Command
		}
	default:
		return q, errors.New("no such operation")
	}
	if r.bad || len(r.b) > 0 {
		return q, errors.New("not well formed")
	}
	return q, nil
}

type result struct {
	Status    byte
	ID        [32]byte
	Answer    answer
	Checks    []check
	Canonical string
	Nodes     int
}

func readAnswer(op byte, b []byte) (a result, err error) {
	r := &reader{b: b}
	a.Status = r.u8()
	if a.Status != stOK {
		if len(b) != 1 {
			err = errors.New("a refusal has more than one byte")
		} else if int(a.Status) >= len(statusNames) {
			err = fmt.Errorf("0x%02x is no status", a.Status)
		}
		return
	}
	copy(a.ID[:], r.take(32))
	switch op {
	case opTable:
		a.Nodes = r.u16()
	case opDecide, opFile, opUpload, opParent:
		a.Answer = answer{r.u8(), r.u8(), r.u8(), r.u8(), uint16(r.u16()), uint16(r.u16()), uint16(r.u16())}
		if op == opDecide {
			a.Checks = many(r, func() check { return check{r.str(), r.u8()} })
		}
		if op == opFile {
			a.Canonical = r.str()
		}
	default:
		return a, errors.New("no payload known for this operation")
	}
	if r.bad || len(r.b) > 0 {
		return a, errors.New("the payload has a wrong length")
	}
	return a, a.wellFormed(op)
}

// wellFormed looks at every field that has a range (sections 2, 9.4 and 11.2).
func (a result) wellFormed(op byte) error {
	if op == opTable {
		if a.Nodes > 1024 {
			return errors.New("more than 1,024 nodes")
		}
		return nil
	}
	w := a.Answer
	i, known := codes[w.Code]
	switch {
	case int(w.Decision) >= len(decisionNames):
		return fmt.Errorf("0x%02x is no decision", w.Decision)
	case int(w.Class) >= len(classNames):
		return fmt.Errorf("0x%02x is no class", w.Class)
	case !known:
		return fmt.Errorf("0x%02x is no code", w.Code)
	case i.class != 9 && (w.Class != i.class || w.Decision != dDENY):
		return fmt.Errorf("%s belongs to a refusal of the class %s", i.name, classNames[i.class])
	case i.class == 9 && (w.Decision == dDENY || w.Class > cIRREVERSIBLE):
		return fmt.Errorf("%s doesn't belong to a refusal", i.name)
	case w.Stage != none && w.Stage >= 16 || w.Word != none && w.Word >= 256 || w.Ticket != none && w.Ticket >= 64:
		return errors.New("a stage, word or ticket that no question can have")
	case w.Decision == dDENY && (len(a.Checks) > 0 || w.Ticket != none):
		return errors.New("a refusal with a check or a ticket")
	case w.Decision != dALLOW && a.Canonical != "":
		return errors.New("a canonical path without ALLOW")
	}
	for _, c := range a.Checks {
		if c.Folder > 1 {
			return fmt.Errorf("0x%02x is no flag", c.Folder)
		}
	}
	return nil
}

// apart shows the first byte in which two answers differ, and what stands there.
func apart(op byte, want, got []byte) string {
	i := 0
	for i < len(want) && i < len(got) && want[i] == got[i] {
		i++
	}
	value := func(b []byte) string {
		if i < len(b) {
			return fmt.Sprintf("0x%02x", b[i])
		}
		return "nothing"
	}
	if i == len(want) && i == len(got) {
		return "no byte differs"
	}
	return fmt.Sprintf("byte %d of the answer (%s): expected %s, got %s. Expected length %d, got %d", i, field(op, i), value(want), value(got), len(want), len(got))
}

func field(op byte, i int) string {
	names := []string{"decision", "class", "code", "detail", "stage", "stage", "word", "word", "ticket", "ticket"}
	switch {
	case i == 0:
		return "status"
	case op == opHello && i < 3:
		return "protocol"
	case op == opHello:
		return "hello"
	case i <= 32:
		return "table id"
	case op == opTable:
		return "nodes"
	case i-33 < len(names):
		return names[i-33]
	case op == opDecide:
		return "checks"
	case op == opFile:
		return "canonical path"
	}
	return "behind the end"
}

type hello struct {
	Protocol      int
	Name, Version string
}

func readHello(b []byte) (h hello, err error) {
	r := &reader{b: b}
	if r.u8() != stOK {
		return h, errors.New("hello was refused")
	}
	h.Protocol, h.Name, h.Version = r.u16(), r.str(), r.str()
	zero, frame, ops := string(r.take(32)), binary.BigEndian.Uint32(r.take(4)), many(r, r.u8)
	if r.bad || len(r.b) > 0 {
		return h, errors.New("the answer to hello has a wrong length")
	}
	if h.Protocol != 3 {
		return h, fmt.Errorf("the program speaks protocol %d, this exam is for protocol 3", h.Protocol)
	}
	for _, s := range []string{h.Name, h.Version} {
		if len(s) < 1 || len(s) > 64 || strings.Trim(s, letters+digits+"._+-") != "" {
			return h, errors.New("name or version in hello isn't 1 to 64 of the allowed bytes")
		}
	}
	if zero != strings.Repeat("\x00", 32) {
		return h, errors.New("the 32 bytes after the version in hello aren't zero")
	}
	if frame != maxFrame {
		return h, fmt.Errorf("maxFrame in hello is %d, not %d", frame, maxFrame)
	}
	if string(ops) != "\x20\x21\x22\x23\x24" {
		return h, fmt.Errorf("the operations in hello are % x, not 20 21 22 23 24", ops)
	}
	return h, nil
}

const (
	letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"
	digits  = "0123456789"
)

// Codes of section 9.4 with their class. Class 9 stands for "that of the write".
type codeInfo struct {
	name  string
	class byte
}

const (
	cREAD, cREVERSIBLE, cIRREVERSIBLE, cFORBIDDEN, cUNKNOWN, cSECRET = 0, 1, 2, 3, 4, 5
	dDENY, dAPPROVAL, dALLOW                                         = 0, 1, 2
)

var codes = map[byte]codeInfo{
	0x00: {"UNDERSTOOD", 9}, 0x01: {"UNKNOWN_VERB", 4}, 0x02: {"VERB_DIRECTORY", 4}, 0x03: {"UNKNOWN_SUBCOMMAND", 4},
	0x04: {"MISSING_SUBCOMMAND", 4}, 0x05: {"UNKNOWN_OPTION", 4}, 0x06: {"UNEXPECTED_VALUE", 4}, 0x07: {"MISSING_VALUE", 4},
	0x08: {"VALUE_FORM", 4}, 0x09: {"OPTION_LIKE_VALUE", 4}, 0x0A: {"REPEATED_OPTION", 4}, 0x0B: {"DASHDASH_REFUSED", 4},
	0x0C: {"OPTION_AFTER_OPERAND", 4}, 0x0D: {"BAD_ARGUMENT", 4}, 0x0E: {"TOO_FEW_OPERANDS", 4}, 0x0F: {"TOO_MANY_OPERANDS", 4},
	0x11: {"FORBIDDEN_EFFECT", 3}, 0x12: {"SELECTOR_MISSING", 3}, 0x13: {"SENDS_AFTER_PIPE", 3}, 0x14: {"FOLLOWS_LINKS", 3},
	0x15: {"NO_TARGET", 3}, 0x16: {"NEEDS_OPTION", 4}, 0x20: {"INVALID_UTF8", 4}, 0x21: {"BLANK", 4},
	0x22: {"CONTROL_CHARACTER", 4}, 0x23: {"SPLIT_ERROR", 4}, 0x24: {"NO_STAGE", 4}, 0x25: {"TOO_MANY_WORDS", 4},
	0x26: {"TOO_MUCH_TEXT", 4}, 0x30: {"NET_LIMIT", 5}, 0x31: {"NET_REFUSED", 5}, 0x40: {"BAD_DIRECTORY", 4},
	0x41: {"DIRECTORY_REFUSED", 5}, 0x42: {"SERVER_WORD", 3}, 0x43: {"PATH_RELATIVE", 5}, 0x44: {"PATH_REFUSED", 5},
	0x45: {"WALK_REFUSED", 5}, 0x46: {"WRITE_REFUSED", 3}, 0x47: {"WRITE_NOT_LISTED", 3}, 0x48: {"WRITE_IN_DIRECTORY", 3},
	0x49: {"UPLOAD_REFUSED", 3}, 0x4A: {"PARENT_REFUSED", 3}, 0x4B: {"SEVERAL_WRITES", 3}, 0x4C: {"RUNS_UNASKED", 9},
	0x4D: {"SENDS_BEFORE_WRITE", 3},
}

const (
	unknownVerb = iota + 1
	verbDirectory
	unknownSubcommand
	missingSubcommand
	unknownOption
	unexpectedValue
	missingValue
	valueForm
	optionLikeValue
	repeatedOption
	dashdashRefused
	optionAfterOperand
	badArgument
	tooFewOperands
	tooManyOperands
	_
	forbiddenEffect
	selectorMissing
	sendsAfterPipe
	followsLinks
	noTarget
	needsOption
)

const (
	invalidUTF8 = iota + 0x20
	blank
	controlCharacter
	splitError
	noStage
	tooManyWords
	tooMuchText
)

const (
	netLimit   = 0x30
	netRefused = 0x31
)

const (
	badDirectory = iota + 0x40
	directoryRefused
	serverWord
	pathRelative
	pathRefused
	walkRefused
	writeRefused
	writeNotListed
	writeInDirectory
	uploadRefused
	parentRefused
	severalWrites
	runsUnasked
	sendsBeforeWrite
)

var (
	opNames       = map[byte]string{opHello: "hello", opTable: "table", opDecide: "decide", opFile: "file", opUpload: "upload", opParent: "parent"}
	statusNames   = []string{"OK", "MALFORMED", "UNKNOWN_OPCODE", "LIMIT_EXCEEDED", "BAD_TABLE", "BAD_POLICY", "BAD_SERVER"}
	decisionNames = []string{"DENY", "APPROVAL", "ALLOW"}
	classNames    = []string{"READ", "REVERSIBLE", "IRREVERSIBLE", "FORBIDDEN", "UNKNOWN", "SECRET"}
)

func nameOf(l []string, i byte) string {
	if int(i) < len(l) {
		return l[i]
	}
	return fmt.Sprintf("0x%02x", i)
}

func codeName(c byte) string {
	if i, ok := codes[c]; ok {
		return i.name
	}
	return fmt.Sprintf("0x%02x", c)
}

func opName(op byte) string {
	if s, ok := opNames[op]; ok {
		return s
	}
	return fmt.Sprintf("op-0x%02x", op)
}

func at(v uint16) string {
	if v == none {
		return "-"
	}
	return fmt.Sprint(v)
}

// showAnswer prints an answer for a reader.
func showAnswer(op byte, b []byte) string {
	if b == nil {
		return "no answer"
	}
	if op == opHello && len(b) > 1 {
		return fmt.Sprintf("% x", b)
	}
	r, err := readAnswer(op, b)
	if err != nil {
		return fmt.Sprintf("%d bytes, %v: % x", len(b), err, b[:min(len(b), 64)])
	}
	if r.Status != stOK {
		return "status " + nameOf(statusNames, r.Status)
	}
	if op == opTable {
		return fmt.Sprintf("OK, %d nodes", r.Nodes)
	}
	a := r.Answer
	s := fmt.Sprintf("%s %s %s detail=0x%02x stage=%s word=%s ticket=%s", nameOf(decisionNames, a.Decision), nameOf(classNames, a.Class), codeName(a.Code), a.Detail, at(a.Stage), at(a.Word), at(a.Ticket))
	if len(r.Checks) > 0 {
		s += fmt.Sprintf(" checks=%q", r.Checks)
	}
	if r.Canonical != "" {
		s += fmt.Sprintf(" canonical=%s", short(r.Canonical))
	}
	return s
}

func short(s string) string {
	if len(s) > 200 {
		return fmt.Sprintf("%q... (%d bytes)", s[:200], len(s))
	}
	return fmt.Sprintf("%q", s)
}

// showQuestion prints the part of a question that a reader needs first.
func showQuestion(b []byte) string {
	q, err := readQuestion(b)
	if err != nil {
		return fmt.Sprintf("%s, %d bytes, %v: % x", opName(b[0]), len(b), err, b[:min(len(b), 80)])
	}
	switch q.Op {
	case opHello:
		return "hello"
	case opTable:
		return fmt.Sprintf("table, %d nodes", len(q.Table.Nodes))
	case opDecide:
		s := "command " + short(q.Command)
		if q.Directory != "" {
			s += " in " + short(q.Directory)
		}
		return s
	case opUpload:
		return "upload " + short(q.Command) + " content " + short(q.Directory)
	case opParent:
		return "file " + short(q.Command) + " parent " + short(q.Directory)
	}
	return "file " + short(q.Command)
}
