// Command rules-check validates one rule file and prints its exact digest.
package main

import (
	"crypto/sha256"
	"fmt"
	"log"
	"os"

	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		log.Fatal("usage: rules-check FILE")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	if _, err = rules.Load(data); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("%x  %s\n", sha256.Sum256(data), os.Args[1])
}
