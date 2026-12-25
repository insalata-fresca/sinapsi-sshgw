// Test program. A fixed-size trailer selects the behavior without arguments
// or environment variables. Only synthetic fixtures are sent to this program.
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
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
	g := core.GoCore{}
	ctx := context.Background()
	question := read()
	b, _ := g.Exchange(ctx, question)
	h, _ := p.DecodeHello(b)
	h.Name = "fixture"
	h.Ops = p.Ops[:3]
	if strings.HasPrefix(mode, "leave-") {
		group, err := syscall.Getpgid(os.Getppid())
		if err != nil || syscall.Setpgid(0, group) != nil {
			os.Exit(2)
		}
	}
	switch mode {
	case "echo-rules":
		_, h.Rules, _ = p.DecodeHelloQuestion(question[1:])
	case "leave-start":
		time.Sleep(4 * time.Second)
	case "hello-late":
		time.Sleep(time.Minute)
	case "protocol":
		h.Protocol++
	case "rules":
		h.Rules[0] ^= 1
	case "all", "no-read", "bad-commands", "bad-writes", "bad-names", "bad-uploads", "bad-parents", "different-upload", "different-parent", "tell-commands", "tell-writes":
		h.Ops = p.Ops
	case "no-rules":
		h.Rules = [32]byte{}
	}
	b, _ = h.Encode()
	switch mode {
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
	op := p.Op(q[0])
	b, _ = g.Exchange(ctx, q)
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
		binary.Write(os.Stdout, binary.BigEndian, uint32(p.MaxStage1Frame+1))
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
		b = p.Refusal(p.StatusLimit)
	case "malformed":
		b = []byte{0}
	case "contradiction":
		if op == p.OpPaths {
			b = []byte{0, 0, 0, 2, '/', 'x'}
		} else {
			q, _ = p.WordsRequest("abc")
			b, _ = g.Exchange(ctx, q)
		}
	case "lex-detail":
		b = []byte{0, 1, 1}
	case "verdict":
		if op == p.OpVerdict {
			b = []byte{0, p.Deny, p.TierUnknown, p.DenyClassification, p.CauseStages, 0, 0, 0}
		}
	case "different-parent":
		if op == p.OpParents {
			b = p.FlagAnswer(false)
		}
	case "different-upload":
		if op == p.OpUploads {
			b = p.FlagAnswer(false)
		}
	case "different":
		if op == p.OpPaths {
			b = []byte{0, byte(p.PathWildcard), 0, 0}
		} else {
			b = []byte{0, 1, 0}
		}
	case "stderr":
		os.Stderr.Write(bytes.Repeat([]byte("fixture-private"), 20000))
		b = []byte{99}
	case "cancel":
		if bytes.Contains(q, []byte("first")) {
			time.Sleep(time.Second)
		}
	case "bad-commands":
		if op == p.OpCommands {
			b, _ = (p.CommandsAnswer{Stages: []p.StageAnswer{{}}, DirectorySecret: true, DirectoryReason: "fixture-private"}).Encode()
		}
	case "bad-writes":
		if op == p.OpWrites {
			b, _ = (p.WritesAnswer{IsWrite: true, PathsKnown: true}).Encode()
		}
	case "tell-commands", "tell-writes":
		// A reason in words that Go would not use.
		if op == p.OpCommands && mode == "tell-commands" {
			question, _ := p.DecodeCommandsQuestion(q[1:])
			var a p.CommandsAnswer
			for range question.Stages {
				a.Stages = append(a.Stages, p.StageAnswer{Class: p.ClassForbidden, Reason: "no: " + question.Command})
			}
			b, _ = a.Encode()
		}
		if op == p.OpWrites && mode == "tell-writes" {
			question, _ := p.DecodeWritesQuestion(q[1:])
			b, _ = (p.WritesAnswer{IsWrite: true, Refusal: "no: " + question.Command}).Encode()
		}
	case "bad-names":
		if op == p.OpNames {
			b = p.NamesAnswer(16)
		}
	case "bad-uploads", "bad-parents":
		if mode == "bad-"+op.String() {
			b = []byte{0, 2}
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
