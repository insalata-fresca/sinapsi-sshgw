//go:build linux

package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// Questions for section 6 of the specification: kinds, patterns and bad tables.

func sectionKinds(s *set) {
	s.q = demo()
	bad := refuse(badArgument, 0, 2)
	// The word stands after "--", so that a dash in front is no option.
	kind := func(verb string, a answer, l ...string) {
		for _, w := range l {
			s.cmd("k"+verb+" -- '"+w+"'", a)
		}
	}
	s.in("6.1 PATH")
	kind("path", reads, "a", "-a", "a b", "--", "a*", "\u00e9")
	kind("path", bad, "", "-")
	s.cmd("show -- -", reads)
	s.cmd("show -- ''", bad)
	s.cmd("show -", reads)
	s.cmd("show -f -", reads)
	s.cmd("show -f-", reads)
	s.cmd("show -f ''", bad)
	s.cmd("show ''", refuse(badArgument, 0, 1))
	s.cmd("show a '' b", refuse(badArgument, 0, 2))
	// STDIN counts on the node that lists the option, or on the leaf for an operand.
	in := s.q
	in.Table.Nodes = []node{
		group("g", nSTDIN, opt("-f", mEITHER, path(0))), leaf("g x", 0, 1, 0, args(path(0)), opt("-f", mEITHER, path(0))),
		group("h", 0, opt("-f", mEITHER, path(0))), leaf("h x", 0, 1, nSTDIN, args(path(0)), opt("-f", mEITHER, path(0))),
	}
	for _, t := range []struct {
		c string
		a answer
	}{{"g -f - x", reads}, {"g -f- x", reads}, {"g x -f -", refuse(badArgument, 0, 3)}, {"g x -", refuse(badArgument, 0, 2)}, {"h -f - x", refuse(badArgument, 0, 2)}, {"h -f- x", refuse(badArgument, 0, 1)}, {"h x -f -", reads}, {"h x -", reads}} {
		in.Command = t.c
		s.ask(in, t.a)
	}

	s.in("6.1 NUMBER")
	kind("number", reads, "5", "0", "007", "+5", "-5", "+0", strings.Repeat("9", 18), "-"+strings.Repeat("9", 18), "+"+strings.Repeat("0", 18))
	kind("number", bad, "", "+", "-", "5a", "a5", "1.5", "++5", "+-5", "--5", " 5", "5 ", "0x5", "5+", "1,5", "\u0665", "/5", ":5", "5:", "5/", strings.Repeat("9", 19), "+"+strings.Repeat("0", 19))

	s.in("6.1 WORD")
	kind("word", reads, "alpha", "beta", "a b", "last")
	kind("word", bad, "", "Alpha", "alph", "alphab", "alpha ", " alpha", "las", "lasta", "a  b", "-")
	kind("none", bad, "", "a", "-")

	s.in("6.1 HOST")
	label := strings.Repeat("a", 253)
	kind("host", reads, "demo", "demo.invalid", "1demo", "Demo-1.x_y",
		"192.0.2.1", "192.0.2.255", "192.0.2.0", "0.0.0.0", "255.255.255.255", "192.0.2.1.", "192.0.2.1:80", "192.0.2.1:", "192.0.2.1:abc", "192.0.2.1.:80", "demo:80", "demo:", "demo.", "demo.:80", "a.1", "1.a", "1.2.3.demo", "1.2.3.4.demo", "0xg", "0xg.1.2.3", "0x1.demo", "0x.a", "1.0x2.demo", "0xff.1.2.3.demo", "x0", "a-", "a_", "a.-b", "a._b", "192.0.2.1a", "00.a",
		"::1", "::", "2001:db8::1", "2001:DB8::1", "1::ffff:1", "::fffe:1", "::ffff", "::ffff1:2", "a:b:c", "x:y:z", ":::", "a::", "::1:", "0:0:0:0:0:0:0:1", "a:b:", "1:2:3-4_5", label, label[:200]+":80",
		"@demo", "+demo", "@192.0.2.1", "+::1", "@demo.")
	kind("host", bad, "", ".", ".demo", "-demo", "_demo", "@", "+", "@@demo", "@+demo", "#demo", "demo..", "a..b", "a...", "demo.. :80", ":80", ":", "demo/x", "demo x", "demo@x", "[::1]", "d\u00e9mo", "demo%1", "demo\\", "\u0661",
		"9", "0", "3221225985", "192.0.2", "192.2", "1.2.3.4.5", "1.2.3.4.5.", "192.0.2.256", "192.0.2.300:80", "256.0.0.1", "1.256.0.1", "1.1.999.1", "192.0.2.01", "192.0.2.00", "01.0.2.1", "192.0.2.1000", "0001.0.0.1", "0xC0.0.2.1", "0x", "0X", "0x1", "0xffffffff", "0Xc0000201", "192.0.2.0x1", "0x.0.0.1", "1.0x", "0x7f.1", "192.0..1", "192.0.2.1..", "1.", "9:80", "0x7f000001:80",
		"::ffff:c000:201", "::FFFF:c000:201", "::fFfF:1", "0:0:0:0:0:ffff:c000:201", "ffff:1:2", "0000:0:ffff:1", "::0ffff:1", ":0:ffff:", "::ffff:192.0.2.1", "::192.0.2.1", "a:b.c:d", "2001:db8::1.", ".::1", "-::1", "::1%1", label+"a", "@"+label+"a", "@ffff:1:2", "@192.0.2")
	kind("host", reads, "@"+label) // the beginning isn't counted
	kind("host", bad, "+"+label+"a")
	// Beginnings of more than one byte, and one that is a beginning of another one.
	in = s.q
	in.Table.Nodes = []node{leaf("h", 1, 1, nDASHDASH, args(host("a.", "a", "user@", "last="))), leaf("p", 1, 1, nDASHDASH, args(host()))}
	for _, w := range []string{"user@demo", "last=demo", "a.192.0.2.1", "a192.0.2.1", "demo", "a.demo"} {
		in.Command = "h -- " + w
		s.ask(in, reads)
	}
	for _, w := range []string{"user@", "user@user@demo", "us@demo", "a..demo", "b..demo", "last=1.2.3", "@demo", "USER@demo"} {
		in.Command = "h -- " + w
		s.ask(in, bad)
	}
	in.Command = "h -- a1.2.3" // "a1.2.3" is a name of its own
	s.ask(in, reads)
	in.Command = "p -- demo"
	s.ask(in, reads)
	in.Command = "p -- @demo"
	s.ask(in, bad)

	s.in("6.1 URL")
	kind("url", reads, "http://demo", "https://demo.invalid/x", "HTTP://demo", "hTTps://demo", "http://demo/", "http://demo?x", "http://demo#x", "http://demo?x/y", "http://demo:80/x", "http://192.0.2.1/", "http://demo/x@y", "http://demo/://x", "http://demo/a://b", "http://demo/~x", "http://demo/%7B", "http://demo/a|b^`\"<>", "http://a::1/", "http://demo./", "http://demo/!~", "http://"+strings.Repeat("a", 253)+"/x")
	kind("url", bad, "", "demo", "http", "http:", "http:/demo", "http://", "http:///demo", "http://?x", "http://#x", "ftp://demo", "FTP://demo", "httpx://demo", "xhttp://demo", " http://demo", "://demo", "file:///x", "http//demo", "http://a@demo", "http://a:b@demo/", "http://@demo", "http://-demo", "http://.demo",
		"http://demo/{x", "http://demo/}", "http://demo/[", "http://demo/]", `http://demo/\`, "http://demo/a b", "http://demo/\u00e9", "http://d\u00e9mo/", "http://192.0.2.300/", "http://127.1/", "http://0x7f000001/", "http://2130706433/", "http://192.0.2.1.5/", "http://[::1]/", "http://::ffff:7f00:1/", "http://a..b/", "http://demo..", "http://"+strings.Repeat("a", 254)+"/x", "http://demo%2e/", "http://demo\\x", "x=http://demo", "http://demo&x", "http://demo;x/")

	s.in("6.1 TEXT")
	kind("text", reads, "", "-", "a", "--", "a b", "{}[]", "\u00e9", "-x=y")

	s.in("6.1 LISTED")
	in = s.q
	long := strings.Repeat("u", 128)
	in.Server.Units = []string{"demo.service", "other", ".service", "x.service.service", long, long + "v", long + ".service", long + "v.service", "-dash.service", "a@b.service", "a.b", "ok-1_Z", "sshd.service", "ssh", "SSHX.service", "d.SERVICE", "a b", "vsftpd", "ssh.service.d", "q", "7.service", "last"}
	in.Policy[pUNITDENY] = []string{"ssh*", "vsftp?", "**.service"}
	units := map[string]answer{
		"demo.service": reads, "other": reads, long: reads, long + ".service": reads, "ok-1_Z": reads, "last": reads, "q": reads, "7.service": reads,
		"demo": bad, "other.service": bad, ".service": bad, "": bad, "x.service.service": bad, "x.service": bad, long + "v": bad, long + "v.service": bad, "-dash.service": bad, "a@b.service": bad, "a.b": bad, "d.SERVICE": bad, "a b": bad,
		"sshd.service": bad, "ssh": bad, "SSHX.service": bad, "vsftpd": bad, "Demo.service": bad, "las": bad, "demo.servic": bad, "ssh.service.d": bad,
	}
	for _, w := range slices.Sorted(maps.Keys(units)) {
		in.Command = "klisted -- '" + w + "'"
		s.ask(in, units[w])
	}
	in.Command = "unit other"
	s.ask(in, asks(cIRREVERSIBLE, 0))
	in.Server.Units = nil
	s.ask(in, refuse(badArgument, 0, 1))
}

func sectionPatterns(s *set) {
	s.q = demo()
	s.in("6.2")
	try := func(p []part, yes, no []string) {
		q := s.q
		q.Table.Nodes = []node{leaf("p", 1, 1, nDASHDASH, args(pattern(p...)))}
		for _, w := range yes {
			q.Command = "p -- '" + w + "'"
			s.ask(q, reads)
		}
		for _, w := range no {
			q.Command = "p -- '" + w + "'"
			s.ask(q, refuse(badArgument, 0, 2))
		}
	}
	w := func(repeat byte, l ...string) part { return part{Repeat: repeat, Words: l} }
	lead := func(repeat byte, d string, l ...string) part { return part{Repeat: repeat, Lead: d, Words: l} }
	try([]part{w(rONCE, "ab", "c")}, []string{"ab", "c"}, []string{"", "abc", "a", "b", "cc", "AB", "abab"})
	try([]part{w(rMAYBE, "ab", "c")}, []string{"", "ab", "c"}, []string{"abc", "a", "cc"})
	try([]part{w(rANY, "ab", "c")}, []string{"", "ab", "c", "abc", "cab", "ccabab"}, []string{"a", "aab", "abca", "d"})
	try([]part{w(rSOME, "ab", "c")}, []string{"ab", "c", "abc", "cab", "ccabab"}, []string{"", "a", "aab", "abca", "d"})
	// A list of columns.
	try([]part{w(rONCE, "name", "size"), lead(rANY, ",", "name", "size")}, []string{"name", "size,name", "name,name,size"}, []string{"", ",name", "name,", "name,,size", "namesize", "name,nam", "name;size", "name, size", "name,sizes"})
	// A name with one "@".
	an := part{Repeat: rSOME, Class: cLOWER | cUPPER | cDIGIT}
	try([]part{an, w(rONCE, "@"), an}, []string{"a@b", "Az09@zZ90"}, []string{"@b", "a@", "a@b@c", "ab", "a_@b", "a@@b", ""})
	// More than one way to cut.
	try([]part{w(rSOME, "a", "ab"), w(rONCE, "b")}, []string{"ab", "abb", "aab", "aabb", "aabab"}, []string{"a", "b", "abbb", "aaba"})
	try([]part{w(rMAYBE, "a"), w(rONCE, "a")}, []string{"a", "aa"}, []string{"", "aaa"})
	try([]part{w(rANY, "a"), w(rONCE, "a"), w(rANY, "a"), w(rMAYBE, "b")}, []string{"a", "aa", "aaaa", "aab", "ab"}, []string{"", "b", "ba", "abb"})
	try([]part{w(rANY, "aab", "a", "ba"), w(rONCE, "ab")}, []string{"ab", "aab", "aabab", "baab", "aaaab"}, []string{"aaba", "bab", "aabb"})
	try([]part{w(rONCE, "abc", "ab", "a"), w(rONCE, "d", "cd", "bcd")}, []string{"abcd", "abd", "ad", "acd", "abcbcd"}, []string{"abc", "d", "abccdd", "a"})
	try([]part{w(rMAYBE, "ab"), lead(rANY, ",", "x")}, []string{"ab,x", ",x", "ab", ",x,x"}, []string{"ab,", "abx", "x", ",xab"})
	try([]part{w(rANY, "a", "bc"), lead(rONCE, "-", "x"), w(rMAYBE, "a")}, []string{"abc-x", "bca-xa", "-x"}, []string{"b-x", "abc-", "abc"})
	// Lead with classes and bytes. Each item has it.
	try([]part{{Repeat: rSOME, Lead: ".", Class: cDIGIT, Bytes: "x-", Words: []string{"yy"}}}, []string{".1", ".x.-", ".yy.0", ".9"}, []string{"", ".", "1", ".12", "..", ".y", ".1.", "x", ".yyy"})
	try([]part{{Repeat: rMAYBE, Lead: "-", Class: cLOWER}, {Repeat: rONCE, Bytes: "-"}}, []string{"-", "-a-"}, []string{"-a", "a-", "--", ""})
	// Classes end where they should.
	class := func(c byte, first, last byte) {
		yes, no := []string{string(first), string(last)}, []string{string(rune(first - 1)), string(rune(last + 1)), "\u00e9", " ", "-"}
		for _, o := range []string{"a", "Z", "5"} {
			if o[0] < first || o[0] > last {
				no = append(no, o)
			}
		}
		try([]part{{Repeat: rONCE, Class: c}}, yes, no)
	}
	class(cLOWER, 'a', 'z')
	class(cUPPER, 'A', 'Z')
	class(cDIGIT, '0', '9')
	try([]part{{Repeat: rSOME, Class: cLOWER | cDIGIT}}, []string{"a1", "z9"}, []string{"A", "aB"})
	// Bytes: single ones, never as a word. The first and the last one allowed.
	try([]part{{Repeat: rONCE, Bytes: " ~ab"}}, []string{" ", "~", "a", "b"}, []string{"ab", "", "A"})
	try([]part{{Repeat: rSOME, Bytes: "0123456789abcdefghijklmnopqrstuv"}}, []string{"v0", "uv"}, []string{"w", "v0w"})
	// Words with other bytes, long words, the last word.
	try([]part{w(rSOME, "\u00e9", "x")}, []string{"\u00e9x\u00e9"}, []string{"\u00e8", "e"})
	try([]part{w(rSOME, strings.Repeat("a", 64), "b")}, []string{strings.Repeat("a", 64), strings.Repeat("a", 128) + "b"}, []string{strings.Repeat("a", 63), strings.Repeat("a", 65)})
	var l []string
	for i := range 127 {
		l = append(l, fmt.Sprintf("n%d", i))
	}
	try([]part{w(rONCE, plus(l, "last")...)}, []string{"last", "n126"}, []string{"n127", "n12last"})
	// Eight parts.
	var eight []part
	for _, c := range "abcdefg" {
		eight = append(eight, w(rONCE, string(c)))
	}
	try(append(eight, w(rMAYBE, "h")), []string{"abcdefg", "abcdefgh"}, []string{"abcdef", "abcdefghh", "abcdefgi", "bcdefgh"})
	// 1,024 bytes are the limit, whatever the parts say.
	try([]part{w(rANY, "a")}, []string{strings.Repeat("a", 1023), strings.Repeat("a", 1024)}, []string{strings.Repeat("a", 1025), strings.Repeat("a", 1023) + "b", strings.Repeat("a", 2048)})
	try([]part{w(rANY, "ab")}, []string{strings.Repeat("ab", 512)}, []string{strings.Repeat("ab", 511) + "a", strings.Repeat("ab", 513)})
	// The pattern of an option, attached and separate.
	q := s.q
	q.Table.Nodes = []node{leaf("p", 0, 0, 0, nil, opt("-o", mEITHER, pattern(w(rANY, "x"))), opt("--o", mEITHER, pattern(w(rANY, "x"))))}
	forms := map[string]answer{"p -oxx": reads, "p -o xx": reads, "p -o ''": reads, "p --o=": reads, "p --o=x": reads, "p -oxy": refuse(badArgument, 0, 1), "p -o xy": refuse(badArgument, 0, 2), "p --o=y": refuse(badArgument, 0, 1)}
	for _, c := range slices.Sorted(maps.Keys(forms)) {
		q.Command = c
		s.ask(q, forms[c])
	}
}

// shellWords are the words of section 6.3, rule 12.
const shellWords = "! { } [[ ]] case coproc do done elif else esac fi for function if in select then time until while " +
	". alias bg bind break builtin cd chdir compgen complete compopt continue declare dirs disown enable eval exec exit export fc fg getopts hash history " +
	"let local logout mapfile popd pushd read readarray readonly return set shift shopt source suspend trap typeset ulimit umask unalias unset"

func sectionBadTables(s *set) {
	id := [32]byte{1, 31: 9}
	ask := func(t table, bad bool) {
		q := question{Op: opTable, ID: id, Table: t}
		want := tableBody(id, len(t.Nodes))
		if bad {
			want = status(stTable)
		}
		s.add("", q.body(), want)
	}
	good := func(n ...node) { ask(table{Nodes: n}, false) }
	bad := func(n ...node) { ask(table{Nodes: n}, true) }
	x := func(o ...option) node { return leaf("x", 0, 0, 0, nil, o...) }
	b := func(from, to int, except string) (l []string) {
		for i := from; i <= to; i++ {
			if !strings.ContainsRune(except, rune(i)) {
				l = append(l, string([]byte{byte(i)}))
			}
		}
		return
	}

	s.in("6.3 rule 1")
	dirs := func(bad bool, l ...string) {
		for _, d := range l {
			ask(table{VerbDirs: []string{"/bin", d}}, bad)
		}
	}
	dirs(false, "/", "/a", "/a/b", "/a.b/..c/...", "/a/b/c/d", "/-=~!", "/bin", "/"+strings.Repeat("a", 255))
	dirs(true, "", "a", "a/", "/a/", "//", "//a", "/a//b", "/.", "/..", "/a/.", "/a/..", "/a/../b", "/./a", "/a b", "/a\x7f", "/a\x20", "/\u00e9", "/a\x00", "/a\n", ".", "bin")

	s.in("6.3 rule 2")
	for _, w := range append(b(0x21, 0x7e, "/=-!{}."), "a-", "a!", "[", "{}", "!!", "..", "a{", "\\", strings.Repeat("a", 64)) {
		good(leaf(w, 0, 0, 0, nil))
		good(node{Path: []string{"x", w}})
	}
	for _, w := range append(append(b(0, 0x20, ""), b(0x7f, 0xff, "")...), "", "/", "a/b", "=", "a=b", "-", "-a", "--", "a b", "a\x7f", "\u00e9") {
		bad(node{Path: []string{w}})
		bad(node{Path: []string{"x", w}})
	}
	bad(node{Path: []string{"x", "y", "z", "-"}})
	good(node{Path: []string{"x", "y", "z", "!"}})

	s.in("6.3 rule 3")
	bad(x(), x())
	bad(x(), leaf("y", 0, 0, 0, nil), leaf("z a", 0, 0, 0, nil), group("x", 0))
	bad(leaf("x y", 0, 0, 0, nil), leaf("x z", 0, 0, 0, nil), leaf("x y", 0, 0, 0, nil))
	good(x(), leaf("X", 0, 0, 0, nil), leaf("x x", 0, 0, 0, nil), leaf("x x x", 0, 0, 0, nil))
	good(leaf("a bc", 0, 0, 0, nil), leaf("ab c", 0, 0, 0, nil), leaf("abc", 0, 0, 0, nil))
	bad(x(bare("-a -b -a")...))
	bad(x(bare("--aa --ab --aa")...))
	good(x(bare("-a -A --a --A")...))
	good(leaf("x", 0, 0, 0, nil, bare("-a")...), leaf("y", 0, 0, 0, nil, bare("-a")...))
	var full []option
	for i := range 255 {
		full = append(full, option{Name: fmt.Sprintf("--o%d", i)})
	}
	good(x(plus(full, option{Name: "--last"})...))
	bad(x(plus(full, option{Name: "--o254"})...))
	bad(x(plus(full, option{Name: "--o0"})...))

	s.in("6.3 rule 4")
	for _, w := range []string{"--a", "--a-b", "--a.b_c", "--1", "--.", "--_", "--A", "--a-", "--" + strings.Repeat("a", 62), "-a", "-Z", "-0", "-9"} {
		good(x(option{Name: w}))
		good(leaf("x", 0, 0, nWORDSTYLE, nil, option{Name: w}))
	}
	for _, w := range []string{"", "-", "--", "---", "---a", "a", "a-", "ab", "+a", "-.", "-_", "-?", "--a=", "--a b", "--a/", "--\u00e9", "--a+", "--=", "-\u00e9", "-+", "- ", "--a\x00", "--" + strings.Repeat("a", 61) + "+"} {
		bad(x(option{Name: w}))
		bad(leaf("x", 0, 0, nWORDSTYLE, nil, option{Name: w}))
	}
	for _, w := range []string{"-ab", "-a-b", "-a.b_c", "-0a", "-aa", "-" + strings.Repeat("a", 62)} {
		bad(x(option{Name: w}))
		good(leaf("x", 0, 0, nWORDSTYLE, nil, option{Name: w}))
	}
	for _, w := range []string{"-" + strings.Repeat("a", 63), "-_a", "-.a", "-a=", "-a b", "-a+"} {
		bad(leaf("x", 0, 0, nWORDSTYLE, nil, option{Name: w}))
	}
	good(group("x", nWORDSTYLE, option{Name: "-ab"}))
	bad(group("x", 0, option{Name: "-ab"}))
	bad(group("x", nWORDSTYLE), leaf("x y", 0, 0, 0, nil, option{Name: "-ab"})) // the flag isn't handed down

	s.in("6.3 rule 5")
	bad(leaf("x", 0, 0, nBARE, nil))
	bad(leaf("x", 0, 1, nBARE, args(text)))
	bad(leaf("x", 2, 1, 0, args(text)))
	good(leaf("x", 1, 1, 0, args(text)))
	good(leaf("x", 0, 512, 0, args(text)))
	good(leaf("x", 512, 512, 0, args(text)))
	bad(leaf("x", 0, 513, 0, args(text)))
	bad(leaf("x", 513, 513, 0, args(text)))
	bad(leaf("x", 0, 65535, 0, args(text)))
	bad(leaf("x", 0, 1, 0, nil))
	bad(leaf("x", 1, 1, 0, nil))
	bad(leaf("x", 1, 0, 0, nil))
	bad(leaf("x", 0, 0, 0, args(text)))
	good(leaf("x", 0, 1, 0, args(text, text, text, text))) // more slots than operands
	first := opt("-e", mEITHER, text).with(oFIRST)
	bad(x(first))
	bad(leaf("x", 0, 1, 0, args(text), first))
	good(leaf("x", 0, 1, 0, args(text, text), first))
	bad(leaf("x", 0, 1, 0, args(text), fl("-a", 0), fl("-e", oFIRST)))
	good(leaf("x", 0, 1, 0, args(text, text), fl("-a", 0), fl("-e", oFIRST)))

	s.in("6.3 rule 6")
	good(group("x", 0))
	bad(node{Path: []string{"x"}, Kind: 1, Max: 1})
	bad(node{Path: []string{"x"}, Kind: 1, Min: 1})
	bad(node{Path: []string{"x"}, Kind: 1, Min: 1, Max: 1, Slots: args(text)})
	bad(node{Path: []string{"x"}, Kind: 1, Slots: args(text)})
	bad(node{Path: []string{"x"}, Kind: 1, Max: 1, Slots: args(text)})
	bad(group("x", 0, first))
	bad(group("x", nBARE, fl("-a", 0), fl("-e", oFIRST)))

	s.in("6.3 rule 7")
	w1 := opt("-w", mEITHER, path(aWRITE)).eff(1)
	bad(leaf("x", 0, 1, nSTDIN, args(path(aWRITE))).eff(1))
	bad(leaf("x", 0, 2, nSTDIN, args(path(0), path(aWRITE))).eff(1))
	good(leaf("x", 0, 1, 0, args(path(aWRITE))).eff(1))
	bad(leaf("x", 0, 0, nSTDIN, nil, fl("-a", 0), w1))
	bad(group("x", nSTDIN, w1))
	good(x(w1))
	good(leaf("x", 0, 1, nSTDIN, args(path(aTARGET|aDASH)), opt("-f", mEITHER, path(0)).eff(1)))
	each := func(a arg, isBad bool) {
		for _, n := range []node{leaf("x", 0, 1, 0, args(a)).eff(1), leaf("x", 0, 9, 0, args(text, text, text, a)).eff(1), x(opt("-a", mEITHER, a).eff(1)), x(fl("-b", 0), opt("--aa", mOPTIONAL, a).eff(2)), group("x", 0, opt("-a", mATTACHED, a).eff(1))} {
			ask(table{Nodes: []node{n}}, isBad)
		}
	}
	some := part{Repeat: rSOME, Words: []string{"a"}}
	for k := byte(kPATH); k <= kLISTED; k++ {
		base := arg{Kind: k}
		if k == kPATTERN {
			base.Parts = []part{some}
		}
		each(base, false)
		for _, f := range []byte{aTARGET, aWRITE, aWRITE | aFOLDER, aTARGET | aWRITE, aTARGET | aWRITE | aFOLDER} {
			a := base
			a.Flags = f
			each(a, k != kPATH)
		}
		a := base
		a.Flags = aFOLDER
		each(a, true)
		a.Flags = aFOLDER | aTARGET
		each(a, true)
		a.Flags = aDASH
		each(a, false)
		a = base
		a.Words = []string{"a", "b"}
		each(a, k != kWORD && k != kHOST && k != kURL)
		a.Words = []string{"a"}
		each(a, k != kWORD && k != kHOST && k != kURL)
		a.Words = []string{"a", ""}
		each(a, true)
		if k != kPATTERN {
			a = base
			a.Parts = []part{some}
			each(a, true)
		}
	}
	each(arg{Kind: kPATTERN}, true)
	each(path(aTARGET|aWRITE|aFOLDER|aDASH), false)
	each(word(), false)
	each(url(), false)
	each(word("a", "a"), false)
	each(word("\u00e9", "\x00", "\xff", strings.Repeat("a", 64)), false)
	each(host(" ", "\xff"), false)

	s.in("6.3 rule 8")
	each(pattern(part{}), true)
	each(pattern(some, part{Repeat: rANY, Lead: ","}), true)
	each(pattern(part{Class: cLOWER}), false)
	each(pattern(part{Class: cUPPER}), false)
	each(pattern(part{Class: cDIGIT}), false)
	each(pattern(part{Bytes: "a"}), false)
	each(pattern(part{Words: []string{"a", ""}}), true)
	each(pattern(some, some, some, some, some, some, some, part{Words: []string{""}, Class: 1}), true)
	each(pattern(part{Words: []string{"\xff\x00"}}), false)
	for i := range 256 {
		c, isBad := string([]byte{byte(i)}), i < 0x20 || i > 0x7e
		ask(table{Nodes: []node{leaf("x", 0, 1, 0, args(pattern(part{Bytes: "a" + c})))}}, isBad)
		ask(table{Nodes: []node{leaf("x", 0, 1, 0, args(pattern(part{Lead: c, Class: cLOWER})))}}, isBad)
	}
	each(pattern(part{Bytes: strings.Repeat("a", 31) + "\x7f"}), true)

	s.in("6.3 rule 9")
	bad(x(fl("-a", 0).need("-b")))
	good(x(fl("-a", 0).need("-b"), fl("-b", 0)))
	good(x(fl("-b", 0), fl("-a", 0).need("-b")))
	bad(x(fl("-a", 0).need("-a"))) // "another option" is not the option itself
	bad(x(fl("-a", 0).need("b"), fl("-b", 0)))
	bad(x(fl("-a", 0).need("-B"), fl("-b", 0)))
	bad(group("x", 0, fl("-b", 0)), leaf("x y", 0, 0, 0, nil, fl("-a", 0).need("-b")))
	bad(x(fl("-b", 0), fl("-a", 0).need("-b", "v")))
	bad(x(fl("-b", 0), option{Name: "-a", Mode: mEITHER, Arg: text, Plain: []string{"v"}}))
	bad(x(fl("-b", 0), option{Name: "-a", Plain: []string{"v"}}))
	good(x(fl("-b", 0), opt("-a", mEITHER, text).need("-b", "v", "", "\xff")))
	good(x(fl("-b", 0), opt("-a", mOPTIONAL, text).need("-b", "v")))
	good(x(fl("-b", 0), opt("-a", mEITHER, word("p")).need("-b", "never")))

	s.in("6.3 rule 10")
	bad(leaf("x", 0, 1, 0, args(path(aWRITE))))
	bad(leaf("x", 0, 2, 0, args(path(0), path(aWRITE))))
	bad(leaf("x", 0, 4, 0, args(text, text, text, path(aWRITE|aFOLDER))))
	good(leaf("x", 0, 1, 0, args(path(aWRITE))).eff(2))
	good(leaf("x", 0, 1, 0, args(path(aWRITE))).eff(3))
	bad(leaf("x", 0, 0, 0, nil, opt("-w", mEITHER, path(aWRITE))).eff(2)) // the effect of the node doesn't count for an option
	bad(leaf("x", 0, 1, 0, args(path(aWRITE)), fl("-e", 0).eff(2)))       // nor the other way round
	bad(group("x", 0, fl("-a", 0).eff(1), opt("-w", mEITHER, path(aWRITE))))
	bad(group("x", 0).eff(1), leaf("x y", 0, 1, 0, args(path(aWRITE)))) // nor the effect of the group
	good(x(opt("-w", mEITHER, path(aWRITE)).eff(1), opt("-v", mEITHER, path(aWRITE)).eff(3)))

	s.in("6.3 rule 11")
	bad(group("x", nLITERAL))
	bad(group("x", nLITERAL|nBARE))
	good(leaf("x", 0, 9, nLITERAL, args(text)))
	good(leaf("x", 0, 9, nLITERAL, args(text, text, text, text)))
	good(leaf("x", 0, 0, nLITERAL, nil))
	bad(leaf("x", 0, 9, nLITERAL, args(text), fl("-a", 0)))
	for _, a := range []arg{path(0), number, word("a"), host(), url("http"), pattern(some), listed} {
		bad(leaf("x", 0, 9, nLITERAL, args(a)))
		bad(leaf("x", 0, 9, nLITERAL, args(text, text, text, a)))
	}

	s.in("6.3 rule 12")
	for _, w := range words(shellWords) {
		bad(leaf(w, 0, 0, 0, nil))
		bad(group(w, 0))
		bad(x(), node{Path: []string{w, "sub"}})
		good(node{Path: []string{"sub", w}})
		if w != "{" && w != "}" && w != "." && w != "!" {
			good(leaf(w+"x", 0, 0, 0, nil))
		}
		if up := strings.ToUpper(w); up != w {
			good(leaf(up, 0, 0, 0, nil))
		}
	}
	for _, w := range words("[ ] test echo printf true false pwd kill wait command type : jobs times env sh") {
		good(leaf(w, 0, 0, 0, nil))
	}

	s.in("6.3 every node")
	// The mistake stands in the last node, or in one that can't be reached.
	var l []node
	for i := range 1022 {
		l = append(l, leaf(fmt.Sprintf("n%d", i), 0, 0, 0, nil))
	}
	good(plus(l, x())...)
	bad(plus(l, leaf("x", 0, 0, nBARE, nil))...)
	bad(plus(l, leaf("n0", 0, 0, 0, nil))...)
	bad(leaf("no parent here", 0, 0, nBARE, nil))
	good(leaf("no parent here", 0, 0, 0, nil))

	s.in("6.3 allowed")
	good()
	ask(table{VerbDirs: []string{"/bin", "/bin", "/", "/"}}, false)
	good(group("x", nDASHDASH|nINTERLEAVE|nWORDSTYLE|nSTDIN|nSENDS|nRECURSES|nSELECTOR|nPIPE|nBARE))
	good(leaf("x", 0, 0, nDASHDASH|nINTERLEAVE|nWORDSTYLE|nSTDIN|nSENDS|nRECURSES|nSELECTOR|nPIPE|nLITERAL, nil))
	for e := byte(0); e < 4; e++ {
		good(x(fl("-a", oREPEAT|oSENDS|oRECURSES|oFOLLOWS|oSELECTOR).eff(e)).eff(e))
	}
	good(leaf("x", 0, 1, 0, args(text, text), fl("-a", oREPEAT|oSENDS|oRECURSES|oFOLLOWS|oSELECTOR|oFIRST)))
	bad(leaf("x", 0, 0, 1023, nil)) // all flags are well formed, but not together
	bad(group("x", 1023))
	q := demo()
	q.Op = opTable
	s.add("", q.body(), tableBody(q.ID, len(q.Table.Nodes)))
	// decide refuses a bad table too, also when the command doesn't name the row.
	q = demo()
	q.Command = "say a"
	s.ask(q, reads)
	q.Table.Nodes = plus(q.Table.Nodes, leaf("cd", 0, 1, 0, args(path(0))))
	s.status("", q, stTable)
}
