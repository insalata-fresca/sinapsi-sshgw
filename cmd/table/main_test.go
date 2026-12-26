package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"os/exec"
	"strings"
	"testing"

	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

func TestTableCommand(t *testing.T) {
	if len(os.Args) >= 3 && os.Args[2] == "--" {
		os.Args = append([]string{os.Args[0]}, os.Args[3:]...)
		main()
		os.Exit(0)
	}
	run := func(data string, check bool, want int) []byte {
		t.Helper()
		path := t.TempDir() + "/rules.txt"
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		args := []string{"-test.run=^TestTableCommand$", "--"}
		if check {
			args = append(args, "-check")
		}
		cmd := exec.Command(os.Args[0], append(args, path)...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != want {
			t.Fatalf("want exit %d, got %v, %v, %s", want, cmd.ProcessState, err, stderr.String())
		}
		if want == 0 && stderr.Len() != 0 || want != 0 && !strings.Contains(stderr.String(), path+":1:") {
			t.Errorf("unexpected stderr %q", stderr.String())
		}
		if (check || want != 0) && len(out) != 0 {
			t.Errorf("unexpected %d output bytes", len(out))
		}
		return out
	}
	const good = "tool demo\nsource manual\ntrial none: example\nrow demo : leaf 0-0\npass demo\nrefuse demo -x\n"
	for _, check := range []bool{false, true} {
		run("policy protected relative\n", check, 1)
		frame := run(good, check, 0)
		if !check && (len(frame) < 5 || int(binary.BigEndian.Uint32(frame)) != len(frame)-4 ||
			frame[4] != c.TableOp || c.Core(frame[4:])[0] != c.OK) {
			t.Fatal("expected one complete table request")
		}
	}
}
