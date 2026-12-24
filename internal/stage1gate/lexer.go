//go:build stage1oracle

// Frozen at 5e1c782 for the Stage 1 benchmark.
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
					return nil, "escaped double quotes are not allowed on a read surface"
				case '\\':
					i++
				}
			}
			if c == quote {
				quote = 0
				continue
			}
			if quote == '"' && (c == '$' || c == '`') {
				return nil, fmt.Sprintf("command contains a shell expansion ('%c') inside double quotes, not allowed on a read surface", c)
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
						return nil, "background jobs are not allowed"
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
				return nil, "command contains a shell control character ('&'), chaining and backgrounding are not allowed on a read surface; use a single read pipeline"
			} else if c == ';' {
				return nil, "command contains a shell control character (';'), chaining, redirection, subshell, and expansion are not allowed on a read surface; use a single read pipeline"
			}
			endToken()
			if len(segment) == 0 {
				return nil, "pipeline has an empty stage (a leading or doubled '|')"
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
					return nil, "explicit file descriptors are not allowed for writes"
				}
				endToken()
				segment = append(segment, outputRedirect)
				if i+1 < len(command) && command[i+1] == '>' {
					i++
				}
				continue
			}
			if quotedToken || strings.ContainsFunc(token.String(), func(r rune) bool { return r < '0' || r > '9' }) {
				return nil, redirectionRefusal
			}
			next, ok := consumeRedirection(command, i, true)
			if !ok {
				return nil, redirectionRefusal
			}
			token.Reset()
			inToken = false
			i = next - 1
		case '#':
			if !inToken {
				return nil, "shell comments ('#') are not allowed on a read surface"
			}
			token.WriteByte(c)
		case '<', '(', ')', '{', '}', '`', '$', '\\', '\n', '\r':
			metachar := string(c)
			switch c {
			case '\n':
				metachar = "\\n"
			case '\r':
				metachar = "\\r"
			}
			return nil, fmt.Sprintf("command contains a shell control character ('%s'), chaining, redirection, subshell, and expansion are not allowed on a read surface; use a single read pipeline", metachar)
		default:
			if strings.ContainsRune("*?[", rune(c)) || (c == '~' && (!inToken || command[i-1] == '=')) {
				expandsPath = true
			}
			token.WriteByte(c)
			inToken = true
		}
	}

	if quote != 0 {
		return nil, "command has an unterminated quote"
	}
	endToken()
	if len(segment) > 0 {
		segments = append(segments, commandSegment{segment, stage})
	} else if len(segments) > 0 {
		return nil, "pipeline has an empty final stage (a trailing '|')"
	}
	if expandsPath {
		return nil, shellPathExpansion
	}
	return segments, ""
}
