package corev3

import "encoding/binary"

const (
	OK = iota
	Malformed
	UnknownOpcode
	LimitExceeded
	BadTable
	BadPolicy
	BadServer
)
const (
	Hello   = 0x10
	TableOp = 0x20
	Decide  = 0x21
	File    = 0x22
	Upload  = 0x23
	Parent  = 0x24
)

// The same grammar reads and writes. Keep scanning after a limit violation:
// a later malformed field takes precedence. Allocate only as items arrive.
type codec struct {
	read                  bool
	v4                    bool // protocol 4, otherwise 3
	buf                   []byte
	malformed, limit      bool
	options, words, globs int
}

func (d *codec) raw(b []byte) {
	if d.malformed {
		return
	}
	if d.read {
		if len(b) > len(d.buf) {
			d.malformed = true
			return
		}
		copy(b, d.buf)
		d.buf = d.buf[len(b):]
	} else {
		d.buf = append(d.buf, b...)
	}
}
func (d *codec) u8(v *byte, max byte) {
	if d.read {
		if len(d.buf) == 0 {
			d.malformed = true
			return
		}
		*v = d.buf[0]
		d.buf = d.buf[1:]
	} else {
		d.buf = append(d.buf, *v)
	}
	if *v > max {
		d.malformed = true
	}
}
func (d *codec) u16(v *uint16) {
	if d.read {
		if len(d.buf) < 2 {
			d.malformed = true
			return
		}
		*v = binary.BigEndian.Uint16(d.buf)
		d.buf = d.buf[2:]
	} else {
		d.buf = binary.BigEndian.AppendUint16(d.buf, *v)
	}
}
func (d *codec) count(n, max int) int {
	v := uint16(n)
	d.u16(&v)
	if int(v) > max || n > max {
		d.limit = true
	}
	if !d.read {
		return n
	}
	return int(v)
}
func (d *codec) str(s *string, max int) {
	n := d.count(len(*s), max)
	if d.read {
		if n > len(d.buf) {
			d.malformed = true
			return
		}
		*s = string(d.buf[:n])
		d.buf = d.buf[n:]
	} else {
		d.buf = append(d.buf, *s...)
	}
}
func sequence[T any](d *codec, a *[]T, max int, f func(*T)) {
	n := d.count(len(*a), max)
	for i := 0; i < n && !d.malformed; i++ {
		if d.read {
			var v T
			f(&v)
			*a = append(*a, v)
		} else {
			f(&(*a)[i])
		}
	}
}
func (d *codec) strings(a *[]string, count, size int) {
	sequence(d, a, count, func(v *string) { d.str(v, size) })
}
func (d *codec) wordList(a *[]string) {
	d.strings(a, 128, 64)
	d.words += len(*a)
	if d.words > 16384 {
		d.limit = true
	}
}
func (d *codec) arg(a *Arg) {
	last := byte(Listed)
	if d.v4 {
		last = Range
	}
	d.u8(&a.Kind, last)
	if a.Kind == 0 {
		d.malformed = true
	}
	d.u8(&a.Flags, 15)
	d.wordList(&a.Words)
	sequence(d, &a.Parts, 8, func(p *Part) {
		d.u8(&p.Repeat, 3)
		d.str(&p.Lead, 1)
		if len(p.Lead) > 1 {
			d.malformed = true
		}
		d.wordList(&p.Words)
		d.u8(&p.Class, 7)
		d.str(&p.Chars, 32)
	})
	if d.v4 {
		d.u8(&a.KeySep, 255)
		d.u16(&a.KeyMax)
		d.u8(&a.RangeSep, 255)
		d.u64(&a.Step)
	} else {
		d.only4(a.KeySep != 0 || a.KeyMax != 0 || a.RangeSep != 0 || a.Step != 0)
	}
}

// only4 refuses to write a protocol 3 message that would silently lose a protocol 4 field.
func (d *codec) only4(used bool) {
	if used {
		d.malformed = true
	}
}
func (d *codec) table(t *Table) {
	d.strings(&t.VerbDirs, 8, 256)
	sequence(d, &t.Nodes, 1024, func(n *Node) {
		d.strings(&n.Path, 4, 64)
		if len(n.Path) == 0 {
			d.malformed = true
		}
		d.u8(&n.Kind, 1)
		d.u8(&n.Effect, 3)
		d.u16(&n.Flags)
		known := uint16(DiskCheck - 1)
		if d.v4 {
			known |= DiskCheck
		}
		if n.Flags > known {
			d.malformed = true
		}
		d.u16(&n.Min)
		d.u16(&n.Max)
		sequence(d, &n.Slots, 4, d.arg)
		sequence(d, &n.Options, 256, func(o *Option) {
			d.options++
			if d.options > 8192 {
				d.limit = true
			}
			d.str(&o.Name, 64)
			d.u8(&o.Mode, 4)
			d.u8(&o.Effect, 3)
			d.u8(&o.Flags, 63)
			d.str(&o.Needs, 64)
			d.wordList(&o.Plain)
			if d.v4 {
				d.str(&o.Excludes, 64)
			} else {
				d.only4(o.Excludes != "")
			}
			if o.Mode != None {
				d.arg(&o.Arg)
			}
		})
	})
}
func (d *codec) policy(p *Policy) {
	for i, a := range p.Lists() {
		if i == 1 {
			d.strings(a, 32, 256)
		} else {
			d.strings(a, 1024, 256)
			d.globs += len(*a)
		}
	}
	if d.globs > 2048 {
		d.limit = true
	}
}
func (d *codec) status() byte {
	if d.malformed || d.read && len(d.buf) > 0 {
		return Malformed
	}
	if d.limit || len(d.buf) > MaxFrame {
		return LimitExceeded
	}
	return OK
}
func TableBody(id [32]byte, t Table) ([]byte, byte) { return tableBody(codec{}, id, t) }
func tableBody(d codec, id [32]byte, t Table) ([]byte, byte) {
	op := byte(TableOp)
	d.op(&op)
	d.raw(id[:])
	d.table(&t)
	return d.buf, d.status()
}
func PolicyStatus(p Policy) byte { var d codec; d.policy(&p); return d.status() }
