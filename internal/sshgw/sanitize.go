package sshgw

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	redacted       = "[redacted]"
	maxErrorLength = 2000
)

var privateKeyBlock = regexp.MustCompile("(?s)-----BEGIN [^-]*PRIVATE KEY-----.*?-----END [^-]*PRIVATE KEY-----")
var assignmentKey = regexp.MustCompile("(?i)password|passwd|secret|token|api[-_]?key|bearer|authorization")
var sensitiveKeys = []string{"password", "passwd", "secret", "token", "apikey", "api-key", "api_key", "bearer", "authorization"}

func Sanitize(message string) string {
	if isBlank(message) {
		return ""
	}
	if !utf8.ValidString(message) {
		return redacted
	}
	message = privateKeyBlock.ReplaceAllString(message, redacted)
	message = strings.TrimFunc(redactAssignments(message), unicode.IsSpace)

	units := 0
	for i, r := range message {
		if units == maxErrorLength {
			return message[:i] + "\u2026 [truncated]"
		}
		units++
		if r > '\uFFFF' {
			units++
			if units > maxErrorLength {
				// C# can cut after a high surrogate. The JSON wire encoder
				// represents that unpaired surrogate by U+FFFD.
				return message[:i] + "\uFFFD\u2026 [truncated]"
			}
		}
	}
	return message
}

// Match the C# assignment regex with .NET's word boundaries and whitespace.
// The key candidates use RE2, with a second check for the narrower invariant
// case equivalence. Greedy whitespace may cross a newline, while .* may not.
func redactAssignments(message string) string {
	var output strings.Builder
	written := 0
	for offset := 0; offset < len(message); {
		match := assignmentKey.FindStringIndex(message[offset:])
		if match == nil {
			break
		}
		start, end := offset+match[0], offset+match[1]
		offset = end
		prev, _ := utf8.DecodeLastRuneInString(message[:start])
		next, _ := utf8.DecodeRuneInString(message[end:])
		if regexWord(prev) || regexWord(next) || !slices.Contains(sensitiveKeys, strings.Map(invariantLower, message[start:end])) {
			continue
		}
		sep := len(message) - len(strings.TrimLeftFunc(message[end:], unicode.IsSpace))
		if sep == len(message) || (message[sep] != ':' && message[sep] != '=') {
			continue
		}
		value := len(message) - len(strings.TrimLeftFunc(message[sep+1:], unicode.IsSpace))
		if value == len(message) {
			continue
		}
		offset = len(message)
		if newline := strings.IndexByte(message[value:], '\n'); newline >= 0 {
			offset = value + newline
		}
		output.WriteString(message[written : sep+1])
		output.WriteByte(' ')
		output.WriteString(redacted)
		written = offset
	}
	output.WriteString(message[written:])
	return output.String()
}

// .NET regex word boundaries include ZWNJ and ZWJ in addition to the \w
// character categories. Surrogates are non-word characters.
func regexWord(r rune) bool {
	return r <= '\uFFFF' && (unicode.In(r, unicode.L, unicode.Mn, unicode.Nd, unicode.Pc) || r == '\u200C' || r == '\u200D')
}

func utf16Length(s string) int {
	length := 0
	for _, r := range s {
		length++
		if r > '\uFFFF' {
			length++
		}
	}
	return length
}

func isBlank(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return !unicode.IsSpace(r) })
}

// RegexOptions.IgnoreCase under .NET invariant globalization uses lowercase
// equivalence, distinct from RE2's Unicode simple-fold buckets. Invariant
// lowercase leaves Latin capital I with dot above unchanged.
func invariantLower(r rune) rune {
	if r == '\u0130' {
		return r
	}
	return unicode.ToLower(r)
}
