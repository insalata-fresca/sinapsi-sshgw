//go:build linux

package main

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// Random questions. The expected answer comes from the Go core in this repository.
// Most of them start as a command that a row accepts and then lose something:
// a word, a byte, an entry of a list. So they end close to a rule and not far from all of them.

type maker struct {
	*rand.Rand
	real *realRules
}

func newMaker(seed, stream uint64, real *realRules) *maker {
	return &maker{rand.New(rand.NewPCG(seed, stream)), real}
}

func (m *maker) one(in int) bool { return m.IntN(in) == 0 }
func pick[T any](m *maker, l []T) T {
	return l[m.IntN(len(l))]
}

func reference(body []byte) []byte { return corev3.Core(body) }

// randoms makes n questions with two seeds: the one of the day and the free one.
func (e *exam) randoms(n int, day uint64) (l []item) {
	e.Seeds = []uint64{day, e.seed}
	for i, seed := range e.Seeds {
		m := newMaker(seed, 1, e.real)
		for range (n + i) / 2 {
			if m.one(100) { // the answer has to be the one from the start
				h := question{Op: opHello, Now: uint64(m.IntN(65536)), ID: [32]byte{byte(m.IntN(256))}}
				l = append(l, item{"random", "", fmt.Sprintf("seed %d", seed), h.body(), nil})
				continue
			}
			b := m.body()
			l = append(l, item{"random", "", fmt.Sprintf("seed %d", seed), b, reference(b)})
		}
	}
	return
}

func (m *maker) body() []byte {
	q, _ := m.question()
	b := q.body()
	if m.one(12) {
		b = m.damage(b)
	}
	return b[:min(len(b), maxFrame)]
}

// damage changes a few bytes of the message itself.
func (m *maker) damage(b []byte) []byte {
	b = slices.Clone(b)
	for range 1 + m.IntN(2) {
		i := m.IntN(len(b))
		switch m.IntN(5) {
		case 0:
			b[i] = byte(m.Uint32())
		case 1:
			b[i] ^= 1 << m.IntN(8)
		case 2:
			b = slices.Insert(b, i, byte(m.IntN(3)))
		case 3:
			if len(b) > 1 {
				b = slices.Delete(b, i, i+1)
			}
		case 4:
			b[i]++
		}
	}
	return b
}

// question returns a question and says whether its table is one of the invented ones.
func (m *maker) question() (question, bool) {
	q := question{Op: opDecide, Context: pick(m, []string{"", "demo-1", "demo-2", "\x00\xff"}), Now: m.time()}
	for i := range q.ID {
		q.ID[i] = byte(m.Uint32())
	}
	invented := false
	switch m.IntN(5) {
	case 0, 1:
		q.Table, q.Policy = m.real.table, m.real.policy
		q.Policy[pWALK] = plus(q.Policy[pWALK], "/demo/**", "/var/log/**")
		q.Policy[pWRITABLE] = plus(q.Policy[pWRITABLE], "/srv/**")
		q.Policy[pWRITEWALK] = plus(q.Policy[pWRITEWALK], "/srv/demo/tree/**")
	case 2:
		q.Table, q.Policy = demoTable(), demoPolicy()
	default:
		q.Table, q.Policy = m.table(), m.policy()
		invented = true
	}
	q.Server = m.server(q)
	switch m.IntN(24) {
	case 0, 1:
		q.Op = opFile
		q.Command = m.path(q)
		if m.one(4) { // a control character, or a sign beside them
			i := m.IntN(len(q.Command) + 1)
			r := rune(m.IntN(0x22))
			if m.one(2) {
				r = 0x7e + rune(m.IntN(0x24))
			}
			q.Command = q.Command[:i] + string(r) + q.Command[i:]
			q.Command = q.Command[:min(len(q.Command), 4096)]
		}
		return q, invented
	case 2, 3, 4:
		q.Op = opUpload
		q.Command, q.Directory = m.path(q), pick(m, []string{"", "size 1", "size 2"})
		if m.one(3) {
			q.Server.Uploads = m.shuffled(plus(q.Server.Uploads, m.globFor(q.Command)))
		}
		q.Tickets = m.tickets(q)
		return q, invented
	case 5:
		q.Op = opParent
		q.Command = m.path(q)
		q.Directory = pick(m, []string{"/srv/demo", q.Command, m.path(q), "/"})
		if i := strings.LastIndexByte(q.Command, '/'); i >= 0 && !m.one(3) {
			q.Directory = q.Command[:i]
		}
		return q, invented
	case 6:
		q.Op = opTable
		if m.one(2) {
			q.Table = m.spoil(q.Table)
		}
		return q, invented
	case 7:
		q.Table = m.spoil(q.Table)
	}
	if m.one(4) {
		q.Directory = m.directory(q)
	}
	var used []stage
	q.Command, used = m.command(q)
	if m.one(3) {
		q.Command = m.change(q.Command)
	}
	if m.one(25) {
		q.Command, q.Directory = m.near(q)
	}
	q.Table = rowsFor(q.Table, m.someVerbs(q))
	q.Server.Runs = m.runs(used)
	q.Tickets = m.tickets(q)
	if m.one(15) {
		m.late(&q)
	}
	return q, invented
}

