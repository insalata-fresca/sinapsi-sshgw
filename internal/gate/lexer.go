package gate

import (
	"fmt"
	"strings"
)

const redirectionRefusal = "command redirects output to a file, only the safe stream forms " +
	"('2>/dev/null', '2>&1', '>/dev/null') are permitted on a read surface"

const shellPathExpansion = "command contains an unquoted wildcard or home-directory expansion"

func asciiDigit(c byte) bool { return c >= '0' && c <= '9' }

func redirectionBoundary(command string, i int) bool {
	return i == len(command) || strings.IndexByte(" \t|", command[i]) >= 0
}

// consumeRedirection permits /dev/null and ASCII descriptor duplication.
func consumeRedirection(command string, start int, allowFD bool) (int, bool) {
	i := start + 1
	if i < len(command) && command[i] == '&' {
		if !allowFD {
			return 0, false
		}
		startDigits := i + 1
		i = startDigits
		for i < len(command) && asciiDigit(command[i]) {
			i++
		}
		return i, i > startDigits && redirectionBoundary(command, i)
	}
	if i < len(command) && command[i] == '>' {
		i++
	}
	for i < len(command) && (command[i] == ' ' || command[i] == '\t') {
		i++
	}
	const devNull = "/dev/null"
	if !strings.HasPrefix(command[i:], devNull) {
		return 0, false
	}
	i += len(devNull)
	return i, redirectionBoundary(command, i)
}

// Shell syntax is ASCII. Each byte of any other character is copied into the
// token unchanged.
type commandSegment struct {
	argv  []string
	stage int
}

func lex(command string) ([]commandSegment, string) {
	return lexMode(command, false)
}

// A validated command cannot contain NUL, even inside quotes.
const outputRedirect = "\x00>"

func lexMode(command string, write bool) ([]commandSegment, string) {
	segs, code, detail, other := split(command, write)
	if other != "" {
		return nil, other
	}
	return segs, LexReason(code, detail)
}

// LexReason returns the exact diagnostic for a Stage 1 lexer answer.
// An empty diagnostic for a nonzero code indicates an invalid detail.
func LexReason(code, detail byte) string {
	if code != 2 && code != 8 && detail != 0 {
		return ""
	}
	switch code {
	case 1:
		return "escaped double quotes are not allowed on a read surface"
	case 2:
		if detail != '$' && detail != '`' {
			return ""
		}
		return fmt.Sprintf("command contains a shell expansion ('%c') inside double quotes, not allowed on a read surface", detail)
	case 3:
		return "command contains a shell control character ('&'), chaining and backgrounding are not allowed on a read surface; use a single read pipeline"
	case 4:
		return "command contains a shell control character (';'), chaining, redirection, subshell, and expansion are not allowed on a read surface; use a single read pipeline"
	case 5:
		return "pipeline has an empty stage (a leading or doubled '|')"
	case 6:
		return redirectionRefusal
	case 7:
		return "shell comments ('#') are not allowed on a read surface"
	case 8:
		if strings.IndexByte("<(){}`$\\\n\r", detail) < 0 {
			return ""
		}
		metachar := string(detail)
		switch detail {
		case '\n':
			metachar = "\\n"
		case '\r':
			metachar = "\\r"
		}
		return fmt.Sprintf("command contains a shell control character ('%s'), chaining, redirection, subshell, and expansion are not allowed on a read surface; use a single read pipeline", metachar)
	case 9:
		return "command has an unterminated quote"
	case 10:
		return "pipeline has an empty final stage (a trailing '|')"
	case 11:
		return shellPathExpansion
	}
	return ""
}

func split(command string, write bool) ([]commandSegment, byte, byte, string) {
	var segments []commandSegment
	stage := 0
	var segment []string
	var token strings.Builder
	var inToken, quotedToken, expandsPath bool
	var quote byte
	endToken := func() {
		if inToken {
			segment = append(segment, token.String())
			token.Reset()
			inToken = false
			quotedToken = false
		}
	}

	for i := 0; i < len(command); i++ {
		c := command[i]
		if quote != 0 {
			if quote == '"' && c == '\\' && i+1 < len(command) {
				switch command[i+1] {
				case '"':
					// An escaped quote cannot end a double-quoted word.
					return nil, 1, 0, ""
				case '\\':
					i++
				}
			}
			if c == quote {
				quote = 0
				continue
			}
			if quote == '"' && (c == '$' || c == '`') {
				return nil, 2, c, ""
			}
			token.WriteByte(c)
			inToken = true
			continue
		}

		switch c {
		case '\'', '"':
			quote, inToken = c, true
			quotedToken = true
		case ' ', '\t':
			endToken()
		case '|', ';', '&':
			list := c != '|' || (i+1 < len(command) && command[i+1] == '|')
			if write && list {
				if c != ';' {
					if i+1 == len(command) || command[i+1] != c {
						return nil, 0, 0, "background jobs are not allowed"
					}
					i++
				}
			} else if c == '&' {
				if i+1 < len(command) && command[i+1] == '>' {
					if next, ok := consumeRedirection(command, i+1, false); ok {
						endToken()
						i = next - 1
						continue
					}
				}
				return nil, 3, 0, ""
			} else if c == ';' {
				return nil, 4, 0, ""
			}
			endToken()
			if len(segment) == 0 {
				return nil, 5, 0, ""
			}
			segments = append(segments, commandSegment{segment, stage})
			segment = nil
			if list {
				stage = 0
			} else {
				stage++
			}
		case '>':
			if write {
				if !quotedToken && inToken && strings.Trim(token.String(), "0123456789") == "" {
					return nil, 0, 0, "explicit file descriptors are not allowed for writes"
				}
				endToken()
				segment = append(segment, outputRedirect)
				if i+1 < len(command) && command[i+1] == '>' {
					i++
				}
				continue
			}
			if quotedToken || strings.ContainsFunc(token.String(), func(r rune) bool { return r < '0' || r > '9' }) {
				return nil, 6, 0, ""
			}
			next, ok := consumeRedirection(command, i, true)
			if !ok {
				return nil, 6, 0, ""
			}
			token.Reset()
			inToken = false
			i = next - 1
		case '#':
			if !inToken {
				return nil, 7, 0, ""
			}
			token.WriteByte(c)
		case '<', '(', ')', '{', '}', '`', '$', '\\', '\n', '\r':
			return nil, 8, c, ""
		default:
			if strings.ContainsRune("*?[", rune(c)) || (c == '~' && (!inToken || command[i-1] == '=')) {
				expandsPath = true
			}
			token.WriteByte(c)
			inToken = true
		}
	}

	if quote != 0 {
		return nil, 9, 0, ""
	}
	endToken()
	if len(segment) > 0 {
		segments = append(segments, commandSegment{segment, stage})
	} else if len(segments) > 0 {
		return nil, 10, 0, ""
	}
	if expandsPath {
		return nil, 11, 0, ""
	}
	return segments, 0, 0, ""
}
