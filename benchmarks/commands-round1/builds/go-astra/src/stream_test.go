package main

import (
	"bytes"
	"context"
	"debug/elf"
	"encoding/binary"
	"io"
	"os/exec"
	"testing"
	"testing/iotest"
	"time"
)

const program = "../out/commands"

func TestExecutable(t *testing.T) {
	f, err := elf.Open(program)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if f.Machine != elf.EM_X86_64 || f.Class != elf.ELFCLASS64 {
		t.Fatal("wrong architecture")
	}
	for _, p := range f.Progs {
		if p.Type == elf.PT_INTERP || p.Type == elf.PT_DYNAMIC {
			t.Fatal("dynamic executable")
		}
	}
}

func TestStream(t *testing.T) {
	// Prefixes at every possible cut, including complete frame boundaries.
	reqs := [][]byte{{2}, {1}, question{}.body(), question{dirs: []string{"bad"}}.body(), question{dirs: make([]string, 9)}.body()}
	replies := [][]byte{{2}, {1}, {0, 0, 0}, {4}, {3}}
	var in, want []byte
	check := func(input []byte, status int) {
		t.Helper()
		var out bytes.Buffer
		code := serve(iotest.OneByteReader(bytes.NewReader(input)), &out)
		if status != code || !bytes.Equal(out.Bytes(), want) {
			t.Fatalf("cut %d: exit %d output %x, want %d %x", len(input), code, out.Bytes(), status, want)
		}
	}
	check(nil, 0)
	for i, b := range reqs {
		start := len(in)
		in = append(in, frame(b)...)
		for cut := start + 1; cut < len(in); cut++ {
			check(in[:cut], 2)
		}
		want = append(want, frame(replies[i])...)
		check(in, 0)
	}
	for _, size := range []uint32{0, 262145, 1 << 31, 0xffffffff} {
		check(binary.BigEndian.AppendUint32(in, size), 2)
	}
}

func TestProcess(t *testing.T) {
	good := frame(question{}.body())
	for _, tc := range []struct {
		in, want []byte
		exit     int
	}{
		{nil, nil, 0}, {[]byte{0, 0, 0, 0}, nil, 2},
		{frame(make([]byte, 65537)), frame([]byte{2}), 0},
		{frame(make([]byte, 262144)), frame([]byte{2}), 0},
		{frame(make([]byte, 262145)), nil, 2},
		{append(good, 0, 0, 1), frame(response()), 2},
		{append(good, 0, 0, 0, 2, 1), frame(response()), 2},
	} {
		cmd := exec.Command(program)
		cmd.Stdin = bytes.NewReader(tc.in)
		out, err := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != tc.exit || !bytes.Equal(out, tc.want) {
			t.Fatalf("input size %d: %v, %v, output %x", len(tc.in), cmd.ProcessState, err, out)
		}
	}
}

func TestFlush(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, program)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	// Supply no further input until the exact preceding response arrives.
	q := demo()
	q.stages = [][]string{{"scan", "-r", "x", "target"}, {"demo", "--push"}}
	for _, b := range [][]byte{{1}, {7}, q.body(), question{}.body(), q.body()} {
		send, want := frame(b), frame(core(b))
		for _, c := range send {
			if _, err = in.Write([]byte{c}); err != nil {
				t.Fatal(err)
			}
		}
		got := make([]byte, len(want))
		if _, err = io.ReadFull(out, got); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%v, got %x want %x", err, got, want)
		}
	}
	if err = in.Close(); err != nil {
		t.Fatal(err)
	}
	extra, err := io.ReadAll(out)
	if err != nil || len(extra) != 0 {
		t.Fatalf("%v, extra %x", err, extra)
	}
	if err = cmd.Wait(); err != nil {
		t.Fatal(err)
	}
}
