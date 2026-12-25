//go:build stage1oracle

package core

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1"
	gate "github.com/insalata-fresca/sinapsi-sshgw/internal/stage1gate"
)

var program = flag.String("core-program", "", "optional pinned Stage 1 program")
var digest = flag.String("core-digest", "", "SHA-256 for -core-program")

// Replay the seven frames per public vector from cmd/gate-bench/golden.go.
// The hash pins requests and expected responses, including limit statuses.
func TestExternalGolden(t *testing.T) {
	if *program == "" && *digest == "" {
		t.Skip("supply -core-program and -core-digest")
	}
	for _, compare := range []bool{false, true} {
		t.Run(fmt.Sprintf("compare=%t", compare), func(t *testing.T) {
			env := []string{"SSHGW_CORE=external", "SSHGW_CORE_PATH=" + *program, "SSHGW_CORE_SHA256=" + *digest}
			if !compare {
				env = append(env, "SSHGW_CORE_COMPARE=false")
			}
			s, err := parseSettings(env)
			if err != nil || s.compare != compare {
				t.Fatal("unexpected comparison setting", s.compare, err)
			}
			d, err := startExternal(s)
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			if !slices.Equal(d.external.hello.Ops, p.Ops[:3]) {
				t.Fatal("expected Stage 1 operations")
			}
			f, err := os.Open("../gate/testdata/golden/vectors.jsonl.gz")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			z, err := gzip.NewReader(f)
			if err != nil {
				t.Fatal(err)
			}
			defer z.Close()
			scanner := bufio.NewScanner(z)
			scanner.Buffer(nil, 2<<20)
			pin := sha256.New()
			total, frames := 0, 0
			var latency []time.Duration
			run := func(q []byte) {
				want := stage1.Core(q)
				pin.Write(stage1.Frame(q))
				pin.Write(stage1.Frame(want))
				var got []byte
				start := time.Now()
				err := d.ask(t.Context(), func(b []byte) error { got = b; return nil })(q, nil)
				latency = append(latency, time.Since(start))
				if err != nil || !bytes.Equal(got, want) {
					t.Fatalf("vector %d op %d mismatch, error %v", total, q[0], err)
				}
				frames++
			}
			for scanner.Scan() {
				var v struct{ Input string }
				if err := json.Unmarshal(scanner.Bytes(), &v); err != nil {
					t.Fatal(err)
				}
				total++
				run(stage1.LexRequest(v.Input))
				for _, cfg := range goldenConfigs {
					policy := gate.Stage1DefaultPolicy()
					if cfg != nil {
						policy.Allow, policy.Deny = cfg.Allow, cfg.Deny
					}
					run(stage1.EvaluateRequest(v.Input, policy))
					hit, classes, err := gate.Stage1Classify(cfg, v.Input)
					if err != nil {
						t.Fatal(err)
					}
					var raw byte
					if hit {
						raw = 1
					}
					var values []byte
					for _, c := range classes {
						values = append(values, byte(c))
					}
					run(stage1.AggregateRequest(v.Input, raw, values))
				}
			}
			if scanner.Err() != nil || total != 21047 || fmt.Sprintf("%x", pin.Sum(nil)) != goldenWireSHA256 {
				t.Fatal("unexpected corpus", total, scanner.Err())
			}
			h := d.Health()
			if len(h.Failures) != 0 || compare && h.Agreements != uint64(frames) {
				t.Fatal(h)
			}
			slices.Sort(latency)
			t.Logf("gateway question median %s, p99 %s", latency[frames/2], latency[(99*frames-1)/100])
			t.Logf("%d vectors, %d frames, %d agreements", total, frames, h.Agreements)
		})
	}
}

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

const goldenWireSHA256 = "7ec04c7a9c4f2601a79f7cac58781aad17b6e4c28eebc3d7614b0d2fe1261b6c"
