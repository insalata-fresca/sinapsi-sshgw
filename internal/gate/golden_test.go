package gate

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const (
	expectedVectorCount = 21_047
	divergenceManifest  = "testdata/golden/divergences.jsonl"
)

type pathResult struct {
	CanonicalPath string
	Refusal       string
}

type authVerdict struct {
	Decision string `json:"decision"`
	Tier     string `json:"tier"`
	Deny     string `json:"deny"`
	Reason   string `json:"reason,omitempty"`
}

type evalVerdict struct {
	CanonicalPath string `json:"canonicalPath"`
	Refusal       string `json:"refusal"`
}

type divergenceEntry struct {
	Vector int          `json:"vector"`
	Source string       `json:"source"`
	Kind   string       `json:"kind"`
	Policy int          `json:"policy"`
	Input  string       `json:"input"`
	Rule   string       `json:"rule"`
	CSAuth *authVerdict `json:"csharpAuth,omitempty"`
	GoAuth *authVerdict `json:"goAuth,omitempty"`
	CSEval *evalVerdict `json:"csharpEval,omitempty"`
	GoEval *evalVerdict `json:"goEval,omitempty"`
}

func decisionLabel(d Decision) string {
	switch d {
	case DecisionAllow:
		return "allow"
	case DecisionRequiresApproval:
		return "requiresApproval"
	case DecisionDeny:
		return "deny"
	default:
		return "invalid"
	}
}

func denyLabel(k DenyKind) string {
	switch k {
	case DenyNone:
		return "none"
	case DenySecretPath:
		return "secretPath"
	case DenyClassification:
		return "classification"
	default:
		return "invalid"
	}
}

func toAuthVerdict(r Result) *authVerdict {
	return &authVerdict{
		Decision: decisionLabel(r.Decision),
		Tier:     TierLabel(r.Tier),
		Deny:     denyLabel(r.Deny),
		Reason:   r.Reason,
	}
}

func toEvalVerdict(r pathResult) *evalVerdict {
	return &evalVerdict{
		CanonicalPath: r.CanonicalPath,
		Refusal:       r.Refusal,
	}
}

func sameAuthVerdict(a, b *authVerdict) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sameEvalVerdict(a, b *evalVerdict) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sameDivergence(a, b divergenceEntry) bool {
	return a.Vector == b.Vector &&
		a.Source == b.Source &&
		a.Kind == b.Kind &&
		a.Policy == b.Policy &&
		a.Input == b.Input &&
		a.Rule == b.Rule &&
		sameAuthVerdict(a.CSAuth, b.CSAuth) &&
		sameAuthVerdict(a.GoAuth, b.GoAuth) &&
		sameEvalVerdict(a.CSEval, b.CSEval) &&
		sameEvalVerdict(a.GoEval, b.GoEval)
}

type goldenDivergence struct {
	name  string
	match func(input string, got, want Result) bool
}

type evalDivergence struct {
	name  string
	match func(input string, got, want pathResult) bool
}