func (m *maker) time() uint64 { return pick(m, []uint64{0, 1000, 1000, 1 << 33, 1<<64 - 1}) }

// someVerbs are the verbs of the command, and sometimes one more or one less.
func (m *maker) someVerbs(q question) map[string]bool {
	l := verbs(q.Command)
	if m.one(4) {
		l[pick(m, q.Table.Nodes).Path[0]] = true
	}
	return l
}

func (m *maker) tickets(q question) (l []ticket) {
	if m.one(2) {
		return nil
	}
	fits := ticket{1, q.Context, q.Directory, q.Command, q.Now + 1, 0}
	if q.Op == opUpload {
		fits.Kind = 2
	}
	if q.Now == 1<<64-1 {
		fits.Expires = q.Now
	}
	for range 1 + m.IntN(4) {
		t := fits
		switch m.IntN(9) {
		case 0:
			t.Kind = 3 - t.Kind
		case 1:
			t.Context += "x"
		case 2:
			t.Directory += "/"
		case 3:
			t.Text = m.change(t.Text)
		case 4:
			t.Expires = q.Now
		case 5:
			t.Used = 1
		}
		t.Text = t.Text[:min(len(t.Text), 8192)]
		l = append(l, t)
	}
	return
}

func (m *maker) runs(used []stage) (l []entry) {
	if m.one(2) {
		return nil
	}
	for range 1 + m.IntN(4) {
		if len(used) == 0 {
			break
		}
		s := pick(m, used)
		for range 4 { // a stage that writes is worth more
			if s.effect == 0 {
				s = pick(m, used)
			}
		}
		e := entry{Words: s.path, Effect: byte(1 + m.IntN(2)), Options: s.options}
		for _, v := range s.values {
			e.Args = append(e.Args, m.globFor(v))
		}
		if len(e.Args) > 1 && m.one(3) {
			e.Args = e.Args[:1+m.IntN(len(e.Args)-1)]
		}
		if m.one(6) {
			e.Options = plus(e.Options, "-x")
		} else if len(e.Options) > 0 && m.one(6) {
			e.Options = e.Options[1:]
		}
		if m.one(8) {
			e.Words = e.Words[:len(e.Words)-1]
			if len(e.Words) == 0 {
				e.Words = []string{"other"}
			}
		}
		e.Options, e.Args = m.shuffled(e.Options), e.Args[:min(len(e.Args), 32)]
		l = append(l, e)
	}
	return
}

func (m *maker) shuffled(l []string) []string {
	l = slices.Clone(l)
	m.Shuffle(len(l), func(i, j int) { l[i], l[j] = l[j], l[i] })
	return l
}

// globFor returns a glob that fits s, or almost.
func (m *maker) globFor(s string) string {
	s = s[:min(len(s), 250)]
	if s == "" || !validUTF8(s) {
		return "*"
	}
	switch m.IntN(9) {
	case 0:
		return "**"
	case 1:
		return "*"
	case 2:
		if i := strings.LastIndexByte(s, '/'); i >= 0 {
			return s[:i+1] + "*"
		}
	case 3:
		if i := m.IntN(len(s)); s[i] < 128 {
			return s[:i] + "?" + s[i+1:]
		}
	case 4:
		if i := m.IntN(len(s)); validUTF8(s[:i]) {
			return s[:i] + pick(m, []string{"*", "**", "***"})
		}
	case 5:
		return strings.ToUpper(s)
	case 6:
		if i := m.IntN(len(s)); validUTF8(s[i:]) {
			return pick(m, []string{"*", "**"}) + s[i:]
		}
	}
	return s
}

