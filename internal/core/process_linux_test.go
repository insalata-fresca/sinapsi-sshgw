package core

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestSessionLimit(t *testing.T) {
	if maxSessions != min(16, max(4, runtime.NumCPU())) {
		t.Fatal("unexpected session capacity", maxSessions)
	}
}

func TestDelayedReap(t *testing.T) {
	// Hold the exit notification even after the kernel has killed the child.
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = []string{}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	c := &process{cmd: cmd, in: w, out: r, exited: make(chan struct{})}
	e := &external{}
	e.running(1)
	d := &Decider{external: e}
	timer := time.AfterFunc(5*time.Second, func() { close(c.exited) })
	start := time.Now()
	err = e.reap(c)
	elapsed := time.Since(start)
	running := d.Health().Running
	if timer.Stop() {
		close(c.exited)
	}
	for deadline := time.Now().Add(time.Second); d.Health().Running && time.Now().Before(deadline); {
		time.Sleep(time.Millisecond)
	}
	if !errors.Is(err, ErrRefused) || elapsed > 3*time.Second || !running || d.Health().Running {
		t.Fatal("timeout must refuse and leave the reaper in charge", err, elapsed, running, d.Health())
	}
}

func TestExitedReapIgnoresGrace(t *testing.T) {
	// Delay the exit accounting beyond the forced-kill grace period.
	// An already exited child must still report its own result.
	cmd := exec.Command(os.Args[0], "-test.run=^$")
	cmd.Env = []string{}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var info unix.Siginfo
	for {
		err = unix.Waitid(unix.P_PID, cmd.Process.Pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
		if err != unix.EINTR {
			break
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	c := &process{cmd: cmd, in: w, out: r, exited: make(chan struct{})}
	close(c.exited)
	reaped := false
	err = c.stop(func() {
		time.Sleep(1500 * time.Millisecond)
		reaped = true
	})
	if err != nil || !reaped || cmd.ProcessState == nil || !cmd.ProcessState.Success() {
		t.Fatal("clean exit must be reaped before stop returns", err, reaped, cmd.ProcessState)
	}
}
