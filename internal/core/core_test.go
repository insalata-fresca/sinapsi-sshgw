package core

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

func TestHeldOut(t *testing.T) {
	data, err := os.ReadFile("../../testdata/stage1-heldout.bin")
	if err != nil {
		t.Fatal(err)
	}
	frame := func() []byte {
		if len(data) < 4 {
			t.Fatal("missing length")
		}
		n := binary.BigEndian.Uint32(data)
		data = data[4:]
		if uint64(n) > uint64(len(data)) {
			t.Fatal("short body")
		}
		b := data[:n]
		data = data[n:]
		return b
	}
	for i := range 4000 {
		req, want := frame(), frame()
		if !bytes.Equal(gate.Stage1(req), want) {
			t.Fatalf("Stage 1 frame %d differs", i)
		}
		// Two negative Stage 1 fixtures use opcodes assigned in version 2.
		if p.Op(req[0]) == p.OpWrites || p.Op(req[0]) == p.OpHello {
			if !bytes.Equal(want, p.Refusal(p.StatusUnknownOpcode)) {
				t.Fatal(i)
			}
			want = p.Refusal(p.StatusMalformed)
		}
		got, err := (GoCore{}).Exchange(t.Context(), req)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("frame %d, op %d: different answer", i, req[0])
		}
	}
	if len(data) != 0 {
		t.Fatal("extra frames")
	}
}

type exchange func(context.Context, []byte) ([]byte, error)

func (f exchange) Exchange(ctx context.Context, b []byte) ([]byte, error) { return f(ctx, b) }

func TestRouting(t *testing.T) {
	var ops []p.Op
	d := NewDecider(func(op p.Op) Core { ops = append(ops, op); return GoCore{} })
	ctx := t.Context()
	a := d.Command(ctx, "ls | head", "", Policy{})
	if a.Err != nil || a.Decision != Allow || a.Rules != rules.Digest {
		t.Fatal(a)
	}
	w := d.Writes(ctx, "ls | head", "", a, Policy{}, WritePolicy{})
	if w.IsWrite || w.Refusal != "" {
		t.Fatal(w)
	}
	x := d.Path(ctx, "/srv/report", Policy{}, nil)
	if x.Refusal != "" || x.Canonical != "/srv/report" {
		t.Fatal(x)
	}
	if !d.Upload(ctx, "/srv/report", Policy{}, WritePolicy{}).Allowed {
		t.Fatal("upload")
	}
	if !d.Parent(ctx, "/srv/demo/report", "/srv/demo", WritePolicy{Roots: []string{"/srv/demo"}}).Allowed {
		t.Fatal("parent")
	}
	if !slices.Equal(ops, []p.Op{p.OpWords, p.OpCommands, p.OpVerdict, p.OpWrites, p.OpPaths, p.OpNames, p.OpUploads, p.OpParents}) {
		t.Fatal(ops)
	}
	b, err := (GoCore{}).Exchange(ctx, p.HelloRequest(rules.Digest))
	h, e := p.DecodeHello(b)
	if err != nil || e != nil || h.Rules != rules.Digest || !slices.Equal(h.Ops, p.Ops) {
		t.Fatal(h, err, e)
	}
}

func TestRefusal(t *testing.T) {
	ctx := t.Context()
	for _, reply := range [][]byte{nil, {255}, {0}, {0, 1, 3}, {1}, make([]byte, p.MaxFrame+1)} {
		d := NewDecider(func(p.Op) Core { return exchange(func(context.Context, []byte) ([]byte, error) { return reply, nil }) })
		if a := d.Command(ctx, "ls", "", Policy{}); a.Err != ErrRefused || a.Decision != Deny {
			t.Fatal("command")
		}
		if a := d.Path(ctx, "/srv/report", Policy{}, nil); a.Refusal == "" {
			t.Fatal("path")
		}
		if d.Upload(ctx, "/srv/report", Policy{}, WritePolicy{}).Allowed || d.Parent(ctx, "/srv/report", "/srv", WritePolicy{}).Allowed {
			t.Fatal("flag")
		}
		if d.Writes(ctx, "ls", "", CommandAnswer{Result: Result{Decision: Allow}, Rules: rules.Digest}, Policy{}, WritePolicy{}).Refusal == "" {
			t.Fatal("write")
		}
	}
	for _, op := range []p.Op{p.OpWords, p.OpCommands, p.OpVerdict} {
		d := NewDecider(func(o p.Op) Core {
			if o != op {
				return GoCore{}
			}
			return exchange(func(ctx context.Context, b []byte) ([]byte, error) {
				ans, _ := (GoCore{}).Exchange(ctx, b)
				return ans, errors.New("test")
			})
		})
		if d.Command(ctx, "ls", "", Policy{}).Err != ErrRefused {
			t.Fatal(op)
		}
	}
	for _, cmd := range []string{strings.Repeat("ls | ", 64) + "ls", strings.Repeat("x ", 513), strings.Repeat("x", p.MaxCommand+1)} {
		if Builtin().Command(ctx, cmd, "", Policy{}).Err != ErrRefused {
			t.Fatal("command limit")
		}
	}
	if Builtin().Path(ctx, "/"+strings.Repeat("a", 4096), Policy{}, nil).Refusal == "" {
		t.Fatal("path limit")
	}
}