func (m *maker) server(q question) server {
	s := server{Units: []string{"demo.service", "other", "ssh.service", "nginx.service", "x@1.service"}, Roots: []string{"/srv/demo", "/a"}, Only: byte(m.IntN(4) / 3)}
	for range m.IntN(3) {
		s.Words = append(s.Words, pick(m, []string{"731", "7", "0", "stop", "Beta", "b", "\u00e9", "00012", "/x", "1", "77777777777777777777777"}))
	}
	if !m.one(4) {
		s.Words = nil
	}
	if s.Only == 1 {
		for range m.IntN(12) {
			if len(q.Table.Nodes) == 0 {
				break
			}
			n := pick(m, q.Table.Nodes).Path
			s.Writes = append(s.Writes, n[:1+m.IntN(len(n))])
		}
	}
	if m.one(40) {
		switch m.IntN(4) {
		case 0:
			s.Roots = append(s.Roots, pick(m, []string{"/", "a", "/a/", "/a/../b"}))
		case 1:
			s.Words = append(s.Words, pick(m, []string{"", "\xff"}))
		case 2:
			s.Writes = append(s.Writes, nil)
		case 3:
			s.Uploads = append(s.Uploads, "")
		}
	}
	return s
}

// policy makes short lists over few names, so that they often meet the paths of a command.
func (m *maker) policy() (p policy) {
	glob := func() string {
		s := pick(m, []string{"/", "**/", "/", "**", "/a/", "*"})
		for range 1 + m.IntN(3) {
			s += pick(m, []string{"a", "b", "ab", "*", "**", "?", "/", "x*", "A", ".b", "srv", "demo", "a/b"})
		}
		return s
	}
	for i := range p {
		for range m.IntN(3) {
			p[i] = append(p[i], glob())
		}
	}
	p[pSAFE] = nil
	if m.one(3) {
		p[pSAFE] = []string{pick(m, []string{"/a", "/a/b", "/~/a", "/srv/demo/a"})}
	}
	if !m.one(4) {
		p[pALLOW] = nil
	} else {
		p[pALLOW] = append(p[pALLOW], "/a/**", "/srv/**")
	}
	for _, l := range []int{pWALK, pWRITABLE, pWRITEWALK} {
		if m.one(2) {
			p[l] = append(p[l], pick(m, []string{"/**", "/a/**", "/srv/demo/**"}))
		}
	}
	if m.one(2) {
		p[pPROTECTED] = nil
	}
	if m.one(60) {
		p[m.IntN(pLISTS)] = []string{"\xff"}
	}
	return
}

// path returns a path near an entry of the lists.
func (m *maker) path(q question) string {
	var s string
	switch m.IntN(6) {
	case 0:
		s = pick(m, []string{"/a", "/a/b", "/srv/demo/a", "/srv/demo/tree/a", "/demo/log", "/var/log/demo", "/", "/x", "/a/a/b/ab"})
	case 1, 2, 3:
		l := q.Policy[pick(m, []int{pPROTECTED, pPROTECTED, pGLOBALDENY, pOVERRIDE, pALLOW, pDENY, pWALK, pWRITABLE, pNOWRITE, pWRITEWALK, pNOUPLOAD, pSAFE})]
		if len(l) == 0 {
			s = "/srv/demo/a"
			break
		}
		s = m.fits(pick(m, l))
	case 4:
		s = "/srv/demo/" + pick(m, []string{"a", "b", "tree/a", "tree/b/c", "fixed/a", "bin/a", "a.b-c_d", "x.pem"})
	case 5:
		s = pick(m, []string{"a", "b", "a/b", "./a", "../a", "demo/a", "x.pem", "..", ".", "a/", "-a", "-"})
	}
	switch m.IntN(14) {
	case 0:
		s = strings.ToUpper(s)
	case 1:
		s += "/"
	case 2:
		s = strings.Replace(s, "/", "//", 1)
	case 3:
		s = strings.Replace(s, "/", "/./", 1)
	case 4:
		s = strings.Replace(s, "/", "/x/../", 1)
	case 5:
		s = m.change(s)
	case 6:
		if i := strings.LastIndexByte(s, '/'); i > 0 {
			s = s[:i]
		}
	case 7:
		s += "/.."
	}
	return s[:min(len(s), 4096)]
}

