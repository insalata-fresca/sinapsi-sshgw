package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// Write the wire form independently of the decoder. Raw flag and enum
// values in the fixtures also test the mapping of bits to semantics.
type question struct {
	dirs   []string
	nodes  []node
	stages [][]string
}

type writer struct{ bytes.Buffer }

func (w *writer) u(v int)      { w.WriteByte(byte(v >> 8)); w.WriteByte(byte(v)) }
func (w *writer) str(s string) { w.u(len(s)); w.WriteString(s) }
func (w *writer) strings(ss []string) {
	w.u(len(ss))
	for _, s := range ss {
		w.str(s)
	}
}
func (w *writer) arg(a arg) {
	w.WriteByte(a.kind)
	w.WriteByte(a.flags)
	w.str(a.seps)
	w.strings(a.words)
}
func (q question) body() []byte {
	var w writer
	w.WriteByte(1)
	w.strings(q.dirs)
	w.u(len(q.nodes))
	for _, n := range q.nodes {
		w.strings(n.path)
		w.Write([]byte{n.kind, n.effect, n.flags})
		w.u(n.min)
		w.u(n.max)
		w.u(len(n.slots))
		for _, a := range n.slots {
			w.arg(a)
		}
		w.u(len(n.options))
		for _, o := range n.options {
			w.str(o.name)
			w.Write([]byte{o.mode, o.effect, o.flags})
			if o.mode != 0 {
				w.arg(o.arg)
			}
		}
	}
	w.u(len(q.stages))
	for _, s := range q.stages {
		w.strings(s)
	}
	return w.Bytes()
}

func response(entries ...entry) []byte {
	var w writer
	w.WriteByte(0)
	w.u(len(entries))
	for _, e := range entries {
		w.Write([]byte{e.class, e.code, e.detail})
		w.u(e.word)
		w.u(len(e.paths))
		for _, p := range e.paths {
			w.u(p.word)
			w.u(p.offset)
			w.WriteByte(p.flags)
		}
	}
	return w.Bytes()
}

func expect(t *testing.T, body, want []byte) {
	t.Helper()
	got := core(body)
	if !bytes.Equal(got, want) {
		t.Fatalf("got %x, want %x; request starts %x", got, want, body[:min(len(body), 80)])
	}
}
func success(class byte, p ...candidate) entry { return entry{class: class, word: 65535, paths: p} }
func rejection(code byte, i int) entry {
	class := byte(4)
	if code > 16 {
		class = 3
	}
	return entry{class: class, code: code, word: i}
}

func (q question) check(t *testing.T, stage []string, want entry) {
	t.Helper()
	q.stages = append(q.stages, stage)
	entries := make([]entry, len(q.stages))
	for i := range entries {
		entries[i] = success(0)
	}
	entries[len(entries)-1] = want
	expect(t, q.body(), response(entries...))
}

func frame(body []byte) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...)
}

func demo() question {
	file := arg{kind: 1}
	txt := arg{kind: 6}
	target := arg{kind: 1, flags: 1}
	choices := func(s ...string) arg { return arg{kind: 3, words: s} }
	return question{dirs: []string{"/demo/bin"}, nodes: []node{
		{path: []string{"demo"}, flags: 11, max: 3, slots: []arg{file}, options: []option{
			{name: "-a"}, {name: "-b", flags: 1}, {name: "-n", mode: 3, arg: arg{kind: 2}}, {name: "-x", mode: 2, arg: txt},
			{name: "--alpha"}, {name: "--alpha-two"},
			{name: "--mode", mode: 3, arg: choices("fast", "slow")},
			{name: "--color", mode: 4, arg: choices("never", "auto")},
			{name: "--from", mode: 1, arg: file}, {name: "--head", mode: 3, arg: arg{kind: 6, seps: "@="}},
			{name: "--push", flags: 2}, {name: "--save", mode: 2, effect: 1, arg: file},
			{name: "--wipe", effect: 2}, {name: "--unsafe", effect: 3},
		}},
		{path: []string{"scan"}, flags: 138, min: 1, max: 512, slots: []arg{txt, target}, options: []option{
			{name: "-r", flags: 4}, {name: "-R", flags: 12}, {name: "-e", mode: 3, flags: 33, arg: txt},
		}},
		{path: []string{"walk"}, flags: 38, max: 16, slots: []arg{target}, options: []option{
			{name: "-a"}, {name: "-b"}, {name: "-name", mode: 2, flags: 1, arg: txt}, {name: "-follow", flags: 8}, {name: "-purge", effect: 2},
		}},
		{path: []string{"tool"}, kind: 1, options: []option{{name: "-C", mode: 2, arg: file}, {name: "--quiet"}}},
		{path: []string{"tool", "show"}, flags: 64, max: 1, slots: []arg{txt}, options: []option{{name: "--brief", flags: 16}, {name: "--long"}}},
		{path: []string{"tool", "send"}, flags: 16, min: 1, max: 1, slots: []arg{{kind: 4}}},
		{path: []string{"tool", "set"}, effect: 1, min: 1, max: 2, slots: []arg{choices("on", "off"), file}},
		{path: []string{"tool", "drop"}, effect: 3},
		{path: []string{"get"}, min: 1, max: 1, slots: []arg{{kind: 5, words: []string{"https"}}}},
	}}
}
