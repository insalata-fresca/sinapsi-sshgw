package sshgw

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"path"
)

// Decision events repeat caller text in command, verb and reason, the write
// audit in command. Other steps shorten that text before it gets there. So the
// place where a credential can begin is looked for in the command as the caller
// sent it, and each field is then decided from that place and never from the
// shortened text.

const hiddenText = "[redacted]"

// Signs of a credential. The end of a match is the last byte that an event may
// show, and the earliest end counts.
var credentialSigns = []*regexp.Regexp{
	// --password VALUE
	regexp.MustCompile(`(?i)--[^\s=]*?(?:pass|secret|token|api[-_]?key)`),
	// PGPASSWORD=VALUE or user[password]=VALUE. Sanitize also reads spaces
	// before the separator.
	regexp.MustCompile(`(?i)(?:pass|pwd|secret|token|key|cred|auth|bearer)[^\s=:]*[\s\v\x{85}\p{Z}]*[=:]`),
	regexp.MustCompile(`(?i)-----BEGIN `),
}

// credentialMark returns the first place in the command from which on it can
// hold a credential, or -1. It reads the text as a shell does, without quotes
// and backslashes, because they can split a name or an address.
func credentialMark(command string) int {
	plain := make([]byte, 0, len(command))
	places := make([]int, 0, len(command))
	for i := range len(command) {
		if c := command[i]; c != '\'' && c != '"' && c != '\\' {
			plain = append(plain, c)
			places = append(places, i)
		}
	}
	text := string(plain)
	mark := -1
	for _, sign := range credentialSigns {
		if loc := sign.FindStringIndex(text); loc != nil && (mark < 0 || loc[1] < mark) {
			mark = loc[1]
		}
	}
	// A password in an address can hold a slash, a space or an @ itself.
	if i := strings.Index(text, "//"); i >= 0 && strings.LastIndexByte(text, '@') > i && (mark < 0 || i+2 < mark) {
		mark = i + 2
	}
	if mark < 0 {
		return -1
	}
	return places[mark-1] + 1
}

// hideCommand returns shown without anything that stands behind the mark in the
// original. shown is the original after steps that keep its beginning. The
// result is shown itself, or a beginning of it and a marker.
func hideCommand(shown, original string) string {
	original = strings.TrimLeftFunc(original, unicode.IsSpace)
	mark := credentialMark(original)
	if mark < 0 {
		return shown
	}
	same := 0
	for same < mark && same < len(shown) {
		r, size := utf8.DecodeRuneInString(original[same:mark])
		if s, n := utf8.DecodeRuneInString(shown[same:]); s != r || n != size {
			break
		}
		same += size
	}
	if strings.TrimSpace(shown[same:]) == hiddenText {
		return shown
	}
	return shown[:same] + hiddenText
}

// hideVerb returns verb unless the mark stands in the first word of the
// original, from which the verb was taken.
func hideVerb(verb, original string) string {
	original = strings.TrimLeftFunc(original, unicode.IsSpace)
	end := strings.IndexAny(original, " \t")
	if end < 0 {
		end = len(original)
	}
	if mark := credentialMark(original); mark >= 0 && mark < end {
		return hiddenText
	}
	return verb
}

// ContentSummary is for event display only. Keep payloads out of both logs,
// even when syntax is invalid or the command was refused.
var displayPath = regexp.MustCompile(`^/[A-Za-z0-9_./-]+$`)

func ContentSummary(command string) (string, bool) {
	stages, code, _ := v.Words(command)
	if code != 0 {
		return hiddenText, true
	}
	var summary []string
	for _, argv := range stages {
		verb := path.Base(argv[0])
		switch verb {
		case "echo", "printf", "tee", "sed":
		default:
			continue
		}
		text := verb
		if (verb == "tee" && len(argv) > 1) || (verb == "sed" && len(argv) == 4 && argv[1] == "-i") {
			if argv[1] == "-a" || argv[1] == "-i" {
				text += " " + argv[1]
			}
			if dest := argv[len(argv)-1]; displayPath.MatchString(dest) {
				text += " " + dest
			}
		}
		summary = append(summary, text)
	}
	return strings.Join(summary, " | "), len(summary) > 0
}