// fits returns a string that a glob matches.
func (m *maker) fits(glob string) string {
	var b strings.Builder
	for i := 0; i < len(glob); i++ {
		switch {
		case strings.HasPrefix(glob[i:], "**"):
			b.WriteString(pick(m, []string{"", "a", "/a", "a/b", "/srv/demo"}))
			i++
		case glob[i] == '*':
			b.WriteString(pick(m, []string{"", "a", "ab"}))
		case glob[i] == '?':
			b.WriteByte('a')
		default:
			b.WriteByte(glob[i])
		}
	}
	return b.String()
}

func (m *maker) directory(q question) string {
	if m.one(3) {
		if p := m.path(q); strings.HasPrefix(p, "/") || m.one(6) {
			return p
		}
	}
	return pick(m, []string{"/", "/a", "/a/b", "/srv", "/srv/demo", "/demo", "/var/log", "/x"})
}

// A stage is what the maker put into one stage, for entries that could cover it.
type stage struct {
	path, options, values []string
	effect                byte
}

func (m *maker) command(q question) (string, []stage) {
	if len(q.Table.Nodes) == 0 {
		return "say a", nil
	}
	if m.one(6) && len(q.Table.Nodes) == len(m.real.table.Nodes) {
		return pick(m, m.real.commands), nil
	}
	n := 1
	if m.one(3) {
		n += 1 + m.IntN(3)
	}
	var b strings.Builder
	var l []stage
	for i := range n {
		if i > 0 {
			b.WriteString(pick(m, []string{"|", " | ", ";", " ; ", "&&", " && "}))
		}
		node := pick(m, q.Table.Nodes)
		for range 5 { // a group alone is seldom a command
			if node.Kind == 1 && node.Flags&nBARE == 0 {
				node = pick(m, q.Table.Nodes)
			}
		}
		for range 3 { // a write in most commands with several stages
			if node.Effect == 0 && m.one(3) {
				node = pick(m, q.Table.Nodes)
			}
		}
		words, s := m.stage(q, node)
		l = append(l, s)
		for j, w := range words {
			if j > 0 {
				b.WriteString(pick(m, []string{" ", " ", " ", "  "}))
			}
			b.WriteString(m.quoted(w))
		}
		if m.one(12) {
			b.WriteString(pick(m, []string{" 2>&1", " 2>/dev/null", " >/dev/null", " > /dev/null 2>&1", " &>/dev/null", " 12>&1"}))
		}
	}
	return b.String(), l
}

func (m *maker) quoted(w string) string {
	plain := w != "" && strings.Trim(w, letters+digits+"-_./=:@,+%") == ""
	if plain && !m.one(20) {
		return w
	}
	if m.one(4) && !strings.ContainsAny(w, "\"$`\\") {
		return `"` + w + `"`
	}
	return "'" + strings.ReplaceAll(w, "'", `'"'"'`) + "'"
}

