package corev3

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"os/exec"
	"reflect"
	"strings"
	"testing"
)

const demoDisk = "/dev/disk/by-id/example-disk-a"

// sample uses every field that version 4 adds.
func sample() Request {
	q := demo()
	part := leaf("sgdisk", Arg{Kind: Disk})
	part.Max = 1
	part.Flags = NeedsSelector | DiskCheck
	part.Options = []Option{
		{Name: "--print", Flags: Selector, Excludes: "--new"},
		{Name: "--new", Mode: Attached, Flags: Selector, Effect: 2, Needs: "--typecode",
			Arg: Arg{Kind: Range, KeySep: ':', KeyMax: 999, RangeSep: ':', Step: 2048}},
		{Name: "--typecode", Mode: Attached, Needs: "--new", Arg: Arg{Kind: Word, Words: []string{"BF01"}, KeySep: ':', KeyMax: 999}},
	}
	q.Table.Nodes = append(q.Table.Nodes, part)
	q.Server.Disks = []string{demoDisk}
	return q
}
func unchecked4(q Request) []byte { d := codec{v4: true}; d.request(&q); return d.buf }
func status4(t testing.TB, q Request, want byte) {
	t.Helper()
	if _, got := DecodeRequest4(unchecked4(q)); got != want {
		t.Fatalf("got status %d want %d", got, want)
	}
}

func TestRequest4RoundTrip(t *testing.T) {
	for _, op := range []byte{Hello, TableOp, Decide, File, Upload, Parent} {
		q := sample()
		q.Op = op
		q.TableID[0] = 45
		b, err := EncodeRequest4(q)
		if err != nil {
			t.Fatal(op, err)
		}
		if want := map[byte]byte{Hello: 0x10, TableOp: 0x30, Decide: 0x31, File: 0x32, Upload: 0x33, Parent: 0x34}[op]; b[0] != want {
			t.Errorf("operation %x on the wire, want %x", b[0], want)
		}
		got, st := DecodeRequest4(b)
		if st != OK || got.Op != op {
			t.Fatal(op, st, got.Op)
		}
		if again, err := EncodeRequest4(got); err != nil || !bytes.Equal(again, b) {
			t.Error("second encoding differs", op)
		}
		n := len(q.Table.Nodes) - 1
		if op == TableOp || op == Decide {
			g, w := got.Table.Nodes[n], q.Table.Nodes[n]
			same := g.Flags == w.Flags && reflect.DeepEqual(g.Slots, w.Slots) && len(g.Options) == len(w.Options)
			for i := range w.Options {
				same = same && reflect.DeepEqual(g.Options[i], w.Options[i])
			}
			if !same {
				t.Errorf("table row %+v, want %+v", g, w)
			}
		}
		if op != Hello && op != TableOp && !reflect.DeepEqual(got.Server.Disks, q.Server.Disks) {
			t.Error("disks", got.Server.Disks)
		}
		for i := range b {
			if _, st := DecodeRequest4(b[:i]); st != Malformed {
				t.Fatalf("operation %x cut to %d bytes: status %d", b[0], i, st)
			}
		}
		if _, st := DecodeRequest4(append(b, 0)); st != Malformed {
			t.Error("trailing byte", op)
		}
	}
}

