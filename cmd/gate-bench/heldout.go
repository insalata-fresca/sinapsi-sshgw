//go:build stage1oracle

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1"
)

// The held-out file is a sequence of frame pairs: request, expected response.
const (
	heldoutSeed  = 2026122101
	heldoutCases = 4000
)

// outcome labels a reference response for the diversity report.
func outcome(request, response []byte) string {
	if response[0] != stage1.StatusOK {
		return fmt.Sprintf("status %d", response[0])
	}
	switch request[0] {
	case stage1.OpEvaluate:
		return fmt.Sprintf("path verdict %d", response[1])
	case stage1.OpLex:
		return fmt.Sprintf("lex code %d", response[1])
	default:
		return fmt.Sprintf("decision %d kind %d cause %d", response[1], response[3], response[4])
	}
}

func generateHeldout() ([]byte, map[string]int) {
	g := newGenerator(heldoutSeed)
	var out bytes.Buffer
	seen := map[string]bool{}
	counts := map[string]int{}
	for len(seen) < heldoutCases {
		request := g.structured()
		if seen[string(request)] {
			continue
		}
		seen[string(request)] = true
		response := stage1.Core(request)
		counts[outcome(request, response)]++
		out.Write(stage1.Frame(request))
		out.Write(stage1.Frame(response))
	}
	return out.Bytes(), counts
}

func describe(counts map[string]int) string {
	keys := make([]string, 0, len(counts))
	for k := range counts {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for i, k := range keys {
		keys[i] = fmt.Sprintf("%s: %d", k, counts[k])
	}
	return strings.Join(keys, "; ")
}

func readFrame(r io.Reader) ([]byte, error) {
	var header [4]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, err
	}
	n := binary.BigEndian.Uint32(header[:])
	if n == 0 || n > stage1.MaxFrame {
		return nil, fmt.Errorf("frame length %d", n)
	}
	b := make([]byte, n)
	_, err := io.ReadFull(r, b)
	return b, err
}

func heldoutSuite(c *candidate, s *Suite, path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	counts := map[string]int{}
	r := bytes.NewReader(data)
	for i := 1; ; i++ {
		request, err := readFrame(r)
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		want, err := readFrame(r)
		if err != nil {
			return fmt.Errorf("case %d: %w", i, err)
		}
		// The reference must still agree with the frozen expectation.
		if now, ok := oracle(s, request); ok && !bytes.Equal(now, want) {
			s.OracleErrors++
			s.sample("case %d: reference drifted from the frozen response", i)
		}
		counts[outcome(request, want)]++
		c.run(s, Case{fmt.Sprintf("case %d", i), request, exact(want)})
	}
	s.Notes = append(s.Notes, describe(counts))
	return nil
}