func (m *maker) stage(q question, last node) (l []string, s stage) {
	s.path, s.effect = last.Path, last.Effect
	add := func(n node, in int) {
		for range m.IntN(3) {
			if len(n.Options) == 0 || !m.one(in) {
				continue
			}
			o := pick(m, n.Options)
			if o.Effect == 3 && !m.one(10) {
				continue
			}
			if o.Flags&oREPEAT == 0 && slices.Contains(s.options, o.Name) && !m.one(6) {
				continue
			}
			l = m.option(q, n, o, l, &s)
			if o.Needs != "" && !m.one(3) {
				for _, p := range n.Options {
					if p.Name == o.Needs {
						l = m.option(q, n, p, l, &s)
					}
				}
			}
		}
	}
	for i := range last.Path {
		w := last.Path[i]
		if i == 0 && m.one(12) && len(q.Table.VerbDirs) > 0 {
			w = strings.TrimSuffix(pick(m, q.Table.VerbDirs), "/") + "/" + w
		}
		l = append(l, w)
		if i == len(last.Path)-1 {
			break
		}
		for _, n := range q.Table.Nodes {
			if slices.Equal(n.Path, last.Path[:i+1]) {
				add(n, 5)
			}
		}
	}
	if last.Flags&nLITERAL == 0 {
		add(last, 1)
		if last.Flags&nSELECTOR != 0 {
			for _, o := range last.Options {
				if o.Flags&oSELECTOR != 0 && m.one(2) {
					l = m.option(q, last, o, l, &s)
					break
				}
			}
		}
	}
	if len(last.Slots) == 0 {
		return
	}
	n := int(last.Min) + m.IntN(2)
	if m.one(5) {
		n = int(last.Min) + m.IntN(4) - 1
	}
	if !m.one(12) {
		n = min(max(n, int(last.Min)), int(last.Max))
	}
	if last.Flags&nDASHDASH != 0 && m.one(8) {
		l = append(l, "--")
	}
	for i := range n {
		v := m.value(q, last.Slots[min(i, len(last.Slots)-1)])
		l, s.values = append(l, v), append(s.values, v)
		if last.Flags&nINTERLEAVE != 0 && m.one(5) {
			add(last, 1)
		}
	}
	return
}

func (m *maker) option(q question, n node, o option, l []string, s *stage) []string {
	s.options, s.effect = append(s.options, o.Name), max(s.effect, o.Effect)
	mode := o.Mode
	if mode == mEITHER {
		mode = pick(m, []byte{mATTACHED, mSEPARATE})
	}
	if mode == mOPTIONAL {
		mode = pick(m, []byte{mNONE, mATTACHED})
	}
	if m.one(25) {
		mode = byte(m.IntN(3))
	}
	if mode == mNONE {
		return append(l, o.Name)
	}
	v := m.value(q, o.Arg)
	s.values = append(s.values, v)
	if mode == mSEPARATE {
		return append(l, o.Name, v)
	}
	if strings.HasPrefix(o.Name, "--") || n.Flags&nWORDSTYLE != 0 || m.one(25) {
		return append(l, o.Name+"="+v)
	}
	return append(l, o.Name+v)
}

var hosts = []string{"demo", "demo.invalid", "192.0.2.1", "192.0.2.1:80", "2001:db8::1", "::1", "::ffff:c000:201", "192.0.2", "0x7f.1", "1.2.3.256", "demo.", "a..b", "192.0.2.01", "3221225985", "-x", "x_y", "demo:80", "ffff:1::2"}

func (m *maker) value(q question, a arg) string {
	if m.one(30) {
		return pick(m, []string{"", "-", "--", "-x", "a b", "x", "\u00e9", "0", "=", "~"})
	}
	word := func() string {
		if len(a.Words) == 0 {
			return "x"
		}
		return pick(m, a.Words)
	}
	switch a.Kind {
	case kPATH:
		if a.Flags&aWRITE != 0 && !m.one(5) {
			return pick(m, []string{"/srv/demo/a", "/srv/demo/b", "/srv/demo/tree/a", "/a/b", "/srv/demo/x.y"})
		}
		return m.path(q)
	case kNUMBER:
		return pick(m, []string{"0", "1", "7", "731", "+5", "-5", "00012", "999999999999999999", "9999999999999999999", "5a", "1000"})
	case kWORD:
		if m.one(12) {
			return m.change(word())
		}
		return word()
	case kHOST:
		h := pick(m, hosts)
		if len(a.Words) > 0 && m.one(2) {
			h = word() + h
		}
		return h
	case kURL:
		s := word()
		if m.one(5) {
			s = strings.ToUpper(s)
		}
		return s + "://" + pick(m, hosts) + pick(m, []string{"", "/", "/a", "?a=b", "#a", "/{a}", "/a b", "/x//y", "@demo"})
	case kPATTERN:
		return m.pattern(a.Parts)
	case kLISTED:
		if len(q.Server.Units) == 0 {
			return "demo"
		}
		return pick(m, q.Server.Units)
	}
	return pick(m, []string{"", "a", "a b", "x=y", "-x", "/a", "a:/a/b", "%s", "731", "http://demo/a", strings.Repeat("a", 60)})
}

