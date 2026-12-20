package jsontext

import (
	"strconv"
	"unicode/utf8"
)

// ValidString checks the encoding of a syntactically valid JSON string.
// encoding/json substitutes U+FFFD for a lone UTF-16 surrogate. Check the raw
// escapes so a correctly encoded U+FFFD can still be used as part of a string.
func ValidString(raw []byte) bool {
	if !utf8.Valid(raw) || len(raw) < 2 || raw[0] != '"' || raw[len(raw)-1] != '"' {
		return false
	}
	for i := 1; i < len(raw)-1; i++ {
		if raw[i] != '\\' {
			continue
		}
		i++
		if i >= len(raw)-1 {
			return false
		}
		if raw[i] != 'u' {
			continue
		}
		if i+4 >= len(raw)-1 {
			return false
		}
		code, _ := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
		i += 4
		if code < 0xd800 || code > 0xdfff {
			continue
		}
		if code >= 0xdc00 || i+6 >= len(raw)-1 || raw[i+1] != '\\' || raw[i+2] != 'u' {
			return false
		}
		next, _ := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
		if next < 0xdc00 || next > 0xdfff {
			return false
		}
		i += 6
	}
	return true
}
