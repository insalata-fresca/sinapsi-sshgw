//go:build linux

package main

import (
	"bytes"
	"math/rand"
	"os"
	"reflect"
	"testing"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"golang.org/x/sys/unix"
)

func TestFreshMinimum(t *testing.T) {
	for _, op := range p.Ops {
		short := newSelection(1).cases(op)
		if len(short) < 200 || !reflect.DeepEqual(short, newSelection(1).cases(op)) {
			t.Fatalf("%s: missing or unstable minimum", op)
		}
		seen := make(map[string]bool)
		for _, x := range short {
			if p.Op(x.q[0]) != op || seen[string(x.q)] || x.want[0] != 0 {
				t.Fatalf("%s: bad minimum sample", op)
			}
			seen[string(x.q)] = true
		}
	}
}

func TestFreshStrata(t *testing.T) {
	for _, op := range p.Ops {
		r := rand.New(rand.NewSource(1))
		plan := newSelection(2)
		for _, suite := range []string{"positions", "limits", "text", "made", "legacy"} {
			for i := range 300 {
				q := made(r, op, i)
				b := reference(q)
				plan.keep(question{suite, "Go", q, b}, outcome(op, b))
			}
		}
		sample := plan.cases(op)
		suites := map[string]int{}
		check := newSelection(3)
		for _, x := range sample {
			suites[x.suite]++
			check.keep(x, outcome(op, x.want))
		}
		if !reflect.DeepEqual(check.reasons, plan.reasons) || suites["made"] < 200 || suites["positions"] < 96 || suites["text"] < 128 || suites["limits"] < 128 || suites["legacy"] < 12 {
			t.Fatalf("%s: missing reason or sample: %v", op, suites)
		}
	}
}

func TestStageOneStatuses(t *testing.T) {
	q := make([]byte, p.MaxStage1Frame+1)
	limit := p.Refusal(p.StatusLimit)
	malformed := p.Refusal(p.StatusMalformed)
	for _, op := range p.Ops {
		q[0] = byte(op)
		if !matches(q, limit, limit) || matches(q, malformed, limit) != (op <= 3) || matches(q[:p.MaxStage1Frame], malformed, limit) || matches(q, []byte{1, 0}, limit) || matches(q, []byte{0}, limit) {
			t.Fatalf("%s: wrong status tolerance", op)
		}
	}
}

func TestSealedExecutable(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	x, err := openCore(exe, "")
	if err != nil {
		t.Fatal(err)
	}
	defer x.file.Close()
	want := unix.F_SEAL_WRITE | unix.F_SEAL_GROW | unix.F_SEAL_SHRINK | unix.F_SEAL_SEAL
	got, err := unix.FcntlInt(x.file.Fd(), unix.F_GET_SEALS, 0)
	if err != nil || got&want != want {
		t.Fatalf("seals %#x: %v", got, err)
	}
	var magic [4]byte
	if _, err := x.file.ReadAt(magic[:], 0); err != nil || !bytes.Equal(magic[:], []byte("\x7fELF")) {
		t.Fatal("invalid sealed image")
	}
}
