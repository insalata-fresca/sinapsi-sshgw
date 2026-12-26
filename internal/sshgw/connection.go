package sshgw

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxConnectionNameLength = 128
)

func ValidateConnectionName(s *string) string {
	return validateRequired(s, "connectionName", maxConnectionNameLength, "control characters")
}

func validateRequired(s *string, paramName string, limit int, controls string) string {
	if s == nil || isBlank(*s) {
		return paramName + " is required"
	}
	if length := utf16Length(*s); length > limit {
		return tooLong(paramName, length, limit)
	}
	switch {
	case !utf8.ValidString(*s):
		return paramName + " contains invalid UTF-8"
	case strings.ContainsFunc(*s, unicode.IsControl):
		return paramName + " contains " + controls
	default:
		return ""
	}
}

func tooLong(paramName string, length, limit int) string {
	return fmt.Sprintf("%s too long (%d chars; max %d)", paramName, length, limit)
}