func TestContradictions(t *testing.T) {
	for _, op := range []p.Op{p.OpWords, p.OpVerdict, p.OpPaths} {
		d := NewDecider(func(o p.Op) Core {
			if op != o {
				return GoCore{}
			}
			return exchange(func(ctx context.Context, b []byte) ([]byte, error) {
				if op == p.OpPaths {
					return []byte{0, 0, 0, 2, '/', 'b'}, nil
				}
				if op == p.OpWords {
					b, _ = p.WordsRequest("ls")
				} else {
					b, _ = p.VerdictRequest("ls", false, []p.Class{p.ClassRead})
				}
				return (GoCore{}).Exchange(ctx, b)
			})
		})
		if op == p.OpPaths {
			if d.Path(t.Context(), "/a", Policy{}, nil).Refusal == "" {
				t.Fatal(op)
			}
		} else if d.Command(t.Context(), "unknown", "", Policy{}).Err == nil {
			t.Fatal(op)
		}
	}
}

func TestWriteQuestions(t *testing.T) {
	ctx := t.Context()
	cfg := Policy{}
	policy := WritePolicy{Roots: []string{"/srv/demo"}}
	command := "touch /srv/demo/report"
	read := Builtin().Command(ctx, command, "", cfg)
	a := Builtin().Writes(ctx, command, "", read, cfg, policy)
	if a.Refusal != "" || !a.IsWrite || !a.PathsKnown || len(a.Paths) != 1 || a.Paths[0].Path != "/srv/demo/report" {
		t.Fatal(a)
	}
	policy.Allow = []string{}
	if Builtin().Writes(ctx, command, "", read, cfg, policy).Refusal == "" {
		t.Fatal("empty prefix list")
	}
	policy.Allow = nil
	d := NewDecider(func(p.Op) Core {
		return exchange(func(context.Context, []byte) ([]byte, error) {
			return (p.WritesAnswer{IsWrite: true, PathsKnown: true}).Encode()
		})
	})
	if d.Writes(ctx, command, "", read, cfg, policy).Refusal == "" {
		t.Fatal("missing changed path")
	}
	if Builtin().Command(ctx, strings.Repeat("ls; ", 64)+"ls", "", cfg).Err != ErrRefused {
		t.Fatal("write stage limit")
	}
}

func TestDirectoryAndNames(t *testing.T) {
	ctx := t.Context()
	d := Builtin()
	cfg := Policy{Deny: []string{"/srv/demo/**"}}
	if a := d.Command(ctx, "cat report", "/srv/demo", cfg); a.Deny != Secret || a.Err != nil {
		t.Fatal(a)
	}
	if a := d.ReadFile(ctx, "/srv/demo/report", Policy{}, []string{"demo"}, false); a.Refusal != "server denied file path" {
		t.Fatal(a)
	}
	if a := d.ReadFile(ctx, "relative", Policy{}, nil, false); a.Refusal != "remotePath must be an absolute path" {
		t.Fatal(a)
	}
	if a := d.ReadFile(ctx, "/srv/demo/../report", Policy{}, nil, false); a.Refusal != "" || a.Canonical != "/srv/report" {
		t.Fatal(a)
	}
}

func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	d := NewDecider(func(p.Op) Core {
		return exchange(func(c context.Context, b []byte) ([]byte, error) {
			ans, err := (GoCore{}).Exchange(c, b)
			cancel()
			return ans, err
		})
	})
	if d.Command(ctx, "ls", "", Policy{}).Err != ErrRefused {
		t.Fatal("late answer")
	}
	if d.Upload(ctx, "/srv/demo/report", Policy{}, WritePolicy{}).Allowed {
		t.Fatal("cancelled upload")
	}
}

func TestReadFilePrecedence(t *testing.T) {
	for _, tc := range []struct{ file, word, want string }{
		{"x/.env.local", "local", "path blocked by read_file secret denylist"},
		{"/proc/kmsg", "kmsg", "server denied file path"},
		{"report/*", "report", "server denied file path"},
		{"report/*", "other", "remotePath must be an absolute path"},
	} {
		for _, resolved := range []bool{false, true} {
			want := tc.want
			if resolved {
				if want == "server denied file path" {
					want = "server denied resolved file path"
				} else {
					want = "symlink target blocked: " + want
				}
			}
			if a := Builtin().ReadFile(t.Context(), tc.file, Policy{}, []string{tc.word}, resolved); a.Refusal != want {
				t.Errorf("%q resolved=%v: %q, want %q", tc.file, resolved, a.Refusal, want)
			}
		}
	}
}
