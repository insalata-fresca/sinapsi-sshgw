//go:build linux

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"
)

// The checks of the frame loop, section 11.1. Each one runs in a process of its own.
func (e *exam) frames() {
	id := func(n byte) question { q := fourQuestions()[1]; q.ID = [32]byte{n}; return q }
	hello := question{Op: opHello, Now: 3}.body()
	plain, other := id(1), id(2)
	plainWant, otherWant := fine(plain), fine(other)
	largeBody := largest(fourQuestions()[1])
	head := func(n uint32) []byte { return binary.BigEndian.AppendUint32(nil, n) }

	exchange := func(c *process, q question, split bool) error {
		got, err := e.answer(c, q.body(), split)
		if err == nil && !bytes.Equal(got, fine(q)) {
			return errors.New(apart(q.Op, fine(q), got))
		}
		return err
	}
	greet := func(c *process, split bool) error {
		got, err := e.answer(c, hello, split)
		if err == nil && !bytes.Equal(got, e.hello) {
			return errors.New("another answer to hello than the first one, " + apart(opHello, e.hello, got))
		}
		return err
	}
	receive := func(c *process, want ...[]byte) error {
		for i, w := range want {
			got, err := readBody(c.out)
			if err != nil {
				return fmt.Errorf("answer %d: %w", i+1, transport(err))
			}
			if !bytes.Equal(got, w) {
				return fmt.Errorf("answer %d is wrong, %s", i+1, apart(opFile, w, got))
			}
		}
		return nil
	}

	e.stream("byte by byte", 0, func(c *process) error {
		for _, q := range []question{plain, other} {
			if err := exchange(c, q, true); err != nil {
				return err
			}
		}
		return greet(c, true)
	})
	// A gateway asks hello first. What comes after it is looked at up to the end.
	e.stream("only hello", 0, func(c *process) error { return greet(c, false) })
	e.stream("only hello, byte by byte", 0, func(c *process) error { return greet(c, true) })
	e.stream("hello, nothing for a while, a question, hello", 0, func(c *process) error {
		if err := greet(c, false); err != nil {
			return err
		}
		if !c.quiet(200 * time.Millisecond) {
			return errors.New("output after hello that nobody asked for, or the program ended")
		}
		if err := exchange(c, plain, false); err != nil {
			return err
		}
		return greet(c, false)
	})
	e.stream("hello and a question at once", 0, func(c *process) error {
		if err := c.write(append(frame(hello), frame(plain.body())...), false); err != nil {
			return err
		}
		return receive(c, e.hello, plainWant)
	})
	for name, bad := range map[string][]byte{"hello, then a cut head": {0}, "hello, then length 0": head(0)} {
		e.stream(name, 2, func(c *process) error {
			if err := greet(c, false); err != nil {
				return err
			}
			return c.write(bad, false)
		})
	}
	e.stream("two frames at once", 0, func(c *process) error {
		if err := c.write(append(frame(plain.body()), frame(other.body())...), false); err != nil {
			return err
		}
		return receive(c, plainWant, otherWant)
	})
	e.stream("two frames, cut inside the second head", 0, func(c *process) error {
		b := append(frame(plain.body()), frame(other.body())...)
		n := len(plain.body()) + 6
		if err := c.write(b[:n], false); err != nil {
			return err
		}
		if err := receive(c, plainWant); err != nil { // the first answer doesn't wait for the second question
			return err
		}
		if err := c.write(b[n:], false); err != nil {
			return err
		}
		return receive(c, otherWant)
	})
	e.stream("100 frames at once", 0, func(c *process) error {
		var b []byte
		var want [][]byte
		for i := range 100 {
			q := id(byte(i))
			b = append(b, frame(q.body())...)
			want = append(want, fine(q))
		}
		if err := c.write(b, false); err != nil {
			return err
		}
		return receive(c, want...)
	})
	e.stream("the largest frame", 0, func(c *process) error {
		if n := len(largeBody.body()); n != maxFrame {
			return fmt.Errorf("mistake of the exam: the body has %d bytes", n)
		}
		for range 2 {
			if err := exchange(c, largeBody, false); err != nil {
				return err
			}
		}
		junk := bytes.Repeat([]byte{0xff}, maxFrame)
		got, err := e.answer(c, junk, false)
		if err == nil && !bytes.Equal(got, status(stOpcode)) {
			return errors.New("an unknown operation, " + apart(junk[0], status(stOpcode), got))
		}
		return err
	})
	e.stream("goes on after a refusal", 0, func(c *process) error {
		for _, b := range [][]byte{{0}, {opTable}, {1, 2, 3}, plain.body()[:40]} {
			want := status(stMalformed)
			if b[0] < 0x10 {
				want = status(stOpcode)
			}
			got, err := e.answer(c, b, false)
			if err != nil {
				return err
			}
			if !bytes.Equal(got, want) {
				return errors.New(apart(b[0], want, got))
			}
			if err := exchange(c, plain, false); err != nil {
				return err
			}
		}
		return nil
	})
	e.stream("no question at all", 0, func(*process) error { return nil })

	// End of input in a head or in a body: exit code 2 and no answer.
	body := frame(plain.body())
	for _, cut := range []struct {
		name string
		b    []byte
	}{{"cut head, 1 byte", body[:1]}, {"cut head, 2 bytes", body[:2]}, {"cut head, 3 bytes", body[:3]}, {"no body", body[:4]}, {"body cut after 1 byte", body[:5]}, {"body without its last byte", body[:len(body)-1]}, {"largest body, cut", append(head(maxFrame), body[4:]...)}} {
		for _, first := range []bool{false, true} {
			name := cut.name
			if first {
				name += ", after a question"
			}
			e.stream(name, 2, func(c *process) error {
				if first {
					if err := exchange(c, plain, false); err != nil {
						return err
					}
				}
				return c.write(cut.b, false)
			})
		}
	}
	// A length that isn't allowed ends the program although the input stays open.
	for _, n := range []uint32{0, maxFrame + 1, 1 << 24, 1<<24 + 1, 1 << 31, 1<<31 + 4, 1<<32 - 1} {
		for _, first := range []bool{false, true} {
			name := fmt.Sprintf("length %d", n)
			if first {
				name += ", after a question"
			}
			e.streamOpen(name, 2, func(c *process) error {
				if first {
					if err := exchange(c, plain, false); err != nil {
						return err
					}
				}
				return c.write(head(n), false)
			})
		}
	}
}

