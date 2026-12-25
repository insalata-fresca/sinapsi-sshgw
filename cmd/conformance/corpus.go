//go:build linux

package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func fixture(path, sum string) *bytes.Reader {
	data, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != sum {
		fail("missing or changed corpus: run from the repository root")
	}
	return bytes.NewReader(data)
}

func (e *exam) heldout() {
	if !e.selected(1) && !e.selected(2) && !e.selected(3) {
		return
	}
	r := fixture("testdata/stage1-heldout.bin", "ebf0c1c23445b99a2a7337370a4353fae74df3159931f37c21a29672f93e1582")
	for range 4000 {
		q, err := readBody(r, p.MaxStage1Frame)
		want, err2 := readBody(r, p.MaxStage1Frame)
		if err != nil || err2 != nil {
			fail("invalid frame pair")
		}
		// Stage 1 treated two now-assigned opcodes as unknown.
		if want[0] == byte(p.StatusUnknownOpcode) && (q[0] == byte(p.OpHello) || q[0] >= 4 && q[0] <= 8) {
			continue
		}
		e.check("heldout", "heldout", q, want)
	}
	if r.Len() != 0 {
		fail("extra fixture data")
	}
}

// Same policies as internal/gate/golden_test.go.
var configs = []gate.PolicyConfig{
	{},
	{Allow: []string{"/var/log/**", "/etc/*.env", "/unicode/?", "/unicode/check/K", "/unicode/check/Σ", "/unicode/check/I", "/unicode/check/𐐀", "/literal/[a]+.log", "/single/*"}, Deny: []string{"/var/log/secret/**", "/var/log/*.key", "/etc/config.env"}},
	{Deny: []string{"/var/log/**", "/data/**", "**/local-confidential/*", "/unicode/check/K"}},
}

type vector struct {
	Input     string
	Evaluate  []struct{ CanonicalPath, Refusal string }
	Authorize []struct{ Decision, Tier, Deny byte }
}

func (e *exam) legacy() {
	r := fixture("internal/gate/testdata/golden/vectors.jsonl.gz", "3f551cc52bc428088c6d6d29e1f023ed61c5963ec114dae84018f5a8c5ed4563")
	gz, err := gzip.NewReader(r)
	if err != nil {
		fail("invalid corpus")
	}
	defer gz.Close()
	scanner := bufio.NewScanner(gz)
	scanner.Buffer(nil, 2<<20)
	count := 0
	for scanner.Scan() {
		count++
		if e.short && count > 128 && count%128 != 0 {
			continue
		}
		var v vector
		if json.Unmarshal(scanner.Bytes(), &v) != nil || len(v.Evaluate) != 3 || len(v.Authorize) != 3 {
			fail("invalid vector")
		}
		s := v.Input
		e.compare("legacy", words(s))
		e.compare("legacy", names(s, nil))
		e.compare("legacy", parents(p.ParentsQuestion{File: s, Parent: folder, Roots: []string{folder}}))
		l := gate.Words(s)
		for i, cfg := range configs {
			if e.selected(1) {
				e.legacyPath(v, i, cfg)
			}
			e.compare("legacy", uploads(p.UploadsQuestion{Path: s, Allow: cfg.Allow, Deny: cfg.Deny}))
			if !e.selected(3) && !e.selected(4) && !e.selected(5) {
				continue
			}
			q := commands(p.CommandsQuestion{Command: s, Stages: l.Stages, Allow: cfg.Allow, Deny: cfg.Deny})
			b := reference(q)
			e.check("legacy", "Go", q, b)
			if b[0] != 0 {
				continue
			}
			a, err := p.DecodeCommands(b, len(l.Stages))
			if err != nil {
				fail("invalid reference classes")
			}
			cl := make([]byte, len(a.Stages))
			for j, stage := range a.Stages {
				cl[j] = byte(stage.Class)
			}
			var raw byte
			if a.RawSecret {
				raw = 1
			}
			q = verdict(s, raw, cl)
			want := reference(q)
			if want[0] != 0 {
				e.check("legacy", "Go", q, want)
				continue
			}
			// The legacy classifier supplies a floor, not a wire verdict. Current
			// rules can tighten it. It has no decisive index or lexer code.
			floor := v.Authorize[i]
			if want[1] > 2-floor.Decision || floor.Deny == 1 && want[3] != 1 || floor.Decision == 1 && want[1] == 1 && floor.Tier > want[2] {
				fail("reference below legacy decision floor")
			}
			e.check("legacy", "Go+legacy-floor", q, want)
			e.compare("legacy", writes(p.WritesQuestion{Command: s, Read: want[1], Allow: cfg.Allow, Deny: cfg.Deny}))
		}
	}
	if scanner.Err() != nil || count != 21047 {
		fail("incomplete corpus")
	}
}

func (e *exam) legacyPath(v vector, i int, cfg gate.PolicyConfig) {
	q := paths(v.Input, gate.Lists(cfg))
	if len(v.Input) > p.MaxStage1Path {
		e.check("legacy", "spec", q, []byte{3})
		return
	}
	a := v.Evaluate[i]
	// Newer rules can tighten the legacy answer. Pin the complete set of
	// exceptions in TestPathDivergences, including the exact wire replies.
	b := reference(q)
	actual, canonical, err := p.DecodePaths(b)
	if err != nil {
		fail("bad reference path")
	}
	if gate.PathReasons[actual] != a.Refusal || canonical != a.CanonicalPath {
		if actual != p.PathWildcard && actual != p.PathProtected {
			fail("reference below legacy path floor")
		}
		e.check("legacy", "Go-stricter", q, b)
		return
	}
	// Two codes share a legacy message. Resolve only that distinction
	// through the reference and retain the recorded canonical path.
	for code, reason := range gate.PathReasons {
		if a.Refusal != reason {
			continue
		}
		source := "legacy"
		if code == int(p.PathProtected) {
			code = int(actual)
			if code != int(p.PathProtected) && code != int(p.PathDenylist) {
				fail("reference below legacy path floor")
			}
			source = "legacy+Go"
		}
		e.check("legacy", source, q, wantEval(byte(code), a.CanonicalPath))
		return
	}
	fail("unmapped legacy result")
}

// Section 3 fixes the mapping independently of the local Go toolchain.
func (e *exam) lowerTable() {
	if !e.selected(p.OpPaths) {
		return
	}
	r := fixture("docs/rattle-stage1-unicode15-lower.tsv", "9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf")
	for range 1172 {
		var upper, lower rune
		if _, err := fmt.Fscanf(r, "%X\t%X\n", &upper, &lower); err != nil {
			fail("invalid lower table")
		}
		a, b := "/"+string(upper), "/"+string(lower)
		e.check("unicode", "lower-table", paths(a, p.Lists{Allow: []string{b}}), wantEval(0, a))
		e.check("unicode", "lower-table", paths(b, p.Lists{Deny: []string{a}}), wantEval(8, b))
	}
}
