package corev3

import (
	"slices"
	"strconv"
	"strings"
)

func digits(s string) bool { return len(s) > 0 && strings.Trim(s, "0123456789") == "" }
func hostname(h string) bool {
	if len(h) == 0 || len(h) > 253 || !letter(h[0]) && !digit(h[0]) && h[0] != ':' {
		return false
	}
	for i := range h {
		if !letter(h[i]) && !digit(h[i]) && !strings.ContainsRune("._:-", rune(h[i])) {
			return false
		}
	}
	if strings.Count(h, ":") >= 2 {
		return !strings.Contains(h, ".") && !strings.HasPrefix(strings.ToLower(strings.TrimLeft(h, "0:")), "ffff:")
	}
	e, _, _ := strings.Cut(h, ":")
	parts := strings.Split(strings.TrimSuffix(e, "."), ".")
	if slices.Contains(parts, "") {
		return false
	}
	for _, x := range parts {
		if digits(x) {
			continue
		}
		if len(x) >= 2 && (x[:2] == "0x" || x[:2] == "0X") && strings.Trim(x[2:], "0123456789abcdefABCDEF") == "" {
			continue
		}
		return true
	}
	if len(parts) != 4 {
		return false
	}
	for _, x := range parts {
		if len(x) > 3 || !digits(x) || len(x) > 1 && x[0] == '0' {
			return false
		}
		v, _ := strconv.Atoi(x)
		if v > 255 {
			return false
		}
	}
	return true
}
func (p Part) fits(b byte) bool {
	return p.Class&Lower != 0 && b >= 'a' && b <= 'z' || p.Class&Upper != 0 && b >= 'A' && b <= 'Z' || p.Class&Digit != 0 && digit(b) || strings.IndexByte(p.Chars, b) >= 0
}
func pattern(parts []Part, s string) bool {
	if len(s) > 1024 {
		return false
	}
	var cur, next [1025]bool
	cur[0] = true
	for _, p := range parts {
		clear(next[:])
		for i := 0; i < len(s); i++ {
			if !cur[i] && !(p.Repeat >= Any && next[i]) {
				continue
			}
			if !strings.HasPrefix(s[i:], p.Lead) {
				continue
			}
			j := i + len(p.Lead)
			if j < len(s) && p.fits(s[j]) {
				next[j+1] = true
			}
			for _, w := range p.Words {
				if strings.HasPrefix(s[j:], w) {
					next[j+len(w)] = true
				}
			}
		}
		if p.Repeat == Maybe || p.Repeat == Any {
			for j := 0; j <= len(s); j++ {
				next[j] = next[j] || cur[j]
			}
		}
		cur = next
	}
	return cur[len(s)]
}
func (x *evaluation) fits(v string, a Arg, n *Node) bool {
	if a.KeySep != 0 {
		var ok bool
		if v, ok = a.suffix(v); !ok {
			return false
		}
	}
	switch a.Kind {
	case Path:
		return v != "" && (v != "-" || n.Flags&Stdin != 0)
	case Number:
		if len(v) > 0 && (v[0] == '+' || v[0] == '-') {
			v = v[1:]
		}
		return len(v) <= 18 && digits(v)
	case Word:
		return slices.Contains(a.Words, v)
	case Text:
		return true
	case Pattern:
		return pattern(a.Parts, v)
	case Host:
		if hostname(v) {
			return true
		}
		for _, b := range a.Words {
			if s, ok := strings.CutPrefix(v, b); ok && hostname(s) {
				return true
			}
		}
	case URL:
		s, r, ok := strings.Cut(v, "://")
		if !ok || !Printable(v, 33) || strings.ContainsAny(v, "{}[]\\") || !slices.Contains(a.Words, strings.ToLower(s)) {
			return false
		}
		if i := strings.IndexAny(r, "/?#"); i >= 0 {
			r = r[:i]
		}
		return hostname(r)
	case Listed:
		u := strings.TrimSuffix(v, ".service")
		if len(u) < 1 || len(u) > 128 || u[0] == '-' || !slices.Contains(x.q.Server.Units, v) {
			return false
		}
		for i := range u {
			if !letter(u[i]) && !digit(u[i]) && u[i] != '_' && u[i] != '-' {
				return false
			}
		}
		return !x.any(x.UnitDeny, u)
	case Disk:
		return slices.Contains(x.q.Server.Disks, v)
	case Range:
		return a.span(v)
	}
	return false
}
