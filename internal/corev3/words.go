package corev3

import (
	"strings"
	"unicode/utf8"
)

func control(s string) bool {
	return strings.ContainsFunc(s, func(r rune) bool { return r < 32 || r >= 127 && r <= 159 })
}

// Cut preserves part boundaries and reports the first ambiguous shell form
// in the whole command, before any part goes to Lex.
func Cut(s string) ([]string, byte) {
	var parts []string
	var quote, odd byte
	from := 0
	for i := 0; i < len(s); i++ {
		b := s[i]
		switch {
		case quote == '"' && b == '\\' && i+1 < len(s):
			i++
		case quote != 0:
			if b == quote {
				quote = 0
			}
		case b == '\'' || b == '"':
			quote = b
		case b == ';':
			parts, from = append(parts, s[from:i]), i+1
		case b == '&' && i+1 < len(s) && s[i+1] == '&':
			parts, from = append(parts, s[from:i]), i+2
			i++
		case odd == 0 && b == '&' && i+1 < len(s) && s[i+1] == '>':
			odd = 0x03
		case odd == 0 && b == '>' && i >= 2 && asciiDigit(s[i-1]) && asciiDigit(s[i-2]):
			odd = 0x06
		case odd == 0 && b == '~' && i >= 1 && s[i-1] == ':':
			odd = 0x0B
		}
	}
	return append(parts, s[from:]), odd
}

func Words(s string) ([][]string, byte, byte) {
	return split(s, nil)
}

func split(s string, positions *[16]int) ([][]string, byte, byte) {
	if !utf8.ValidString(s) {
		return nil, InvalidUTF8, 0
	}
	if strings.TrimSpace(s) == "" {
		return nil, Blank, 0
	}
	if control(s) {
		return nil, ControlCharacter, 0
	}
	parts, odd := Cut(s)
	if odd != 0 {
		return nil, SplitError, odd
	}
	var stages [][]string
	for _, part := range parts {
		pipeline, why := Lex(part)
		if why != 0 {
			return nil, SplitError, why
		}
		if len(pipeline) == 0 {
			return nil, NoStage, 0
		}
		if positions != nil && len(stages)+len(pipeline) <= len(positions) {
			for i := range pipeline {
				positions[len(stages)+i] = i
			}
		}
		stages = append(stages, pipeline...)
	}
	count := 0
	for _, stage := range stages {
		count += len(stage)
		for _, w := range stage {
			if len(w) > 4096 {
				return nil, TooManyWords, 0
			}
		}
	}
	if len(stages) > 16 || count > 256 {
		return nil, TooManyWords, 0
	}
	return stages, 0, 0
}

// Stage 1 read lexer, adapted from internal/gate/lexer.go in v0.3.1.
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

func Lex(command string) ([][]string, byte) {
	var segments [][]string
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
					return nil, 1
				case '\\':
					i++
				}
			}
			if c == quote {
				quote = 0
				continue
			}
			if quote == '"' && (c == '$' || c == '`') {
				return nil, 2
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
			if c == '&' {
				if i+1 < len(command) && command[i+1] == '>' {
					if next, ok := consumeRedirection(command, i+1, false); ok {
						endToken()
						i = next - 1
						continue
					}
				}
				return nil, 3
			} else if c == ';' {
				return nil, 4
			}
			endToken()
			if len(segment) == 0 {
				return nil, 5
			}
			segments = append(segments, segment)
			segment = nil
		case '>':
			if quotedToken || strings.ContainsFunc(token.String(), func(r rune) bool { return r < '0' || r > '9' }) {
				return nil, 6
			}
			next, ok := consumeRedirection(command, i, true)
			if !ok {
				return nil, 6
			}
			token.Reset()
			inToken = false
			i = next - 1
		case '#':
			if !inToken {
				return nil, 7
			}
			token.WriteByte(c)
		case '<', '(', ')', '{', '}', '`', '$', '\\', '\n', '\r':
			return nil, 8
		default:
			if strings.ContainsRune("*?[", rune(c)) || (c == '~' && (!inToken || command[i-1] == '=')) {
				expandsPath = true
			}
			token.WriteByte(c)
			inToken = true
		}
	}

	if quote != 0 {
		return nil, 9
	}
	endToken()
	if len(segment) > 0 {
		segments = append(segments, segment)
	} else if len(segments) > 0 {
		return nil, 10
	}
	if expandsPath {
		return nil, 11
	}
	return segments, 0
}
