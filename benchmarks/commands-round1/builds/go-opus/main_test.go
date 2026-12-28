package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os/exec"
	"testing"
	"testing/iotest"
	"time"

	"commands/core"
)

// The program that build.sh made; check.sh builds it before the tests.
const program = "out/commands"

func frame(body []byte) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...)
}

// question is the frame of section 9.4, answer the response of its row "none".
var (
	question = []byte("\x01\x00\x00\x00\x01\x00\x01\x00\x04demo\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x01\x00\x01\x00\x04demo")
	answer   = []byte("\x00\x00\x01\x00\x00\x00\xFF\xFF\x00\x00")
)

// run gives the input to serve and to the program. Both must agree.
func run(t *testing.T, input []byte) (output []byte, code int) {
	t.Helper()
	var out bytes.Buffer
	code = serve(bytes.NewReader(input), &out)
	command := exec.Command(program)
	command.Stdin = bytes.NewReader(input)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	if command.ProcessState.ExitCode() != code || !bytes.Equal(stdout.Bytes(), out.Bytes()) || stderr.Len() > 0 {
		t.Fatalf("program: exit %d, % x, %s\nserve: exit %d, % x", command.ProcessState.ExitCode(), stdout.Bytes(), stderr.Bytes(), code, out.Bytes())
	}
	return out.Bytes(), code
}

func expect(t *testing.T, name string, input, output []byte, code int) {
	t.Helper()
	if got, gotCode := run(t, input); gotCode != code || !bytes.Equal(got, output) {
		t.Errorf("%s: exit %d, want %d, output % x, want % x", name, gotCode, code, got, output)
	}
}

// TestLengths has the rows of section 9.5 and the borders of the length (W1, W3).
func TestLengths(t *testing.T) {
	for _, c := range []struct {
		length   int
		response []byte
		code     int
	}{
		{0, nil, 2}, {1, frame([]byte{2}), 0}, {255, frame([]byte{2}), 0}, {65537, frame([]byte{2}), 0},
		{262143, frame([]byte{2}), 0}, {262144, frame([]byte{2}), 0}, {262145, nil, 2}, {1 << 24, nil, 2},
	} {
		expect(t, "one frame", frame(make([]byte, c.length)), c.response, c.code)
	}
	good := frame(question)
	for _, length := range []string{"\x00\x00\x00\x00", "\x00\x04\x00\x01", "\xFF\xFF\xFF\xFF", "\x80\x00\x00\x01"} {
		input := append(append(bytes.Clone(good), length...), good...)
		expect(t, "a wrong length after a frame", input, frame(answer), 2)
	}
}

// TestSequence: responses come in order, every status leaves the next frame
// alone, and the core gets each body as it is (W1, W4, W5).
func TestSequence(t *testing.T) {
	expect(t, "no frame", nil, nil, 0)
	expect(t, "the frame of the specification", frame(question), frame(answer), 0)
	bodies := [][]byte{question, {2}, question[:20], append(bytes.Clone(question), 0), question, {1}, bytes.Repeat([]byte{1}, 262144), question}
	var input, output []byte
	for _, body := range bodies {
		input = append(input, frame(body)...)
		output = append(output, frame(core.Answer(body))...)
	}
	expect(t, "many frames", input, output, 0)
	for name, reader := range map[string]io.Reader{"one byte": iotest.OneByteReader(bytes.NewReader(input[:2000])),
		"halves": iotest.HalfReader(bytes.NewReader(input)), "data with EOF": iotest.DataErrReader(bytes.NewReader(input))} {
		var out bytes.Buffer
		code := serve(reader, &out)
		want, wantCode := output, 0
		if name == "one byte" {
			want, wantCode = run(t, input[:2000])
		}
		if code != wantCode || !bytes.Equal(out.Bytes(), want) {
			t.Errorf("%s: exit %d", name, code)
		}
	}
}

// TestCuts ends the input after every byte of two frames (W2, W3).
func TestCuts(t *testing.T) {
	one := frame(question)
	input := append(bytes.Clone(one), one...)
	for n := range len(input) + 1 {
		code := 2
		if n%len(one) == 0 {
			code = 0
		}
		expect(t, "cut", input[:n], bytes.Repeat(frame(answer), n/len(one)), code)
	}
}

// TestFlush asks the running program again only after its answer (W4).
func TestFlush(t *testing.T) {
	command := exec.Command(program)
	in, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	watchdog := time.AfterFunc(20*time.Second, func() { command.Process.Kill() })
	defer watchdog.Stop()
	for range 100 {
		if _, err := in.Write(frame(question)); err != nil {
			t.Fatal(err)
		}
		got := make([]byte, len(frame(answer)))
		if _, err := io.ReadFull(out, got); err != nil || !bytes.Equal(got, frame(answer)) {
			t.Fatalf("% x, %v", got, err)
		}
	}
	in.Close()
	if rest, _ := io.ReadAll(out); len(rest) > 0 {
		t.Errorf("% x after the last answer", rest)
	}
	if err := command.Wait(); err != nil {
		t.Error(err)
	}
}

type fullWriter struct{}

func (fullWriter) Write([]byte) (int, error) { return 0, io.ErrShortWrite }

func TestWriteError(t *testing.T) {
	if code := serve(bytes.NewReader(frame(question)), fullWriter{}); code != 1 {
		t.Errorf("exit %d", code)
	}
}
