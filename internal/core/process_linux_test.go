package core

import (
	"errors"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"
	"time"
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
	timer := time.AfterFunc(2*time.Second, func() { close(c.exited) })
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
	if !errors.Is(err, ErrRefused) || elapsed > time.Second || !running || d.Health().Running {
		t.Fatal("timeout must refuse and leave the reaper in charge", err, elapsed, running, d.Health())
	}
}
