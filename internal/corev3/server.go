package corev3

import (
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

type Server struct {
	Words, Units, Roots []string
	Only                bool
	Writes              [][]string
	Runs                []RunEntry
	Uploads             []string
	Disks               []string // protocol 4
}

type RunEntry struct {
	Words         []string
	Effect        byte
	Options, Args []string
}

func validStrings(list []string) bool {
	for _, w := range list {
		if w == "" || !utf8.ValidString(w) {
			return false
		}
	}
	return true
}

func (s Server) valid() bool {
	if !validStrings(s.Words) || !validStrings(s.Units) || !validStrings(s.Uploads) {
		return false
	}
	for _, entry := range s.Runs {
		if len(entry.Words) == 0 || entry.Effect < 1 || entry.Effect > 2 ||
			!validStrings(entry.Words) || !validStrings(entry.Options) || !validStrings(entry.Args) {
			return false
		}
	}
	for _, r := range s.Roots {
		if len(r) < 2 || r[0] != '/' || path.Clean(r) != r {
			return false
		}
	}
	for _, entry := range s.Writes {
		if !s.Only || len(entry) == 0 || slices.Contains(entry, "") {
			return false
		}
	}
	return !slices.ContainsFunc(s.Disks, func(d string) bool { return !validDisk(d) })
}
func (x *evaluation) denies(v string) bool {
	s := x.q.Server
	for _, d := range s.Words {
		if !digits(d) {
			if strings.Contains(x.lower(v), x.lower(d)) {
				return true
			}
			continue
		}
		for i := 0; i < len(v); {
			if v[i] > 127 {
				return true
			}
			if !digit(v[i]) {
				i++
				continue
			}
			j := i
			for i < len(v) && digit(v[i]) {
				i++
			}
			if strings.TrimLeft(v[j:i], "0") == strings.TrimLeft(d, "0") {
				return true
			}
		}
	}
	return false
}
func (x *evaluation) directory() Answer {
	d := x.q.Directory
	if d != "" {
		if d[0] != '/' || !utf8.ValidString(d) || path.Clean(d) != d || control(d) || strings.ContainsAny(d, " ;&|$\x60\"'<> (){}[]*?~\\!#") {
			return answer(Unknown, BadDirectory)
		}
		if x.denies(d) {
			return answer(Forbidden, ServerWord)
		}
		if x.hiddenFolded(x.lower(d)) {
			return answer(Secret, DirectoryRefused)
		}
	}
	return answer(Read, 0)
}
func (r *reading) server() {
	d, s := r.q.Directory, r.q.Server
	for i, a := range r.args {
		if a.operand && a.kind.Kind == Disk && r.node.Flags&DiskCheck != 0 && r.effect > 0 {
			r.Checks = append(r.Checks, Check{Path: a.v, Disk: true})
		}
		if a.kind.Kind != Path || a.v == "-" {
			continue
		}
		r.Row = a.row
		v := a.v
		abs := strings.HasPrefix(v, "/")
		p := v
		var clean string
		if !abs {
			if d != "" {
				p = d + "/" + v
				r.folded[p] = r.lower(d) + "/" + r.lower(v)
			} else if len(r.Allow) > 0 {
				r.stop(Secret, PathRelative, i)
				return
			} else {
				p = ""
			}
		}
		if p != "" {
			var detail byte
			detail, clean = r.eval(p)
			if detail != 0 {
				r.stop(Secret, PathRefused, i)
				r.Detail = detail
				return
			}
		}
		// With no directory, a relative path still has to pass steps 3 and 4 (P6, Q4).
		write := a.kind.Flags&Write != 0
		if r.recurse && a.kind.Flags&Target != 0 {
			list := r.Walk
			if write {
				list = r.WriteWalk
			}
			if !abs || slices.Contains(strings.Split(v, "/"), "..") || !r.any(list, clean) {
				r.stop(Secret, WalkRefused, i)
				return
			}
		}
		if write {
			if !r.app(v, s.Roots) {
				r.stop(Forbidden, WriteRefused, i)
				return
			}
			r.Checks = append(r.Checks, Check{Path: v, Folder: a.kind.Flags&Folder != 0})
		}
	}
	r.Row = r.node.Row
	if r.effect > 0 {
		if s.Only && !slices.ContainsFunc(s.Writes, func(w []string) bool { return len(w) <= len(r.node.Path) && slices.Equal(w, r.node.Path[:len(w)]) }) {
			r.stop(Forbidden, WriteNotListed, Absent)
			return
		}
		if d != "" && r.count != 1 {
			r.stop(Forbidden, WriteInDirectory, Absent)
			return
		}
	}
	r.Class = r.effect
}
