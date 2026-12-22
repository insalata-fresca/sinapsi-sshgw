//go:build stage1oracle

// Command gate-bench scores a Stage 1 filter executable against the Go
// reference. Run it from the repository root.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"
)

type scorecard struct {
	Candidate       string   `json:"candidate"`
	CandidateSHA256 string   `json:"candidateSha256"`
	HeldoutSHA256   string   `json:"heldoutSha256,omitempty"`
	FuzzSeed        uint64   `json:"fuzzSeed"`
	FuzzIterations  int      `json:"fuzzIterations"`
	Pass            bool     `json:"pass"`
	Suites          []*Suite `json:"suites"`
}

func fileSum(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func main() {
	var (
		binary       = flag.String("candidate", "", "filter executable to score")
		suites       = flag.String("suites", "spec,golden,heldout,fuzz", "comma-separated suites")
		goldenDir    = flag.String("golden", "internal/gate/testdata/golden", "historical corpus directory")
		heldout      = flag.String("heldout", "testdata/stage1-heldout.bin", "held-out test set")
		genHeldout   = flag.Bool("gen-heldout", false, "write the held-out test set and exit")
		fuzzIters    = flag.Int("fuzz-iters", 5000, "fuzz iterations")
		fuzzSeed     = flag.Uint64("fuzz-seed", 1, "fuzz seed")
		frameTimeout = flag.Duration("frame-timeout", 2*time.Second, "limit per response")
		totalTimeout = flag.Duration("total-timeout", 10*time.Minute, "limit for the whole run")
		jsonPath     = flag.String("json", "", "write the JSON scorecard here ('-' for stdout)")
	)
	flag.Parse()
	fail := func(err error) {
		fmt.Fprintln(os.Stderr, "gate-bench:", err)
		os.Exit(2)
	}
	if *genHeldout {
		data, counts := generateHeldout()
		if err := os.WriteFile(*heldout, data, 0o644); err != nil {
			fail(err)
		}
		fmt.Printf("%s: seed %d, %d cases, sha256 %x\n%s\n", *heldout, heldoutSeed, heldoutCases, sha256.Sum256(data), describe(counts))
		return
	}
	if *binary == "" {
		fail(fmt.Errorf("--candidate is required; extra candidate arguments follow the flags"))
	}
	argv := append([]string{*binary}, flag.Args()...)
	ctx, cancel := context.WithTimeout(context.Background(), *totalTimeout)
	defer cancel()

	card := &scorecard{Candidate: strings.Join(argv, " "), CandidateSHA256: fileSum(*binary),
		FuzzSeed: *fuzzSeed, FuzzIterations: *fuzzIters, Pass: true}
	for _, name := range strings.Split(*suites, ",") {
		s := &Suite{Name: name, ByOpcode: tallies{}}
		c := &candidate{argv: argv, frameTimeout: *frameTimeout, deadline: ctx}
		start := time.Now()
		var err error
		switch name {
		case "spec":
			for _, k := range specCases() {
				// The reference is judged against the specification text too.
				if now, ok := oracle(s, k.Request); ok {
					if why := k.Check(now); why != "" {
						s.OracleErrors++
						s.sample("specification defect, %s: reference: %s", k.Name, why)
					}
				}
				c.run(s, k)
			}
			c.finish(s)
			c.framingCases(s)
		case "golden":
			err = goldenSuite(c, s, *goldenDir)
		case "heldout":
			card.HeldoutSHA256 = fileSum(*heldout)
			err = heldoutSuite(c, s, *heldout)
		case "fuzz":
			g := newGenerator(*fuzzSeed)
			for i := range *fuzzIters {
				c.differential(s, fmt.Sprintf("seed %d iteration %d", *fuzzSeed, i), g.fuzz())
			}
		default:
			err = fmt.Errorf("unknown suite %q", name)
		}
		if err != nil {
			fail(err)
		}
		c.finish(s)
		s.Seconds = time.Since(start).Seconds()
		card.Pass = card.Pass && s.Clean()
		card.Suites = append(card.Suites, s)
	}

	table := os.Stdout
	if *jsonPath == "-" {
		table = os.Stderr
	}
	w := tabwriter.NewWriter(table, 0, 4, 2, ' ', tabwriter.AlignRight)
	fmt.Fprintln(w, "suite\tcases\tpassed\tmismatch\tcrash\teof\ttimeout\tprotocol\tnot run\tref err\tlooser\tseconds\t")
	for _, s := range card.Suites {
		fmt.Fprintf(w, "%s\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%d\t%.1f\t\n", s.Name, s.Cases, s.Passed, s.Mismatches,
			s.Crashes, s.EOFs, s.Timeouts, s.ProtocolErrors, s.NotRun, s.OracleErrors, s.Looser, s.Seconds)
	}
	_ = w.Flush()
	for _, s := range card.Suites {
		for _, note := range s.Notes {
			fmt.Fprintf(table, "[%s] %s\n", s.Name, note)
		}
		for _, sample := range s.Samples {
			fmt.Fprintf(table, "[%s] FAIL %s\n", s.Name, sample)
		}
	}
	fmt.Fprintf(table, "result: %s\n", map[bool]string{true: "PASS", false: "FAIL"}[card.Pass])

	if *jsonPath != "" {
		data, err := json.MarshalIndent(card, "", "  ")
		if err != nil {
			fail(err)
		}
		data = append(data, '\n')
		if *jsonPath == "-" {
			_, err = os.Stdout.Write(data)
		} else {
			err = os.WriteFile(*jsonPath, data, 0o644)
		}
		if err != nil {
			fail(err)
		}
	}
	if !card.Pass {
		os.Exit(1)
	}
}
