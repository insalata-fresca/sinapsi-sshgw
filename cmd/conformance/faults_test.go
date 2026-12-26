//go:build linux && conformancefaults

package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Broken processes: the answers come from the Go core, the way they are given is wrong.
// The last bytes of a copy of the test program say which one it is, because a core
// gets no argument and no environment.

const trailer = 48

func TestMain(m *testing.M) {
	if os.Args[0] == "sleeper" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	if os.Args[0] == "/proc/self/fd/3" {
		f, err := os.Open("/proc/self/exe")
		if err != nil {
			os.Exit(8)
		}
		var b [trailer]byte
		f.Seek(-trailer, io.SeekEnd)
		io.ReadFull(f, b[:])
		f.Close()
		os.Exit(broken(strings.TrimSpace(string(b[:]))))
	}
	os.Exit(m.Run())
}

// late is a mode that begins with a certain question of the process: "NAME 123".
func late(mode string) (name string, from int) {
	fmt.Sscanf(mode, "%s %d", &name, &from)
	return
}

func broken(mode string) int {
	if dir, _ := os.Getwd(); dir != "/" || len(os.Args) != 1 || len(os.Environ()) != 0 {
		return 9
	}
	if mode == "orphan" {
		cmd := exec.Command("/proc/self/exe")
		cmd.Args[0] = "sleeper"
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.Stdout = os.Stdout
		if cmd.Start() != nil {
			return 8
		}
		return 1
	}
	if mode == "helper" { // ends well, but something that it has started goes on
		cmd := exec.Command("/proc/self/exe")
		cmd.Args[0] = "sleeper"
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if cmd.Start() != nil {
			return 8
		}
	}
	var kept []byte
	helloFirst, last := false, byte(0)
	for n := 1; ; n++ {
		var head [4]byte
		if mode == "one read" { // expects a whole head in one read
			if k, err := os.Stdin.Read(head[:]); k == 0 && err != nil {
				return 0
			} else if k < 4 {
				return 2
			}
		} else if _, err := io.ReadFull(os.Stdin, head[:]); err == io.EOF {
			switch mode {
			case "exit":
				return 1
			case "exit after hello":
				if last == opHello {
					return 1
				}
			case "exit when hello was first":
				if helloFirst {
					return 1
				}
			case "extraEOF":
				os.Stdout.Write([]byte{1})
			case "lazy":
				os.Stdout.Write(kept)
			}
			return 0
		} else if err != nil {
			if mode == "framing" {
				return 0
			}
			return 2
		}
		size := binary.BigEndian.Uint32(head[:])
		if size == 0 || size > maxFrame {
			switch {
			case mode == "framing", mode == "oversize" && size > maxFrame, mode == "empty" && size == 0:
				return 0
			case mode == "status for length":
				os.Stdout.Write(frame(status(stLimit)))
			case mode == "waits after length":
				io.Copy(io.Discard, os.Stdin)
			}
			return 2
		}
		body := make([]byte, size)
		if _, err := io.ReadFull(os.Stdin, body); err != nil {
			switch mode {
			case "partial":
				return 0
			case "answers a cut body":
				os.Stdout.Write(frame(status(stMalformed)))
			}
			return 2
		}
		if mode == "smaller frames" && size == maxFrame {
			return 2
		}
		b := reference(body)
		last = body[0]
		if n == 1 {
			helloFirst = body[0] == opHello
		}
		// Only the questions for the promises come this late.
		if name, from := late(mode); from > 0 && n >= from && n < from+10 && b[0] == stOK {
			switch name {
			case "status":
				b = []byte{0xff}
			case "id":
				b[1] ^= 1
			case "decision":
				b[33] = 7
			case "class":
				b[34] = 9
			case "code":
				b[35] = 0x10
			case "swapped": // well formed, and always the same for the same question
				b = answerBody([32]byte(b[1:33]), refuse(blank, none, none), nil, true)
			}
		}
		switch mode {
		case "extra after hello":
			if n == 1 && body[0] == opHello {
				os.Stdout.Write(append(frame(b), 0))
				return 1
			}
		case "byte after hello":
			if n == 1 && body[0] == opHello {
				os.Stdout.Write(append(frame(b), 0))
				io.Copy(io.Discard, os.Stdin)
				return 0
			}
		case "gone after hello":
			if n == 1 && body[0] == opHello {
				os.Stdout.Write(frame(b))
				return 1
			}
		case "hello is third":
			if n == 3 && body[0] == opHello {
				b = status(stMalformed)
			}
		case "hello again":
			if n > 1 && body[0] == opHello && last == opHello && len(b) > 1 && n < 10 {
				b[4+4] = 'x'
			}
		case "silent":
			time.Sleep(time.Minute)
		case "early":
			return 0
		case "extra":
			os.Stdout.Write([]byte{7})
		case "short":
			os.Stdout.Write(frame(b)[:5])
			return 0
		case "long":
			os.Stdout.Write([]byte{255, 255, 255, 255})
			return 0
		case "status":
			b = []byte{127}
		case "stalled":
			if n > 3 {
				time.Sleep(time.Minute)
			}
		case "state":
			if n == 513 {
				b = status(stLimit)
			}
		case "first":
			if n == 1 && body[0] != opHello {
				b = status(stLimit)
			}
		case "second":
			if n == 2 {
				b = status(stLimit)
			}
		case "identity":
			if n > 1 && body[0] == opHello && len(b) > 1 {
				b[len(b)-46] ^= 1
			}
		case "version":
			if body[0] == opHello && len(b) > 1 {
				b[2] = 2
			}
		case "lazy": // answers when the next question comes
			kept, b = frame(b), kept
			os.Stdout.Write(b)
			continue
		}
		os.Stdout.Write(frame(b))
		if n == 3 {
			switch mode {
			case "duplicate":
				os.Stdout.Write(frame(b))
			case "late":
				time.Sleep(150 * time.Millisecond)
				os.Stdout.Write(frame(b))
			}
		}
	}
}

