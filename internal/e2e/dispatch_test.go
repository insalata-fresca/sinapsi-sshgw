//go:build e2e && linux

package e2e

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
)

// The fixture shell appends one line and waits for release. Unlike a file
// mutation, this command has no parent probe ahead of the audited connection.
const delayed = "systemctl restart delayed.service"

func holdCommand(t *testing.T) {
	t.Helper()
	const hold = targetDir + "hold-command"
	writeFile(t, hold, nil, 0o644, 0)
	t.Cleanup(func() { must(t, os.Remove(hold)) })
}

func awaitLine(t *testing.T, want string) {
	t.Helper()
	waitFor(t, "target append", func() error {
		if file(t, lines) != want {
			return errors.New("missing or duplicate append")
		}
		return nil
	})
}

// Use the actual client connection for cancellation. The gateway cannot
// return an MCP response to a client that has left.
func cancellable(t *testing.T, c gatewayClient, args object) func() {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	req := toolRequest(t, c, "execute-command", args).WithContext(ctx)
	done := make(chan error, 1)
	go func() { done <- exchange(c, req, new(object)) }()
	return func() {
		t.Helper()
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("request ended before cancellation: %v", err)
		}
	}
}

func relayListener(t *testing.T) *net.TCPListener {
	t.Helper()
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2224})
	must(t, err)
	t.Cleanup(func() { listener.Close() })
	must(t, listener.SetDeadline(time.Now().Add(10*time.Second)))
	return listener
}

// Leave the server greeting pending. Check the client's identification so
// that a TCP connection alone cannot satisfy the handshake test.
func stallHandshake(t *testing.T, listener *net.TCPListener) {
	t.Helper()
	conn, err := listener.Accept()
	must(t, err)
	t.Cleanup(func() { conn.Close() })
	must(t, conn.SetReadDeadline(time.Now().Add(5*time.Second)))
	version, err := bufio.NewReader(conn).ReadString('\n')
	must(t, err)
	if !strings.HasPrefix(version, "SSH-2.0-") {
		t.Fatal("missing SSH identification")
	}
}

func testCuts(t *testing.T, c gatewayClient, a *testApprover, js nats.JetStreamContext) {
	t.Run("13_after_exec", func(t *testing.T) {
		id := approveOn(t, c, a, relay, delayed)
		before, uses, start := file(t, lines), a.uses.Load(), nextAuditSequence(t, js)
		holdCommand(t)
		listener := relayListener(t)
		req := toolRequest(t, c, "execute-command", stepArgs(relay, id, 0, delayed))
		var out execution
		done := make(chan error, 1)
		go func() { done <- readTool(c, req, &out, true) }()
		client, err := listener.Accept()
		must(t, err)
		defer client.Close()
		target, err := net.DialTimeout("tcp4", "127.0.0.1:2222", time.Second)
		must(t, err)
		defer target.Close()
		go io.Copy(client, target)
		go io.Copy(target, client)
		awaitLine(t, before+"delayed\n")
		must(t, client.Close())
		must(t, <-done)
		if out.OK || out.Outcome != "unknown_remote_outcome" || out.ExitCode != nil || out.AuditUnconfirmed || out.ResultUnconfirmed || a.uses.Load() != uses+1 {
			t.Fatalf("cut after exec: %+v", out)
		}
		auditPair(t, js, start, relay, out.Outcome)
		assertFile(t, lines, before+"delayed\n")
		// A retry would have queued another connection even if it never got a greeting.
		must(t, listener.SetDeadline(time.Now().Add(100*time.Millisecond)))
		if extra, err := listener.Accept(); !errors.Is(err, os.ErrDeadlineExceeded) {
			if extra != nil {
				extra.Close()
			}
			t.Fatalf("unexpected retry after a lost connection: %v", err)
		}
	})
	t.Run("13_after_status", func(t *testing.T) {
		before, start := file(t, serviceLog), nextAuditSequence(t, js)
		peer := startPeer(t, "after-status")
		var out execution
		callResult(t, c, "execute-command", object{"server": scripted, "cmdString": serviceCommand}, &out, true)
		must(t, <-peer)
		assertFile(t, serviceLog, before+"after-status\n")
		auditPair(t, js, start, scripted, "exited")
		if out.OK || out.Outcome != "exited" || out.ExitCode == nil || *out.ExitCode != 37 || !out.Truncated || out.AuditUnconfirmed || auditRecord(t, js, start+1)["exit_code"] != float64(37) {
			t.Fatalf("cut after status: %+v", out)
		}
	})
}

