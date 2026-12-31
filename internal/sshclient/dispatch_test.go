package sshclient

import (
	"context"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"golang.org/x/crypto/ssh"
)

var notStarted = ExecResult{Phase: NotStarted, ExitCode: -1}

// execCounter serves one command and counts the exec requests that arrive.
func execCounter(t *testing.T) (registry.ServerEntry, *atomic.Int32) {
	t.Helper()
	var seen atomic.Int32
	return loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
		for req := range reqs {
			if req.Type == "exec" {
				seen.Add(1)
				_ = req.Reply(true, nil)
				sendExit(ch, 0)
				return
			}
			_ = req.Reply(false, nil)
		}
	}), &seen
}

// delayedProxy holds back everything the server sends for a while.
func delayedProxy(t *testing.T, entry registry.ServerEntry, delay time.Duration) registry.ServerEntry {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	target := net.JoinHostPort(entry.Host, strconv.Itoa(entry.Port))
	done := make(chan struct{})
	t.Cleanup(func() {
		_ = listener.Close()
		<-done
	})
	go func() {
		defer close(done)
		client, err := listener.Accept()
		if err != nil {
			return
		}
		defer client.Close()
		server, err := net.Dial("tcp4", target)
		if err != nil {
			return
		}
		defer server.Close()
		up := make(chan struct{})
		go func() {
			defer close(up)
			_, _ = io.Copy(server, client)
			_ = server.Close()
		}()
		time.Sleep(delay)
		_, _ = io.Copy(client, server)
		_ = client.Close()
		<-up
	}()
	entry.Port = listener.Addr().(*net.TCPAddr).Port
	return entry
}

// awaitLimit is bounded so that a missing start limit fails instead of hanging.
func awaitLimit(ctx context.Context) {
	select {
	case <-ctx.Done():
	case <-time.After(3 * time.Second):
	}
}

func TestDispatchOrder(t *testing.T) {
	entry, seen := execCounter(t)
	calls := 0
	result, err := testClient(t, config.Defaults()).ExecuteDispatch(t.Context(), entry, "fixture", nil, "", Dispatch{
		NotAfter: time.Now().Add(time.Minute),
		Before: func(context.Context, ReadDisk) error {
			calls++
			if seen.Load() != 0 {
				t.Error("the command was sent before the hook")
			}
			return nil
		},
	})
	if err != nil || result != (ExecResult{Phase: Exited}) || calls != 1 || seen.Load() != 1 {
		t.Fatalf("exec = %+v, %v; hook calls %d, exec requests %d", result, err, calls, seen.Load())
	}
}

func TestDelayedSetupNeverStarts(t *testing.T) {
	const window = 300 * time.Millisecond
	for _, tt := range []struct {
		name   string
		delay  time.Duration
		notAt  time.Duration
		before func(context.Context) error
		hook   bool
	}{
		{name: "expired_on_arrival", notAt: -time.Second},
		{name: "slow_handshake", delay: 3 * window, notAt: window},
		{name: "hook_waits_for_the_limit", notAt: window, hook: true, before: func(ctx context.Context) error {
			awaitLimit(ctx)
			return ctx.Err()
		}},
		// The hook succeeds, but too late.
		{name: "hook_ignores_the_limit", notAt: window, hook: true, before: func(context.Context) error {
			time.Sleep(2 * window)
			return nil
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			entry, seen := execCounter(t)
			if tt.delay > 0 {
				entry = delayedProxy(t, entry, tt.delay)
			}
			called := false
			d := Dispatch{NotAfter: time.Now().Add(tt.notAt), Before: func(ctx context.Context, _ ReadDisk) error {
				called = true
				if tt.before == nil {
					return nil
				}
				return tt.before(ctx)
			}}
			begin := time.Now()
			result, err := testClient(t, config.Defaults()).ExecuteDispatch(t.Context(), entry, "fixture", nil, "", d)
			elapsed := time.Since(begin)
			if !errors.Is(err, ErrStartExpired) || result != notStarted || called != tt.hook {
				t.Fatalf("exec = %+v, %v; hook called %v", result, err, called)
			}
			if tt.delay > 0 && elapsed >= tt.delay {
				t.Fatalf("setup was not cut at the limit, took %s", elapsed)
			}
			// Let a request that slipped through arrive.
			time.Sleep(50 * time.Millisecond)
			if n := seen.Load(); n != 0 {
				t.Fatalf("server received %d exec requests", n)
			}
		})
	}
}

func TestStartLimitEndsAtDispatch(t *testing.T) {
	// A command that has started outlives its start window.
	const window = 400 * time.Millisecond
	entry := loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
		if takeExec(t, reqs) {
			time.Sleep(2 * window)
			sendExit(ch, 3)
		}
	})
	result, err := testClient(t, config.Defaults()).ExecuteDispatch(t.Context(), entry, "fixture", nil, "",
		Dispatch{NotAfter: time.Now().Add(window)})
	if err != nil || result != (ExecResult{Phase: Exited, ExitCode: 3}) {
		t.Fatalf("exec = %+v, %v", result, err)
	}
}