// Explicit stricter-than-C# divergences allowed against the intact C# golden
// fixture (the legacy fixture). Every mismatch must be at least as strict as
// C#, match one of these named hardening rules, and match the committed
// divergence manifest 1-to-1; every rule must fire.
var expectedAuthDivergences = []goldenDivergence{
	{name: "shared-disclosure", match: func(_ string, got, _ Result) bool {
		return got.Decision == DecisionDeny && got.Deny == DenySecretPath && got.Reason == "sensitive command or operand"
	}},
	{
		name: "lexer-escaped-double-quote",
		match: func(_ string, got, _ Result) bool {
			return got.Decision == DecisionDeny && got.Deny == DenyClassification &&
				got.Reason == "escaped double quotes are not allowed on a read surface"
		},
	},
	{
		name: "lexer-shell-comment",
		match: func(_ string, got, _ Result) bool {
			return got.Decision == DecisionDeny && got.Deny == DenyClassification &&
				got.Reason == "shell comments ('#') are not allowed on a read surface"
		},
	},
	{
		name: "lexer-ascii-redirection",
		match: func(_ string, got, _ Result) bool {
			return got.Decision == DecisionDeny && got.Deny == DenyClassification &&
				(got.Reason == redirectionRefusal || strings.Contains(got.Reason, "shell control character ('&')"))
		},
	},
	{
		name: "lexer-wildcard-or-tilde",
		match: func(_ string, got, _ Result) bool {
			return got.Decision == DecisionDeny && got.Deny == DenySecretPath &&
				got.Reason == shellPathExpansion
		},
	},
	{
		name: "secret-path-hardening",
		match: func(_ string, got, _ Result) bool {
			return got.Decision == DecisionDeny && got.Deny == DenySecretPath &&
				strings.HasPrefix(got.Reason, "reads a secret-policy-blocked path (")
		},
	},
	{
		name: "recursive-secret-path",
		match: func(_ string, got, _ Result) bool {
			return got.Decision == DecisionDeny && got.Deny == DenySecretPath &&
				strings.HasPrefix(got.Reason, "recursively reads a secret-policy-blocked path (")
		},
	},
	{
		name: "verb-path-qualification",
		match: func(_ string, got, _ Result) bool {
			return got.Decision == DecisionDeny && got.Deny == DenyClassification &&
				strings.HasSuffix(got.Reason, "is not a recognised read command") &&
				strings.Contains(got.Reason, "/")
		},
	},
	{
		name: "strict-subcommand-and-options",
		match: func(_ string, got, _ Result) bool {
			if got.Decision == DecisionDeny && got.Deny == DenyClassification {
				return strings.HasSuffix(got.Reason, "is not a recognised read operation") ||
					strings.HasSuffix(got.Reason, "requires an explicit supported read operation")
			}
			return got.Decision == DecisionRequiresApproval &&
				strings.Contains(got.Reason, "is a write/mutating operation")
		},
	},
	{
		name: "strict-leaf-invocation",
		match: func(_ string, got, _ Result) bool {
			return got.Decision == DecisionDeny && got.Deny == DenyClassification &&
				strings.HasSuffix(got.Reason, "requires a supported read-only invocation")
		},
	},
	{
		name: "write-flag-hardening",
		match: func(_ string, got, _ Result) bool {
			return got.Decision == DecisionRequiresApproval &&
				strings.Contains(got.Reason, "writes or uploads")
		},
	},
}

var expectedEvalDivergences = []evalDivergence{
	{
		name: "eval-wildcard-path",
		match: func(input string, got, _ pathResult) bool {
			return strings.ContainsAny(input, "*?[]") &&
				got.CanonicalPath == "" &&
				got.Refusal == "remotePath must not contain wildcard characters"
		},
	},
	{
		name: "eval-protected-path",
		match: func(_ string, got, want pathResult) bool {
			return got.CanonicalPath == want.CanonicalPath &&
				got.Refusal == "path blocked by read_file secret denylist"
		},
	},
}

func decisionStrictness(d Decision) int {
	switch d {
	case DecisionAllow:
		return 0
	case DecisionRequiresApproval:
		return 1
	case DecisionDeny:
		return 2
	default:
		return -1
	}
}

func isStricterOrEqualAuth(got, want Result) bool {
	if decisionStrictness(got.Decision) < decisionStrictness(want.Decision) {
		return false
	}
	if want.Decision == DecisionDeny && want.Deny == DenySecretPath &&
		(got.Decision != DecisionDeny || got.Deny != DenySecretPath) {
		return false
	}
	if got.Decision == DecisionRequiresApproval && want.Decision == DecisionRequiresApproval &&
		want.Tier == TierWriteIrreversible && got.Tier != TierWriteIrreversible {
		return false
	}
	return true
}

func classifyAuthDivergence(input string, got, want Result) string {
	if !isStricterOrEqualAuth(got, want) {
		return ""
	}
	for _, rule := range expectedAuthDivergences {
		if rule.match(input, got, want) {
			return rule.name
		}
	}
	return ""
}

