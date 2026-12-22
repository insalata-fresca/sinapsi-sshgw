//go:build stage1oracle

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"syscall"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1"
)

const (
	maxSamples  = 10
	maxFailures = 50 // process failures per suite before it is abandoned
)

// Suite is the score of one evaluation suite.
type Suite struct {
	Name           string   `json:"name"`
	Cases          int      `json:"cases"`
	Passed         int      `json:"passed"`
	Mismatches     int      `json:"mismatches"`
	Crashes        int      `json:"crashes"`
	EOFs           int      `json:"eof"`
	Timeouts       int      `json:"timeouts"`
	ProtocolErrors int      `json:"protocolErrors"`
	NotRun         int      `json:"notRun"`
	OracleErrors   int      `json:"oracleErrors"`
	Looser         int      `json:"looserThanCSharpFloor"`
	Seconds        float64  `json:"seconds"`
	ByOpcode       tallies  `json:"mismatchesByOpcode,omitempty"`
	Notes          []string `json:"notes,omitempty"`
	Samples        []string `json:"samples,omitempty"`
}

type tallies map[string]int

// Clean reports whether every case ran and passed.
func (s *Suite) Clean() bool {
	return s.Cases > 0 && s.Passed == s.Cases && s.Mismatches+s.Crashes+s.EOFs+s.Timeouts+
		s.ProtocolErrors+s.NotRun+s.OracleErrors+s.Looser == 0
}

func (s *Suite) sample(format string, args ...any) {
	if len(s.Samples) < maxSamples {
		s.Samples = append(s.Samples, fmt.Sprintf(format, args...))
	}
}

type candidate struct {
	argv          []string
	frameTimeout  time.Duration
	deadline      context.Context
	cmd           *exec.Cmd
	in            io.WriteCloser
	out           io.ReadCloser
	stderr        *tail
	processErrors int
}

// tail keeps the last bytes of stderr for crash reports.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if len(t.b) > 400 {
		t.b = t.b[len(t.b)-400:]
	}
	return len(p), nil
}

func (c *candidate) start() error {
	cmd := exec.Command(c.argv[0], c.argv[1:]...)
	c.stderr = &tail{}
	cmd.Stderr = c.stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	c.cmd, c.in, c.out = cmd, in, out
	return nil
}

// stop kills the process group and returns a description of the exit.
func (c *candidate) stop() string {
	if c.cmd == nil {
		return ""
	}
	// Give a process that is already dying the chance to report its own status.
	done := make(chan error, 1)
	c.in.Close()
	go func() {
		_, _ = io.Copy(io.Discard, c.out)
		done <- c.cmd.Wait()
	}()
	var err error
	select {
	case err = <-done:
	case <-time.After(time.Second):
		_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
		err = <-done
	}
	c.cmd = nil
	if err == nil {
		return "exit 0"
	}
	return err.Error()
}

var (
	errTimeout = errors.New("timeout")
	errFraming = errors.New("response length out of range")
)

type reply struct {
	body []byte
	err  error
}

// exchange sends one frame and reads one response. A failure kills the process.
func (c *candidate) exchange(body []byte) ([]byte, error) {
	if c.cmd == nil {
		if err := c.start(); err != nil {
			return nil, err
		}
	}
	ch := make(chan reply, 1)
	in, out := c.in, c.out
	go func() {
		// A write error is not final: the response, or its absence, decides.
		go func() { _, _ = in.Write(stage1.Frame(body)) }()
		var header [4]byte
		if _, err := io.ReadFull(out, header[:]); err != nil {
			ch <- reply{err: err}
			return
		}
		n := binary.BigEndian.Uint32(header[:])
		if n == 0 || n > stage1.MaxFrame {
			ch <- reply{err: errFraming}
			return
		}
		b := make([]byte, n)
		_, err := io.ReadFull(out, b)
		ch <- reply{b, err}
	}()
	timer := time.NewTimer(c.frameTimeout)
	defer timer.Stop()
	select {
	case r := <-ch:
		return r.body, r.err
	case <-timer.C:
	case <-c.deadline.Done():
	}
	_ = syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
	<-ch
	return nil, errTimeout
}

// check judges one response. It returns "" to accept it, or the reason.
type check func(response []byte) string

// Case is one request with its judge.
type Case struct {
	Name    string
	Request []byte
	Check   check
}

// exact accepts only the given response bytes.
func exact(want []byte) check {
	return func(got []byte) string {
		if bytes.Equal(got, want) {
			return ""
		}
		return "want " + short(want) + " got " + short(got)
	}
}

func short(b []byte) string {
	if len(b) > 64 {
		return hex.EncodeToString(b[:64]) + fmt.Sprintf("...(%d bytes)", len(b))
	}
	return hex.EncodeToString(b)
}