// The bytes stand here by hand, so a field in the wrong place can't cancel out.
func TestLayout4(t *testing.T) {
	arg := Arg{Kind: Range, KeySep: ':', KeyMax: 999, RangeSep: ',', Step: 2048}
	row := Node{Path: []string{"d"}, Min: 1, Max: 1, Flags: DiskCheck, Slots: []Arg{{Kind: Disk}},
		Options: []Option{{Name: "-a", Mode: Attached, Arg: arg, Excludes: "-b"}, {Name: "-b"}}}
	got, st := TableBody4([32]byte{7}, Table{Nodes: []Node{row}})
	want := append([]byte{0x30, 7}, make([]byte, 31)...)
	want = append(want, 0, 0, 0, 1, 0, 1, 0, 1, 'd', 0, 0, 4, 0, 0, 1, 0, 1)
	want = append(want, 0, 1, 9, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
	want = append(want, 0, 2, 0, 2, '-', 'a', 1, 0, 0, 0, 0, 0, 0, 0, 2, '-', 'b')
	want = append(want, 10, 0, 0, 0, 0, 0, ':', 3, 231, ',', 0, 0, 0, 0, 0, 0, 8, 0)
	want = append(want, 0, 2, '-', 'b', 0, 0, 0, 0, 0, 0, 0, 0, 0)
	if st != OK || !bytes.Equal(got, want) {
		t.Fatalf("status %d\n got %x\nwant %x", st, got, want)
	}
	file := unchecked4(Request{Op: File, Server: Server{Disks: []string{"/x"}}})
	if tail := []byte{0, 0, 0, 1, 0, 2, '/', 'x', 0, 0}; !bytes.HasSuffix(file, tail) || len(file) != 33+24+13+6+2 {
		t.Fatalf("server %x", file)
	}
	r := Response{Answer: answer(Irreversible, 0)}
	r.Checks = []Check{{Path: "/a", Folder: true}, {Path: "/b", Disk: true}}
	b, err := EncodeResponse4(Decide, r)
	if tail := []byte{0, 2, 0, 0, 2, '/', 'a', 1, 1, 0, 2, '/', 'b'}; err != nil || !bytes.HasSuffix(b, tail) {
		t.Fatalf("checks %x %v", b, err)
	}
}

func TestResponse4(t *testing.T) {
	r := Response{Answer: answer(Irreversible, 0)}
	r.Checks = []Check{{Path: "/srv/demo/a", Folder: true}, {Path: demoDisk, Disk: true}, {Path: "/srv/demo/b"}}
	b, err := EncodeResponse4(Decide, r)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeResponse4(Decide, b); err != nil || !reflect.DeepEqual(got, r) {
		t.Fatalf("%+v %v", got, err)
	}
	for i := range b {
		if _, err := DecodeResponse4(Decide, b[:i]); err == nil {
			t.Fatal("accepted a cut response", i)
		}
	}
	unknownTag := bytes.Clone(b)
	unknownTag[45] = 2 // status, table ID, ten bytes of the answer, count
	if _, err := DecodeResponse4(Decide, unknownTag); err == nil {
		t.Error("accepted an unknown check tag")
	}
	r.Checks = []Check{{Path: demoDisk, Disk: true, Folder: true}}
	if _, err := EncodeResponse4(Decide, r); err == nil {
		t.Error("accepted a disk check with a folder flag")
	}
	for _, code := range []byte{ValuesDiffer, ExcludedOption} {
		b, err := EncodeResponse4(Decide, Response{Answer: answer(Unknown, code)})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := DecodeResponse(Decide, b); err == nil {
			t.Errorf("version 3 accepted code %x", code)
		}
	}
	_, ops := (&codec{v4: true}).version()
	hello := Response{Protocol: 4, Name: "demo", Version: "1", MaxFrame: MaxFrame, Ops: ops}
	if b, err = EncodeResponse4(Hello, hello); err != nil || !bytes.HasSuffix(b, []byte{0, 5, 0x30, 0x31, 0x32, 0x33, 0x34}) {
		t.Fatalf("hello %x %v", b, err)
	}
	if got, err := DecodeResponse4(Hello, b); err != nil || !reflect.DeepEqual(got, hello) {
		t.Fatal(got, err)
	}
	if _, err := DecodeResponse(Hello, b); err == nil {
		t.Error("version 3 accepted the hello of version 4")
	}
	if _, err := DecodeResponse4(Hello, Core(append([]byte{Hello}, make([]byte, 34)...))); err == nil {
		t.Error("version 4 accepted the hello of version 3")
	}
}

// Neither version answers for the other one, and a field that version 3 can't carry is never dropped.
func TestVersionsStayApart(t *testing.T) {
	for op := byte(TableOp); op <= Parent; op++ {
		if _, st := DecodeRequest4([]byte{op}); st != UnknownOpcode {
			t.Errorf("version 4 knows %x", op)
		}
		if got := Core([]byte{op + shift4}); !bytes.Equal(got, []byte{UnknownOpcode}) {
			t.Errorf("version 3 knows %x: %x", op+shift4, got)
		}
	}
	for _, op := range []byte{0, TableOp + shift4, 255} {
		if _, err := EncodeRequest4(Request{Op: op}); err == nil {
			t.Errorf("encoded operation %x", op)
		}
	}
	for name, set := range map[string]func(*Request, *Node, *Arg){
		"key":        func(q *Request, n *Node, a *Arg) { a.KeySep = ':' },
		"key max":    func(q *Request, n *Node, a *Arg) { a.KeySep = ':'; a.KeyMax = 1 },
		"disk":       func(q *Request, n *Node, a *Arg) { a.Kind = Disk },
		"range":      func(q *Request, n *Node, a *Arg) { *a = Arg{Kind: Range, RangeSep: ':', Step: 1} },
		"excludes":   func(q *Request, n *Node, a *Arg) { n.Options[0].Excludes = "--all" },
		"disk-check": func(q *Request, n *Node, a *Arg) { a.Kind = Disk; n.Min, n.Max = 1, 1; n.Flags = DiskCheck },
		"disks":      func(q *Request, n *Node, a *Arg) { q.Server.Disks = []string{demoDisk} },
	} {
		q := demo()
		q.Op = Decide
		n := &q.Table.Nodes[0]
		set(&q, n, &n.Slots[0])
		if _, err := EncodeRequest4(q); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := EncodeRequest(q); err == nil {
			t.Errorf("version 3 encoded %s", name)
		}
	}
	r := Response{Answer: answer(Irreversible, 0)}
	r.Checks = []Check{{Path: demoDisk, Disk: true}}
	if _, err := EncodeResponse(Decide, r); err == nil {
		t.Error("version 3 encoded a disk check")
	}
}

func TestLimits4(t *testing.T) {
	for name, set := range map[string]func(*Request, int){
		"disks": func(q *Request, k int) {
			for range 256 + k {
				q.Server.Disks = append(q.Server.Disks, demoDisk)
			}
		},
		"disk length": func(q *Request, k int) {
			const dir = "/dev/disk/by-id/"
			q.Server.Disks = []string{dir + strings.Repeat("x", 256-len(dir)+k)}
		},
		"excludes": func(q *Request, k int) {
			name := "--" + strings.Repeat("x", 62)
			n := leaf("demo")
			n.Options = []Option{{Name: name}, {Name: "-a", Excludes: name + strings.Repeat("x", k)}}
			q.Table.Nodes = []Node{n}
		},
		"command": func(q *Request, k int) { q.Command = strings.Repeat("x", 8192+k) },
	} {
		for k, want := range []byte{OK, LimitExceeded} {
			t.Run(name, func(t *testing.T) {
				q := Request{Op: Decide}
				set(&q, k)
				status4(t, q, want)
			})
		}
	}
	// A limit comes before the meaning of the table and the server, a malformed field before both.
	q := sample()
	q.Op = Decide
	q.Server.Disks = make([]string, 257)
	q.Table.Nodes[0].Options[0].Excludes = "--missing"
	status4(t, q, LimitExceeded)
	q.Table.Nodes[0].Flags = DiskCheck << 1
	status4(t, q, Malformed)
	q = sample()
	q.Op = TableOp
	q.Table.Nodes[0].Slots[0].Kind = Range + 1
	status4(t, q, Malformed)

	r := Response{Answer: answer(Irreversible, 0)}
	for range 256 {
		r.Checks = append(r.Checks, Check{Path: demoDisk, Disk: true})
	}
	if _, err := EncodeResponse4(Decide, r); err != nil {
		t.Error(err)
	}
	r.Checks = append(r.Checks, r.Checks[0])
	if _, err := EncodeResponse4(Decide, r); err == nil {
		t.Error("257 checks")
	}
}

func TestTableRules4(t *testing.T) {
	for _, tc := range []struct {
		name string
		want byte
		arg  Arg
	}{
		{"key", OK, Arg{Kind: Number, KeySep: ':'}},
		{"key with a maximum", OK, Arg{Kind: Text, KeySep: ',', KeyMax: 65535}},
		{"key of a word", OK, Arg{Kind: Word, Words: []string{"a"}, KeySep: '='}},
		{"key of a pattern", OK, Arg{Kind: Pattern, Parts: []Part{{Class: Digit}}, KeySep: '~'}},
		{"key of a range", OK, Arg{Kind: Range, KeySep: '!', RangeSep: '/', Step: 1}},
		{"maximum without a key", BadTable, Arg{Kind: Number, KeyMax: 1}},
		{"key of a path", BadTable, Arg{Kind: Path, KeySep: ':'}},
		{"key of a host", BadTable, Arg{Kind: Host, KeySep: ':'}},
		{"key of a url", BadTable, Arg{Kind: URL, KeySep: ':'}},
		{"key of a unit", BadTable, Arg{Kind: Listed, KeySep: ':'}},
		{"key of a disk", BadTable, Arg{Kind: Disk, KeySep: ':'}},
		{"space as key", BadTable, Arg{Kind: Number, KeySep: ' '}},
		{"digit as key", BadTable, Arg{Kind: Number, KeySep: '0'}},
		{"letter as key", BadTable, Arg{Kind: Number, KeySep: 'z'}},
		{"control byte as key", BadTable, Arg{Kind: Number, KeySep: 127}},
		{"high byte as key", BadTable, Arg{Kind: Number, KeySep: 200}},
		{"largest step", OK, Arg{Kind: Range, RangeSep: ':', Step: 999_999_999_999_999}},
		{"step above", BadTable, Arg{Kind: Range, RangeSep: ':', Step: 1_000_000_000_000_000}},
		{"no step", BadTable, Arg{Kind: Range, RangeSep: ':'}},
		{"no range separator", BadTable, Arg{Kind: Range, Step: 1}},
		{"letter as range separator", BadTable, Arg{Kind: Range, RangeSep: 'A', Step: 1}},
		{"range separator elsewhere", BadTable, Arg{Kind: Number, RangeSep: ':'}},
		{"step elsewhere", BadTable, Arg{Kind: Disk, Step: 1}},
		{"words of a disk", BadTable, Arg{Kind: Disk, Words: []string{"a"}}},
		{"disk as a file to write", BadTable, Arg{Kind: Disk, Flags: Write}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			status4(t, Request{Op: TableOp, Table: Table{Nodes: []Node{leaf("demo", tc.arg)}}}, tc.want)
			n := leaf("demo")
			n.Options = []Option{{Name: "-a", Mode: Either, Arg: tc.arg}}
			status4(t, Request{Op: TableOp, Table: Table{Nodes: []Node{n}}}, tc.want)
		})
	}
	for name, set := range map[string]func(*Node){
		"excludes itself":         func(n *Node) { n.Options[0].Excludes = "--print" },
		"excludes nothing known":  func(n *Node) { n.Options[0].Excludes = "--other" },
		"disk-check, two values":  func(n *Node) { n.Max = 2 },
		"disk-check, no value":    func(n *Node) { n.Min = 0 },
		"disk-check, two slots":   func(n *Node) { n.Slots = append(n.Slots, n.Slots[0]) },
		"disk-check, other value": func(n *Node) { n.Slots[0].Kind = Number },
		"disk-check on a group":   func(n *Node) { n.Kind, n.Min, n.Max, n.Slots = Group, 0, 0, nil },
	} {
		t.Run(name, func(t *testing.T) {
			q := sample()
			q.Op = TableOp
			status4(t, q, OK)
			set(&q.Table.Nodes[len(q.Table.Nodes)-1])
			status4(t, q, BadTable)
		})
	}
}

