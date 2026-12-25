//go:build linux

package main

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func TestPathDivergences(t *testing.T) {
	t.Chdir("../..")
	r := fixture("internal/gate/testdata/golden/vectors.jsonl.gz", "3f551cc52bc428088c6d6d29e1f023ed61c5963ec114dae84018f5a8c5ed4563")
	gz, _ := gzip.NewReader(r)
	defer gz.Close()
	scan := bufio.NewScanner(gz)
	scan.Buffer(nil, 2<<20)
	m := map[string]int{}
	h := sha256.New()
	for scan.Scan() {
		var v vector
		if json.Unmarshal(scan.Bytes(), &v) != nil {
			t.Fatal("bad vector")
		}
		if len(v.Input) > 4096 {
			continue
		}
		for i, cfg := range configs {
			q := paths(v.Input, gate.Lists(cfg))
			b := reference(q)
			verdict, canonical, err := p.DecodePaths(b)
			if err != nil {
				t.Fatal(err)
			}
			a := v.Evaluate[i]
			if a.Refusal != gate.PathReasons[verdict] || a.CanonicalPath != canonical {
				m[fmt.Sprintf("%q -> %d same canonical %t", a.Refusal, verdict, canonical == a.CanonicalPath)]++
				h.Write(frame(q))
				h.Write(frame(b))
			}
		}
	}
	if scan.Err() != nil || fmt.Sprintf("%x", h.Sum(nil)) != "ba03f580d4bc321d0afc22b68648265983310bba378533facfa4d9391a1e1fb2" {
		t.Fatalf("changed legacy exceptions: %v %x", m, h.Sum(nil))
	}
}
