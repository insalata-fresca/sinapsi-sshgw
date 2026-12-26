package corev3

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

// Exercise independent wire bytes, including zero counts and reserved bits.
func TestProtocolExamples(t *testing.T) {
	raw := func(op byte, n int) []byte { b := make([]byte, n); b[0] = op; return b }
	msg := raw(Hello, 35)
	msg[2] = 2
	msg[34] = 1
	want := append([]byte{0, 0, 3, 0, 2, 'g', 'o', 0, 3, '3', '.', '0'}, make([]byte, 32)...)
	want = append(want, 0, 4, 0, 0, 0, 5, 32, 33, 34, 35, 36)
	if got := Core(msg); !bytes.Equal(got, want) {
		t.Fatalf("hello %x", got)
	}
	table := raw(TableOp, 37)
	table[1] = 91
	if !bytes.Equal(Core(table), append([]byte{0}, table[1:35]...)) {
		t.Fatal("empty table")
	}
	for _, op := range []byte{1, 2, 3, 4, 5, 6, 7, 8, 255} {
		if !bytes.Equal(Core([]byte{op}), []byte{2}) {
			t.Fatal(op)
		}
	}
	for _, bad := range [][]byte{{0, 0}, {0, 1, 0, 1, 'a', 2}, {0, 1, 0, 1, 'a', 0, 4}, {0, 1, 0, 1, 'a', 0, 0, 4, 0, 0, 0, 0, 0, 0, 0, 0, 0}} {
		b := bytes.Clone(table)
		b[36] = 1
		b = append(b, bad...)
		if !bytes.Equal(Core(b), []byte{Malformed}) {
			t.Fatalf("node %x", b)
		}
	}
	// One legal decide body exactly fills the frame. Add one byte without breaking a list limit.
	q := Request{Op: Decide}
	for i := 0; i < 31; i++ {
		q.Tickets = append(q.Tickets, Ticket{Kind: 1, Text: strings.Repeat("x", 8192)})
	}
	q.Command = strings.Repeat("a", MaxFrame-len(unchecked(q)))
	b, err := EncodeRequest(q)
	if err != nil || len(b) != MaxFrame {
		t.Fatal(err, len(b))
	}
	if Core(b)[0] != OK {
		t.Fatal("max frame")
	}
	q.Command += "a"
	if _, err := EncodeRequest(q); err == nil {
		t.Fatal("oversize frame")
	}
	for _, n := range []int{1, 64, 65} {
		r := Response{Protocol: 3, Name: strings.Repeat("a", n), Version: strings.Repeat("v", n), MaxFrame: MaxFrame, Ops: []byte{32, 33, 34, 35, 36}}
		if _, err := EncodeResponse(Hello, r); (err == nil) != (n <= 64) {
			t.Fatal(n)
		}
	}
	for _, f := range []byte{2, 255} {
		b := unchecked(Request{Op: File})
		b[63] = f
		if Core(b)[0] != Malformed {
			t.Fatal("flag", f)
		}
	}
	b = unchecked(Request{Op: File})
	binary.BigEndian.PutUint16(b[33:35], 513)
	if Core(b)[0] != Malformed {
		t.Fatal("truncated over-limit list")
	}
}
func TestAdditionalLimits(t *testing.T) {
	for k, want := range []byte{OK, LimitExceeded} {
		name := "--" + strings.Repeat("x", 62)
		for _, field := range []string{"needs", "plain", "plain-size", "part", "part-size", "plain-total"} {
			n := leaf("example")
			o := Option{Name: "-a", Mode: Either, Arg: Arg{Kind: Text}, Needs: name}
			q := Request{Op: TableOp}
			switch field {
			case "needs":
				o.Needs += strings.Repeat("x", k)
			case "plain":
				o.Plain = many(128 + k)
			case "plain-size":
				o.Plain = []string{strings.Repeat("x", 64+k)}
			case "part":
				o.Arg = Arg{Kind: Pattern, Parts: []Part{{Words: many(128 + k)}}}
			case "part-size":
				o.Arg = Arg{Kind: Pattern, Parts: []Part{{Words: []string{strings.Repeat("x", 64+k)}}}}
			case "plain-total":
				for i := 0; i < 128; i++ {
					x := leaf("n" + strings.Repeat("x", i%32) + string(rune('a'+i/32)))
					x.Options = []Option{{Name: "-q"}, {Name: "-p", Needs: "-q", Plain: many(128), Mode: Either, Arg: Arg{Kind: Text}}}
					q.Table.Nodes = append(q.Table.Nodes, x)
				}
				o.Plain = many(k)
			}
			n.Options = []Option{{Name: name}, o}
			q.Table.Nodes = append(q.Table.Nodes, n)
			t.Run(field, func(t *testing.T) { status(t, q, want) })
		}
		q := Request{Op: TableOp, Table: Table{Nodes: []Node{leaf("x", Arg{Kind: Pattern, Parts: []Part{{Lead: strings.Repeat(",", 1+k), Class: Lower}}})}}}
		status(t, q, []byte{OK, Malformed}[k])
	}
}
func TestInvalidServersAndPolicies(t *testing.T) {
	for _, s := range []Server{{Words: []string{""}}, {Units: []string{"\xff"}}, {Roots: []string{"/"}}, {Roots: []string{"a"}}, {Roots: []string{"/a/.."}}, {Only: true, Writes: [][]string{{}}}, {Only: true, Writes: [][]string{{""}}}, {Writes: [][]string{{"a"}}}} {
		status(t, Request{Op: File, Server: s}, BadServer)
	}
	for _, p := range []Policy{{Safe: []string{"A"}}, {Safe: []string{"\x1f"}}, {UnitDeny: []string{"\xff"}}} {
		status(t, Request{Op: File, Policy: p}, BadPolicy)
	}
}
