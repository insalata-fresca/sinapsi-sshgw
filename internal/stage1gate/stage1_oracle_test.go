//go:build stage1oracle

package gate

import (
	"bufio"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestStage1DefaultPolicyMatchesPackageValues(t *testing.T) {
	d := Stage1DefaultPolicy()
	source := func(res []*regexp.Regexp) (out []string) {
		for _, r := range res {
			out = append(out, r.String())
		}
		return out
	}
	for name, pair := range map[string]struct {
		strings []string
		values  []*regexp.Regexp
	}{
		"protected": {d.Protected, protectedPaths},
		"deny":      {d.GlobalDeny, globalDeny},
		"override":  {d.GlobalAllowOverride, globalAllowOverride},
	} {
		if !slices.Equal(source(defaultGlobs(pair.strings...)), source(pair.values)) {
			t.Errorf("%s list differs from the package value", name)
		}
	}
	safe := set(d.Safe...)
	if len(safe) != len(safeDevPaths) {
		t.Fatal("safe list differs from the package value")
	}
	for k := range safe {
		if !safeDevPaths.has(k) {
			t.Errorf("safe entry %q is not in the package value", k)
		}
	}
}

func TestStage1LowercaseTable(t *testing.T) {
	raw, err := os.ReadFile("../../docs/rattle-stage1-unicode15-lower.tsv")
	if err != nil {
		t.Fatal(err)
	}
	const sum = "9a0541cc6e233161dc4c36bd5b93159eab8c3016640be836b42258c1c0d3b1bf"
	if got := fmt.Sprintf("%x", sha256.Sum256(raw)); got != sum {
		t.Fatalf("table checksum %s", got)
	}
	table := map[rune]rune{}
	for _, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		from, to, _ := strings.Cut(line, "\t")
		a, _ := strconv.ParseInt(from, 16, 32)
		b, _ := strconv.ParseInt(to, 16, 32)
		table[rune(a)] = rune(b)
	}
	for u := rune(0); u <= 0xFFFF; u++ {
		if u >= 0xD800 && u <= 0xDFFF {
			continue
		}
		want, ok := table[u]
		if !ok {
			want = u
		}
		if got := invariantLower(u); got != want {
			t.Fatalf("lower(%U) = %U, table says %U", u, got, want)
		}
	}
}

func TestStage1AggregateMatchesAuthorize(t *testing.T) {
	file, err := os.Open("../gate/testdata/golden/vectors.jsonl.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	zr, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &PolicyConfig{Deny: []string{"/var/log/**", "**/local-confidential/*"}}
	policy, err := NewReadFilePolicy(cfg)
	if err != nil {
		t.Fatal(err)
	}
	a := NewAuthorizer(policy)
	extra := []string{
		"reboot | ls /etc/shadow", "rm x | nosuchverb | cat y", "mkdir a | rm b | mkdir c", "rm b | mkdir c | ls",
	}
	check := func(command string) {
		raw, classes, err := Stage1Classify(cfg, command)
		if err != nil {
			t.Fatal(err)
		}
		v, _, done := Stage1Precheck(command, raw)
		if !done {
			v = Stage1Aggregate(classes)
		}
		want := a.Authorize(command)
		if v.Decision != uint8(want.Decision) || v.Tier != uint8(want.Tier) || v.DenyKind != uint8(want.Deny) {
			t.Fatalf("%q: adapter %+v, Authorize %+v", command, v, want)
		}
	}
	for _, c := range extra {
		check(c)
	}
	scanner := bufio.NewScanner(zr)
	scanner.Buffer(make([]byte, 4096), 2<<20)
	for scanner.Scan() {
		var vector struct{ Input string }
		if err := json.Unmarshal(scanner.Bytes(), &vector); err != nil {
			t.Fatal(err)
		}
		check(vector.Input)
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}
