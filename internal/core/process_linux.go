package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"golang.org/x/sys/unix"
)

// Only the fixed step and the OS error number may leave this boundary.
func loadError(step string, err error) error {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return fmt.Errorf("SSHGW_CORE_PATH: %s: %s", step, errno)
	}
	return fmt.Errorf("SSHGW_CORE_PATH: %s", step)
}

func fdPath(f *os.File) string { return fmt.Sprintf("/proc/self/fd/%d", f.Fd()) }

// A single sealed copy supplies every exec, including recovery. Hash after
// sealing so neither a rename nor an in-place write can change the image.
func pin(s settings) (*os.File, error) {
	src, err := os.OpenFile(s.path, os.O_RDONLY|unix.O_NONBLOCK, 0)
	if err != nil {
		return nil, loadError("open executable", err)
	}
	defer src.Close()
	info, err := src.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, loadError("expected a regular file", err)
	}
	if err = unix.Access(fdPath(src), unix.X_OK); err != nil {
		return nil, loadError("check execute permission", err)
	}
	fd, err := unix.MemfdCreate("decision-core", unix.MFD_CLOEXEC|unix.MFD_ALLOW_SEALING)
	if err != nil {
		return nil, loadError("create image", err)
	}
	image := os.NewFile(uintptr(fd), "decision-core")
	ok := false
	defer func() {
		if !ok {
			image.Close()
		}
	}()
	if n, err := io.Copy(image, io.NewSectionReader(src, 0, info.Size())); err != nil || n != info.Size() {
		return nil, loadError("copy executable", err)
	}
	if _, err = unix.FcntlInt(image.Fd(), unix.F_ADD_SEALS, unix.F_SEAL_WRITE|unix.F_SEAL_GROW|unix.F_SEAL_SHRINK|unix.F_SEAL_SEAL); err != nil {
		return nil, loadError("seal image", err)
	}
	h := sha256.New()
	if _, err = io.Copy(h, io.NewSectionReader(image, 0, info.Size())); err != nil {
		return nil, loadError("hash image", err)
	}
	if !bytes.Equal(h.Sum(nil), s.sum[:]) {
		return nil, errors.New("SSHGW_CORE_SHA256: executable checksum mismatch")
	}
	// Only native programs may be launched. A script would also select
	// an interpreter outside the pinned image.
	var magic [4]byte
	if _, err := image.ReadAt(magic[:], 0); err != nil || string(magic[:]) != "\x7fELF" {
		return nil, loadError("expected Linux executable", err)
	}
	ok = true
	return image, nil
}

type process struct {
	cmd     *exec.Cmd
	in, out *os.File
	exited  chan struct{}
}

func launch(image *os.File) (*process, error) {
	r, in, err := os.Pipe()
	if err != nil {
		return nil, loadError("open input", err)
	}
	defer r.Close()
	out, w, err := os.Pipe()
	if err != nil {
		in.Close()
		return nil, loadError("open output", err)
	}
	defer w.Close()
	// Child setup may repurpose any unlisted descriptor, for example
	// when moving the exec error pipe. Give the sealed image a fixed slot.
	cmd := exec.Command("/proc/self/fd/3")
	cmd.ExtraFiles = []*os.File{image}
	cmd.Dir = "/"
	cmd.Env = []string{}
	cmd.Stdin, cmd.Stdout = r, w
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		in.Close()
		out.Close()
		return nil, loadError("start executable", err)
	}
	c := &process{cmd, in, out, make(chan struct{})}
	go func() {
		// Leave the PID reserved until the entire process group is stopped.
		var info unix.Siginfo
		for unix.Waitid(unix.P_PID, cmd.Process.Pid, &info, unix.WEXITED|unix.WNOWAIT, nil) == unix.EINTR {
		}
		close(c.exited)
	}()
	return c, nil
}

func (c *process) closePipes() {
	c.in.Close()
	c.out.Close()
}

// Exactly one caller reaps each child, even on a failed handshake.
func (c *process) stop(onExit func()) error {
	c.closePipes()
	_ = unix.Kill(-c.cmd.Process.Pid, unix.SIGKILL)
	// A process can change groups. Its own PID is reserved until Wait.
	_ = c.cmd.Process.Kill()
	select {
	case <-c.exited:
		// Wait cannot block here. Reap inline so scheduler or lock delays
		// cannot turn a clean exit into a refusal.
		err := c.cmd.Wait()
		onExit()
		return err
	default:
	}
	reaped := make(chan error, 1)
	go func() {
		<-c.exited
		err := c.cmd.Wait()
		onExit()
		reaped <- err
	}()
	select {
	case err := <-reaped:
		return err
	case <-time.After(time.Second):
		// The reaper still owns Wait if the kernel delays exit.
		return ErrRefused
	}
}

func (c *process) quiet() bool {
	raw, err := c.out.SyscallConn()
	if err != nil {
		return false
	}
	quiet := false
	err = raw.Control(func(fd uintptr) {
		fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		for {
			n, err := unix.Poll(fds, 0)
			if err == unix.EINTR {
				continue
			}
			quiet = err == nil && n == 0
			break
		}
	})
	return err == nil && quiet
}

// Protocol 4 has no request ID. After hello send one decision question,
// then require EOF and a clean exit. No stream can carry two decisions.
func (c *process) frame(ctx context.Context, body []byte, final bool) ([]byte, string) {
	interrupt := context.AfterFunc(ctx, c.closePipes)
	defer interrupt()
	if !c.quiet() {
		return nil, "unexpected_output"
	}
	frame := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	if _, err := c.in.Write(append(frame, body...)); err != nil {
		return nil, "write"
	}
	if final {
		c.in.Close()
	}
	var size [4]byte
	if n, err := io.ReadFull(c.out, size[:]); err != nil {
		if n == 0 {
			return nil, "no_answer"
		}
		return nil, "short_frame"
	}
	n := binary.BigEndian.Uint32(size[:])
	if n == 0 || n > p.MaxFrame {
		return nil, "length"
	}
	answer := make([]byte, n)
	if _, err := io.ReadFull(c.out, answer); err != nil {
		return nil, "short_frame"
	}
	if !final {
		if !c.quiet() {
			return nil, "unexpected_output"
		}
		return answer, ""
	}
	if n, err := c.out.Read(size[:1]); n != 0 || err != io.EOF {
		return nil, "extra_output"
	}
	select {
	case <-ctx.Done():
		return nil, timeoutKind(ctx)
	case <-c.exited:
		return answer, ""
	}
}