// run feeds one case to the candidate and scores it.
func (c *candidate) run(s *Suite, k Case) {
	s.Cases++
	if c.processErrors >= maxFailures || c.deadline.Err() != nil {
		s.NotRun++
		return
	}
	got, err := c.exchange(k.Request)
	if err == nil {
		if why := k.Check(got); why != "" {
			s.Mismatches++
			if len(k.Request) > 0 {
				s.ByOpcode[fmt.Sprintf("0x%02x", k.Request[0])]++
			}
			s.sample("%s: request %s: %s", k.Name, short(k.Request), why)
			return
		}
		s.Passed++
		return
	}
	c.processErrors++
	exit := c.stop()
	stderr := string(c.stderr.b)
	switch {
	case errors.Is(err, errTimeout):
		s.Timeouts++
	case errors.Is(err, errFraming):
		s.ProtocolErrors++
	case exit != "exit 0":
		s.Crashes++
	default:
		s.EOFs++
	}
	s.sample("%s: request %s: %v (%s) %s", k.Name, short(k.Request), err, exit, stderr)
}

// finish closes stdin and requires a silent exit 0 (spec W2 and W4).
func (c *candidate) finish(s *Suite) {
	if c.cmd == nil {
		return
	}
	cmd, out := c.cmd, c.out
	c.in.Close()
	ch := make(chan reply, 1)
	go func() {
		extra, _ := io.ReadAll(io.LimitReader(out, 1024))
		_, _ = io.Copy(io.Discard, out)
		ch <- reply{extra, cmd.Wait()}
	}()
	s.Cases++
	select {
	case r := <-ch:
		switch {
		case len(r.body) > 0:
			s.ProtocolErrors++
			s.sample("unsolicited output after the last response: %s", short(r.body))
		case r.err != nil:
			s.Crashes++
			s.sample("exit at end of input: %v %s", r.err, c.stderr.b)
		default:
			s.Passed++
		}
	case <-time.After(c.frameTimeout):
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		<-ch
		s.Timeouts++
		s.sample("no exit after end of input")
	}
	c.cmd = nil
}

// oracle runs the reference core in process.
func oracle(s *Suite, request []byte) (response []byte, ok bool) {
	defer func() {
		if p := recover(); p != nil {
			s.OracleErrors++
			s.sample("reference panic on %s: %v", short(request), p)
			ok = false
		}
	}()
	return stage1.Core(request), true
}

// differential scores the candidate against the reference on one request.
func (c *candidate) differential(s *Suite, name string, request []byte) {
	if want, ok := oracle(s, request); ok {
		c.run(s, Case{name, request, exact(want)})
	}
}

// framingCases are process-level checks of spec obligations W1 to W4.
func (c *candidate) framingCases(s *Suite) {
	unknown := []byte{0xEE}
	lexA := stage1.LexRequest("a")
	wantUnknown, wantLex := stage1.Frame(stage1.Core(unknown)), stage1.Frame(stage1.Core(lexA))
	join := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }
	maxBody := make([]byte, stage1.MaxFrame)
	maxBody[0] = 0xEE
	for _, k := range []struct {
		name  string
		input []byte
		out   []byte
		exit  int
	}{
		{"empty input", nil, nil, 0},
		{"pipelined frames", join(stage1.Frame(lexA), stage1.Frame(unknown), stage1.Frame(lexA)), join(wantLex, wantUnknown, wantLex), 0},
		{"largest frame", stage1.Frame(maxBody), wantUnknown, 0},
		{"length zero", []byte{0, 0, 0, 0}, nil, 2},
		{"length above cap", []byte{0, 1, 0, 1, 0xEE}, nil, 2},
		{"length huge", []byte{0xFF, 0xFF, 0xFF, 0xFF}, nil, 2},
		{"truncated header", []byte{0, 0}, nil, 2},
		{"truncated body", []byte{0, 0, 0, 5, 2}, nil, 2},
		{"error after good frame", join(stage1.Frame(lexA), []byte{0, 0, 0, 9, 2}), wantLex, 2},
		{"zero length after good frame", join(stage1.Frame(lexA), []byte{0, 0, 0, 0}, stage1.Frame(lexA)), wantLex, 2},
	} {
		s.Cases++
		ctx, cancel := context.WithTimeout(c.deadline, c.frameTimeout)
		cmd := exec.CommandContext(ctx, c.argv[0], c.argv[1:]...)
		cmd.Stdin = bytes.NewReader(k.input)
		var errOut tail
		var full bytes.Buffer
		cmd.Stdout, cmd.Stderr, cmd.WaitDelay = &limited{&full, 1 << 20}, &errOut, time.Second
		err := cmd.Run()
		timedOut := ctx.Err() != nil
		cancel()
		code := -1
		if cmd.ProcessState != nil {
			code = cmd.ProcessState.ExitCode()
		}
		switch {
		case timedOut:
			s.Timeouts++
			s.sample("framing %s: timeout", k.name)
		case code < 0:
			s.Crashes++
			s.sample("framing %s: %v %s", k.name, err, errOut.b)
		case code != k.exit || !bytes.Equal(full.Bytes(), k.out):
			s.Mismatches++
			s.ByOpcode["framing"]++
			s.sample("framing %s: want exit %d output %s, got exit %d output %s %s",
				k.name, k.exit, short(k.out), code, short(full.Bytes()), errOut.b)
		default:
			s.Passed++
		}
	}
}

// limited discards output beyond n bytes so a runaway candidate stays bounded.
type limited struct {
	w io.Writer
	n int
}

func (l *limited) Write(p []byte) (int, error) {
	keep := min(len(p), l.n)
	l.n -= keep
	if _, err := l.w.Write(p[:keep]); err != nil {
		return 0, err
	}
	return len(p), nil
}
