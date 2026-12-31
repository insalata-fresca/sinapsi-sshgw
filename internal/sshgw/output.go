package sshgw

import (
	"regexp"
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

// credentialOutput finds a line that names a credential, a key or a file that
// holds them. It hides too much rather than too little.
var credentialOutput = regexp.MustCompile(`(?i)passw|passphrase|\bpwd=|(?:private|api|access).?key|secret|token|bearer|authorization|credential|ssh-(?:rsa|ed25519)|/etc/(?:pve/priv|g?shadow)|/dev/k?mem\b|://[^/\s]*:[^/\s]*@`)

var (
	keyBegins = regexp.MustCompile(`-----? ?BEGIN `)
	keyEnds   = regexp.MustCompile(`-----? ?END `)
)

// credentialLines returns the filter for one stream of an approved command. Its
// lines must come in order: a PEM block goes as a whole, because the lines of
// a key say nothing about themselves. Without an end the rest goes too.
func credentialLines(words []string) func(string) bool {
	inside := false
	return func(line string) bool {
		if begin := keyBegins.FindStringIndex(line); begin != nil {
			inside = true
			line = line[begin[1]:]
		} else if !inside {
			return blocksOutput(words, line) || credentialOutput.MatchString(line)
		}
		if keyEnds.MatchString(line) {
			inside = false
		}
		return true
	}
}