func (m *maker) pattern(parts []part) string {
	var b strings.Builder
	for _, p := range parts {
		n := 1
		switch p.Repeat {
		case rMAYBE:
			n = m.IntN(2)
		case rANY:
			n = m.IntN(4)
		case rSOME:
			n = 1 + m.IntN(4)
		}
		if m.one(25) {
			n = 1 - min(n, 1)
		}
		for range n {
			b.WriteString(p.Lead)
			var l []string
			if len(p.Words) > 0 {
				l = append(l, pick(m, p.Words), pick(m, p.Words))
			}
			for i, c := range []string{"abz", "ABZ", "059"} {
				if p.Class>>i&1 == 1 {
					l = append(l, string(c[m.IntN(3)]))
				}
			}
			if p.Bytes != "" {
				l = append(l, string(p.Bytes[m.IntN(len(p.Bytes))]))
			}
			if len(l) > 0 {
				b.WriteString(pick(m, l))
			}
		}
	}
	s := b.String()
	if m.one(10) {
		s = m.change(s)
	}
	return s
}

// change makes one or two small changes in a text.
func (m *maker) change(s string) string {
	for range 1 + m.IntN(2) {
		i := m.IntN(len(s) + 1)
		switch m.IntN(8) {
		case 0, 1:
			s = s[:i] + pick(m, []string{" ", ";", "|", "&&", "&", "'", `"`, "\\", "-", "--", "=", "/", ".", "..", "/../", "*", "?", "~", ":~", ">", "<", "$", "(", "#", "\t", "\n", "\x00", "\x7f", "\u0085", "\u00e9", "\xff", "0", "731", "://", "@", ":", ",", "\u212a", " -- ", " - ", "[", "]", "{", "stop"}) + s[i:]
		case 2:
			if i < len(s) {
				s = s[:i] + s[i+1:]
			}
		case 3:
			if i < len(s) {
				s = s[:i] + string([]byte{s[i] ^ 0x20}) + s[i+1:]
			}
		case 4, 5, 6: // whole words
			w := strings.Split(s, " ")
			j := m.IntN(len(w))
			switch m.IntN(3) {
			case 0:
				w = slices.Delete(w, j, j+1)
			case 1:
				w = slices.Insert(w, j, w[j])
			case 2:
				k := m.IntN(len(w))
				w[j], w[k] = w[k], w[j]
			}
			s = strings.Join(w, " ")
		case 7:
			s = s[:i]
		}
	}
	return s
}

// near returns a command close to one of the limits of section 3.3 or 5.
func (m *maker) near(q question) (command, directory string) {
	verb := pick(m, q.Table.Nodes).Path[0]
	switch m.IntN(6) {
	case 0:
		return repeated(15+m.IntN(3), verb+" a", pick(m, []string{"|", ";", "&&"})), q.Directory
	case 1:
		return verb + " " + repeated(254+m.IntN(3), "a", " "), ""
	case 2:
		return verb + " a " + strings.Repeat("a", 4095+m.IntN(3)), q.Directory
	case 3: // each word has a load of 1,024
		c := verb + " " + repeated(31+m.IntN(2), "a", " ")
		if m.one(2) {
			c += " /" + strings.Repeat("b", 1018+m.IntN(6))
		}
		return c, "/" + strings.Repeat("d", 1016+m.IntN(3))
	case 4:
		c := pick(m, []string{"=", ":", "@"})
		return verb + " " + pick(m, []string{"", "a", "-a", "--", "-ab/", "/"}) + strings.Repeat(c, 60+m.IntN(7)) + pick(m, []string{"", "x"}), q.Directory
	default: // much text for the net
		c := verb
		for range 7 {
			c += " " + strings.Repeat(pick(m, []string{"a/", "=/", "//", "ab", "x=", "../"}), 40+m.IntN(300))
		}
		return c[:min(len(c), 8192)], pick(m, []string{"", "/a", "/" + strings.Repeat("d", 200)})
	}
}

