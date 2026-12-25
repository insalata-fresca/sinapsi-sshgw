//go:build linux && conformancefaults

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

// A trailer in a temporary test executable selects the mode. The child
// gets the same sealed descriptor, argv and empty environment as a core.
func TestMain(m *testing.M) {
	if os.Args[0] == "probe-sleeper" {
		time.Sleep(time.Minute)
		os.Exit(0)
	}
	if os.Args[0] == "/proc/self/fd/3" {
		f, err := os.Open("/proc/self/exe")
		if err != nil {
			os.Exit(8)
		}
		var trailer [48]byte
		f.Seek(-int64(len(trailer)), io.SeekEnd)
		io.ReadFull(f, trailer[:])
		f.Close()
		os.Exit(simulate(strings.TrimSpace(string(trailer[:]))))
	}
	os.Exit(m.Run())
}

func simulate(mode string) int {
	if dir, _ := os.Getwd(); dir != "/" || len(os.Args) != 1 || len(os.Environ()) != 0 {
		return 9
	}
	if mode == "sleeper" {
		time.Sleep(time.Minute)
		return 0
	}
	if mode == "orphan" {
		cmd := exec.Command("/proc/self/exe")
		cmd.Args[0] = "probe-sleeper"
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		cmd.Stdout = os.Stdout
		if cmd.Start() != nil {
			return 8
		}
		return 1
	}
	var header [4]byte
	for n := 1; ; n++ {
		_, err := io.ReadFull(os.Stdin, header[:])
		if err == io.EOF {
			if mode == "exit" {
				return 1
			}
			if mode == "extraEOF" {
				os.Stdout.Write([]byte{1})
			}
			return 0
		}
		size := binary.BigEndian.Uint32(header[:])
		if err != nil || size == 0 || size > p.MaxFrame {
			if mode == "framing" || mode == "oversize" && size > p.MaxFrame {
				return 0
			}
			return 2
		}
		q := make([]byte, size)
		if _, err := io.ReadFull(os.Stdin, q); err != nil {
			if mode == "partial" {
				return 0
			}
			return 2
		}
		b := reference(q)
		op := p.Op(q[0])
		if op == p.OpHello && b[0] == 0 {
			h, _ := p.DecodeHello(b)
			switch mode {
			case "version":
				h.Protocol++
			case "digest":
				h.Rules[0] ^= 1
			case "identity":
				if n > 1 {
					h.Version = "2"
				}
			case "subset":
				h.Ops = []p.Op{p.OpNames}
			}
			b, _ = h.Encode()
		} else if mode == "subset" && op >= 1 && op <= 8 && op != p.OpNames {
			return 7
		}
		if kind, num, ok := strings.Cut(mode, "-"); ok && num == strconv.Itoa(int(op)) && b[0] == 0 {
			b = mutate(kind, op, q, b)
			if !validReply(op, q, b) {
				return 8
			}
		}
		switch mode {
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
		case "slow":
			time.Sleep(5 * time.Millisecond)
		case "unloaded":
			if n == 2 && len(b) > 1 && b[0] == 0 {
				switch op {
				case p.OpNames:
					b = p.NamesAnswer(0)
				case p.OpParents, p.OpUploads:
					b = p.FlagAnswer(true)
				case p.OpPaths:
					b[1] = 0
				}
			}
		case "first":
			if n == 2 && op == p.OpNames {
				b = p.NamesAnswer(p.NameDeniedWord)
			}
		case "state":
			if n == 513 {
				b = []byte{3}
			}
		case "stalled":
			if n > 3 {
				time.Sleep(time.Minute)
			}
		}
		os.Stdout.Write(frame(b))
		if op == p.OpPaths && n == 3 {
			if mode == "duplicate" {
				os.Stdout.Write(frame(b))
			}
			if mode == "late" {
				time.Sleep(150 * time.Millisecond)
				os.Stdout.Write(frame(b))
			}
		}
	}
}