func classifyEvalDivergence(input string, got, want pathResult) string {
	if got.Refusal == "" && want.Refusal != "" {
		return ""
	}
	for _, rule := range expectedEvalDivergences {
		if rule.match(input, got, want) {
			return rule.name
		}
	}
	return ""
}

func loadDivergenceManifest(t *testing.T) []divergenceEntry {
	t.Helper()
	file, err := os.Open(divergenceManifest)
	if err != nil {
		t.Fatalf("open divergence manifest %s: %v", divergenceManifest, err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 4096), 2<<20)
	var entries []divergenceEntry
	line := 0
	for scanner.Scan() {
		line++
		var entry divergenceEntry
		if err := json.Unmarshal(scanner.Bytes(), &entry); err != nil {
			t.Fatalf("%s line %d: %v", divergenceManifest, line, err)
		}
		entries = append(entries, entry)
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read divergence manifest %s: %v", divergenceManifest, err)
	}
	return entries
}

func writeDivergenceManifest(t *testing.T, entries []divergenceEntry) {
	t.Helper()
	var buf bytes.Buffer
	for _, entry := range entries {
		raw, err := json.Marshal(entry)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(raw)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(divergenceManifest, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write divergence manifest %s: %v", divergenceManifest, err)
	}
}

func TestCSharpGolden(t *testing.T) {
	configs := []*PolicyConfig{
		nil,
		{
			Allow: []string{"/var/log/**", "/etc/*.env", "/unicode/?", "/unicode/check/K", "/unicode/check/Σ",
				"/unicode/check/I", "/unicode/check/𐐀", "/literal/[a]+.log", "/single/*"},
			Deny: []string{"/var/log/secret/**", "/var/log/*.key", "/etc/config.env"},
		},
		{
			Allow: []string{},
			Deny:  []string{"/var/log/**", "/data/**", "**/local-confidential/*", "/unicode/check/K"},
		},
	}
	policies := make([]*ReadFilePolicy, len(configs))
	authors := make([]*Authorizer, len(configs))
	for i, config := range configs {
		policies[i] = mustPolicy(t, config)
		authors[i] = NewAuthorizer(policies[i])
	}

	updateManifest := os.Getenv("UPDATE_GOLDEN_DIVERGENCES") == "1"
	var manifest []divergenceEntry
	if !updateManifest {
		manifest = loadDivergenceManifest(t)
	}
	var observed []divergenceEntry

	file, err := os.Open("testdata/golden/vectors.jsonl.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	fixture, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer fixture.Close()

	scanner := bufio.NewScanner(fixture)
	scanner.Buffer(make([]byte, 4096), 2<<20)
	counts := make(map[string]int)
	authDivs := make(map[string]int, len(expectedAuthDivergences))
	evalDivs := make(map[string]int, len(expectedEvalDivergences))
	var total, mismatches int
	for scanner.Scan() {
		var vector struct {
			Input                                *string
			Source                               string
			Authorize                            []Result
			Evaluate                             []pathResult
			Connection, Command, Path, LocalPath string
			Directory, Sanitize                  string
		}
		total++
		if err := json.Unmarshal(scanner.Bytes(), &vector); err != nil {
			t.Fatalf("vector %d: %v", total, err)
		}
		if len(vector.Authorize) != len(authors) || len(vector.Evaluate) != len(policies) {
			t.Fatalf("vector %d has incorrect policy count", total)
		}
		counts[vector.Source]++
		input := ""
		if vector.Input != nil {
			input = *vector.Input
		}
		mismatch := func(name string, policy int, got, want any) {
			mismatches++
			if mismatches <= 20 {
				t.Errorf("vector %d (%q), %s policy %d: Go %#v, C# %#v", total, input, name, policy, got, want)
			}
		}
		for i := range authors {
			// Call the classifier directly, even when the preceding validator
			// would stop the request, so both entry points are compared.
			want := vector.Authorize[i]
			// The fixture carries the C# enum ordinals, independent of Go.
			switch want.Decision {
			case 0:
				want.Decision = DecisionAllow
			case 1:
				want.Decision = DecisionRequiresApproval
			case 2:
				want.Decision = DecisionDeny
			default:
				t.Fatalf("unrecognized C# decision %d", want.Decision)
			}
			if got := authors[i].Authorize(input); got != want {
				if rule := classifyAuthDivergence(input, got, want); rule != "" {
					authDivs[rule]++
					observed = append(observed, divergenceEntry{
						Vector: total,
						Source: vector.Source,
						Kind:   "authorize",
						Policy: i,
						Input:  input,
						Rule:   rule,
						CSAuth: toAuthVerdict(want),
						GoAuth: toAuthVerdict(got),
					})
				} else {
					mismatch("Authorize", i, got, want)
				}
			}
			canonical, refusal := policies[i].Evaluate(input)
			if got := (pathResult{canonical, refusal}); got != vector.Evaluate[i] {
				if rule := classifyEvalDivergence(input, got, vector.Evaluate[i]); rule != "" {
					evalDivs[rule]++
					observed = append(observed, divergenceEntry{
						Vector: total,
						Source: vector.Source,
						Kind:   "evaluate",
						Policy: i,
						Input:  input,
						Rule:   rule,
						CSEval: toEvalVerdict(vector.Evaluate[i]),
						GoEval: toEvalVerdict(got),
					})
				} else {
					mismatch("Evaluate", i, got, vector.Evaluate[i])
				}
			}
		}
		for _, check := range []struct{ name, got, want string }{
			{"ValidateConnectionName", ValidateConnectionName(vector.Input), vector.Connection},
			{"ValidateCommand", ValidateCommand(vector.Input), vector.Command},
			{"ValidatePath(remotePath)", ValidatePath(vector.Input, "remotePath"), vector.Path},
			{"ValidatePath(localPath)", ValidatePath(vector.Input, "localPath"), vector.LocalPath},
			{"ValidateDirectory", ValidateDirectory(vector.Input), vector.Directory},
			{"Sanitize", Sanitize(input), vector.Sanitize},
		} {
			if check.got != check.want {
				mismatch(check.name, -1, check.got, check.want)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if total != expectedVectorCount {
		t.Fatalf("vector count = %d, want %d", total, expectedVectorCount)
	}
	if counts["mutation"] != 20_000 || counts["source-test"] == 0 || counts["corpus"] == 0 ||
		counts["edge"] == 0 || counts["capability"] == 0 {
		t.Fatalf("unexpected vector counts by source: %v", counts)
	}
	for _, rule := range expectedAuthDivergences {
		if authDivs[rule.name] == 0 {
			t.Errorf("expected Authorize divergence rule %q never fired", rule.name)
		}
	}
	for _, rule := range expectedEvalDivergences {
		if evalDivs[rule.name] == 0 {
			t.Errorf("expected Evaluate divergence rule %q never fired", rule.name)
		}
	}
	if updateManifest {
		if mismatches == 0 {
			writeDivergenceManifest(t, observed)
		}
		t.Logf("wrote %d divergence entries to %s", len(observed), divergenceManifest)
		return
	}
	if len(observed) != len(manifest) {
		t.Errorf("divergence count = %d, manifest has %d", len(observed), len(manifest))
	}
	limit := min(len(observed), len(manifest))
	manifestMismatches := 0
	for i := 0; i < limit; i++ {
		if !sameDivergence(observed[i], manifest[i]) {
			manifestMismatches++
			if manifestMismatches <= 20 {
				t.Errorf("divergence[%d] mismatch:\n  got:  %+v\n  want: %+v", i, observed[i], manifest[i])
			}
		}
	}
	if manifestMismatches > 0 {
		t.Errorf("%d divergence manifest mismatches", manifestMismatches)
	}
	t.Logf("%d vectors (%v), %d unexpected mismatches, %d pinned divergences (auth=%v, eval=%v)",
		total, counts, mismatches, len(observed), authDivs, evalDivs)
}

func mustPolicy(t *testing.T, config *PolicyConfig) *ReadFilePolicy {
	t.Helper()
	policy, err := NewReadFilePolicy(config)
	if err != nil {
		t.Fatal(err)
	}
	return policy
}
