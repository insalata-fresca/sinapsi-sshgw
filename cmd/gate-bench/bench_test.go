//go:build stage1oracle

package main

import (
	"bytes"
	"fmt"
	"os"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1"
)

func TestReferenceMatchesSpecificationExamples(t *testing.T) {
	for _, k := range specCases() {
		if why := k.Check(stage1.Core(k.Request)); why != "" {
			t.Errorf("%s: %s", k.Name, why)
		}
	}
}

func TestHeldoutIsReproducibleAndDiverse(t *testing.T) {
	data, counts := generateHeldout()
	committed, err := os.ReadFile("../../testdata/stage1-heldout.bin")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, committed) {
		t.Fatal("testdata/stage1-heldout.bin differs from the generator output")
	}
	var want []string
	for status := 1; status <= 5; status++ {
		want = append(want, fmt.Sprintf("status %d", status))
	}
	for verdict := 0; verdict <= 8; verdict++ {
		want = append(want, fmt.Sprintf("path verdict %d", verdict))
	}
	for code := 0; code <= 11; code++ {
		want = append(want, fmt.Sprintf("lex code %d", code))
	}
	want = append(want, "decision 2 kind 0 cause 0", "decision 1 kind 0 cause 0", "decision 0 kind 1 cause 0",
		"decision 0 kind 1 cause 3", "decision 0 kind 2 cause 0", "decision 0 kind 2 cause 1",
		"decision 0 kind 2 cause 2", "decision 0 kind 2 cause 3", "decision 0 kind 2 cause 4")
	for _, k := range want {
		if counts[k] == 0 {
			t.Errorf("held-out set has no %q case", k)
		}
	}
}