func TestDiskNames(t *testing.T) {
	for name, want := range map[string]byte{
		demoDisk: OK, "/dev/disk/by-id/wwn-0x5000": OK, "/dev/disk/by-id/a-part": OK, "/dev/disk/by-id/a-part1x": OK,
		"/dev/disk/by-id/part1": OK, "/dev/disk/by-id/...": OK, "/dev/disk/by-id/a:b=c~!": OK,
		"": BadServer, "/dev/sda": BadServer, "sda": BadServer, "dev/disk/by-id/a": BadServer, "/dev/disk/by-id/": BadServer,
		"/dev/disk/by-id": BadServer, "/dev/disk/by-path/a": BadServer, "/dev/disk/by-id/.": BadServer, "/dev/disk/by-id/..": BadServer,
		"/dev/disk/by-id/a/b": BadServer, "/dev/disk/by-id/./a": BadServer, "/dev//disk/by-id/a": BadServer, "/dev/disk/by-id/a/": BadServer,
		"/dev/disk/by-id/a*": BadServer, "/dev/disk/by-id/a?": BadServer, "/dev/disk/by-id/a[": BadServer, "/dev/disk/by-id/a]": BadServer,
		"/dev/disk/by-id/a b": BadServer, "/dev/disk/by-id/a\x7f": BadServer, "/dev/disk/by-id/é": BadServer, "/dev/disk/by-id/a\xff": BadServer,
		demoDisk + "-part1": BadServer, demoDisk + "-part12": BadServer, demoDisk + "-part0": BadServer,
	} {
		t.Run(name, func(t *testing.T) {
			status4(t, Request{Op: File, Server: Server{Disks: []string{demoDisk, name}}}, want)
		})
	}
}

