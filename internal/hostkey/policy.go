package hostkey

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
)

type Policy struct {
	pins       [][sha256.Size]byte
	requirePin bool
}

func New(fingerprints []string, requirePin bool) (Policy, error) {
	policy := Policy{requirePin: requirePin}
	for i, raw := range fingerprints {
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		digest, err := parseFingerprint(value)
		if err != nil {
			return Policy{}, fmt.Errorf("host-key fingerprint %d: %w", i+1, err)
		}
		policy.pins = append(policy.pins, digest)
	}
	return policy, nil
}

func (p Policy) HasPin() bool {
	return len(p.pins) != 0
}

func (p Policy) IsTrusted(keyBlob []byte) bool {
	if !p.HasPin() {
		return !p.requirePin
	}
	digest := sha256.Sum256(keyBlob)
	match := 0
	for _, pin := range p.pins {
		match |= subtle.ConstantTimeCompare(digest[:], pin[:])
	}
	return match == 1
}

func FingerprintOf(keyBlob []byte) string {
	digest := sha256.Sum256(keyBlob)
	return "SHA256:" + base64.RawStdEncoding.EncodeToString(digest[:])
}

func parseFingerprint(value string) ([sha256.Size]byte, error) {
	const prefix = "SHA256:"
	var digest [sha256.Size]byte
	if len(value) >= len(prefix) && strings.EqualFold(value[:len(prefix)], prefix) {
		value = value[len(prefix):]
	}

	hexValue := strings.ReplaceAll(value, ":", "")
	if len(hexValue) == hex.EncodedLen(len(digest)) {
		if _, err := hex.Decode(digest[:], []byte(hexValue)); err == nil {
			return digest, nil
		}
	}

	// Match Convert.FromBase64String: add padding based on the original string
	// length, then ignore only the four ASCII whitespace characters it accepts.
	switch len(value) % 4 {
	case 1:
		return digest, fmt.Errorf("expected a SHA256 base64 or hex digest")
	case 2:
		value += "=="
	case 3:
		value += "="
	}
	value = strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r':
			return -1
		}
		return r
	}, value)
	decoded, err := base64.StdEncoding.DecodeString(value)
	if err != nil || len(decoded) != len(digest) {
		return digest, fmt.Errorf("expected a 32-byte SHA256 base64 or hex digest")
	}
	copy(digest[:], decoded)
	return digest, nil
}
