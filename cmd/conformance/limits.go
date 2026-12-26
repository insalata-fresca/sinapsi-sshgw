//go:build linux

package main

import (
	"slices"
	"strings"
)

// heavy makes the questions of section 11.4 that ask for the most work: the real rules
// and commands that come close to every limit. The Go core gives the expected answers.
// They are there for the time of the longest answer.
func (e *exam) heavy() (l []item) {
	add := func(note string, q question) {
		b := q.body()
		if len(b) > maxFrame {
			q.Server.Runs = nil // so that a longer rule file doesn't end these questions
			b = q.body()
		}
		l = append(l, item{"heavy", "11.4", note, b, reference(b)})
	}
	real := e.real
	q := question{Op: opDecide, ID: real.id, Policy: real.policy, Server: server{Roots: []string{"/srv/demo"}}}
	q.Table = table{real.table.VerbDirs, []node{leaf("x", 0, 512, 0, args(text)).eff(1)}}
	for i := range 64 {
		entry := entry{[]string{"x"}, 2, nil, fill(32, strings.Repeat("*a", 40)+string(rune('a'+i%26)))}
		q.Server.Runs = append(q.Server.Runs, entry)
	}
	refused := func(command string) bool {
		n := q
		n.Command, n.Server.Runs = command, nil
		r, err := readAnswer(opDecide, reference(n.body()))
		return err != nil || !possible(r)
	}
	// The fixed texts of as many globs as possible, in a word that no glob fits.
	var texts []string
	for _, list := range [][]string{real.policy[pPROTECTED], real.policy[pGLOBALDENY], real.policy[pDENY]} {
		for _, g := range list {
			longest := ""
			for _, t := range strings.FieldsFunc(g, func(r rune) bool { return r == '*' || r == '?' }) {
				if len(t) > len(longest) {
					longest = t
				}
			}
			longest = strings.Trim(longest, "/")
			for _, t := range []string{"/" + longest + "q", "q" + longest + "q", "/q" + longest + "q"} {
				if longest != "" && !refused("x 'a"+t+"'") {
					texts = append(texts, t)
					break
				}
			}
		}
	}
	word := "a=a=a=a=a=a=q"
	for l := range slices.Chunk(texts, 16) { // together they can fit a glob that none of them fits alone
		if t := strings.Join(l, ""); len(word)+len(t) <= 4000 && !refused("x '"+word+t+"'") {
			word += t
		}
	}
	word += strings.Repeat("a", max(0, 4096-len(word)))
	for _, w := range []string{word, strings.Replace(word, "/", "//", 1)[:4096], strings.Repeat("a", 4096), "a=a=a=a=a=a=" + strings.Repeat("a/", 2042), "/" + strings.Repeat("a/", 2047)} {
		n := q
		n.Command = "x '" + w + "'"
		add("one long word", n)
	}
	for _, directory := range []string{"/" + strings.Repeat("d", 1017), "/" + strings.Repeat("d/", 508) + "d", "/srv/demo"} {
		for _, w := range []string{"a", "b/c", "a=b"} {
			n := q
			n.Directory = directory
			for k := 250; k > 0; k-- { // as many as the load allows
				n.Command = "x " + repeated(k, w, " ")
				r, err := readAnswer(opDecide, reference(n.body()))
				if err == nil && r.Answer.Code != tooMuchText && r.Answer.Code != tooManyWords {
					add("many short words in a folder", n)
					break
				}
			}
		}
	}
	// The longest value of each pattern of the table.
	n := question{Op: opDecide, ID: real.id, Policy: real.policy}
	for _, r := range real.table.Nodes {
		patterns := slices.Clone(r.Slots)
		for _, o := range r.Options {
			patterns = append(patterns, o.Arg)
		}
		for _, a := range patterns {
			if a.Kind != kPATTERN {
				continue
			}
			for _, p := range a.Parts {
				item := p.Lead
				switch {
				case len(p.Words) > 0:
					item += p.Words[len(p.Words)-1]
				case p.Bytes != "":
					item += p.Bytes[:1]
				default:
					item += map[byte]string{cUPPER: "A", cDIGIT: "1"}[p.Class&^cLOWER]
				}
				if item == p.Lead || p.Repeat < rANY || len(l) > 400 || strings.Contains(item, "'") {
					continue
				}
				n.Table = table{nil, []node{leaf("x", 0, 512, 0, args(arg{Kind: kPATTERN, Parts: a.Parts}))}}
				n.Command = "x -- '" + strings.Repeat(item, 1024/len(item)) + "'"
				n.Table.Nodes[0].Flags = nDASHDASH
				add("a long value for a pattern", n)
			}
		}
	}
	return
}