// A malformed mutant would test the parser instead of the decision.
func validReply(op p.Op, q, b []byte) bool {
	if len(b) == 1 {
		return b[0] == byte(p.StatusLimit)
	}
	var err error
	switch op {
	case p.OpPaths:
		_, _, err = p.DecodePaths(b)
	case p.OpWords:
		_, err = p.DecodeWords(b)
	case p.OpVerdict:
		_, err = p.DecodeVerdict(b)
	case p.OpCommands:
		a, _ := p.DecodeCommandsQuestion(q[1:])
		_, err = p.DecodeCommands(b, len(a.Stages))
	case p.OpWrites:
		_, err = p.DecodeWrites(b)
	case p.OpNames:
		_, err = p.DecodeNames(b)
	case p.OpUploads, p.OpParents:
		_, err = p.DecodeFlag(b)
	}
	return err == nil
}

func mutate(kind string, op p.Op, q, b []byte) []byte {
	first := int(binary.BigEndian.Uint16(q[1:]))
	s := string(q[3 : 3+first])
	switch kind {
	case "limit":
		if first == []int{0, 4096, 24576, 24576, 24576, 24576, 12288, 12288, 12288}[op] {
			return []byte{3}
		}
	case "late":
		switch op {
		case 1:
			// Skip the final entry of a full protected list.
			off := 3 + first
			if binary.BigEndian.Uint16(q[off:]) == 256 {
				tail := off + 2
				for range 255 {
					tail += 2 + int(binary.BigEndian.Uint16(q[tail:]))
				}
				end := tail + 2 + int(binary.BigEndian.Uint16(q[tail:]))
				altered := append(bytes.Clone(q[:tail]), q[end:]...)
				binary.BigEndian.PutUint16(altered[off:], 255)
				return reference(altered)
			}
		case 2:
			l, _ := p.DecodeWords(b)
			if len(l.Stages) == 1 && len(l.Stages[0]) == 512 {
				return wantLexed(l.Stages[0][:511])
			}
		case 3:
			if len(q) == first+6+64 {
				q[len(q)-1] = 0
				return reference(q)
			}
		case 4:
			a, _ := p.DecodeCommandsQuestion(q[1:])
			if len(a.Deny) == 1024 {
				a.Deny = a.Deny[:1023]
				return reference(commands(a))
			}
		case 5:
			a, _ := p.DecodeWritesQuestion(q[1:])
			if len(a.Policy.Units) == 1024 {
				a.Policy.Units = a.Policy.Units[:1023]
				return reference(writes(a))
			}
		case 6:
			_, v, _ := p.DecodeNamesQuestion(q[1:])
			if len(v) == 1024 {
				return reference(names(s, v[:1023]))
			}
		case 7:
			a, _ := p.DecodeUploadsQuestion(q[1:])
			if len(a.Allow) == 1024 {
				a.Allow = a.Allow[:1023]
				return reference(uploads(a))
			}
		case 8:
			a, _ := p.DecodeParentsQuestion(q[1:])
			if len(a.Roots) == 1024 {
				a.Roots = a.Roots[:1023]
				return reference(parents(a))
			}
		}
	case "rule":
		r := rules.Default
		switch op {
		case 1:
			if s == r.SafeDevPaths[0].Name && b[1] == 0 {
				return wantEval(5, s)
			}
		case 2:
			if strings.HasPrefix(s, "#") && b[1] == 7 {
				return wantLexed([]string{s})
			}
		case 3:
			if b[4] == p.CauseWords && b[5] == 11 && q[3+first] == 0 {
				b[3] = p.DenyClassification
				b[5] = 9
			}
		case 4:
			if s == "basename" {
				return reference(commands(p.CommandsQuestion{Command: "orchid", Stages: [][]string{{"orchid"}}}))
			}
		case 5:
			if s == "systemctl restart "+r.ProtectedUnitNames[0].Name {
				a, _ := (p.WritesAnswer{IsWrite: true, PathsKnown: true}).Encode()
				return a
			}
		case 6:
			if strings.Contains(s, r.SecretParts[0].Name) {
				b[1] &^= p.NameCredential
			}
		case 7:
			if strings.HasPrefix(s, r.ProtectedUploadRoots[0].Name+"/") {
				return p.FlagAnswer(true)
			}
		case 8:
			if strings.HasSuffix(s, "."+r.ExecutableEndings[0].Name) {
				return p.FlagAnswer(true)
			}
		}
	case "neighbour":
		switch op {
		case 1:
			if b[1] == 7 {
				b[1] = 8
			}
		case 2:
			if b[1] == 10 {
				b[1] = 5
			}
		case 3:
			if b[1] == 1 && b[2] == 2 {
				b[2] = 1
			}
		case 4:
			a, _ := p.DecodeCommandsQuestion(q[1:])
			ans, _ := p.DecodeCommands(b, len(a.Stages))
			for i, v := range ans.Stages {
				if v.Class == 1 {
					ans.Stages[i].Class = 2
				}
			}
			b, _ = ans.Encode()
		case 5:
			a, _ := p.DecodeWrites(b)
			if len(a.Paths) > 1 {
				a.Paths[0].AllowDirectory = !a.Paths[0].AllowDirectory
			}
			b, _ = a.Encode()
		case 6:
			if b[1] == 8 {
				b[1] = 4
			}
		case 7:
			a, _ := p.DecodeUploadsQuestion(q[1:])
			if len(a.Deny) > 0 && b[1] == 0 {
				b[1] = 1
			}
		case 8:
			a, _ := p.DecodeParentsQuestion(q[1:])
			if a.Parent != "" && filepath.Dir(s) != a.Parent && b[1] == 0 {
				b[1] = 1
			}
		}
	}
	return portFault(kind, q, b)
}

