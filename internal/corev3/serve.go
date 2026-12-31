package corev3

import (
	"bufio"
	"encoding/binary"
	"io"
)

// Serve runs the frame loop of section 11.1 and returns the exit code.
func Serve(in io.Reader, out io.Writer, core func([]byte) []byte) int {
	w := bufio.NewWriter(out)
	for {
		var head [4]byte
		if _, err := io.ReadFull(in, head[:]); err == io.EOF {
			return 0
		} else if err != nil {
			return 2
		}
		n := binary.BigEndian.Uint32(head[:])
		if n == 0 || n > MaxFrame {
			return 2
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(in, body); err != nil {
			return 2
		}
		b := core(body)
		binary.BigEndian.PutUint32(head[:], uint32(len(b)))
		if _, err := w.Write(head[:]); err != nil {
			return 2
		}
		if _, err := w.Write(b); err != nil {
			return 2
		}
		if w.Flush() != nil {
			return 2
		}
	}
}
