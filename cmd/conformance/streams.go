//go:build linux

package main

import (
	"bytes"
	"errors"
	"os"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func matches(q, got, want []byte) bool {
	if bytes.Equal(got, want) {
		return true
	}
	return q[0] >= 1 && q[0] <= 3 && len(q) > p.MaxStage1Frame && bytes.Equal(got, p.Refusal(p.StatusMalformed)) && bytes.Equal(want, p.Refusal(p.StatusLimit))
}

func transport(err error) {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		fail("too slow: response deadline")
	}
	fail("missing or invalid frame")
}

// Keep the long single-stream history when possible. For slower cores,
// overlap independent legacy exchanges without dropping any questions.
// Number replies in input order, independently of scheduling.
func (e *exam) replay() {
	if e.Streams == 1 {
		e.legacy()
		return
	}
	e.pool = []*process{e.c}
	defer func() {
		ok := true
		for _, c := range e.pool[1:] {
			if !c.terminate() {
				ok = false
			}
		}
		e.pool = nil
		if !ok {
			fail("process cleanup failed")
		}
		// The enclosing session owns the subreaper until its own child exits.
	}()
	for len(e.pool) < e.Streams {
		c, err := e.x.start(e.until)
		if err != nil {
			fail("could not start legacy process")
		}
		e.pool = append(e.pool, c)
		h := challenge()
		e.mark("legacy-start", h)
		e.count("handshake", "hello")
		reply, err := c.exchange(h, false)
		if err != nil {
			transport(err)
		}
		if !bytes.Equal(reply, e.hello) {
			fail("changed hello")
		}
	}
	e.legacy()
	e.flush()
	for _, c := range e.pool[1:] {
		if !c.finish(nil, 0, true) {
			fail("unexpected legacy output or wrong exit")
		}
	}
}

func (e *exam) flush() {
	for i, x := range e.pending {
		if err := e.pool[i].write(x.q, false); err != nil {
			e.Questions += i
			e.mark(x.suite, x.q)
			transport(err)
		}
	}
	for i, x := range e.pending {
		e.record(x)
		got, err := readBody(e.pool[i].out, p.FrameLimit(p.Op(x.q[0])))
		if err != nil {
			transport(err)
		}
		if !matches(x.q, got, x.want) {
			fail("wrong answer")
		}
	}
	e.pending = e.pending[:0]
}

func (e *exam) record(x question) {
	e.mark(x.suite, x.q)
	op := p.Op(x.q[0])
	kind := outcome(op, x.want)
	e.count(x.source, kind)
	if s := e.plan[op]; s != nil {
		s.keep(x, kind)
	}
}
