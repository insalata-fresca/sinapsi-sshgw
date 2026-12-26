package main

import (
	"bytes"
	"encoding/binary"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"io"
	"testing"
)

func TestLoop(t *testing.T) {
	header := func(n uint32) []byte { return binary.BigEndian.AppendUint32(nil, n) }
	for _, tc := range []struct {
		b    []byte
		exit int
	}{
		{nil, 0}, {[]byte{0}, 2}, {header(0), 2}, {header(corev3.MaxFrame + 1), 2}, {append(header(2), 1), 2},
	} {
		var buf bytes.Buffer
		if loop(bytes.NewReader(tc.b), &buf, corev3.Core) != tc.exit || buf.Len() != 0 {
			t.Fatal(tc)
		}
	}
	b := append(header(corev3.MaxFrame), make([]byte, corev3.MaxFrame)...)
	b = append(b, append(header(1), corev3.Hello)...)
	var buf bytes.Buffer
	if loop(bytes.NewReader(b), &buf, corev3.Core) != 0 || !bytes.Equal(buf.Bytes(), []byte{0, 0, 0, 1, 2, 0, 0, 0, 1, 1}) {
		t.Fatal(buf.Bytes())
	}
}

// A reader with one frame per read cycle checks that replies are flushed
// before requesting another header.
type steps struct {
	frames  [][]byte
	output  *bytes.Buffer
	replies int
	t       *testing.T
}

func (s *steps) Read(p []byte) (int, error) {
	if s.output.Len() != s.replies*5 {
		s.t.Fatalf("reply %d was not flushed", s.replies)
	}
	if len(s.frames) == 0 {
		return 0, io.EOF
	}
	n := copy(p, s.frames[0])
	s.frames[0] = s.frames[0][n:]
	if len(s.frames[0]) == 0 {
		s.frames = s.frames[1:]
		s.replies++
	}
	return n, nil
}

type closedOutput struct{}

func (closedOutput) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }
func TestFrameOrder(t *testing.T) {
	var out bytes.Buffer
	s := steps{frames: [][]byte{{0, 0, 0, 1, 1}, {0, 0, 0, 1, corev3.Hello}, {0, 0, 0, 1, 2}}, output: &out, t: t}
	if loop(&s, &out, corev3.Core) != 0 || !bytes.Equal(out.Bytes(), []byte{0, 0, 0, 1, 2, 0, 0, 0, 1, 1, 0, 0, 0, 1, 2}) {
		t.Fatal(out.Bytes())
	}
	for _, size := range []int{1, 4097} {
		if loop(bytes.NewReader([]byte{0, 0, 0, 1, 0}), closedOutput{}, func([]byte) []byte { return make([]byte, size) }) != 2 {
			t.Fatal(size)
		}
	}
}
