// Command commands answers request frames from standard input on standard
// output, one response frame per request (section 7.1 of the specification).
package main

import (
	"bufio"
	"encoding/binary"
	"io"
	"os"

	"commands/core"
)

// maxBody is the largest valid length of a frame body; the smallest is 1.
const maxBody = 262144

const (
	exitClean = 0 // end of input between two frames
	exitWrite = 1 // the response could not be written
	exitFrame = 2 // wrong length, or end of input inside a frame
)

func main() {
	os.Exit(serve(os.Stdin, os.Stdout))
}

// serve is the wrapper: it hands every body to core.Answer and returns the exit
// code. out is written without a buffer, so a response is out before the next
// length is looked at.
func serve(in io.Reader, out io.Writer) int {
	input := bufio.NewReader(in)
	for {
		var header [4]byte
		if _, err := io.ReadFull(input, header[:]); err == io.EOF {
			return exitClean
		} else if err != nil {
			return exitFrame
		}
		length := binary.BigEndian.Uint32(header[:])
		if length < 1 || length > maxBody {
			return exitFrame
		}
		body := make([]byte, length)
		if _, err := io.ReadFull(input, body); err != nil {
			return exitFrame
		}
		response := core.Answer(body)
		frame := binary.BigEndian.AppendUint32(nil, uint32(len(response)))
		if _, err := out.Write(append(frame, response...)); err != nil {
			return exitWrite
		}
	}
}
