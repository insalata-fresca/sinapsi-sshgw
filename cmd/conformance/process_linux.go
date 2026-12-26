//go:build linux

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

type executable struct {
	file *os.File
	sum  string
}

func openCore(name, pin string) (*executable, error) {
	f, err := os.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.New("cannot open core")
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("expected an executable regular file")
	}
	if unix.Access(fmt.Sprintf("/proc/self/fd/%d", f.Fd()), unix.X_OK) != nil {
		return nil, errors.New("missing executable permission")
	}
	// Match the gateway's pin and launch contract. Hash the sealed image
	// so a later in-place write cannot change what any session executes.
	fd, err := unix.MemfdCreate("decision-core", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, errors.New("cannot create executable image")
	}
	image := os.NewFile(uintptr(fd), "decision-core")
	ok := false
	defer func() {
		if !ok {
			image.Close()
		}
	}()
	if n, err := io.Copy(image, io.NewSectionReader(f, 0, info.Size())); err != nil || n != info.Size() {
		return nil, errors.New("cannot copy executable")
	}
	if _, err = unix.FcntlInt(image.Fd(), unix.F_ADD_SEALS, unix.F_SEAL_WRITE|unix.F_SEAL_GROW|unix.F_SEAL_SHRINK|unix.F_SEAL_SEAL); err != nil {
		return nil, errors.New("cannot seal executable")
	}
	var magic [4]byte
	image.ReadAt(magic[:], 0)
	if string(magic[:2]) == "#!" {
		return nil, errors.New("script rejected: supply a native executable")
	}
	if string(magic[:]) != "\x7fELF" {
		return nil, errors.New("expected a native ELF executable")
	}
	h := sha256.New()
	if _, err := io.Copy(h, io.NewSectionReader(image, 0, info.Size())); err != nil {
		return nil, errors.New("cannot hash core")
	}
	sum := fmt.Sprintf("%x", h.Sum(nil))
	if pin != "" && !strings.EqualFold(pin, sum) {
		return nil, errors.New("SHA-256 mismatch")
	}
	ok = true
	return &executable{image, sum}, nil
}

// The command owns one candidate at a time. Adopt orphaned descendants,
// including those that move out of the process group.
func adopt() error {
	const setChildSubreaper = 36
	_, _, errno := syscall.Syscall6(syscall.SYS_PRCTL, setChildSubreaper, 1, 0, 0, 0, 0)
	if errno != 0 {
		return errors.New("cannot supervise descendants")
	}
	return nil
}

type process struct {
	cmd     *exec.Cmd
	in, out *os.File
	limit   time.Duration // for one answer
	done    chan struct{}
	sent    []byte // everything written to the program, if keep is set
	keep    bool
}

func (x *executable) start(limit time.Duration) (*process, error) {
	cmd := exec.Command("/proc/self/fd/3")
	cmd.ExtraFiles = []*os.File{x.file}
	cmd.Dir = "/"
	cmd.Env = []string{}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	r, in, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out, w, err := os.Pipe()
	if err != nil {
		in.Close()
		return nil, err
	}
	defer w.Close()
	cmd.Stdin, cmd.Stdout = r, w
	if err := cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, err
	}
	return &process{cmd: cmd, in: in, out: out, limit: limit}, nil
}

func (c *process) deadline() time.Time {
	return time.Now().Add(c.limit)
}

func frame(body []byte) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...)
}

func readBody(r io.Reader) ([]byte, error) {
	var h [4]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(h[:])
	if n == 0 || n > maxFrame {
		return nil, errors.New("bad frame length")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
}

func (c *process) exchange(body []byte, split bool) ([]byte, error) {
	if err := c.write(frame(body), split); err != nil {
		return nil, err
	}
	return readBody(c.out)
}

func (c *process) write(b []byte, split bool) error {
	d := c.deadline()
	if err := c.in.SetWriteDeadline(d); err != nil {
		return err
	}
	if err := c.out.SetReadDeadline(d); err != nil {
		return err
	}
	if c.keep {
		c.sent = append(c.sent, b...)
	}
	for len(b) > 0 {
		chunk := b
		if split {
			chunk = b[:1]
		}
		if _, err := c.in.Write(chunk); err != nil {
			return err
		}
		b = b[len(chunk):]
		if split && len(b) > 0 {
			// Give a reader that assumes a full header or payload a chance to run.
			time.Sleep(time.Millisecond)
		}
	}
	return nil
}

// Observe stdout while there is no pending question. A single byte fails.
func (c *process) quiet(duration time.Duration) bool {
	d := time.Now().Add(duration)
	if c.out.SetReadDeadline(d) != nil {
		return false
	}
	var b [1]byte
	n, err := c.out.Read(b[:])
	return n == 0 && errors.Is(err, os.ErrDeadlineExceeded)
}

// finish expects the end of the program: no more output and this exit code.
func (c *process) finish(code int, closeInput bool) error {
	d := c.deadline()
	if c.out.SetReadDeadline(d) != nil {
		return errors.New("cannot read from the program")
	}
	if closeInput {
		c.in.Close()
	}
	var b [1]byte
	if n, err := c.out.Read(b[:]); n != 0 {
		return errors.New("output without a question")
	} else if err != io.EOF {
		return errors.New("the program doesn't end")
	}
	if !c.wait(d) {
		return errors.New("the program closed its output and doesn't end")
	}
	if got := c.cmd.ProcessState.ExitCode(); got != code {
		return fmt.Errorf("exit code %d", got)
	}
	return nil
}

func (c *process) wait(d time.Time) bool {
	if c.done == nil {
		c.done = make(chan struct{})
		go func() { c.cmd.Wait(); close(c.done) }()
	}
	select {
	case <-c.done:
		return true
	case <-time.After(time.Until(d)):
		return false
	}
}

// stop ends the process and everything that it has started. When the program had already
// ended by itself, a process that is still there is an error of the program.
func (c *process) stop() error {
	ended := false
	if c.done != nil {
		select {
		case <-c.done:
			ended = true
		default:
		}
	}
	if !c.terminate() {
		return errors.New("the program can't be ended")
	}
	left, ok := reap()
	if !ok {
		return errors.New("a process that the program has started can't be ended")
	}
	if ended && left {
		return errors.New("the program ended and left a process behind")
	}
	return nil
}

func (c *process) terminate() bool {
	c.in.Close()
	c.out.Close()
	if c.done == nil {
		syscall.Kill(-c.cmd.Process.Pid, syscall.SIGKILL)
	}
	// The leader may have moved to a different process group.
	_ = c.cmd.Process.Kill()
	if !c.wait(time.Now().Add(time.Second)) {
		return false
	}
	return true
}

// reap ends what is left below this program, and says whether there was anything.
func reap() (left, ok bool) {
	end := time.Now().Add(time.Second)
	for time.Now().Before(end) {
		pid, err := syscall.Wait4(-1, nil, syscall.WNOHANG, nil)
		if err == syscall.ECHILD {
			return left, true
		}
		left = true
		if pid > 0 {
			continue
		}
		files, _ := filepath.Glob("/proc/self/task/*/children")
		for _, f := range files {
			data, _ := os.ReadFile(f)
			for child := range bytes.FieldsSeq(data) {
				if id, e := strconv.Atoi(string(child)); e == nil && id > 0 {
					syscall.Kill(id, syscall.SIGKILL)
				}
			}
		}
		time.Sleep(time.Millisecond)
	}
	return left, false
}
