package core

import (
	"context"
	"errors"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"strings"
	"testing"
	"time"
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
			d := newDecider(exchangeFunc(func(_ context.Context, b []byte) ([]byte, error) { return tc.fn(p.Core(b)), nil }), 100*time.Millisecond)
			if r, err := d.Ask(t.Context(), q); !errors.Is(err, tc.want) || r.Decision == p.Allow {
				t.Fatal(r, err)
			}
		})
	}
}
func TestFrameLimit(t *testing.T) {
	for op := byte(p.TableOp); op <= p.Parent; op++ {
		q := p.Request{Op: op, Server: p.Server{Only: true, Writes: [][]string{{"demo"}}, Runs: []p.RunEntry{{Words: []string{"demo"}, Effect: 1}}}, Tickets: []p.Ticket{{Kind: 1, Text: "a"}}}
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
