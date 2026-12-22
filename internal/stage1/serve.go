//go:build stage1oracle

package stage1

import (
	"bufio"
	"encoding/binary"
	"io"
)

// Serve is the wrapper of spec section 7.1. It returns the process exit code:
// 0 at end of input on a frame boundary, 2 on a framing error, 1 on I/O failure.
func Serve(in io.Reader, out io.Writer) int {
	r, w := bufio.NewReader(in), bufio.NewWriter(out)
	var header [4]byte
	for {
		if _, err := io.ReadFull(r, header[:]); err == io.EOF {
			return 0
		} else if err != nil {
			return 2
		}
		n := binary.BigEndian.Uint32(header[:])
		if n == 0 || n > MaxFrame {
			return 2
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			return 2
		}
		if _, err := w.Write(Frame(Core(body))); err != nil {
			return 1
		}
		if err := w.Flush(); err != nil {
			return 1
		}
	}
}

// Frame prefixes body with its length.
func Frame(body []byte) []byte {
	return append(binary.BigEndian.AppendUint32(nil, uint32(len(body))), body...)
}
