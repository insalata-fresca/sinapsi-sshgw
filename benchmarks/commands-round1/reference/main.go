package main

import (
	"bufio"
	"encoding/binary"
	"flag"
	"io"
	"os"
)

func main() {
	program := flag.String("score", "", "program to compare with this one")
	n := flag.Int("n", 100000, "made questions per suite")
	seed := flag.Uint64("seed", 1, "seed")
	show := flag.Int("show", 0, "wrong answers to print, never for a blind builder")
	flag.Parse()
	if *program != "" {
		if !score(*program, *n, *seed, *show) {
			os.Exit(1)
		}
		return
	}
	os.Exit(serve(os.Stdin, os.Stdout))
}

func serve(in io.Reader, out io.Writer) int {
	r, w := bufio.NewReader(in), bufio.NewWriter(out)
	var head [4]byte
	for {
		if _, err := io.ReadFull(r, head[:]); err == io.EOF {
			return 0
		} else if err != nil {
			return 2
		}
		n := binary.BigEndian.Uint32(head[:])
		if n == 0 || n > maxFrame {
			return 2
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(r, body); err != nil {
			return 2
		}
		answer := Core(body)
		w.Write(binary.BigEndian.AppendUint32(nil, uint32(len(answer))))
		w.Write(answer)
		if w.Flush() != nil {
			return 1
		}
	}
}
