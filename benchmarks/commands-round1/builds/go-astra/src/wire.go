package main

import (
	"encoding/binary"
	"io"
	"os"
)

const (
	ok byte = iota
	malformed
	unknownOpcode
	limitExceeded
	badTable
)

const maxFrame = 262144

// No buffered writer: each complete response goes to stdout before the next read.
func serve(in io.Reader, out io.Writer) int {
	var header [4]byte
	for {
		_, err := io.ReadFull(in, header[:])
		if err == io.EOF {
			return 0
		}
		size := binary.BigEndian.Uint32(header[:])
		if err != nil || size == 0 || size > maxFrame {
			return 2
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(in, body); err != nil {
			return 2
		}
		response := core(body)
		binary.BigEndian.PutUint32(header[:], uint32(len(response)))
		if _, err := out.Write(header[:]); err != nil {
			return 2
		}
		if _, err := out.Write(response); err != nil {
			return 2
		}
	}
}

func main() { os.Exit(serve(os.Stdin, os.Stdout)) }

type decoder struct {
	rest                               []byte
	status                             byte
	options, choices, words, wordBytes int
}

// Keep checking structure after a limit violation. A malformed field wins
// immediately and ends every enclosing list.
func (d *decoder) take(n int) []byte {
	if n > len(d.rest) {
		d.status = malformed
		return nil
	}
	p := d.rest[:n]
	d.rest = d.rest[n:]
	return p
}

func (d *decoder) field(bound byte) byte {
	p := d.take(1)
	if p == nil {
		return 0
	}
	if p[0] > bound {
		d.status = malformed
	}
	return p[0]
}

func (d *decoder) number() int {
	p := d.take(2)
	if p == nil {
		return 0
	}
	return int(binary.BigEndian.Uint16(p))
}

func (d *decoder) limit(n, bound int) {
	if n > bound && d.status == ok {
		d.status = limitExceeded
	}
}

func (d *decoder) str(bound int) string {
	n := d.number()
	d.limit(n, bound)
	p := d.take(n)
	if d.status != ok {
		return ""
	}
	return string(p)
}

// Every item consumes at least one byte. Never allocate for unchecked counts.
func list[T any](d *decoder, low, high int, read func() T) []T {
	n := d.number()
	if n < low || n > len(d.rest) {
		d.status = malformed
	}
	d.limit(n, high)
	var items []T
	if d.status == ok {
		items = make([]T, n)
	}
	for i := 0; i < n && d.status != malformed; i++ {
		item := read()
		if d.status == ok {
			items[i] = item
		}
	}
	return items
}

func (d *decoder) arg() arg {
	var a arg
	a.kind = d.field(text)
	if a.kind == 0 {
		d.status = malformed
	}
	a.flags = d.field(1)
	a.seps = d.str(4)
	a.words = list(d, 0, 64, func() string {
		d.choices++
		d.limit(d.choices, 2048)
		return d.str(64)
	})
	return a
}

func (d *decoder) option() option {
	d.options++
	d.limit(d.options, 4096)
	var o option
	o.name = d.str(64)
	o.mode = d.field(optional)
	o.effect = d.field(3)
	o.flags = d.field(63)
	if o.mode != none {
		o.arg = d.arg()
	}
	return o
}

func (d *decoder) node() node {
	var n node
	n.path = list(d, 1, 4, func() string { return d.str(64) })
	n.kind = d.field(group)
	n.effect = d.field(3)
	n.flags = d.field(255)
	n.min, n.max = d.number(), d.number()
	n.slots = list(d, 0, 4, d.arg)
	n.options = list(d, 0, 128, d.option)
	return n
}

func (d *decoder) stage() []string {
	return list(d, 1, 512, func() string {
		d.words++
		d.limit(d.words, 512)
		w := d.str(4096)
		d.wordBytes += len(w)
		d.limit(d.wordBytes, 24576)
		return w
	})
}

func core(body []byte) []byte {
	if len(body) == 0 {
		return []byte{malformed}
	}
	if body[0] != 1 {
		return []byte{unknownOpcode}
	}
	d := decoder{rest: body[1:]}
	dirs := list(&d, 0, 8, func() string { return d.str(256) })
	nodes := list(&d, 0, 512, d.node)
	stages := list(&d, 0, 16, d.stage)
	if len(d.rest) != 0 {
		return []byte{malformed}
	}
	if d.status != ok {
		return []byte{d.status}
	}
	table, valid := index(dirs, nodes)
	if !valid {
		return []byte{badTable}
	}

	buf := []byte{ok, 0, byte(len(stages))}
	for pos, words := range stages {
		e := table.classify(words, pos)
		buf = append(buf, e.class, e.code, e.detail)
		buf = binary.BigEndian.AppendUint16(buf, uint16(e.word))
		buf = append(buf, 0, byte(len(e.paths)))
		for _, p := range e.paths {
			buf = binary.BigEndian.AppendUint16(buf, uint16(p.word))
			buf = binary.BigEndian.AppendUint16(buf, uint16(p.offset))
			buf = append(buf, p.flags)
		}
	}
	return buf
}
