// Command core-go serves the built-in decision engine over standard streams.
package main

import (
	"context"
	"encoding/binary"
	"io"
	"os"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func main() { os.Exit(serve(os.Stdin, os.Stdout)) }

func serve(in io.Reader, out io.Writer) int {
	var header [4]byte
	for {
		if _, err := io.ReadFull(in, header[:]); err == io.EOF {
			return 0
		} else if err != nil {
			return 2
		}
		n := binary.BigEndian.Uint32(header[:])
		if n == 0 || n > p.MaxFrame {
			return 2
		}
		b := make([]byte, n)
		if _, err := io.ReadFull(in, b); err != nil {
			return 2
		}
		reply, err := (core.GoCore{}).Exchange(context.Background(), b)
		if err != nil {
			return 1
		}
		binary.BigEndian.PutUint32(header[:], uint32(len(reply)))
		if _, err = out.Write(header[:]); err != nil {
			return 1
		}
		if _, err = out.Write(reply); err != nil {
			return 1
		}
	}
}
