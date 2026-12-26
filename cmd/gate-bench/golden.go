//go:build stage1oracle

package main

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1gate"
)

const expectedVectors = 21_047

// The three policy configurations of internal/gate/golden_test.go in v0.3.1.
var goldenConfigs = []*gate.PolicyConfig{
	nil,
	{
		Allow: []string{"/var/log/**", "/etc/*.env", "/unicode/?", "/unicode/check/K", "/unicode/check/\u03A3",
			"/unicode/check/I", "/unicode/check/\U00010400", "/literal/[a]+.log", "/single/*"},
		Deny: []string{"/var/log/secret/**", "/var/log/*.key", "/etc/config.env"},
	},
	{
		Allow: []string{},
		Deny:  []string{"/var/log/**", "/data/**", "**/local-confidential/*", "/unicode/check/K"},
	},
}

// C# decision ordinals mapped to wire values; tier and deny kind already agree.
var csharpDecision = map[int]byte{0: 2, 1: 1, 2: 0}

type auth struct{ decision, tier, kind byte }

type evalResult struct{ CanonicalPath, Refusal string }

var refusals = []string{
	"",
	"remotePath must be an absolute path",
	"remotePath contains invalid UTF-8",
	"remotePath must not contain wildcard characters",
	"remotePath escapes root or contains unresolved '..'",
	"path blocked by read_file secret denylist",
	"path not in read_file allowlist for this server",
	"path blocked by read_file deny rule",
	"path blocked by read_file secret denylist",
}

// looserAuth mirrors isStricterOrEqualAuth in internal/gate/golden_test.go in v0.3.1.
func looserAuth(got, floor auth) bool {
	rank := func(d byte) int { return 2 - int(d) } // allow 0, approval 1, deny 2
	return rank(got.decision) < rank(floor.decision) ||
		(floor.decision == 0 && floor.kind == 1 && (got.decision != 0 || got.kind != 1)) ||
		(got.decision == 1 && floor.decision == 1 && floor.tier == 2 && got.tier != 2)
}

// Recorded with the original 5e1c782 harness and its checked manifest.
// Pin every framed request and oracle reply in order.
// This includes the hidden inputs to aggregation (classes and raw path hit).
const goldenWireSHA256 = "7ec04c7a9c4f2601a79f7cac58781aad17b6e4c28eebc3d7614b0d2fe1261b6c"

// goldenSuite replays the historical corpus. Every candidate response must equal
// the reference. Evaluate and authorize results must also equal C#, or be the
// pinned stricter result, and never be looser than C#.
func goldenSuite(c *candidate, s *Suite, dir string) error {
	pin := sha256.New()
	path := filepath.Join(dir, "vectors.jsonl.gz")
	if fileSum(path) != "3f551cc52bc428088c6d6d29e1f023ed61c5963ec114dae84018f5a8c5ed4563" {
		return fmt.Errorf("Stage 1 golden fixture checksum changed: %s", path)
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	zr, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	scanner := bufio.NewScanner(zr)
	scanner.Buffer(make([]byte, 4096), 2<<20)

	total := 0
	covered := map[string]int{}
	skipped := map[string]int{}

	for scanner.Scan() {
		var vector struct {
			Input     *string
			Authorize []gate.Result
			Evaluate  []evalResult
		}
		if err := json.Unmarshal(scanner.Bytes(), &vector); err != nil {
			return err
		}
		total++
		input := ""
		if vector.Input != nil {
			input = *vector.Input
		}
		// Wire lengths are u16; longer inputs cannot be framed at all.
		if len(input) > 60_000 {
			skipped["input too long to frame"]++
			continue
		}

		lex := stage1.LexRequest(input)
		if response, ok := oracle(s, lex); ok {
			pin.Write(stage1.Frame(lex))
			pin.Write(stage1.Frame(response))
			c.run(s, Case{fmt.Sprintf("vector %d lex", total), lex, exact(response)})
		}

		for i, config := range goldenConfigs {
			policy := gate.Stage1DefaultPolicy()
			if config != nil {
				policy.Allow, policy.Deny = config.Allow, config.Deny
			}
			request := stage1.EvaluateRequest(input, policy)
			want, ok := oracle(s, request)
			pin.Write(stage1.Frame(request))
			pin.Write(stage1.Frame(want))
			if !ok {
				continue
			}
			if want[0] == stage1.StatusLimit {
				skipped["evaluate over cap"]++
				c.run(s, Case{fmt.Sprintf("vector %d evaluate", total), request, exact(want)})
			} else {
				covered["evaluate"]++
				floor := vector.Evaluate[i]
				c.run(s, Case{fmt.Sprintf("vector %d evaluate policy %d", total, i), request, func(got []byte) string {
					if len(got) >= 4 && got[0] == 0 && int(got[1]) < len(refusals) &&
						int(binary.BigEndian.Uint16(got[2:])) == len(got)-4 {
						result := evalResult{string(got[4:]), refusals[got[1]]}
						if result.Refusal == "" && floor.Refusal != "" {
							s.Looser++
						}
					}
					return exact(want)(got)
				}})
			}

			rawHit, classes, err := gate.Stage1Classify(config, input)
			if err != nil {
				return err
			}
			var raw byte
			if rawHit {
				raw = 1
			}
			classBytes := make([]byte, len(classes))
			for j, class := range classes {
				classBytes[j] = byte(class)
			}
			request = stage1.AggregateRequest(input, raw, classBytes)
			want, ok = oracle(s, request)
			pin.Write(stage1.Frame(request))
			pin.Write(stage1.Frame(want))
			if !ok {
				continue
			}
			name := fmt.Sprintf("vector %d authorize policy %d", total, i)
			if want[0] != stage1.StatusOK {
				skipped["authorize over cap"]++
				c.run(s, Case{name, request, exact(want)})
				continue
			}
			covered["authorize"]++
			cs := vector.Authorize[i]
			floor := auth{csharpDecision[int(cs.Decision)], byte(cs.Tier), byte(cs.Deny)}
			c.run(s, Case{name, request, func(got []byte) string {
				if len(got) == 8 && got[0] == 0 {
					result := auth{got[1], got[2], got[3]}
					if looserAuth(result, floor) {
						s.Looser++
					}
				}
				return exact(want)(got)
			}})
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if total != expectedVectors {
		return fmt.Errorf("vector count %d, want %d", total, expectedVectors)
	}
	if got := fmt.Sprintf("%x", pin.Sum(nil)); got != goldenWireSHA256 {
		return fmt.Errorf("Stage 1 golden wire checksum changed: %s", got)
	}
	s.Notes = append(s.Notes, fmt.Sprintf("%d vectors; covered %v; not comparable with C# %v", total, covered, skipped))
	return nil
}
