package commands

import (
	"bytes"
	"encoding/binary"
	"io"
	"os/exec"
	"testing"
)

type oneByteReader struct {
	data []byte
	pos  int
}

func (r *oneByteReader) Read(p []byte) (int, error) {
	if r.pos >= len(r.data) {
		return 0, io.EOF
	}
	if len(p) == 0 {
		return 0, nil
	}
	p[0] = r.data[r.pos]
	r.pos++
	return 1, nil
}

func TestWrapperW1ToW5(t *testing.T) {
	// W2: empty input -> exit 0, empty output
	var out bytes.Buffer
	if code := Run(bytes.NewReader(nil), &out); code != 0 || out.Len() != 0 {
		t.Fatalf("W2 empty: code=%d out=%x", code, out.Bytes())
	}

	req1 := encodeRequest(specTable(), [][]string{{"demo", "/a"}})
	req2 := []byte{0x02, 0xAA, 0xBB}
	req3 := encodeRequest(Table{Nodes: []Node{{Path: []string{"x"}, Kind: KindLeaf}}}, [][]string{{"x"}})

	// W1 + W5: multi-frame via 1-byte-at-a-time reader
	stream := append(frameBytes(req1), frameBytes(req2)...)
	stream = append(stream, frameBytes(req3)...)
	out.Reset()
	if code := Run(&oneByteReader{data: stream}, &out); code != 0 {
		t.Fatalf("W1 multi-frame 1-byte reader: code=%d", code)
	}
	want := append(frameBytes(Process(req1)), frameBytes(Process(req2))...)
	want = append(want, frameBytes(Process(req3))...)
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("W5 mismatch:\n got:  %x\n want: %x", out.Bytes(), want)
	}

	// W3: EOF inside length (1, 2, 3 bytes)
	for cut := 1; cut <= 3; cut++ {
		out.Reset()
		if code := Run(bytes.NewReader(stream[:cut]), &out); code != 2 || out.Len() != 0 {
			t.Fatalf("W3 cut len %d: code=%d out=%x", cut, code, out.Bytes())
		}
	}

	// W3: EOF inside body
	f1 := frameBytes(req1)
	for _, cut := range []int{4, 5, len(f1) - 1} {
		out.Reset()
		if code := Run(bytes.NewReader(f1[:cut]), &out); code != 2 || out.Len() != 0 {
			t.Fatalf("W3 cut body %d: code=%d out=%x", cut, code, out.Bytes())
		}
	}

	// W3: Valid frame 1 followed by bad length 0 -> frame 1 written, no response for frame 2, exit 2
	var badSecond []byte
	badSecond = append(badSecond, f1...)
	badSecond = binary.BigEndian.AppendUint32(badSecond, 0)
	out.Reset()
	if code := Run(bytes.NewReader(badSecond), &out); code != 2 {
		t.Fatalf("W3 valid+len0: code=%d", code)
	}
	if !bytes.Equal(out.Bytes(), frameBytes(Process(req1))) {
		t.Fatalf("W3 valid+len0 output: got %x", out.Bytes())
	}

	// W3: Valid frame 1 followed by truncated frame 2 -> frame 1 written, no response for frame 2, exit 2
	truncSecond := append(append([]byte(nil), f1...), f1[:len(f1)-1]...)
	out.Reset()
	if code := Run(bytes.NewReader(truncSecond), &out); code != 2 {
		t.Fatalf("W3 valid+trunc: code=%d", code)
	}
	if !bytes.Equal(out.Bytes(), frameBytes(Process(req1))) {
		t.Fatalf("W3 valid+trunc output: got %x", out.Bytes())
	}

	// W3: length = 0xFFFFFFFF -> exit 2
	out.Reset()
	if code := Run(bytes.NewReader([]byte{0xFF, 0xFF, 0xFF, 0xFF}), &out); code != 2 || out.Len() != 0 {
		t.Fatalf("W3 0xFFFFFFFF: code=%d out=%x", code, out.Bytes())
	}

	// W4: Interactive flushing before next frame length is sent (using io.Pipe)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	done := make(chan int, 1)
	go func() {
		done <- Run(inR, outW)
		outW.Close()
	}()

	readResp := func() []byte {
		t.Helper()
		var lb [4]byte
		if _, err := io.ReadFull(outR, lb[:]); err != nil {
			t.Fatalf("W4 read len: %v", err)
		}
		n := binary.BigEndian.Uint32(lb[:])
		body := make([]byte, n)
		if _, err := io.ReadFull(outR, body); err != nil {
			t.Fatalf("W4 read body: %v", err)
		}
		return body
	}

	if _, err := inW.Write(frameBytes(req1)); err != nil {
		t.Fatal(err)
	}
	if got := readResp(); !bytes.Equal(got, Process(req1)) {
		t.Fatalf("W4 resp1 mismatch")
	}
	if _, err := inW.Write(frameBytes(req2)); err != nil {
		t.Fatal(err)
	}
	if got := readResp(); !bytes.Equal(got, Process(req2)) {
		t.Fatalf("W4 resp2 mismatch")
	}
	inW.Close()
	if code := <-done; code != 0 {
		t.Fatalf("W4 exit code=%d, want 0", code)
	}

	// Failing writer returns exit code 2
	if code := Run(bytes.NewReader(frameBytes(req1)), failWriter{}); code != 2 {
		t.Fatalf("failing writer: code=%d, want 2", code)
	}
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestBinaryEndToEnd(t *testing.T) {
	// Test the built binary out/commands directly via pipes for W1-W5 and 9.5 lengths.
	bin := "./out/commands"

	// Interactive pipe test against real binary
	cmd := exec.Command(bin)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Skipf("binary %s not built yet: %v", bin, err)
	}

	req := encodeRequest(specTable(), [][]string{{"demo", "--wipe", "/a"}, {"scan", "-r", "p"}})
	if _, err := stdin.Write(frameBytes(req)); err != nil {
		t.Fatal(err)
	}
	var lb [4]byte
	if _, err := io.ReadFull(stdout, lb[:]); err != nil {
		t.Fatalf("read len from binary: %v", err)
	}
	respBody := make([]byte, binary.BigEndian.Uint32(lb[:]))
	if _, err := io.ReadFull(stdout, respBody); err != nil {
		t.Fatalf("read body from binary: %v", err)
	}
	if !bytes.Equal(respBody, Process(req)) {
		t.Fatalf("binary response mismatch: got %x, want %x", respBody, Process(req))
	}

	// Send max-size 262144 frame of zeros -> expects 0x02
	maxFrame := make([]byte, 4+MaxFrameLen)
	binary.BigEndian.PutUint32(maxFrame[:4], MaxFrameLen)
	if _, err := stdin.Write(maxFrame); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(stdout, lb[:]); err != nil {
		t.Fatal(err)
	}
	resp2 := make([]byte, binary.BigEndian.Uint32(lb[:]))
	if _, err := io.ReadFull(stdout, resp2); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(resp2, []byte{StatusUnknownOpcode}) {
		t.Fatalf("binary 262144 frame: got %x, want 02", resp2)
	}

	stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("binary exited with error: %v (stderr=%q)", err, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("binary wrote to stderr: %q", stderr.String())
	}

	// Test invalid length 262145 -> exit code 2, empty stdout
	cmd2 := exec.Command(bin)
	badIn := make([]byte, 4+MaxFrameLen+1)
	binary.BigEndian.PutUint32(badIn[:4], MaxFrameLen+1)
	cmd2.Stdin = bytes.NewReader(badIn)
	out2, err := cmd2.Output()
	if err == nil {
		t.Fatalf("expected exit 2 for length 262145, got exit 0")
	}
	exitErr, ok := err.(*exec.ExitError)
	if !ok || exitErr.ExitCode() != 2 {
		t.Fatalf("expected exit 2, got %v", err)
	}
	if len(out2) != 0 {
		t.Fatalf("expected no output for invalid length, got %x", out2)
	}
}
