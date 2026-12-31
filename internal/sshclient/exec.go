package sshclient

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"golang.org/x/crypto/ssh"
)

var ErrOutputLimitExceeded = errors.New("SSH command output limit exceeded")

// ErrExecRefused means the server answered the exec request with a refusal.
var ErrExecRefused = errors.New("SSH server refused exec")

// Phase says how far a command got. The zero value is the cautious answer.
type Phase uint8

const (
	// OutcomeUnknown means the exec request may have reached the server and
	// no exit was received. The command must not be repeated blindly.
	OutcomeUnknown Phase = iota
	// NotStarted means the exec request was never sent or explicitly refused.
	NotStarted
	// Exited means the server reported an exit status or an exit signal.
	Exited
)

// ExecResult carries what is known about a command, also next to an error.
// After an error a Phase of Exited still describes how the command ended, but
// its output may be incomplete. Both streams are then marked truncated. After
// ErrOutputLimitExceeded a stream is only complete if its own EOF was reached
// before the abort.
//
// A command retains at most two streams of CommandMaxOutputBytes each, 16 MiB
// by default and 128 MiB at the hard limit. During growth, each new allocation
// can briefly coexist with its old buffer, giving up to four caps of live
// capture buffers plus allocator rounding, copy buffers and SSH flow-control
// windows.
type ExecResult struct {
	Phase Phase
	// ExitCode is -1 unless an exit status was received. A signal alone has none.
	ExitCode   int
	ExitSignal string
	// A real exit-status of 0xffffffff also decodes to -1.
	SignalOnly      bool
	Stdout          string
	Stderr          string
	StdoutTruncated bool
	StderrTruncated bool
}

func (c *Client) execute(ctx context.Context, entry registry.ServerEntry, command string, timeoutMs *int, d Dispatch) (ExecResult, error) {
	timeout := c.opts.CommandTimeoutMs
	if timeoutMs != nil {
		timeout = min(max(*timeoutMs, 1), config.MaxCommandTimeoutMs)
	}
	s, stop := newStart(ctx, d)
	defer stop()
	if err := s.check(); err != nil {
		return ExecResult{Phase: NotStarted, ExitCode: -1}, err
	}
	// Opening the channel is still setup. The command's timeout starts at dispatch.
	result, err := withSSH(s.ctx, c, entry, c.opts.ConnectTimeoutMs, func(conn *connection) (ExecResult, error) {
		result, err := runCommand(conn, command, c.opts.CommandMaxOutputBytes, timeout, s)
		if d.After != nil && s.dispatched() && result.Phase != NotStarted {
			// Preserve the mutation's deadline before applying the read budget.
			err = deadlineError(s.ctx, conn.deadline, err)
			d.After(diskReader(s.ctx, conn, c.opts.CommandMaxOutputBytes))
		}
		return result, err
	})
	if !s.dispatched() {
		return ExecResult{Phase: NotStarted, ExitCode: -1}, s.explain(err)
	}
	return result, err
}

func runCommand(conn *connection, command string, limit, timeoutMs int, s *start) (ExecResult, error) {
	// Read the exit requests directly. ssh.Session.Wait synthesizes a numeric
	// exit status for a signal-only exit, losing whether the peer sent a code.
	channel, requests, err := conn.OpenChannel("session", nil)
	if err != nil {
		return ExecResult{}, err
	}
	defer channel.Close()
	if err := s.before(conn, diskReader(s.ctx, conn, limit)); err != nil {
		return ExecResult{}, err
	}
	if err := conn.setDeadline(deadlineFor(s.ctx, timeoutMs)); err != nil {
		return ExecResult{}, err
	}
	if err := s.dispatch(); err != nil {
		return ExecResult{}, err
	}
	return sendCommand(conn, channel, requests, command, limit)
}

