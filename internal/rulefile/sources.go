package rulefile

import (
	"crypto/sha256"
	"errors"
	"strings"
	"unicode/utf8"

	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// ReadSources uses the same scanner and checker for immutable input snapshots.
func ReadSources(files []string, dataFor func(string) []byte) (Rules, error) {
	p := parser{lists: map[string]*definition{}, blocks: map[string]*definition{}, tools: map[string]*tool{}}
	if len(files) == 0 {
		return Rules{}, errors.New("no input files")
	}
	// SPEC: hash the exact input bytes in argument order, with no implicit newline.
	h := sha256.New()
	for _, f := range files {
		data := dataFor(f)
		h.Write(data)
		lines := strings.Split(string(data), "\n")
		if len(lines) == 1 || lines[len(lines)-1] != "" {
			p.bad(c.Location{File: f, Line: len(lines)}, "missing final line feed")
		} else {
			lines = lines[:len(lines)-1]
		}
		for i, s := range lines {
			p.at = c.Location{File: f, Line: i + 1}
			if !utf8.ValidString(s) || strings.ContainsFunc(s, forbiddenRune) {
				p.bad(p.at, "invalid text or control character")
				p.previous = ""
				continue
			}
			p.statement(strings.TrimLeft(s, " "))
		}
	}
	copy(p.TableID[:], h.Sum(nil))
	p.finish()
	if len(p.problems) > 0 {
		return Rules{}, errors.Join(p.problems...)
	}
	return p.Rules, nil
}