func TestBrokenProcesses(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	const random = 100
	real, err := readRules("../../rules/table")
	if err != nil {
		t.Fatal(err)
	}
	from := len(written()) + random + len((&exam{real: real}).heavy()) + 1
	atPromises := func(name string) string { return fmt.Sprintf("%s %d", name, from) }
	for mode, want := range map[string]string{
		// The fourteen kinds of the exam for version 2.
		"silent": "no answer within", "early": "", "extra": "", "short": "", "long": "", "stalled": "no answer within", "duplicate": "", "late": "",
		"orphan": "", "exit": "exit code 1", "extraEOF": "output without a question", "framing": "exit code 0", "partial": "exit code 0", "oversize": "exit code 0",
		// More of them.
		"status": "", "state": "", "first": "", "second": "", "identity": "", "version": "speaks protocol 2", "lazy": "no answer within", "one read": "",
		"empty": "exit code 0", "status for length": "output without a question", "waits after length": "doesn't end", "answers a cut body": "output without a question", "smaller frames": "",
		// Kinds that an exam passes when it doesn't look at everything after hello,
		// at a process that has ended, or at every field of an answer.
		"extra after hello": "", "byte after hello": "", "gone after hello": "exit code 1", "exit after hello": "exit code 1", "exit when hello was first": "exit code 1",
		"hello is third": "another answer to hello", "hello again": "another answer to hello", "helper": "left a process behind",
		atPromises("status"): "0xff is no status", atPromises("id"): "names another table", atPromises("decision"): "is no decision", atPromises("class"): "is no class",
		atPromises("code"): "is no code", atPromises("swapped"): "BLANK",
		"right": "",
	} {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(dir, "probe")
			if err := os.WriteFile(path, append(image[:len(image):len(image)], fmt.Sprintf("%-*s", trailer, mode)...), 0o700); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(path)
			r := examine(options{program: path, rules: "../../rules/table", seed: 1, random: random, alone: 20, timeout: time.Second})
			var said []string
			if r.Problem != "" {
				said = append(said, r.Problem)
			}
			for _, d := range r.First {
				said = append(said, d.Question+": "+d.Got)
			}
			t.Logf("%d differences, %.400q", r.Differences, said)
			if mode == "right" {
				if r.Differences > 0 || r.Problem != "" || len(r.Missing) > 0 {
					t.Fatal("a right core didn't pass")
				}
				return
			}
			if r.Passed || r.Differences == 0 && r.Problem == "" {
				t.Fatal("not found")
			}
			if !strings.Contains(strings.Join(said, "\n"), want) {
				t.Fatalf("the report doesn't say %q", want)
			}
		})
	}
}