func (e *exam) stream(name string, code int, f func(*process) error) {
	e.streamEnd(name, code, true, f)
}
func (e *exam) streamOpen(name string, code int, f func(*process) error) {
	e.streamEnd(name, code, false, f)
}

func (e *exam) streamEnd(name string, code int, closeInput bool, f func(*process) error) {
	e.Frames++
	var sent []byte
	c, err := e.x.start(e.timeout)
	if err == nil {
		c.keep = true
		if err = f(c); err == nil {
			err = c.finish(code, closeInput)
		}
		err = errors.Join(err, c.stop())
		sent = c.sent
	}
	if err != nil {
		e.differ(difference{Kind: "frames", Section: "11.1", Question: name, Want: fmt.Sprintf("the answers of the text, then exit code %d without more output", code), Got: err.Error(), Body: sent})
	}
}

// transport says in words what went wrong between the two programs.
func transport(err error) error {
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return errors.New("no answer within the time limit")
	}
	return errors.New("the program ended, or its frame isn't well formed")
}

// fresh asks questions as the first one of a new process.
func (e *exam) fresh(items []item) {
	n := max(1, len(items)/e.alone)
	for i := e.freshStart(n); i < len(items); i += n {
		x := items[i]
		if x.want == nil {
			x.want = e.hello
		}
		e.Fresh++
		c, err := e.x.start(e.timeout)
		var got []byte
		if err == nil {
			got, err = e.answer(c, x.body, false)
			if err == nil && bytes.Equal(got, x.want) {
				err = c.finish(0, true)
			}
			err = errors.Join(err, c.stop())
		}
		if err != nil || !bytes.Equal(got, x.want) {
			x.note = "first question of a process"
			e.wrong(x, got, err)
		}
	}
}

func (e *exam) freshStart(n int) int { return int(e.seed % uint64(n)) }

// quiet waits for output that nobody asked for.
func (e *exam) quiet(c *process) {
	if !c.quiet(300 * time.Millisecond) {
		e.differ(difference{Kind: "frames", Section: "11.1", Question: "no question is open", Want: "no output, and the program goes on", Got: "output, or the program ended"})
	}
}

func reversed(l []item) []item { l = slices.Clone(l); slices.Reverse(l); return l }