// The fixtures have their own encoder in Python and answers written by hand. The core has to
// give each answer, and every request and answer has to survive this encoder.
func TestFixtures4(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("needs python3")
	}
	out, err := exec.Command(python, "-B", "../../conformance/v4/replay.py", "--emit").Output()
	if err != nil {
		t.Fatal(err)
	}
	lines := bufio.NewScanner(bytes.NewReader(out))
	lines.Buffer(nil, 4*MaxFrame)
	count := 0
	for ; lines.Scan(); count++ {
		var v struct{ ID, RequestHex, ResponseHex string }
		if err := json.Unmarshal(lines.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		body, err := hex.DecodeString(v.RequestHex)
		if err != nil {
			t.Fatal(err)
		}
		want, err := hex.DecodeString(v.ResponseHex)
		if err != nil {
			t.Fatal(err)
		}
		q, st := DecodeRequest4(body)
		answer := Core4(body)
		if len(want) == 0 { // hello
			if r, err := DecodeResponse4(Hello, answer); err != nil || r.Name != "go" || r.Version != "4.0" {
				t.Errorf("%s: %+v %v", v.ID, r, err)
			}
			want = []byte{OK}
		} else if !bytes.Equal(answer, want) {
			t.Errorf("%s: got %x, want %x", v.ID, answer, want)
		}
		if st != want[0] {
			t.Errorf("%s: status %d, want %d", v.ID, st, want[0])
			continue
		}
		if st != OK {
			continue
		}
		if again, err := EncodeRequest4(q); err != nil || !bytes.Equal(again, body) {
			t.Errorf("%s: request changed, %v", v.ID, err)
		}
		if len(want) == 1 {
			continue
		}
		r, err := DecodeResponse4(q.Op, want)
		if err != nil {
			t.Errorf("%s: %v", v.ID, err)
			continue
		}
		if again, err := EncodeResponse4(q.Op, r); err != nil || !bytes.Equal(again, want) {
			t.Errorf("%s: response changed, %v", v.ID, err)
		}
	}
	if lines.Err() != nil || count == 0 {
		t.Fatal("no fixtures", lines.Err())
	}
}

func FuzzDecoder4(f *testing.F) {
	for _, op := range []byte{Hello, TableOp, Decide, File, Upload, Parent} {
		q := sample()
		q.Op = op
		f.Add(unchecked4(q))
	}
	r := Response{Answer: answer(Irreversible, 0)}
	r.Checks = []Check{{Path: demoDisk, Disk: true}}
	b, _ := EncodeResponse4(Decide, r)
	f.Add(b)
	f.Fuzz(func(t *testing.T, b []byte) {
		if q, st := DecodeRequest4(b); st == OK {
			if out, err := EncodeRequest4(q); err != nil || !bytes.Equal(b, out) {
				t.Fatal("request round trip")
			}
		}
		for _, op := range []byte{Hello, TableOp, Decide, File, Upload, Parent} {
			if r, err := DecodeResponse4(op, b); err == nil {
				if out, err := EncodeResponse4(op, r); err != nil || !bytes.Equal(b, out) {
					t.Fatal("response round trip")
				}
			}
		}
	})
}
