package gate

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	maxConnectionNameLength = 128
	maxCommandLength        = 8192
	maxPathLength           = 4096
)

func ValidateConnectionName(s *string) string {
	return validateRequired(s, "connectionName", maxConnectionNameLength, "control characters")
}

func ValidateCommand(s *string) string {
	return validateRequired(s, "cmdString", maxCommandLength, "control characters or newlines")
}

func ValidatePath(s *string, paramName string) string {
	if refusal := validateRequired(s, paramName, maxPathLength, "control characters or newlines"); refusal != "" {
		return refusal
	}
	if (*s)[0] == '-' {
		return paramName + " must not start with '-'"
	}
	return ""
}

func ValidateDirectory(s *string) string {
	if s == nil || *s == "" {
		return ""
	}
	if length := utf16Length(*s); length > maxPathLength {
		return tooLong("directory", length, maxPathLength)
	}
	if (*s)[0] != '/' {
		return "directory must be an absolute path"
	}
	if !utf8.ValidString(*s) {
		return "directory contains invalid UTF-8"
	}
	for _, r := range *s {
		if unicode.IsControl(r) {
			return "directory contains control characters or newlines"
		}
		if strings.ContainsRune(" ;&|$`\"'<>(){}[]*?~\\!#", r) {
			return fmt.Sprintf("directory must not contain shell metacharacters (found '%c')", r)
		}
	}
	return ""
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
