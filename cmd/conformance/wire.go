//go:build linux

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

// Encode test inputs independently, including out-of-domain values that
// the gateway encoder would refuse to send.
func wire(op p.Op, fields ...any) []byte {
	b := []byte{byte(op)}
	u16 := func(n int) {
		if n > 65535 {
			fail("test field too large")
		}
		b = binary.BigEndian.AppendUint16(b, uint16(n))
	}
	str := func(s string) { u16(len(s)); b = append(b, s...) }
	list := func(v []string) {
		u16(len(v))
		for _, s := range v {
			str(s)
		}
	}
	for _, field := range fields {
		switch v := field.(type) {
		case byte:
			b = append(b, v)
		case int:
			b = append(b, byte(v))
		case string:
			str(v)
		case []string:
			list(v)
		case [][]string:
			u16(len(v))
			for _, s := range v {
				list(s)
			}
		case []byte:
			u16(len(v))
			b = append(b, v...)
		default:
			fail("unknown test field")
		}
	}
	return b
}

func paths(path string, l p.Lists) []byte {
	return wire(p.OpPaths, path, l.Protected, l.Safe, l.GlobalDeny, l.GlobalAllowOverride, l.Allow, l.Deny)
}
func words(s string) []byte                         { return wire(p.OpWords, s) }
func verdict(s string, raw byte, cls []byte) []byte { return wire(p.OpVerdict, s, raw, cls) }
func commands(q p.CommandsQuestion) []byte {
	return wire(p.OpCommands, q.Command, q.Directory, q.Allow, q.Deny, q.Stages)
}
func writes(q p.WritesQuestion) []byte {
	w := q.Policy
	flag := func(v []string) byte {
		if v != nil {
			return 1
		}
		return 0
	}
	return wire(p.OpWrites, q.Command, q.Directory, q.Read, q.Allow, q.Deny, flag(w.Prefixes), w.Prefixes, flag(w.Tokens), w.Tokens, w.Units, w.Roots, w.SiteWords)
}
func names(path string, list []string) []byte { return wire(p.OpNames, path, list) }
func uploads(q p.UploadsQuestion) []byte      { return wire(p.OpUploads, q.Path, q.Allow, q.Deny, q.Words) }
func parents(q p.ParentsQuestion) []byte {
	return wire(p.OpParents, q.File, q.Parent, q.Roots, q.Words)
}

const (
	folder = "/srv/orchid"
	file   = folder + "/note"
)

func sample(op p.Op) []byte {
	switch op {
	case 1:
		return paths(file, p.Lists{})
	case 2:
		return words("echo blue")
	case 3:
		return verdict("echo blue", 0, []byte{0})
	case 4:
		return commands(p.CommandsQuestion{Command: "echo blue", Stages: [][]string{{"echo", "blue"}}})
	case 5:
		return writes(p.WritesQuestion{Command: "touch " + file, Policy: p.WritePolicy{Roots: []string{folder}}})
	case 6:
		return names(file, []string{"blue"})
	case 7:
		return uploads(p.UploadsQuestion{Path: file})
	case 8:
		return parents(p.ParentsQuestion{File: file, Parent: folder, Roots: []string{folder}})
	}
	return p.HelloRequest(rules.Digest)
}

func (e *exam) behaviour() {
	h := sample(p.OpHello)
	other := bytes.Clone(h)
	for i := 3; i < len(other); i++ {
		other[i] ^= 255
	}
	e.check("identity", "handshake", other, e.hello)
	for _, op := range e.ops {
		q := sample(op)
		e.mark("fragment", q)
		want := reference(q)
		e.count("Go", outcome(op, want))
		if !bytes.Equal(e.send(q, true), want) {
			fail("fragmented request")
		}
		if !e.c.quiet(40 * time.Millisecond) {
			fail("extra output or early exit")
		}
		e.check("fence", "handshake", h, e.hello)
	}
	// A single small write avoids a deadlock even if the peer flushes each
	// answer before consuming another byte. Vary the history and repeat.
	start := time.Now()
	for i := range 32 {
		var batch []byte
		var qs [][]byte
		for j := range 32 {
			q := sample(e.ops[(i+j)%len(e.ops)])
			if j%7 == 3 {
				q = q[:1]
			}
			batch = append(batch, frame(q)...)
			qs = append(qs, q)
		}
		d := e.c.deadline()
		if e.c.in.SetWriteDeadline(d) != nil || e.c.out.SetReadDeadline(d) != nil {
			fail("deadline unavailable")
		}
		if _, err := e.c.in.Write(batch); err != nil {
			fail("burst write failed")
		}
		for _, q := range qs {
			e.mark("burst", q)
			want := reference(q)
			e.count("Go", outcome(p.Op(q[0]), want))
			got, err := readBody(e.c.out, p.MaxFrame)
			if err != nil {
				transport(err)
			}
			if !bytes.Equal(got, want) {
				fail("burst answer")
			}
		}
	}
	if e.Streams == 0 {
		e.Streams = 1
		if !e.short && time.Since(start) > time.Second {
			e.Streams = 8
		}
	}
	e.Repeat += fmt.Sprintf(" -streams %d", e.Streams)
	if !e.c.quiet(300 * time.Millisecond) {
		fail("late output or early exit")
	}
	for _, op := range e.ops {
		e.compare("repeat", sample(op))
		e.check("fence", "handshake", h, e.hello)
	}
}

func (e *exam) ends() {
	h := sample(p.OpHello)
	f := frame(h)
	for _, tail := range [][]byte{nil, f[:1], f[:2], f[:3], f[:4], f[:5], f[:len(f)-1], {0, 0, 0, 0}, binary.BigEndian.AppendUint32(nil, e.h.MaxFrame+1), {255, 255, 255, 255}} {
		e.session(func() {
			if tail != nil {
				e.check("restart", "handshake", h, e.hello)
				e.compare("restart", sample(e.ops[0]))
			}
			e.Suite, e.Operation, e.body = "end", "frame", tail
			code := 0
			if tail != nil {
				code = 2
			}
			if !e.c.finish(tail, code, len(tail) != 4 || bytes.Equal(tail, f[:4])) {
				fail("wrong exit or extra output")
			}
		})
	}
}

func repeat(s string, n int) []string {
	v := make([]string, n)
	for i := range v {
		v[i] = s
	}
	return v
}
func pipeline(n, m int) string {
	return strings.Join(repeat(strings.Join(repeat("a", m), " "), n), "|")
}
