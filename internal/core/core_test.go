package core

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

type exchangeFunc func(context.Context, []byte) ([]byte, error)

func (f exchangeFunc) Exchange(ctx context.Context, b []byte) ([]byte, error) { return f(ctx, b) }

func TestDeciderBoundary(t *testing.T) {
	q := p.Request{Op: p.File, Path: "/demo"}
	for _, tc := range []struct {
		name string
		want error
		fn   func([]byte) []byte
	}{
		{"short", ErrRefused, func(b []byte) []byte { return b[:1] }},
		{"missing", ErrMissing, func([]byte) []byte { return nil }},
		{"extra", ErrRefused, func(b []byte) []byte { return append(b, 1) }},
		{"other table", ErrRefused, func(b []byte) []byte { b[1]++; return b }},
		{"other path", ErrRefused, func(b []byte) []byte { b[len(b)-1]++; return b }},
		{"panic", ErrMissing, func([]byte) []byte { panic("failure") }},
		{"late", ErrTimeout, func(b []byte) []byte { time.Sleep(time.Second); return b }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDecider(exchangeFunc(func(_ context.Context, b []byte) ([]byte, error) { return tc.fn(p.Core4(b)), nil }), 100*time.Millisecond)
			if r, err := d.Ask(t.Context(), q); !errors.Is(err, tc.want) || r.Decision == p.Allow {
				t.Fatal(r, err)
			}
		})
	}
}
func TestFrameLimit(t *testing.T) {
	for op := byte(p.TableOp); op <= p.Parent; op++ {
		q := p.Request{Op: op, Server: p.Server{Disks: []string{"/dev/disk/by-id/example"}, Only: true, Writes: [][]string{{"demo"}}, Runs: []p.RunEntry{{Words: []string{"demo"}, Effect: 1}}}, Tickets: []p.Ticket{{Kind: 1, Text: "a"}}}
		b, err := Encode(q)
		if err != nil || len(b) != size(q) {
			t.Fatal(op, len(b), size(q), err)
		}
	}
	q := p.Request{Op: p.Decide, Command: "ls"}
	for range 64 {
		q.Tickets = append(q.Tickets, p.Ticket{Kind: 1, Text: strings.Repeat("a", 4096)})
	}
	d := NewDecider(exchangeFunc(func(context.Context, []byte) ([]byte, error) { t.Error("sent oversized frame"); return nil, nil }))
	if _, err := d.Ask(t.Context(), q); err != ErrFrame {
		t.Fatal(err)
	}
}
func TestCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := Builtin().Ask(ctx, p.Request{Op: p.File, Path: "/x"}); err != ErrTimeout {
		t.Fatal(err)
	}
}

func TestGatewayProtocol4(t *testing.T) {
	r, err := Builtin().Ask(t.Context(), p.Request{Op: p.Hello, Protocol: 4})
	if err != nil || r.Protocol != 4 || r.Name != "go" || !slices.Equal(r.Ops, []byte{0x30, 0x31, 0x32, 0x33, 0x34}) {
		t.Fatal(r, err)
	}
}

func TestCheckReferencesWholeListedDisk(t *testing.T) {
	const alias = "/dev/disk/by-id/example-disk-a"
	q := p.Request{Op: p.Decide, Command: "demo " + alias, Server: p.Server{Disks: []string{alias}}}
	r := p.Response{Answer: p.Answer{Decision: p.Approval, Class: p.Irreversible, Stage: 0, Word: p.Absent, Ticket: p.Absent, Checks: []p.Check{{Disk: true, Path: alias}}}}
	wire, err := p.EncodeResponse4(p.Decide, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = validate(q, wire); err != nil {
		t.Fatal(err)
	}
	q.Command = "demo --other=" + alias
	if _, err = validate(q, wire); err == nil {
		t.Fatal("accepted a suffix")
	}
	q.Command = "demo " + alias
	q.Server.Disks = nil
	if _, err = validate(q, wire); err == nil {
		t.Fatal("accepted an unlisted disk")
	}
}

func TestDiskFreeFileOperations(t *testing.T) {
	for _, op := range []byte{p.File, p.Upload, p.Parent} {
		for _, path := range []string{"/srv/demo/file", "/dev/disk/by-id/example", "relative"} {
			q := p.Request{Op: op, Path: path, File: path, Parent: "/srv/demo", Content: "example",
				Server: p.Server{Roots: []string{"/srv/demo"}, Uploads: []string{"/srv/demo/*"}},
				Policy: p.Policy{Protected: []string{"/dev/**"}, Writable: []string{"/srv/demo/**"}}}
			body, err := p.EncodeRequest(q)
			if err != nil {
				t.Fatal(err)
			}
			want, err := p.DecodeResponse(op, p.Core(body))
			if err != nil {
				t.Fatal(err)
			}
			got, err := Builtin().Ask(t.Context(), q)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Errorf("op %x path %s: %v %v, want %v", op, path, got, err, want)
			}
		}
	}
}
