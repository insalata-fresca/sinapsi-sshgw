package corev3

import (
	"path"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// Unicode 15.0 lowercase mappings are checked against the Stage 1 artifact in tests.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		if r == 0x130 || r > 0xffff {
			return r
		}
		return unicode.ToLower(r)
	}, s)
}
func key(s string) []uint16 { return utf16.Encode([]rune(fold(s))) }

// Each bit is a position before a token. Adjacent stars of the same
// kind collapse. A run of stars has at most a double then a single.
type mask [5]uint64
type glob struct {
	lit               map[uint16]mask
	star, double, one mask
	end               int
}

func (m *mask) set(i int) { m[i/64] |= 1 << (i % 64) }
func compile(s string) *glob {
	return compileUnits(key(s))
}
func compileUnits(u []uint16) *glob {
	g := &glob{lit: make(map[uint16]mask)}
	for i := 0; i < len(u); i++ {
		switch u[i] {
		case '*':
			j := i + 1
			for j < len(u) && u[j] == '*' {
				j++
			}
			if j-i >= 2 {
				g.double.set(g.end)
				g.end++
			}
			if (j-i)%2 != 0 {
				g.star.set(g.end)
				g.end++
			}
			i = j - 1
		case '?':
			g.one.set(g.end)
			g.end++
		default:
			m := g.lit[u[i]]
			m.set(g.end)
			g.lit[u[i]] = m
			g.end++
		}
	}
	return g
}
func (g *glob) match(u []uint16) bool {
	return g.matches(u, true)
}
func (g *glob) matches(u []uint16, finalLF bool) bool {
	a := mask{1}
	for j := 0; ; j++ {
		var carry uint64
		for i := 0; i <= g.end/64; i++ {
			v := a[i] | carry
			v |= (v & g.double[i]) << 1
			carry = ((v & (g.star[i] | g.double[i])) >> 63)
			a[i] = v | (v&g.star[i])<<1

		}
		if j == len(u) || finalLF && j == len(u)-1 && u[j] == 10 {
			if a[g.end/64]&(1<<(g.end%64)) != 0 {
				return true
			}
			if j == len(u) {
				return false
			}
		}
		lit := g.lit[u[j]]
		carry = 0
		var active uint64
		for i := 0; i <= g.end/64; i++ {
			next, stay := lit[i], uint64(0)
			if u[j] != '/' {
				next |= g.one[i]
				stay |= g.star[i]
			}
			if u[j] != 10 {
				stay |= g.double[i]
			}
			step := a[i] & next
			a[i] = step<<1 | carry | (a[i] & stay)
			carry = step >> 63
			active |= a[i]
		}
		if active == 0 {
			return false
		}
	}
}

// A literal run between wildcards is mandatory. Test the longest one
// before building the automaton. Compare complete folded UTF-8 strings:
// a literal never begins or ends partway through a surrogate pair.
type globPlan struct {
	fixed   string
	matcher *glob
}

func plan(pattern string) *globPlan {
	var longest string
	for len(pattern) > 0 {
		i := strings.IndexAny(pattern, "*?")
		if i < 0 {
			i = len(pattern)
		}
		if i > len(longest) {
			longest = pattern[:i]
		}
		if i == len(pattern) {
			break
		}
		pattern = pattern[i+1:]
	}
	return &globPlan{fixed: fold(longest)}
}

// Both maps belong to a single evaluation.
type paths struct {
	Policy
	plans  map[string]*globPlan
	folded map[string]string
}

func (p *paths) lower(s string) string {
	if v, ok := p.folded[s]; ok {
		return v
	}
	if p.folded == nil {
		p.folded = make(map[string]string)
	}
	v := fold(s)
	p.folded[s] = v
	return v
}
func (p *paths) any(list []string, s string) bool {
	return len(list) > 0 && p.anyFolded(list, p.lower(s))
}
func (p *paths) anyFolded(list []string, s string) bool {
	if len(list) == 0 {
		return false
	}
	if p.plans == nil {
		p.plans = make(map[string]*globPlan)
	}
	var units []uint16
	for _, pattern := range list {
		g := p.plans[pattern]
		if g == nil {
			g = plan(pattern)
			p.plans[pattern] = g
		}
		if !strings.Contains(s, g.fixed) {
			continue
		}
		if g.matcher == nil {
			g.matcher = compile(pattern)
		}
		if units == nil {
			units = utf16.Encode([]rune(s))
		}
		if g.matcher.match(units) {
			return true
		}
	}
	return false
}
func (p *paths) protectedFolded(s string) bool {
	return p.anyFolded(p.Protected, s) && !slices.Contains(p.Safe, s)
}
func (p *paths) deniedFolded(s string) bool {
	return (p.anyFolded(p.GlobalDeny, s) || p.anyFolded(p.Deny, s)) && !p.anyFolded(p.GlobalAllowOverride, s)
}
func (p *paths) hiddenFolded(s string) bool {
	clean := path.Clean(s)
	return p.protectedFolded(s) || s != clean && p.protectedFolded(clean) || p.deniedFolded(clean)
}
func (p *paths) eval(s string) (byte, string) {
	if !strings.HasPrefix(s, "/") {
		return 1, ""
	}
	if !utf8.ValidString(s) {
		return 2, ""
	}
	if strings.ContainsAny(s, "*?[]") {
		return 3, ""
	}
	var parts []string
	for x := range strings.SplitSeq(s, "/") {
		switch x {
		case "", ".":
			continue
		case "..":
			if len(parts) == 0 {
				return 4, ""
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, x)
		}
	}
	clean := "/" + strings.Join(parts, "/")
	// Folding never changes a slash or a dot. Preserve the original
	// spelling for the canonical path returned to the caller.
	raw := p.lower(s)
	if clean != s {
		p.folded[clean] = path.Clean(raw)
	}
	if p.protectedFolded(p.lower(clean)) || clean != s && p.protectedFolded(raw) {
		return 5, clean
	}
	if len(p.Allow) > 0 {
		if !p.any(p.Allow, clean) {
			return 6, clean
		}
		if p.any(p.Deny, clean) {
			return 7, clean
		}
	} else if p.deniedFolded(p.lower(clean)) {
		return 8, clean
	}
	return 0, clean
}
func (p *paths) up(s string) bool {
	if len(s) < 2 || len(s) > 4096 || s[0] != '/' || path.Clean(s) != s {
		return false
	}
	for i := range s {
		if !letter(s[i]) && !digit(s[i]) && !strings.ContainsRune("_./-", rune(s[i])) {
			return false
		}
	}
	v, _ := p.eval(s)
	return v == 0 && !p.any(p.GlobalDeny, s) && !p.any(p.Deny, s) && !p.any(p.NoUpload, s) && !p.any(p.Protected, s)
}
func (p *paths) app(s string, roots []string) bool {
	if !p.up(s) || !p.any(p.Writable, s) || p.any(p.NoWrite, s) {
		return false
	}
	for _, r := range roots {
		if strings.HasPrefix(s, r+"/") {
			return true
		}
	}
	return false
}