func TestSetupDoesNotUseCommandTimeout(t *testing.T) {
	entry, _ := execCounter(t)
	timeout := 300
	result, err := testClient(t, config.Defaults()).ExecuteDispatch(t.Context(), entry, "fixture", &timeout, "",
		Dispatch{Before: func(context.Context, ReadDisk) error {
			time.Sleep(600 * time.Millisecond)
			return nil
		}})
	if err != nil || result != (ExecResult{Phase: Exited}) {
		t.Fatalf("exec = %+v, %v", result, err)
	}
}

func TestStartDecidesOnce(t *testing.T) {
	for range 200 {
		s, stop := newStart(t.Context(), Dispatch{NotAfter: time.Now().Add(50 * time.Microsecond)})
		time.Sleep(40 * time.Microsecond)
		err := s.dispatch()
		time.Sleep(100 * time.Microsecond)
		if canceled := s.ctx.Err() != nil; err == nil && canceled {
			t.Fatal("the timer closed a dispatched command")
		} else if err != nil && s.dispatched() {
			t.Fatal("an expired command counts as dispatched")
		}
		stop()
	}
}

func TestStoppedBeforeDispatch(t *testing.T) {
	refused := errors.New("refused by the hook")
	for _, name := range []string{"hook_error", "canceled_in_hook"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			entry, seen := execCounter(t)
			want := refused
			result, err := testClient(t, config.Defaults()).ExecuteDispatch(ctx, entry, "fixture", nil, "",
				Dispatch{Before: func(context.Context, ReadDisk) error {
					if name == "hook_error" {
						return refused
					}
					cancel()
					return nil
				}})
			if name != "hook_error" {
				want = context.Canceled
			}
			if !errors.Is(err, want) || result != notStarted {
				t.Fatalf("exec = %+v, %v; want %v", result, err, want)
			}
			time.Sleep(50 * time.Millisecond)
			if n := seen.Load(); n != 0 {
				t.Fatalf("server received %d exec requests", n)
			}
		})
	}
}

func TestHookErrorSurvivesExpiry(t *testing.T) {
	entry, _ := execCounter(t)
	unclear := errors.New("no answer from the approver")
	result, err := testClient(t, config.Defaults()).ExecuteDispatch(t.Context(), entry, "fixture", nil, "",
		Dispatch{NotAfter: time.Now().Add(300 * time.Millisecond), Before: func(ctx context.Context, _ ReadDisk) error {
			awaitLimit(ctx)
			return unclear
		}})
	if !errors.Is(err, unclear) || !errors.Is(err, ErrStartExpired) || result != notStarted {
		t.Fatalf("exec = %+v, %v", result, err)
	}
}

func TestExecReply(t *testing.T) {
	for _, tt := range []struct {
		name  string
		serve func(*ssh.ServerConn, ssh.Channel, *ssh.Request)
		want  ExecResult
		err   error
		text  string
	}{
		{"refused", func(_ *ssh.ServerConn, _ ssh.Channel, req *ssh.Request) {
			_ = req.Reply(false, nil)
		}, notStarted, ErrExecRefused, ""},
		{"reply_lost_with_connection", func(conn *ssh.ServerConn, _ ssh.Channel, _ *ssh.Request) {
			_ = conn.Close()
		}, ExecResult{Phase: OutcomeUnknown, ExitCode: -1, StdoutTruncated: true, StderrTruncated: true}, io.EOF, "exec reply lost"},
		{"channel_closed_without_reply", func(_ *ssh.ServerConn, ch ssh.Channel, _ *ssh.Request) {
			_ = ch.Close()
		}, ExecResult{Phase: OutcomeUnknown, ExitCode: -1, StdoutTruncated: true, StderrTruncated: true}, io.EOF, "exec reply lost"},
		{"exit_without_reply", func(conn *ssh.ServerConn, ch ssh.Channel, _ *ssh.Request) {
			sendExit(ch, 4)
			_ = conn.Close()
		}, ExecResult{Phase: Exited, ExitCode: 4, StdoutTruncated: true, StderrTruncated: true}, io.EOF, "exec reply lost"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			entry := loopbackServer(t, func(conn *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				req := <-reqs
				if req == nil || req.Type != "exec" {
					t.Error("expected an exec request")
					return
				}
				tt.serve(conn, ch, req)
			})
			result, err := testClient(t, config.Defaults()).Execute(t.Context(), entry, "fixture", nil, "")
			if !errors.Is(err, tt.err) || !strings.Contains(err.Error(), tt.text) || result != tt.want {
				t.Fatalf("exec = %+v, %v; want %+v, %v", result, err, tt.want, tt.err)
			}
		})
	}
}
