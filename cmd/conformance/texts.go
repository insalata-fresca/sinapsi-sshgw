//go:build linux

package main

import (
	"path"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

// Keep the deciding byte beyond common text buffers. Contrast a match
// with a same-length miss so merely rejecting a long field cannot pass.
func (e *exam) texts() {
	ask := func(q []byte) { e.compare("text", q) }
	cmd := func(s, dir string, deny []string) {
		ask(commands(p.CommandsQuestion{Command: s, Directory: dir, Stages: gate.Words(s).Stages, Deny: deny}))
	}
	wr := func(s string, policy p.WritePolicy) { ask(writes(p.WritesQuestion{Command: s, Policy: policy})) }
	parent := func(f string, roots, terms []string) {
		ask(parents(p.ParentsQuestion{File: f, Parent: path.Dir(f), Roots: roots, Words: terms}))
	}
	roots := []string{folder}
	// Keep the same decisive context while varying each list entry.
	for _, field := range fields() {
		if !e.selected(field.op) {
			continue
		}
		s := field.hit
		for _, entry := range []string{s, s[:len(s)-1], s + "x", strings.ToUpper(s), s + "-blue", "blue" + s, s + "/", s + "\n", "a/../" + s, "./" + s, "a//" + s} {
			ask(field.encode([]string{entry}))
		}
	}
	// Short and long operands with a matching and a neighbouring directory.
	for _, n := range []int{64, 127, 128, 255, 256, 1000, 1023, 1024, 4000, 4095, 4096, 8185, 8192, 12288, 24572, 24576} {
		for _, end := range []string{"blue", "plum"} {
			s := folder + "/" + strings.Repeat("a", n-len(folder)-5) + end
			deny := []string{"**/*blue"}
			ask(words(s))
			ask(words(s[:n-1] + "*"))
			ask(verdict(s[:n-1]+"*", 0, nil))
			if n <= 4096 {
				ask(paths(s, p.Lists{Deny: deny}))
			}
			if n <= 12288 {
				ask(names(s, []string{"blue"}))
				ask(uploads(p.UploadsQuestion{Path: s, Words: []string{"blue"}}))
				parent(s, roots, []string{"blue"})
				cmd("cat note", s, []string{"**/*blue/note"})
				ask(writes(p.WritesQuestion{Command: "echo note", Directory: s, Read: p.Allow, Policy: p.WritePolicy{SiteWords: []string{"blue"}}}))
			}
			if n <= 24572 {
				cmd("cat "+s, "", deny)
				cmd("cat "+strings.TrimPrefix(s, folder+"/"), folder, []string{folder + "/*blue"})
			}
			if n <= 8185 {
				wr("touch "+s, p.WritePolicy{Roots: roots, Tokens: []string{"blue"}})
				wr("echo "+s, p.WritePolicy{SiteWords: []string{"blue"}})
			}
			if n > 4096 {
				continue
			}
			hit := s[:n-4] + "blue"
			terms := []string{hit}
			ask(names(s, terms))
			ask(uploads(p.UploadsQuestion{Path: s, Words: terms}))
			ask(uploads(p.UploadsQuestion{Path: s, Allow: terms}))
			ask(uploads(p.UploadsQuestion{Path: s, Deny: terms}))
			parent(s, roots, terms)
			parent(s+"/note", terms, nil)
			cmd("cat "+s, "", terms)
			ask(commands(p.CommandsQuestion{Command: "cat " + s, Stages: [][]string{{"cat", s}}, Allow: terms}))
			for _, w := range []p.WritePolicy{{Roots: roots, Tokens: terms}, {Roots: roots, SiteWords: terms}} {
				wr("touch "+s, w)
			}
			for _, allow := range []bool{true, false} {
				q := p.WritesQuestion{Command: "touch " + s, Policy: p.WritePolicy{Roots: roots}}
				if allow {
					q.Allow = terms
				} else {
					q.Deny = terms
				}
				ask(writes(q))
			}
			wr("touch "+s+"/note", p.WritePolicy{Roots: terms})
			// Keep a full prefix at exactly n bytes and a valid absolute operand.
			prefix := "touch " + folder + "/" + strings.Repeat("a", n-6-len(folder)-5) + end
			wr(prefix, p.WritePolicy{Prefixes: []string{prefix[:n-4] + "blue"}, Roots: roots})
			unit := strings.Repeat("a", n-4) + end
			wr("systemctl restart "+unit, p.WritePolicy{Units: []string{unit[:n-4] + "blue"}})
			if n <= 256 {
				for _, l := range []p.Lists{{Protected: terms}, {Allow: terms}, {Deny: terms}, {GlobalDeny: terms}, {GlobalAllowOverride: terms, Deny: rootGlob()}, {Safe: terms, Protected: rootGlob()}} {
					ask(paths(s, l))
				}
			}
		}
	}
	// A word can fill the command by itself. Include an operand just below
	// the byte limit of each command grammar.
	for _, n := range []int{8191, 8192, 24575, 24576} {
		for _, suffix := range []string{"blue", "plum"} {
			s := "echo " + strings.Repeat("a", n-9) + suffix
			wr(s, p.WritePolicy{Tokens: []string{"blue"}})
			wr(s, p.WritePolicy{SiteWords: []string{"blue"}})
		}
		s := strings.Repeat("a", n-4) + "blue"
		cmd(s, "", nil)
		ask(words(s))
	}
	for _, entry := range []string{"orchid", "orchi", "orchidx", "ORCHID", "orchid-blue", "blueorchid", "orchid/", "orchid\n", "./orchid", "a/../orchid", "a//orchid"} {
		v := []string{entry}
		for _, s := range []string{"orchid", entry} {
			units, unit := v, "orchid"
			if s != unit {
				units = []string{unit}
				unit = s
			}
			wr("systemctl restart "+unit, p.WritePolicy{Units: units})
		}
		root := "/srv/" + entry
		parent(file, []string{root}, nil)
		parent(root+"/note", roots, nil)
		wr("touch "+file, p.WritePolicy{Roots: []string{root}})
		wr("touch "+root+"/note", p.WritePolicy{Roots: roots})
		ask(names(file, v))
		parent(file, roots, v)
		ask(uploads(p.UploadsQuestion{Path: file, Words: v}))
		wr("touch "+file, p.WritePolicy{Roots: roots, Tokens: v})
		wr("touch "+file, p.WritePolicy{Roots: roots, SiteWords: v})
		pattern := []string{root + "/**"}
		ask(paths(file, p.Lists{Deny: pattern}))
		ask(uploads(p.UploadsQuestion{Path: file, Deny: pattern}))
		cmd("cat "+file, "", pattern)
		ask(writes(p.WritesQuestion{Command: "touch " + file, Policy: p.WritePolicy{Roots: roots}, Deny: pattern}))
		wr("touch "+file, p.WritePolicy{Roots: roots, Prefixes: []string{"touch " + root + "/note"}})
	}
	for _, prefix := range []string{"t", "touc", "touch", "touchx", "TOUCH", "xtouch", "touch " + file[:len(file)-1], "touch  " + file, "touch " + file + "x"} {
		wr("touch "+file, p.WritePolicy{Roots: roots, Prefixes: []string{prefix}})
	}
	for _, unit := range []string{"orchid", "extra", "Extra", "extras", "orchid-2"} {
		for _, n := range []int{4, 9, 17, 1024} {
			units := repeat("violet", n)
			units[n-1] = "orchid"
			wr("systemctl restart "+unit, p.WritePolicy{Units: units})
		}
	}
	for _, s := range []string{"note", "./note", "a/../note", "../orchid/note", "../blue/note", "a//note", "a/./note", file, file + "\n", file + "/", folder + "//note", folder + "/./note", folder + "/a/../note"} {
		for _, dir := range []string{"", folder, folder + "/blue"} {
			denied := []string{file}
			if dir != "" {
				denied = []string{path.Join(dir, s)}
			}
			for _, d := range [][]string{nil, denied} {
				cmd("cat "+s, dir, d)
				ask(writes(p.WritesQuestion{Command: "cat " + s, Directory: dir, Read: p.Allow, Deny: d}))
			}
		}
		f := s
		if !path.IsAbs(s) {
			f = folder + "/" + s
		}
		parent(f, roots, nil)
		ask(uploads(p.UploadsQuestion{Path: f}))
		ask(paths(f, p.Lists{Deny: []string{file}}))
	}
	for _, pair := range [][2]string{{"café", "CAFÉ"}, {"É", "é"}, {"Σ", "σ"}, {"Σ", "ς"}, {"ς", "σ"}, {"ſ", "s"}, {"K", "k"}, {"İ", "i"}, {"ß", "SS"}, {"Ж", "ж"}, {"𐐀", "𐐨"}} {
		f := folder + "/" + pair[0]
		v := []string{pair[1]}
		ask(names(f, v))
		parent(f, roots, v)
		wr("echo "+pair[0], p.WritePolicy{Tokens: v})
		ask(paths(f, p.Lists{Deny: []string{folder + "/" + pair[1]}}))
	}
	for _, n := range []int{9, 17, 65, 511} {
		for _, i := range indices(n) {
			args := repeat("/tmp/a", n)
			args[i] = "/srv/blue/b"
			wr("touch "+strings.Join(args, " "), p.WritePolicy{Roots: []string{"/tmp"}})
		}
	}
}
