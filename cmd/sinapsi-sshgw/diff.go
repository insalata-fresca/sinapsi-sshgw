package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshgw"
)

func runDiff(args []string, out, stderr io.Writer) int {
	var options sshgw.DiffOptions
	var format, failOn string
	flags := flag.NewFlagSet("sinapsi-sshgw diff", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&options.OldRules, "old-rules", "", "old rule directory")
	flags.StringVar(&options.NewRules, "new-rules", "", "new rule directory")
	flags.StringVar(&options.OldServers, "old-servers", "", "old server registry")
	flags.StringVar(&options.NewServers, "new-servers", "", "new server registry")
	flags.StringVar(&options.OldSite, "old-site", "", "old site policy")
	flags.StringVar(&options.NewSite, "new-site", "", "new site policy")
	flags.StringVar(&options.Corpus, "corpus", "", "JSONL corpus")
	flags.StringVar(&options.OldDecisions, "old-decisions", "", "JSONL replay decisions in place of old rules")
	flags.StringVar(&options.Details, "details", "", "new private JSONL file for per-question outcomes")
	flags.StringVar(&format, "format", "text", "report format (text or json)")
	flags.StringVar(&failOn, "fail-on", "", "exit 3 on widening or any change")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 1
	}
	bad := func(message string) int {
		fmt.Fprintln(stderr, "diff:", message)
		return 1
	}
	if flags.NArg() != 0 {
		return bad("unexpected positional arguments")
	}
	if format != "text" && format != "json" {
		return bad("--format must be text or json")
	}
	switch failOn {
	case "", "widening", "any":
	default:
		return bad("--fail-on must be widening or any")
	}
	report, err := sshgw.Diff(options)
	if err != nil {
		return bad(err.Error())
	}
	if err := report.Write(out, format); err != nil {
		return bad("cannot write report")
	}
	if failOn == "widening" && report.Widening() || failOn == "any" && report.Changed() {
		return 3
	}
	return 0
}
