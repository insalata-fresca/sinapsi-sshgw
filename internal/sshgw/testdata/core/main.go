// Test program. A fixed-size trailer selects the behavior without arguments
// or environment variables. Only synthetic fixtures are sent to this program.
package main

import (
	"bytes"

	"encoding/binary"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

func read() []byte {
	var n uint32
	if binary.Read(os.Stdin, binary.BigEndian, &n) != nil || n == 0 || n > p.MaxFrame {
		os.Exit(2)
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(os.Stdin, b); err != nil {
		os.Exit(2)
	}
	return b
}
func frame(b []byte) []byte { return append(binary.BigEndian.AppendUint32(nil, uint32(len(b))), b...) }

func main() {
	dir, _ := os.Getwd()
	if dir != "/" || len(os.Args) != 1 || len(os.Environ()) != 0 {
		os.Exit(2)
	}
	f, err := os.Open("/proc/self/exe")
	if err != nil {
		os.Exit(2)
	}
	// Verify the executable occupies the slot explicitly passed at launch.
	image, err := f.Stat()
	slot, slotErr := os.Stat("/proc/self/fd/3")
	if err != nil || slotErr != nil || !os.SameFile(image, slot) {
		os.Exit(2)
	}
	var trailer [32]byte
	f.Seek(-32, io.SeekEnd)
	if _, err := io.ReadFull(f, trailer[:]); err != nil {
		os.Exit(2)
	}
	f.Close()
	mode := strings.TrimSpace(string(trailer[:]))
	hello := read()
	if q, status := p.DecodeRequest4(hello); status != p.OK || q.Op != p.Hello || q.Protocol != 4 {
		os.Exit(2)
	}
	b := p.Core4(hello)
	h, _ := p.DecodeResponse4(p.Hello, b)
	h.Name = "fixture"
	b, _ = p.EncodeResponse4(p.Hello, h)
	if strings.HasPrefix(mode, "leave-") {
		group, err := syscall.Getpgid(os.Getppid())
		if err != nil || syscall.Setpgid(0, group) != nil {
			os.Exit(2)
		}
	}
	switch mode {
	case "protocol":
		b = p.Core(hello)
	case "rules":
		b[len(b)-12] ^= 1
	case "leave-start":
		time.Sleep(4 * time.Second)
	case "hello-late":
		time.Sleep(time.Minute)
	case "missing-op":
		b = b[:len(b)-1]
		b[len(b)-5] = 4
	case "empty":
		b = b[:len(b)-3]
		binary.BigEndian.PutUint16(b[len(b)-2:], 0)
	case "unknown":
		b[len(b)-1] = 99
	case "repeat":
		b[len(b)-1] = b[len(b)-2]
	case "no-hello":
		return
	case "bad-label":
		b[5] = ' '
	case "hello-extra":
		os.Stdout.Write(append(frame(b), 1))
		return
	}
	os.Stdout.Write(frame(b))
	if mode == "idle-exit" {
		time.Sleep(100 * time.Millisecond)
		return
	}
	if mode == "leave-idle" {
		time.Sleep(4 * time.Second)
	}
	if mode == "no-read" {
		time.Sleep(time.Minute)
	}
	q := read()
	b = p.Core4(q)
	request, _ := p.DecodeRequest4(q)
	op := request.Op
	if (op == p.TableOp || op == p.File && request.Path == "/") && mode != "bad-table" && mode != "no-read" {
		os.Stdout.Write(frame(b))
		return
	}
	switch mode {
	case "leave-question":
		time.Sleep(4 * time.Second)
	case "silent":
		time.Sleep(time.Minute)
	case "late":
		time.Sleep(time.Second)
	case "closed":
		return
	case "zero":
		b = nil
	case "oversize":
		binary.Write(os.Stdout, binary.BigEndian, uint32(p.MaxFrame+1))
		return
	case "short":
		os.Stdout.Write(frame(b)[:2])
		return
	case "truncated":
		os.Stdout.Write(frame(b)[:4])
		return
	case "extra":
		b = append(b, 1)
	case "extra-frame":
		os.Stdout.Write(frame(b))
		time.Sleep(15 * time.Millisecond)
	case "bad-status":
		b = []byte{99}
	case "status-body":
		b = []byte{1, 1}
	case "status":
		b = []byte{p.LimitExceeded}
	case "malformed":
		b = []byte{0}
	case "other-table", "bad-table":
		b[1] ^= 1
	case "other-question":
		b = p.Core4(mustEncode(p.Request{Op: p.File, TableID: request.TableID, Path: "/different"}))
	case "different", "different-upload", "different-parent":
		if mode == "different" || mode == "different-upload" && op == p.Upload || mode == "different-parent" && op == p.Parent {
			r := p.Response{TableID: request.TableID, Answer: p.Answer{Decision: p.Deny, Class: p.Forbidden, Code: p.ServerWord, Stage: p.Absent, Word: p.Absent, Ticket: p.Absent}}
			if op == p.Decide {
				r.Stage = 0
				r.Word = 0
			}
			b, _ = p.EncodeResponse4(op, r)
		}
	case "no-checks":
		r, _ := p.DecodeResponse4(op, b)
		r.Checks = nil
		b, _ = p.EncodeResponse4(op, r)
	case "stderr":
		os.Stderr.Write(bytes.Repeat([]byte("fixture-private"), 20000))
		b = []byte{99}
	case "cancel":
		if request.Path == "/first" {
			time.Sleep(time.Minute)
		}
	}
	os.Stdout.Write(frame(b))
	if mode == "dirty-exit" {
		os.Exit(3)
	}
	if mode == "leave-answer" {
		time.Sleep(4 * time.Second)
	}
	if mode == "hang-exit" {
		time.Sleep(time.Minute)
	}
}

func mustEncode(q p.Request) []byte {
	b, err := p.EncodeRequest4(q)
	if err != nil {
		panic(err)
	}
	return b
}
