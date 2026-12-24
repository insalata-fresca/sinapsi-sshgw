//go:build stage1oracle

// Frozen at 5e1c782 for the Stage 1 benchmark.
package gate

import (
	"strings"
	"unicode"
)

// .NET char predicates inspect one UTF-16 code unit. A supplementary code
// point is two surrogate chars, neither of which is a letter or a digit.
func isCharLetter(r rune) bool {
	return r <= '\uFFFF' && unicode.IsLetter(r)
}

func isCharDigit(r rune) bool {
	return r <= '\uFFFF' && unicode.IsDigit(r)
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