// late fills lists in front of the entries that count.
func (m *maker) late(q *question) {
	i := m.IntN(pLISTS)
	total := 0
	for j, l := range q.Policy {
		if j != pSAFE {
			total += len(l)
		}
	}
	limit := min(1024-len(q.Policy[i]), 2048-total)
	if i == pSAFE {
		limit = 32 - len(q.Policy[i])
	}
	if i != pALLOW && limit > 0 {
		q.Policy[i] = append(fill(limit, "/never/here"), q.Policy[i]...)
	}
	for _, l := range []*[]string{&q.Server.Words, &q.Server.Units, &q.Server.Uploads, &q.Server.Roots} {
		if m.one(2) {
			*l = append(fill(max(0, 256-len(*l)), "/never/here"), *l...)
		}
	}
	if n := len(q.Server.Runs); n > 0 {
		q.Server.Runs = append(slices.Repeat([]entry{{[]string{"never"}, 1, nil, nil}}, 64-n), q.Server.Runs...)
	}
	if n := len(q.Tickets); n > 0 {
		q.Tickets = append(slices.Repeat([]ticket{{Kind: 1, Text: "never"}}, 64-n), q.Tickets...)
	}
	if n := len(q.Table.Nodes); n > 0 && n < 200 {
		for j := range 200 - n {
			q.Table.Nodes = slices.Insert(q.Table.Nodes, 0, leaf(fmt.Sprintf("never%d", j), 0, 0, 0, nil))
		}
	}
}

// table makes a table of a few rows with every kind, mode and flag.
func (m *maker) table() (t table) {
	t.VerbDirs = pick(m, [][]string{nil, {"/bin"}, {"/", "/usr/bin"}, {"/bin", "/usr/bin"}})
	for i := range 1 + m.IntN(4) {
		verb := pick(m, []string{"v", "w", "tool", "x-y", "V"}) + string(rune('0'+i))
		if m.one(2) {
			t.Nodes = append(t.Nodes, m.leaf(verb))
			continue
		}
		g := m.leaf(verb)
		g.Kind, g.Min, g.Max, g.Slots = 1, 0, 0, nil
		g.Flags &^= nLITERAL
		if m.one(3) {
			g.Flags |= nBARE
		}
		for j := range g.Options {
			g.Options[j].Flags &^= oFIRST
		}
		t.Nodes = append(t.Nodes, g)
		for _, sub := range []string{"a", "b", "list"}[:1+m.IntN(3)] {
			t.Nodes = append(t.Nodes, m.leaf(verb+" "+sub))
		}
	}
	return
}

func (m *maker) leaf(path string) node {
	n := node{Path: words(path), Effect: pick(m, []byte{0, 0, 0, 0, 1, 1, 2, 2, 3})}
	for f := range 8 {
		if m.one(5) {
			n.Flags |= 1 << f
		}
	}
	if m.one(2) {
		n.Flags |= nINTERLEAVE | nDASHDASH
	}
	if m.one(10) {
		n.Flags |= nLITERAL
		n.Slots, n.Max = []arg{text}, uint16(1+m.IntN(4))
		return n
	}
	for range m.IntN(4) {
		n.Slots = append(n.Slots, m.arg(n.Flags&nSTDIN == 0 && n.Effect > 0))
	}
	if len(n.Slots) > 0 {
		n.Min = uint16(m.IntN(3))
		n.Max = n.Min + uint16(m.IntN(3))
		n.Max = max(n.Max, 1)
	}
	names := []string{"-a", "-b", "-c", "-d", "-1", "--all", "--num", "--x-y", "-Z"}
	if n.Flags&nWORDSTYLE != 0 {
		names = append(names, "-name", "-type")
	}
	names = m.shuffled(names)[:m.IntN(7)]
	for i, name := range names {
		o := option{Name: name, Mode: byte(m.IntN(5)), Effect: pick(m, []byte{0, 0, 0, 0, 0, 1, 2, 3})}
		for f := range 5 {
			if m.one(6) {
				o.Flags |= 1 << f
			}
		}
		if len(n.Slots) > 1 && m.one(5) {
			o.Flags |= oFIRST
		}
		if o.Mode != mNONE {
			o.Arg = m.arg(n.Flags&nSTDIN == 0 && o.Effect > 0)
		}
		if len(names) > 1 && m.one(5) {
			o.Needs = names[(i+1)%len(names)]
			if o.Mode != mNONE && m.one(2) {
				o.Plain = []string{"x", "a", ""}
				if len(o.Arg.Words) > 0 {
					o.Plain = append(o.Plain, o.Arg.Words[0])
				}
			}
		}
		n.Options = append(n.Options, o)
	}
	return n
}

