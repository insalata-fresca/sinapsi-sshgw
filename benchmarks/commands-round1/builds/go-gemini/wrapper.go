package commands

import (
	"bufio"
	"encoding/binary"
	"io"
)

// Run reads framed requests from r and writes framed responses to w.
// It returns exit code 0 on clean EOF between frames, or 2 on framing/IO error.
func Run(r io.Reader, w io.Writer) int {
	br := bufio.NewReaderSize(r, 64*1024)
	bw := bufio.NewWriterSize(w, 64*1024)

	var lenBuf [4]byte
	var bodyBuf []byte

	for {
		_, err := io.ReadFull(br, lenBuf[:])
		if err == io.EOF {
			return 0
		}
		if err != nil {
			return 2
		}

		frameLen := binary.BigEndian.Uint32(lenBuf[:])
		if frameLen == 0 || frameLen > MaxFrameLen {
			return 2
		}

		if cap(bodyBuf) < int(frameLen) {
			bodyBuf = make([]byte, frameLen)
		} else {
			bodyBuf = bodyBuf[:frameLen]
		}

		if _, err := io.ReadFull(br, bodyBuf); err != nil {
			return 2
		}

		resp := Process(bodyBuf)

		var respLen [4]byte
		binary.BigEndian.PutUint32(respLen[:], uint32(len(resp)))
		if _, err := bw.Write(respLen[:]); err != nil {
			return 2
		}
		if _, err := bw.Write(resp); err != nil {
			return 2
		}
		if err := bw.Flush(); err != nil {
			return 2
		}
	}
}
