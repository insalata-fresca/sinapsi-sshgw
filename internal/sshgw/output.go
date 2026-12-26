package sshgw

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

func asciiDigit(c byte) bool { return c >= '0' && c <= '9' }
func blocksOutput(words []string, value string) bool {
	value = strings.ToLower(value)

	for _, denied := range words {
		if matchesDenyToken(value, strings.ToLower(denied)) {
			return true
		}
	}
	return false
}

// Match complete digit runs. At an ID boundary, ignore leading zeros.
// Snapshot separators like "_" and "-" do not introduce padded IDs.
func matchesDenyToken(value, token string) bool {
	if !strings.Contains(value, token) {
		return false
	}
	if strings.Trim(token, "0123456789") != "" {
		return true
	}
	var prev rune
	for i := 0; i < len(value); {
		if !asciiDigit(value[i]) {
			r, width := utf8.DecodeRuneInString(value[i:])
			prev = r
			i += width
			continue
		}
		start := i
		for i < len(value) && asciiDigit(value[i]) {
			i++
		}
		run := value[start:i]
		if run == token {
			return true
		}
		if start == 0 || prev == '=' || prev == '/' || prev == ':' || unicode.IsSpace(prev) {
			if strings.TrimLeft(run, "0") == strings.TrimLeft(token, "0") {
				return true
			}
		}
	}
	return false
}
