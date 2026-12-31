// Command core-v4 answers protocol 4 on standard input and output.
package main

import (
	"os"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

func main() { os.Exit(corev3.Serve(os.Stdin, os.Stdout, corev3.Core4)) }
