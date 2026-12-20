package hostkey

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

func TestPolicy(t *testing.T) {
	key := []byte("synthetic-host-key-blob-v1")
	other := []byte("a-DIFFERENT-host-key")
	third := []byte("yet-another-key")
	digest := sha256.Sum256(key)
	rawB64 := base64.RawStdEncoding.EncodeToString(digest[:])
	pin := "SHA256:" + rawB64
	hexPin := hex.EncodeToString(digest[:])
	hexPairs := make([]string, len(digest))
	for i := range hexPairs {
		hexPairs[i] = hexPin[i*2 : i*2+2]
	}

	for _, tt := range []struct {
		name    string
		pins    []string
		require bool
		hasPin  bool
		trusted [3]bool
	}{
		{"matching_base64", []string{pin}, false, true, [3]bool{true, false, false}},
		{"prefix_optional", []string{rawB64}, false, true, [3]bool{true, false, false}},
		{"hex_form", []string{hexPin}, false, true, [3]bool{true, false, false}},
		{"hex_colon_form", []string{strings.Join(hexPairs, ":")}, false, true, [3]bool{true, false, false}},
		{"non_matching_key", []string{FingerprintOf(other)}, false, true, [3]bool{false, true, false}},
		{"rotation", []string{pin, FingerprintOf(other)}, false, true, [3]bool{true, true, false}},
		{"unpinned_optional", nil, false, false, [3]bool{true, true, true}},
		{"unpinned_required", nil, true, false, [3]bool{false, false, false}},
		{"configured_pin_under_global_requirement", []string{pin}, true, true, [3]bool{true, false, false}},
		{"blank_entries_ignored", []string{"", "   ", pin}, false, true, [3]bool{true, false, false}},
		{"blank_only_is_unpinned", []string{"", "   "}, true, false, [3]bool{false, false, false}},
		{"prefix_is_case_insensitive_and_padding_is_optional", []string{" sha256:" + rawB64 + "= "}, true, true, [3]bool{true, false, false}},
		{"base64_internal_ascii_whitespace", []string{"SHA256:" + rawB64[:8] + " \t\r\n" + rawB64[8:]}, true, true, [3]bool{true, false, false}},
		{"fingerprint_of_round_trip", []string{FingerprintOf(key)}, true, true, [3]bool{true, false, false}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			policy, err := New(tt.pins, tt.require)
			if err != nil || policy.HasPin() != tt.hasPin {
				t.Fatalf("policy with pin = %v, %v; want %v", policy.HasPin(), err, tt.hasPin)
			}
			for i, blob := range [][]byte{key, other, third} {
				if got := policy.IsTrusted(blob); got != tt.trusted[i] {
					t.Errorf("IsTrusted(%q) = %v; want %v", blob, got, tt.trusted[i])
				}
			}
		})
	}
	if got := FingerprintOf(key); got != pin {
		t.Errorf("FingerprintOf(key) = %q; want %q", got, pin)
	}
	for _, malformed := range []string{"not-base64-or-hex-!!!", "SHA256:@@@invalid@@@", "deadbeef", "AAAA"} {
		t.Run("malformed/"+malformed, func(t *testing.T) {
			if _, err := New([]string{pin, malformed}, false); err == nil {
				t.Fatal("malformed pin was accepted")
			}
		})
	}
}