func (m *maker) arg(write bool) arg {
	a := arg{Kind: byte(1 + m.IntN(8))}
	if m.one(3) {
		a.Kind = kPATH
	}
	if m.one(4) {
		a.Flags = aDASH
	}
	switch a.Kind {
	case kPATH:
		if m.one(2) {
			a.Flags |= aTARGET
		}
		if write && !m.one(3) {
			a.Flags |= aWRITE
			if m.one(3) {
				a.Flags |= aFOLDER
			}
		}
	case kWORD:
		a.Words = []string{"x", "json", "a b", "-x"}[:m.IntN(5)]
	case kHOST:
		a.Words = [][]string{nil, {"@"}, {"u@", "+"}}[m.IntN(3)]
	case kURL:
		a.Words = [][]string{{"http"}, {"http", "https"}, {"FTP", "x"}}[m.IntN(3)]
	case kPATTERN:
		for range 1 + m.IntN(4) {
			p := part{Repeat: byte(m.IntN(4)), Lead: pick(m, []string{"", "", ",", "-", "a"})}
			switch m.IntN(3) {
			case 0:
				p.Words = m.shuffled([]string{"a", "ab", "b", "aab", "ba", ","})[:1+m.IntN(4)]
			case 1:
				p.Class = byte(1 + m.IntN(7))
			case 2:
				p.Bytes = pick(m, []string{"a", "ab", "-_.", "%"})
			}
			a.Parts = append(a.Parts, p)
		}
	}
	return a
}

// spoil changes one thing in a table that can make it bad.
func (m *maker) spoil(t table) table {
	t.Nodes = slices.Clone(t.Nodes)
	i := m.IntN(len(t.Nodes))
	if m.one(3) {
		i = len(t.Nodes) - 1
	}
	n := &t.Nodes[i]
	n.Options, n.Slots = slices.Clone(n.Options), slices.Clone(n.Slots)
	name := func() string {
		return pick(m, []string{"cd", "x", "", "-", "a/b", "a=b", "a b", "[[", "\u00e9", "ok", "-ab", "--", "---x", "--ok", "-.", "-a", t.Nodes[0].Path[0]})
	}
	switch m.IntN(10) {
	case 0:
		n.Path = slices.Clone(n.Path)
		n.Path[m.IntN(len(n.Path))] = name()
	case 1:
		n.Min, n.Max = uint16(m.IntN(3)), pick(m, []uint16{0, 1, 2, 512, 513})
	case 2:
		n.Flags ^= 1 << m.IntN(10)
	case 3:
		n.Effect = byte(m.IntN(4))
	case 4:
		n.Kind ^= 1
	case 5:
		if len(n.Slots) > 0 {
			n.Slots[len(n.Slots)-1].Flags ^= 1 << m.IntN(4)
		}
	case 6:
		t.VerbDirs = plus(t.VerbDirs, pick(m, []string{"/", "/a", "a", "/a/", "/..", "//", "/a//b", "/\u00e9"}))
	default:
		if len(n.Options) == 0 {
			n.Options = []option{{Name: name()}}
			break
		}
		o := &n.Options[pick(m, []int{len(n.Options) - 1, m.IntN(len(n.Options))})]
		switch m.IntN(6) {
		case 0:
			o.Name = name()
		case 1:
			o.Flags ^= 1 << m.IntN(6)
		case 2:
			o.Needs = pick(m, []string{"", o.Name, "-x", n.Options[0].Name})
		case 3:
			o.Plain = plus(o.Plain, "x")
		case 4:
			o.Arg.Kind = byte(1 + m.IntN(8))
		case 5:
			o.Arg.Words = plus(o.Arg.Words, pick(m, []string{"", "x"}))
		}
	}
	return t
}