func testStartLimits(t *testing.T, c gatewayClient, a *testApprover, js nats.JetStreamContext) {
	for _, name := range []string{"07_delayed_handshake", "10_cancel_before_use"} {
		t.Run(name, func(t *testing.T) {
			id := approveOn(t, c, a, relay, delayed)
			before, uses, start := file(t, lines), a.uses.Load(), nextAuditSequence(t, js)
			listener := relayListener(t)
			args := stepArgs(relay, id, 0, delayed)
			// Withhold the greeting after the client reaches the SSH handshake.
			if name == "10_cancel_before_use" {
				cancel := cancellable(t, c, args)
				stallHandshake(t, listener)
				cancel()
				waitFor(t, "cancellation record", func() error {
					if nextAuditSequence(t, js) < start+2 {
						return errors.New("no completion")
					}
					return nil
				})
			} else {
				var out execution
				call(t, c, "execute-command", args, &out)
				stallHandshake(t, listener)
				if out.OK || out.Outcome != "not_started" || out.ApprovalState != "unspent" || out.Error != "command start window expired" {
					t.Fatalf("late handshake: %+v", out)
				}
			}
			auditPair(t, js, start, relay, "not_started")
			end := auditRecord(t, js, start+1)
			if end["approval_state"] != "unspent" || a.uses.Load() != uses {
				t.Fatal("claim before handshake")
			}
			if name == "10_cancel_before_use" && end["reason"] != "request canceled before the command started" {
				t.Fatalf("reason: %v", end["reason"])
			}
			assertFile(t, lines, before)
		})
	}
	t.Run("11_window_after_use", func(t *testing.T) {
		id := approve(t, c, a, delayed)
		before, uses, start := file(t, lines), a.uses.Load(), nextAuditSequence(t, js)
		// Deliver a complete receipt just inside the two-second window. The
		// contract permits extra response fields. Decoding them crosses the
		// deadline after HTTP has succeeded, unlike a lost receipt (case 16).
		var extra strings.Builder
		for i := 0; i < 48000; i++ {
			fmt.Fprintf(&extra, ",\"%d\":0", i)
		}
		deadline := time.Now().Add(2 * time.Second)
		a.intercept(t, approver.UsePath, func(w http.ResponseWriter, r *http.Request) {
			reply := httptest.NewRecorder()
			a.StandIn.ServeHTTP(reply, r)
			body := strings.TrimSuffix(strings.TrimSpace(reply.Body.String()), "}") + extra.String()
			w.WriteHeader(reply.Code)
			_, _ = io.WriteString(w, body)
			w.(http.Flusher).Flush()
			time.Sleep(time.Until(deadline.Add(-15 * time.Millisecond)))
			_, _ = io.WriteString(w, "}")
		})
		out := step(t, c, id, 0, delayed)
		if out.OK || out.Outcome != "not_started" || out.ApprovalState != "spent" || out.Error != "command start window expired" || a.uses.Load() != uses+1 || out.ResultUnconfirmed {
			t.Fatalf("window after Use: %+v", out)
		}
		auditPair(t, js, start, targetName, "not_started")
		if auditRecord(t, js, start+1)["approval_state"] != "spent" {
			t.Fatal("missing spent state")
		}
		assertFile(t, lines, before)
	})
	for _, name := range []string{"12_cancel_after_exec", "14_command_timeout"} {
		t.Run(name, func(t *testing.T) {
			holdCommand(t)
			id := approve(t, c, a, delayed)
			before, start := file(t, lines), nextAuditSequence(t, js)
			finished := a.watchFinish(t)
			args := stepArgs(targetName, id, 0, delayed)
			if name == "12_cancel_after_exec" {
				cancel := cancellable(t, c, args)
				awaitLine(t, before+"delayed\n")
				cancel()
			} else {
				args["timeout"] = 1000
				var out execution
				callResult(t, c, "execute-command", args, &out, true)
				if out.OK || out.Outcome != "unknown_remote_outcome" || out.ExitCode != nil || out.ResultUnconfirmed || out.AuditUnconfirmed {
					t.Fatalf("timeout: %+v", out)
				}
			}
			select {
			case f := <-finished:
				auditPair(t, js, start, targetName, "unknown_remote_outcome")
				if f.ApprovalID != id || f.Outcome != approver.Unknown || f.EventID != auditRecord(t, js, start+1)["id"] {
					t.Fatal("approver did not confirm unknown outcome for this write")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("no confirmed Finish after exec")
			}
			assertFile(t, lines, before+"delayed\n")
		})
	}
}
