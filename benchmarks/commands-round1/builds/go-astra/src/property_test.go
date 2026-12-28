package main

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// Exercise every node/option flag pair on the wire, with and without a
// preceding pipe. FILLS_FIRST switches the operand from TEXT to a target.
func TestPolicy(t *testing.T) {
	for nf := 0; nf < 256; nf++ {
		for of := 0; of < 64; of++ {
			q := question{nodes: []node{{
				path: []string{"v"}, flags: byte(nf), max: 2,
				slots:   []arg{{kind: 6}, {kind: 1, flags: 1, seps: ":"}},
				options: []option{{name: "-x", flags: byte(of)}},
			}}}
			stage := []string{"v", "-x", "a:b"}
			q.stages = [][]string{stage, stage}
			var entries []entry
			for _, pipe := range []bool{false, true} {
				walk := nf&32 != 0 || of&4 != 0
				target := of&32 != 0
				e := success(0)
				if target {
					flag := byte(0)
					if walk {
						flag = 1
					}
					e = success(0, candidate{2, 0, flag}, candidate{2, 2, 0})
				}
				if walk && (target || !pipe || nf&128 == 0) {
					if !target {
						e = rejection(21, 65535)
					}
					if of&8 != 0 {
						e = rejection(20, 65535)
					}
				}
				if pipe && (nf&16 != 0 || of&2 != 0) {
					e = rejection(19, 65535)
				}
				if nf&64 != 0 && of&16 == 0 {
					e = rejection(18, 65535)
				}
				entries = append(entries, e)
			}
			expect(t, q.body(), response(entries...))
		}
	}
}

func TestEffects(t *testing.T) {
	for mask := 0; mask < 1024; mask++ {
		var effects [5]byte
		for i := range effects {
			effects[i] = byte(mask >> (2 * i) & 3)
		}
		q := question{nodes: []node{
			{path: []string{"v"}, kind: 1, effect: effects[0], options: []option{{name: "-a", effect: effects[1]}}},
			{path: []string{"v", "sub"}, effect: effects[2], options: []option{{name: "-a", effect: effects[3]}, {name: "-b", effect: effects[4]}}},
		}}
		want := success(0)
		for j, e := range effects {
			if e == 3 {
				want = rejection(17, min(j, 3))
				break
			}
			want.class = max(want.class, e)
		}
		q.check(t, []string{"v", "-a", "sub", "-ab"}, want)
	}
}

// P4 and exact recognition: exercise every subset of independent deletions.
// A removed token that is actually needed fails at its first use.
func TestSubsets(t *testing.T) {
	stages := []string{"/v s -ab --name ok", "v s -b", "v s --name ok", "v s --name no", "v s -a", "v s", "v", "/v s -ab --name no"}
	makeTable := func(mask int) question {
		q := question{}
		if mask&1 != 0 {
			q.dirs = []string{"/"}
		}
		if mask&2 != 0 {
			q.nodes = append(q.nodes, node{path: []string{"v"}, kind: 1})
		}
		var choices []string
		if mask&64 != 0 {
			choices = append(choices, "ok")
		}
		if mask&128 != 0 {
			choices = append(choices, "no")
		}
		n := node{path: []string{"v", "s"}, flags: 64}
		for i, o := range []option{{name: "-a", effect: 3}, {name: "-b", flags: 16}, {name: "--name", mode: 3, arg: arg{kind: 3, words: choices}}} {
			if mask&(8<<i) != 0 {
				n.options = append(n.options, o)
			}
		}
		if mask&4 != 0 {
			q.nodes = append(q.nodes, n)
		}
		return q
	}
	for _, s := range stages {
		words := strings.Fields(s)
		var full []byte
		for mask := 255; mask >= 0; mask-- {
			q := makeTable(mask)
			q.stages = [][]string{words}
			got := core(q.body())
			if mask == 255 {
				full = got
			}
			if len(got) != 10 || got[0] != 0 || got[3] != 4 && !bytes.Equal(got, full) {
				t.Fatalf("%q mask %x: %x vs %x", s, mask, got, full)
			}
			if mask&2 == 0 || mask&4 == 0 && len(words) > 1 || mask&1 == 0 && words[0] == "/v" ||
				mask&8 == 0 && strings.Contains(s, "-a") || mask&16 == 0 && strings.Contains(s, "b") ||
				mask&32 == 0 && strings.Contains(s, "--name") || mask&64 == 0 && strings.HasSuffix(s, " ok") || mask&128 == 0 && strings.HasSuffix(s, " no") {
				if got[3] != 4 {
					t.Fatalf("missing token accepted: %q mask %x", s, mask)
				}
			} else if !bytes.Equal(got, full) {
				t.Fatalf("unused removal changed %q mask %x", s, mask)
			}
		}
	}
}

func FuzzCore(f *testing.F) {
	q := demo()
	q.stages = [][]string{{"demo", "-abn5", "--save", "x"}, {"scan", "-r", "s", "x"}, {"tool", "show", "--brief"}, {"tool", "send", "h"}}
	for _, seed := range [][]byte{{1}, {0}, {1, 255, 255}, question{}.body(), q.body(), question{dirs: []string{"//"}}.body(), question{dirs: make([]string, 9)}.body()} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) < 1 || len(b) > 262144 {
			return
		}
		original := bytes.Clone(b)
		r := core(b)
		if !bytes.Equal(original, b) || !bytes.Equal(r, core(original)) {
			t.Fatal("mutation or nondeterminism")
		}
		if r[0] > 4 || (r[0] == 2) != (b[0] != 1) {
			t.Fatal("status")
		}
		if r[0] != 0 {
			if len(r) != 1 {
				t.Fatal("nonempty error")
			}
			return
		}
		stages := binary.BigEndian.Uint16(r[1:3])
		if stages > 16 {
			t.Fatal("stage count")
		}
		r = r[3:]
		for range stages {
			class, code := r[0], r[1]
			n := binary.BigEndian.Uint16(r[5:7])
			if class > 4 || code > 21 || (class < 3) != (code == 0) || (class == 3) != (code > 16) || (code != 5 && r[2] != 0) ||
				n > 64 || class >= 3 && n != 0 {
				t.Fatal("entry")
			}
			r = r[7:]
			last := -1
			for range n {
				w, offset := int(binary.BigEndian.Uint16(r)), int(binary.BigEndian.Uint16(r[2:]))
				if w >= 512 || offset >= 4096 || r[4] > 1 || w*4096+offset <= last {
					t.Fatal("path")
				}
				last = w*4096 + offset
				r = r[5:]
			}
		}
		if len(r) != 0 {
			t.Fatal("trailing bytes")
		}
	})
}
