package main

import "encoding/binary"

type enc struct{ b []byte }

func (e *enc) u8(v ...byte) { e.b = append(e.b, v...) }
func (e *enc) u16(v int)    { e.b = binary.BigEndian.AppendUint16(e.b, uint16(v)) }
func (e *enc) str(s string) { e.u16(len(s)); e.b = append(e.b, s...) }
func (e *enc) strs(l []string) {
	e.u16(len(l))
	for _, s := range l {
		e.str(s)
	}
}
func (e *enc) arg(a arg) { e.u8(a.kind, a.flags); e.str(a.seps); e.strs(a.words) }

func encode(t table, stages [][]string) []byte {
	e := &enc{[]byte{1}}
	e.strs(t.verbDirs)
	e.u16(len(t.nodes))
	for _, n := range t.nodes {
		e.strs(n.path)
		e.u8(n.kind, n.effect, n.flags)
		e.u16(n.min)
		e.u16(n.max)
		e.u16(len(n.slots))
		for _, s := range n.slots {
			e.arg(s)
		}
		e.u16(len(n.options))
		for _, o := range n.options {
			e.str(o.name)
			e.u8(o.mode, o.effect, o.flags)
			if o.mode != modeNone {
				e.arg(o.arg)
			}
		}
	}
	e.u16(len(stages))
	for _, s := range stages {
		e.strs(s)
	}
	return e.b
}
