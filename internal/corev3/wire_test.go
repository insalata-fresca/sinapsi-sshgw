package corev3

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func unchecked(q Request) []byte { d := codec{}; d.request(&q); return d.buf }
func TestWire(t *testing.T) {
	for _, op := range []byte{Hello, TableOp, Decide, File, Upload, Parent} {
		q := demo()
		q.Op = op
		q.TableID[0] = 45
		q.Protocol = 2
		q.Command = "show"
		q.Path = "/demo"
		q.File = "/srv/demo/f"
		q.Parent = "/srv/demo"
		r := round(t, q)
		if op == Hello {
			if r.Protocol != 3 || r.TableID != [32]byte{} {
				t.Fatal(r)
			}
		} else if r.TableID != q.TableID {
			t.Fatal(r)
		}
		b := unchecked(q)
		for i := 0; i < len(b); i++ {
			if !bytes.Equal(Core(b[:i]), []byte{Malformed}) {
				t.Fatalf("op %x short %d", op, i)
			}
		}
		if !bytes.Equal(Core(append(b, 0)), []byte{Malformed}) {
			t.Fatal("trailing")
		}
		rb := Core(b)
		for i := 0; i < len(rb); i++ {
			if _, e := DecodeResponse(op, rb[:i]); e == nil {
				t.Fatal("short response")
			}
		}
	}
	if !bytes.Equal(Core([]byte{1, 0}), []byte{UnknownOpcode}) {
		t.Fatal("opcode")
	}
	q := demo()
	q.Server.Only = false
	q.Server.Writes = [][]string{{"x"}}
	status(t, q, BadServer)
	q.Policy.Safe = []string{"A"}
	status(t, q, BadPolicy)
	q.Table.Nodes[0].Max = 513
	status(t, q, BadTable)
	q.Command = strings.Repeat("x", 8193)
	status(t, q, LimitExceeded)
	q.Table.Nodes[1].Flags = 1024
	status(t, q, Malformed)
}
func status(t testing.TB, q Request, want byte) {
	t.Helper()
	b := unchecked(q)
	if got := Core(b)[0]; got != want {
		t.Fatalf("got status %d want %d size %d", got, want, len(b))
	}
}
func TestBadTables(t *testing.T) {
	for i, mut := range []func(*Table, *Node, *Option, *Arg){
		func(a *Table, n *Node, o *Option, v *Arg) { a.VerbDirs = []string{"/a/../b"} },
		func(a *Table, n *Node, o *Option, v *Arg) { n.Path = []string{"-x"} },
		func(a *Table, n *Node, o *Option, v *Arg) { a.Nodes = append(a.Nodes, *n) },
		func(a *Table, n *Node, o *Option, v *Arg) { o.Name = "-ab" },
		func(a *Table, n *Node, o *Option, v *Arg) { n.Flags = Bare },
		func(a *Table, n *Node, o *Option, v *Arg) { n.Kind = Group },
		func(a *Table, n *Node, o *Option, v *Arg) { v.Flags = Target },
		func(a *Table, n *Node, o *Option, v *Arg) { *v = Arg{Kind: Pattern, Parts: []Part{{}}} },
		func(a *Table, n *Node, o *Option, v *Arg) { o.Needs = o.Name },
		func(a *Table, n *Node, o *Option, v *Arg) { *v = Arg{Kind: Path, Flags: Write} },
		func(a *Table, n *Node, o *Option, v *Arg) { n.Max = 0 },
		func(a *Table, n *Node, o *Option, v *Arg) { o.Flags = FillsFirst },
		func(a *Table, n *Node, o *Option, v *Arg) { o.Plain = []string{"x"}; o.Needs = "--all" },
		func(a *Table, n *Node, o *Option, v *Arg) { o.Name = "--all" },
		func(a *Table, n *Node, o *Option, v *Arg) { v.Kind = Pattern },
		func(a *Table, n *Node, o *Option, v *Arg) { v.Kind = Path; v.Flags = Folder },
		func(a *Table, n *Node, o *Option, v *Arg) {
			v.Kind = Path
			v.Flags = Write
			n.Flags = Stdin
			n.Effect = 1
		},
	} {
		t.Run(fmt.Sprint(i+1), func(t *testing.T) {
			q := demo()
			n := &q.Table.Nodes[0]
			mut(&q.Table, n, &n.Options[0], &n.Slots[0])
			status(t, q, BadTable)
		})
	}
}
func FuzzDecoder(f *testing.F) {
	for _, op := range []byte{Hello, TableOp, Decide, File, Upload, Parent} {
		q := demo()
		q.Op = op
		q.Command = "show -a"
		f.Add(unchecked(q))
	}
	f.Add([]byte{})
	f.Add([]byte{255})
	f.Fuzz(func(t *testing.T, b []byte) {
		a := Core(b)
		if !bytes.Equal(a, Core(b)) {
			t.Fatal("Q7")
		}
		if len(b) > 0 {
			if _, err := DecodeResponse(b[0], a); err != nil {
				t.Fatal(err)
			}
			_, _ = DecodeResponse(Decide, b)
		}
		if q, s := DecodeRequest(b); s == OK {
			out, e := EncodeRequest(q)
			if e != nil || !bytes.Equal(b, out) {
				t.Fatal("round trip")
			}
		}
	})
}
func BenchmarkQuestion250(b *testing.B) {
	q := demo()
	q.Command = "show -a 1"
	for len(q.Table.Nodes) < 250 {
		q.Table.Nodes = append(q.Table.Nodes, leaf(fmt.Sprintf("demo%d", len(q.Table.Nodes)), Arg{Kind: Path}))
	}
	data, err := EncodeRequest(q)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	b.ReportMetric(float64(len(data)), "bytes/question")
	for i := 0; i < b.N; i++ {
		if Core(data)[0] != OK {
			b.Fatal("failed")
		}
	}
}