func TestFaults(t *testing.T) {
	t.Chdir("../..")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	image, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	modes := []string{"version", "digest", "identity", "silent", "early", "extra", "short", "long", "status", "state", "stalled", "duplicate", "late", "orphan", "exit", "extraEOF", "framing", "partial", "oversize", "first", "unloaded", "subset"}
	for _, kind := range []string{"late", "limit", "rule", "neighbour"} {
		for _, op := range p.Ops {
			modes = append(modes, fmt.Sprintf("%s-%d", kind, byte(op)))
		}
	}
	modes = append(modes, portModes...)
	for _, mode := range modes {
		t.Run(mode, func(t *testing.T) {
			path := filepath.Join(dir, "probe-"+mode)
			if err := os.WriteFile(path, append(image, fmt.Sprintf("%-48s", mode)...), 0700); err != nil {
				t.Fatal(err)
			}
			defer os.Remove(path)
			_, num, decision := strings.Cut(mode, "-")
			if !decision {
				num = "1"
				if mode == "first" {
					num = "1,6"
				} else if mode == "subset" {
					num = "6"
				}
			}
			r := examine(options{program: path, operations: num, short: true, made: 8, seed: 1})
			t.Logf("%s %s %s %d %s", mode, r.Suite, r.Operation, r.Questions, r.Error)
			if mode == "subset" {
				if !r.Pass || len(r.Expected["names"]) == 0 {
					t.Fatal("subset failed")
				}
				return
			}
			if r.Pass || r.Error == "internal exam error" || r.Error == "process cleanup failed" {
				t.Fatal("fault escaped or exam error")
			}
			if _, num, ok := strings.Cut(mode, "-"); ok {
				i, _ := strconv.Atoi(num)
				if r.Operation != p.Op(i).String() || r.Error != "wrong answer" || len(r.RequestSHA256) != 64 || r.Input != "" || !r.Shortened {
					t.Fatal("wrong failure")
				}
			}
			if (mode == "silent" || mode == "stalled") && !strings.Contains(r.Error, "too slow") {
				t.Fatal("missing speed diagnosis")
			}
			if mode == "unloaded" && (r.Suite != "fresh" || r.Error != "wrong answer") {
				t.Fatal("did not test unloaded tables")
			}
			if mode == "first" && (r.Suite != "fresh" || r.Operation != "names" || r.Error != "wrong answer") {
				t.Fatal("did not catch first decision")
			}
			if slices.Contains([]string{"partial", "oversize", "framing"}, mode) && r.Suite != "end" {
				t.Fatal("did not reach framing test")
			}
		})
	}
}
