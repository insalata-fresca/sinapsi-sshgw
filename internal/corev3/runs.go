package corev3

import (
	"slices"
	"unicode/utf16"
)

// Server patterns use the original UTF-16 units, including a final line feed.
type exactGlobs map[string]*glob

func (m exactGlobs) match(pattern, value string) bool {
	return m.first([]string{pattern}, value) == 0
}

func (m exactGlobs) first(patterns []string, value string) int {
	units := utf16.Encode([]rune(value))
	for i, pattern := range patterns {
		g := m[pattern]
		if g == nil {
			g = compileUnits(utf16.Encode([]rune(pattern)))
			m[pattern] = g
		}
		if g.matches(units, false) {
			return i
		}
	}
	return -1
}

// Return the first failed condition of section 8.1, or zero for a match.
func (r *reading) mismatch(entry RunEntry, globs exactGlobs) int {
	if !slices.Equal(entry.Words, r.node.Path) {
		return 1
	}
	if r.effect > entry.Effect {
		return 2
	}
	for _, u := range r.uses {
		if u.node != r.node || !slices.Contains(entry.Options, u.opt.Name) {
			return 3
		}
	}
	for _, name := range entry.Options {
		if !r.seen[binding{r.node, option(r.node, name)}] {
			return 3
		}
	}
	k, m := 0, len(entry.Args)
	for _, a := range r.args {
		if a.kind.Kind == 0 {
			continue
		}
		if m == 0 || !globs.match(entry.Args[min(k, m-1)], a.v) {
			return 4
		}
		k++
	}
	if k < m {
		return 4
	}
	return 0
}

func (x *evaluation) approve(a Answer, write *reading) Answer {
	a = x.ticket(a)
	if a.Decision != Approval {
		return a
	}
	globs := exactGlobs{}
	index := -1
	if x.q.Op == Upload {
		if len(x.q.Server.Uploads) > 0 && x.app(x.q.Path, x.q.Server.Roots) {
			index = globs.first(x.q.Server.Uploads, x.q.Path)
		}
	} else {
		for i, entry := range x.q.Server.Runs {
			if write.mismatch(entry, globs) == 0 {
				index = i
				break
			}
		}
	}
	if index >= 0 {
		a.Decision, a.Code, a.Detail = Allow, RunsUnasked, byte(index)
	}
	return a
}