func sendCommand(conn *connection, channel ssh.Channel, requests <-chan *ssh.Request, command string, limit int) (ExecResult, error) {
	// Point of no return. Only an explicit refusal proves the command did not
	// run: after any error the server may still have received the request.
	ok, sendErr := channel.SendRequest("exec", true, ssh.Marshal(struct{ Command string }{command}))
	if sendErr == nil && !ok {
		return ExecResult{Phase: NotStarted, ExitCode: -1}, ErrExecRefused
	}
	if sendErr != nil {
		// Still collect what arrived before the reply was lost.
		sendErr = fmt.Errorf("SSH exec reply lost: %w", sendErr)
		_ = conn.Close()
	} else if err := channel.CloseWrite(); err != nil && !errors.Is(err, io.EOF) {
		// The exit may already be here. The deadline bounds the wait for it.
		sendErr = err
	}

	// Closing this call's connection wakes both readers without waiting for
	// the peer to acknowledge an SSH channel close.
	var overflow atomic.Bool
	abort := sync.OnceFunc(func() {
		overflow.Store(true)
		_ = conn.Close()
	})
	stdout := cappedOutput{limit: limit, abort: abort}
	stderr := cappedOutput{limit: limit, abort: abort}
	var readers sync.WaitGroup
	readers.Add(2)
	go func() {
		defer readers.Done()
		stdout.capture(channel, &overflow)
	}()
	go func() {
		defer readers.Done()
		stderr.capture(channel.Stderr(), &overflow)
	}()
	result, err := readExit(requests)
	var missing *ssh.ExitMissingError
	if err != nil && !errors.As(err, &missing) {
		_ = conn.Close()
	}
	readers.Wait()

	result.Stdout, result.Stderr = stdout.text(), stderr.text()
	if overflow.Load() {
		result.StdoutTruncated, result.StderrTruncated = !stdout.eof, !stderr.eof
		return result, ErrOutputLimitExceeded
	}
	err = errors.Join(sendErr, err, stdout.err, stderr.err)
	if err == nil {
		// Both a channel close and a transport loss end the request and data
		// streams. Any global reply proves the peer is still on the connection.
		if _, _, lost := conn.SendRequest("keepalive@openssh.com", true, nil); lost != nil {
			err = fmt.Errorf("SSH connection lost after command exit: %w", lost)
		}
	}
	if err != nil {
		result.StdoutTruncated, result.StderrTruncated = true, true
	}
	return result, err
}

// readExit returns the exit received so far, also next to an error.
func readExit(requests <-chan *ssh.Request) (ExecResult, error) {
	result := ExecResult{ExitCode: -1}
	var statusReceived bool
	for request := range requests {
		switch request.Type {
		case "exit-status":
			var payload struct{ Status uint32 }
			if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
				return result, fmt.Errorf("decode SSH exit status: %w", err)
			}
			result.ExitCode, result.Phase = int(int32(payload.Status)), Exited
			statusReceived, result.SignalOnly = true, false
		case "exit-signal":
			var payload struct {
				Signal       string
				CoreDumped   bool
				ErrorMessage string
				Language     string
			}
			if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
				return result, fmt.Errorf("decode SSH exit signal: %w", err)
			}
			if payload.Signal != "" {
				result.ExitSignal, result.Phase = payload.Signal, Exited
				result.SignalOnly = !statusReceived
			}
		}
		if request.WantReply {
			_ = request.Reply(false, nil)
		}
	}
	if result.Phase != Exited {
		return result, &ssh.ExitMissingError{}
	}
	return result, nil
}

// Each stream is written by a single goroutine. Its Builder transfers the
// captured text to the result without converting a byte slice to a string.
type cappedOutput struct {
	data  *strings.Builder
	limit int
	abort func()
	eof   bool
	err   error
}

func (o *cappedOutput) text() string {
	if o.data == nil {
		return ""
	}
	return o.data.String()
}

func (o *cappedOutput) capture(reader io.Reader, overflow *atomic.Bool) {
	var chunk [32 * 1024]byte
	for !overflow.Load() {
		n, err := reader.Read(chunk[:])
		if n > 0 {
			if _, o.err = o.Write(chunk[:n]); o.err != nil {
				return
			}
		}
		if err != nil {
			// SSH readers also return EOF when the connection is closed by
			// the overflow handler. Only record EOF observed before that abort.
			if err == io.EOF {
				o.eof = !overflow.Load()
			} else {
				o.err = err
			}
			return
		}
	}
}

func (o *cappedOutput) Write(p []byte) (int, error) {
	if o.data == nil {
		o.data = new(strings.Builder)
	}
	n := min(len(p), o.limit-o.data.Len())
	need := o.data.Len() + n
	if need > o.data.Cap() {
		// Grow a fresh builder to bound the requested allocation. Growing a
		// populated Builder can allocate more than the requested total.
		next := new(strings.Builder)
		next.Grow(min(o.limit, max(need, 2*o.data.Cap())))
		next.WriteString(o.data.String())
		o.data = next
	}
	o.data.Write(p[:n])
	if n < len(p) {
		o.abort()
		return n, io.ErrShortWrite
	}
	return n, nil
}
