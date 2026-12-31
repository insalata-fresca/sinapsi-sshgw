package corev3

import (
	"strings"
	"unicode/utf8"
)

func candidates(w string) []string {
	var out []string
	firstSlash := -1
	if strings.HasPrefix(w, "-") {
		firstSlash = strings.IndexByte(w, '/')
	}
	short := strings.HasPrefix(w, "-") && !strings.HasPrefix(w, "--")
	for i := 0; i < len(w); i++ {
		if short && i >= 2 && !letter(w[i-1]) {
			short = false
		}
		if i != 0 && i != firstSlash && !(short && i >= 2 && i <= 7) && !strings.ContainsRune("=:@", rune(w[i-1])) {
			continue
		}
		c := w[i:]
		if i > 0 && w[i-1] == ':' && strings.HasPrefix(c, "//") && !strings.HasPrefix(c, "///") {
			continue
		}
		out = append(out, c)
		if len(out) > 64 {
			break
		}
	}
	return out
}

// Count the same starts as the net, including its 65th (overflow) candidate.
// Size checks apply to the whole command before any stage is evaluated.
func textLoad(stages [][]string, dir string) int {
	total := 0
	for _, words := range stages {
		for _, w := range words[1:] {
			for _, s := range candidates(w) {
				total += len(s) + 3
				if dir != "" && s[0] != '/' {
					total += len(dir) + 1 + len(s)
				}
			}
		}
	}
	return total
}

// net judges the candidates of a word. For a listed disk (protocol 4), a refusal
// of the whole word is deferred: the reading has to show that it is a DISK argument.
func (p *paths) net(w, dir string, listed bool) (code byte, deferred bool) {
	list := candidates(w)
	if len(list) > 64 {
		return NetLimit, false
	}
	// Starts are ordered byte offsets in the original spelling. Each is
	// on a rune boundary. Lowercase preserves rune count, not byte count.
	raw, lower := w, p.lower(w)
	folder := p.lower(dir)
	for _, s := range list {
		for len(raw) > len(s) {
			_, n := utf8.DecodeRuneInString(raw)
			_, m := utf8.DecodeRuneInString(lower)
			raw, lower = raw[n:], lower[m:]
		}
		p.folded[s] = lower
		if s[0] == '/' {
			if v, _ := p.eval(s); v != 0 {
				if !listed || len(s) != len(w) {
					return NetRefused, false
				}
				deferred = true
			}
			continue
		}
		r := lower
		for strings.HasPrefix(r, "./") || strings.HasPrefix(r, "../") {
			r = r[strings.IndexByte(r, '/')+1:]
		}
		if !strings.Contains(s, "/") {
			r = "~/" + lower // a name in an unknown folder
		}
		if p.hiddenFolded("/"+r) || dir != "" && p.hiddenFolded(folder+"/"+lower) {
			return NetRefused, false
		}
	}
	return 0, deferred
}
