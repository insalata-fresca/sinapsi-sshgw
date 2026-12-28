package main

import (
	"os"

	"commands"
)

func main() {
	os.Exit(commands.Run(os.Stdin, os.Stdout))
}
