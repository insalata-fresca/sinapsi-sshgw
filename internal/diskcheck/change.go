package diskcheck

import (
	"maps"
	"regexp"
	"strings"
)

// Change is the only difference permitted between the two observations.
type Change struct {
	number uint64
	add    *partition // nil for deletion
}

var (
	remove   = regexp.MustCompile(`^--delete=([1-9][0-9]{0,2})$`)
	create   = regexp.MustCompile(`^--new=([1-9][0-9]{0,2}):([1-9][0-9]{0,14}):([1-9][0-9]{0,14})$`)
	typecode = regexp.MustCompile(`^--typecode=([1-9][0-9]{0,2}):(BF01|EF00|EF02)$`)
)

// Mutation recognizes the approved words, including either order of the two
// creation options. Never infer an operation from just a path or a row flag.
func Mutation(words []string, alias string) (Change, bool) {
	if len(words) < 3 || words[len(words)-1] != alias {
		return Change{}, false
	}
	switch words[0] {
	case "sgdisk", "/usr/sbin/sgdisk", "/sbin/sgdisk":
	default:
		return Change{}, false
	}
	if len(words) == 3 {
		m := remove.FindStringSubmatch(words[1])
		if m == nil {
			return Change{}, false
		}
		n, _ := numbers(m[1])
		return Change{number: n[0]}, true
	}
	if len(words) != 4 {
		return Change{}, false
	}
	a, b := words[1], words[2]
	if strings.HasPrefix(a, "--typecode=") {
		a, b = b, a
	}
	m, code := create.FindStringSubmatch(a), typecode.FindStringSubmatch(b)
	if m == nil || code == nil || code[1] != m[1] {
		return Change{}, false
	}
	n, _ := numbers(m[1:]...)
	if n[1]%2048 != 0 || n[2] <= n[1] {
		return Change{}, false
	}
	return Change{number: n[0], add: &partition{first: n[1], last: n[2], code: code[2]}}, true
}

// Expected checks the preconditions and constructs the exact expected table
// before the approval is used.
func (s Snapshot) Expected(change Change) (Snapshot, bool) {
	if change.number == 0 || change.number > s.capacity {
		return Snapshot{}, false
	}
	_, exists := s.rows[change.number]
	s.rows = maps.Clone(s.rows)
	if part := change.add; part != nil {
		if exists || part.first < s.first || part.last > s.last || part.first%s.alignment != 0 {
			return Snapshot{}, false
		}
		for _, other := range s.rows {
			if part.first <= other.last && other.first <= part.last {
				return Snapshot{}, false
			}
		}
		s.rows[change.number] = *part
	} else {
		if !exists {
			return Snapshot{}, false
		}
		delete(s.rows, change.number)
	}
	return s, true
}

// Matches ignores the derived alignment and display sizes.
func (s Snapshot) Matches(actual Snapshot) bool {
	return s.device != "" && s.geometry == actual.geometry && maps.Equal(s.rows, actual.rows)
}
