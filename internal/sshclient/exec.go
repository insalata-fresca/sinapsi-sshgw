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

// ExecResult carries the captured command output. After ErrOutputLimitExceeded,
// the command result is incomplete and ExitCode does not describe how the remote
// command ended. Both streams are considered incomplete unless their own EOF
// was reached before the abort, as indicated by their truncation flags.
//
// A command retains at most two streams of CommandMaxOutputBytes each, 16 MiB
// by default and 128 MiB at the hard limit. During growth, each new allocation
// can briefly coexist with its old buffer, giving up to four caps of live
// capture buffers plus allocator rounding, copy buffers and SSH flow-control
// windows.
type ExecResult struct {
	// ExitCode is -1 after an output-limit abort or a signal without an exit-status.
	ExitCode        int
	ExitSignal      string
	Stdout          string
	Stderr          string
	StdoutTruncated bool
	StderrTruncated bool
}

func (c *Client) execute(ctx context.Context, entry registry.ServerEntry, command string, timeoutMs *int) (ExecResult, error) {
	timeout := c.opts.CommandTimeoutMs
	if timeoutMs != nil {
		timeout = min(max(*timeoutMs, 1), config.MaxCommandTimeoutMs)
	}
	return withSSH(ctx, c, entry, timeout, func(client *ssh.Client) (ExecResult, error) {
		return runCommand(client, command, c.opts.CommandMaxOutputBytes)
	})
}

func runCommand(client *ssh.Client, command string, limit int) (ExecResult, error) {
	// Read the exit requests directly. ssh.Session.Wait synthesizes a numeric
	// exit status for a signal-only exit, losing whether the peer sent a code.
	channel, requests, err := client.OpenChannel("session", nil)
	if err != nil {
		return ExecResult{}, err
	}
	defer channel.Close()
	ok, err := channel.SendRequest("exec", true, ssh.Marshal(struct{ Command string }{command}))
	if err != nil {
		return ExecResult{}, err
	}
	if !ok {
		return ExecResult{}, errors.New("SSH server refused exec")
	}
	if err := channel.CloseWrite(); err != nil && !errors.Is(err, io.EOF) {
		return ExecResult{}, err
	}

	// Closing this call's connection wakes both readers without waiting for
	// the peer to acknowledge an SSH channel close.
	var overflow atomic.Bool
	abort := sync.OnceFunc(func() {
		overflow.Store(true)
		_ = client.Close()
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
	exit, err := readExit(requests)
	var missing *ssh.ExitMissingError
	if err != nil && !errors.As(err, &missing) {
		_ = client.Close()
	}
	readers.Wait()

	if overflow.Load() {
		return ExecResult{
			ExitCode: -1, Stdout: stdout.text(), Stderr: stderr.text(),
			StdoutTruncated: !stdout.eof, StderrTruncated: !stderr.eof,
		}, ErrOutputLimitExceeded
	}
	if err := errors.Join(err, stdout.err, stderr.err); err != nil {
		return ExecResult{}, err
	}
	// Both a channel close and a transport loss end the request and data
	// streams. Any global reply proves the peer is still on the connection.
	if _, _, err := client.SendRequest("keepalive@openssh.com", true, nil); err != nil {
		return ExecResult{}, fmt.Errorf("SSH connection lost after command exit: %w", err)
	}
	exit.Stdout, exit.Stderr = stdout.text(), stderr.text()
	return exit, nil
}

func readExit(requests <-chan *ssh.Request) (ExecResult, error) {
	result := ExecResult{ExitCode: -1}
	haveStatus := false
	for request := range requests {
		switch request.Type {
		case "exit-status":
			var payload struct{ Status uint32 }
			if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
				return ExecResult{}, fmt.Errorf("decode SSH exit status: %w", err)
			}
			result.ExitCode = int(int32(payload.Status))
			haveStatus = true
		case "exit-signal":
			var payload struct {
				Signal       string
				CoreDumped   bool
				ErrorMessage string
				Language     string
			}
			if err := ssh.Unmarshal(request.Payload, &payload); err != nil {
				return ExecResult{}, fmt.Errorf("decode SSH exit signal: %w", err)
			}
			result.ExitSignal = payload.Signal
		}
		if request.WantReply {
			_ = request.Reply(false, nil)
		}
	}
	if !haveStatus && result.ExitSignal == "" {
		return ExecResult{}, &ssh.ExitMissingError{}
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
