//go:build stage1oracle

// Package stage1 implements the wire protocol of docs/rattle-stage1-spec.md
// section 7 over the Go reference adapters in internal/stage1gate.
package stage1

import (
	"encoding/binary"
	"strings"
	"unicode/utf8"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1gate"
)

const (
	OpEvaluate  = 0x01
	OpLex       = 0x02
	OpAggregate = 0x03

	StatusOK            = 0x00
	StatusMalformed     = 0x01
	StatusUnknownOpcode = 0x02
	StatusLimit         = 0x03
	StatusBadPolicy     = 0x04
	StatusClassCount    = 0x05

	MaxFrame    = 65536
	MaxPath     = 4096
	MaxGlob     = 256
	MaxGlobs    = 256
	MaxSafe     = 32
	MaxCommand  = 24576
	MaxSegments = 64
	MaxTokens   = 512
	MaxClasses  = 64
)

// EvaluateRequest encodes opcode 0x01. Strings carry raw bytes.
func EvaluateRequest(path string, p gate.Stage1Policy) []byte {
	b := appendBytes([]byte{OpEvaluate}, path)
	for _, list := range [][]string{p.Protected, p.Safe, p.GlobalDeny, p.GlobalAllowOverride, p.Allow, p.Deny} {
		b = binary.BigEndian.AppendUint16(b, uint16(len(list)))
		for _, s := range list {
			b = appendBytes(b, s)
		}
	}
	return b
}

// LexRequest encodes opcode 0x02.
func LexRequest(command string) []byte { return appendBytes([]byte{OpLex}, command) }

// AggregateRequest encodes opcode 0x03.
func AggregateRequest(command string, rawSecretHit byte, classes []byte) []byte {
	b := append(appendBytes([]byte{OpAggregate}, command), rawSecretHit)
	b = binary.BigEndian.AppendUint16(b, uint16(len(classes)))
	return append(b, classes...)
}

func appendBytes(b []byte, s string) []byte {
	return append(binary.BigEndian.AppendUint16(b, uint16(len(s))), s...)
}

type reader struct {
	b   []byte
	bad bool
}

func (r *reader) take(n int) []byte {
	if r.bad || n > len(r.b) {
		r.bad = true
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) u8() byte {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u16() int {
	if b := r.take(2); b != nil {
		return int(binary.BigEndian.Uint16(b))
	}
	return 0
}

func (r *reader) str() string { return string(r.take(r.u16())) }

func (r *reader) list() []string {
	n := r.u16()
	var out []string
	for i := 0; i < n && !r.bad; i++ {
		out = append(out, r.str())
	}
	return out
}

// done reports structural validity, including the absence of trailing bytes.
func (r *reader) done() bool { return !r.bad && len(r.b) == 0 }

func status(s byte) []byte { return []byte{s} }

// Core maps one request body to one response body.
func Core(body []byte) []byte {
	if len(body) == 0 {
		return status(StatusUnknownOpcode) // unreachable through framing
	}
	r := &reader{b: body[1:]}
	switch body[0] {
	case OpEvaluate:
		return evaluate(r)
	case OpLex:
		return lexCommand(r)
	case OpAggregate:
		return aggregate(r)
	}
	return status(StatusUnknownOpcode)
}

func evaluate(r *reader) []byte {
	path := r.str()
	var lists [6][]string
	for i := range lists {
		lists[i] = r.list()
	}
	if !r.done() {
		return status(StatusMalformed)
	}
	p := gate.Stage1Policy{
		Protected: lists[0], Safe: lists[1], GlobalDeny: lists[2],
		GlobalAllowOverride: lists[3], Allow: lists[4], Deny: lists[5],
	}
	globLists := [][]string{p.Protected, p.GlobalDeny, p.GlobalAllowOverride, p.Allow, p.Deny}
	total, over := 0, len(path) > MaxPath || len(p.Safe) > MaxSafe
	for _, list := range globLists {
		total += len(list)
		for _, g := range list {
			over = over || len(g) > MaxGlob
		}
	}
	for _, s := range p.Safe {
		over = over || len(s) > MaxGlob
	}
	if over || total > MaxGlobs {
		return status(StatusLimit)
	}
	for _, list := range globLists {
		for _, g := range list {
			if !utf8.ValidString(g) {
				return status(StatusBadPolicy)
			}
		}
	}
	for _, s := range p.Safe {
		if strings.IndexFunc(s, func(c rune) bool { return c < 0x20 || c > 0x7E || (c >= 'A' && c <= 'Z') }) >= 0 {
			return status(StatusBadPolicy)
		}
	}
	verdict, canonical, err := gate.Stage1Evaluate(path, p)
	if err != nil {
		panic(err) // every glob is valid UTF-8 here
	}
	return appendBytes([]byte{StatusOK, verdict}, canonical)
}

func overOutputCaps(segments [][]string) bool {
	tokens := 0
	for _, s := range segments {
		tokens += len(s)
	}
	return len(segments) > MaxSegments || tokens > MaxTokens
}

func lexCommand(r *reader) []byte {
	command := r.str()
	if !r.done() {
		return status(StatusMalformed)
	}
	if len(command) > MaxCommand {
		return status(StatusLimit)
	}
	code, detail, segments := gate.Stage1Lex(command)
	out := []byte{StatusOK, code, detail}
	if code != 0 {
		return out
	}
	if overOutputCaps(segments) {
		return status(StatusLimit)
	}
	out = binary.BigEndian.AppendUint16(out, uint16(len(segments)))
	for _, s := range segments {
		out = binary.BigEndian.AppendUint16(out, uint16(len(s)))
		for _, token := range s {
			out = appendBytes(out, token)
		}
	}
	return out
}

func aggregate(r *reader) []byte {
	command := r.str()
	raw := r.u8()
	classBytes := r.take(r.u16())
	if !r.done() || raw > 1 {
		return status(StatusMalformed)
	}
	classes := make([]gate.Stage1Class, len(classBytes))
	for i, c := range classBytes {
		if c > byte(gate.Stage1Secret) {
			return status(StatusMalformed)
		}
		classes[i] = gate.Stage1Class(c)
	}
	if len(command) > MaxCommand || len(classes) > MaxClasses {
		return status(StatusLimit)
	}
	v, segments, done := gate.Stage1Precheck(command, raw == 1)
	if !done {
		if overOutputCaps(segments) {
			return status(StatusLimit)
		}
		if len(classes) != len(segments) {
			return status(StatusClassCount)
		}
		v = gate.Stage1Aggregate(classes)
	}
	out := []byte{StatusOK, v.Decision, v.Tier, v.DenyKind, v.Cause, v.LexCode}
	return binary.BigEndian.AppendUint16(out, v.Decisive)
}
