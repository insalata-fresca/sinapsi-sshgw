//go:build stage1oracle

// Command gate-bench-ref is the Go reference filter for the Rattle Corridor
// Stage 1 wire protocol.
package main

import (
	"os"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1"
)

func main() { os.Exit(stage1.Serve(os.Stdin, os.Stdout)) }
