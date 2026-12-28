package main

import (
	"bytes"
	"fmt"
	"testing"
)

// The generator reaches every code, every status and every class, and the
// core never panics on what it makes.
func TestGenerator(t *testing.T) {
	g := newGenerator(1)
	codesSeen, statuses, classes := map[byte]int{}, map[byte]int{}, map[byte]int{}
	for range 60000 {
		body := g.body()
		answer := Core(body)
		statuses[answer[0]]++
		if answer[0] != 0 {
			continue
		}
		tb, stages, _ := decode(body[1:])
		for pos, s := range stages {
			e := tb.read(s, pos)
			codesSeen[e.code]++
			classes[e.class]++
			last := -1
			for _, p := range e.paths {
				if at := p.word<<16 | p.offset; at <= last || p.offset >= len(s[p.word]) {
					t.Fatalf("paths out of order or range: %+v", e)
				} else {
					last = at
				}
			}
		}
	}
	for c := range byte(len(codes)) {
		if codesSeen[c] == 0 {
			t.Error("never seen: ", codes[c])
		}
	}
	for s := range byte(5) {
		if statuses[s] == 0 {
			t.Error("status never seen: ", s)
		}
	}
	t.Log("codes", codesSeen, "statuses", statuses, "classes", classes)
}

func TestGeneratorIsFixed(t *testing.T) {
	a, b := newGenerator(7), newGenerator(7)
	for range 200 {
		if !bytes.Equal(a.body(), b.body()) {
			t.Fatal("not reproducible")
		}
	}
}

// Promise P4: what a smaller table understands, the larger one answers the
// same way.
func TestSmallerTable(t *testing.T) {
	g := newGenerator(3)
	compared := 0
	for range 40000 {
		tb := g.table()
		small := g.smaller(tb)
		if !tb.valid() || !small.valid() {
			continue
		}
		for pos := range 2 {
			s := g.stage(tb)
			if a := small.read(s, pos); a.class != 4 {
				compared++
				if b := tb.read(s, pos); fmt.Sprint(a) != fmt.Sprint(b) {
					t.Fatalf("%q: small %v, large %v", s, a, b)
				}
			}
		}
	}
	if compared < 5000 {
		t.Error("only ", compared, " comparisons")
	}
	t.Log(compared, "comparisons")
}
