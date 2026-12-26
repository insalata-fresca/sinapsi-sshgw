//go:build linux

package main

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Questions for section 4 (paths), and for sections 3 to 5 of Stage 1 that it names.

// Verdicts of Stage 1, section 7.4.
const (
	vALLOW = iota
	vRELATIVE
	vUTF8
	vWILDCARD
	vESCAPES
	vPROTECTED
	vNOTALLOWED
	vRULE
	vDENYLIST
)

func validUTF8(s string) bool { return utf8.ValidString(s) }

func lists(l map[int][]string) (p policy) {
	for i, v := range l {
		p[i] = v
	}
	return
}

func (s *set) file(p policy, path string, verdict byte, canonical ...string) {
	q := question{Op: opFile, ID: [32]byte{7}, Policy: p, Command: path}
	a := reads
	c := ""
	if verdict != vALLOW {
		a = refuse(pathRefused, none, none, verdict)
	} else if c = path; len(canonical) > 0 {
		c = canonical[0]
	}
	s.add("", q.body(), fileBody(q.ID, a, c))
}

// control asks for a file whose path holds a control character.
func (s *set) control(p policy, path string) {
	q := question{Op: opFile, ID: [32]byte{7}, Policy: p, Command: path}
	s.add("", q.body(), fileBody(q.ID, refuse(controlCharacter, none, none), ""))
}

func (s *set) upload(q question, path string, a answer) {
	q.Op, q.Command = opUpload, path
	s.add("", q.body(), answerBody(q.ID, a, nil, false))
}

func sectionPaths(s *set) {
	s.in("4.1, Stage 1 section 4")
	// The glob stands in the protected list, so a match is a refusal.
	match := func(glob, path string, yes bool) {
		v := byte(vALLOW)
		if yes {
			v = vPROTECTED
		}
		if strings.Contains(path, "\n") {
			// Stage 1 says what a glob does with a line break. No question gets that far:
			// file refuses the path before it asks a glob (9.5), and so does every other operation.
			s.control(lists(map[int][]string{pPROTECTED: {glob}}), path)
			return
		}
		s.file(lists(map[int][]string{pPROTECTED: {glob}}), path, v)
	}
	for _, t := range []struct {
		glob, path string
		yes        bool
	}{
		{"/demo/**", "/demo/a\nb", false}, {"/demo/*", "/demo/a\nb", true}, {"/demo/?", "/demo/\n", true}, {"/demo/**", "/demo/a\n", true}, {"/demo/**", "/demo/a\n\n", false},
		{"/demo/*", "/demo/a\n\n", true}, {"/demo/a", "/demo/a\n", true}, {"/demo/a", "/demo/a\n\n", false}, {"/demo/a\n", "/demo/a", false}, {"/demo/a\n", "/demo/a\n", true}, {"/demo/a\n", "/demo/a\n\n", true},
		{"**/x", "/x", true}, {"/demo/?", "/demo/\U0001f600", false}, {"/demo/??", "/demo/\U0001f600", true}, {"/demo/???", "/demo/\U0001f600", false},
		{"/demo/?", "/demo/\u00e9", true}, {"/demo/??", "/demo/\u00e9", false}, {"/demo/?", "/demo/\uffff", true},
		{"**/*.key", "/demo/a.\u212aey", true}, {"/i", "/\u0130", false}, {"/\u0130", "/i", false}, {"/\u0130", "/\u0130", true}, {"/DEMO/A", "/demo/a", true}, {"/demo/a", "/DEMO/A", true},
		{"/\U00010400", "/\U00010428", false}, {"/\U00010400", "/\U00010400", true}, {"/\u00c9", "/\u00e9", true}, {"/\u00e9", "/\u00c9", true}, {"/\u03a3", "/\u03c2", false}, {"/\u03a3", "/\u03c3", true}, {"/\u1e9e", "/\u00df", true},
		{"", "/", false}, {"/", "/", true}, {"/", "/a", false}, {"/demo", "/demo/a", false}, {"demo", "/demo", false}, {"*", "/demo", false}, {"/*", "/demo", true}, {"/*", "/demo/a", false}, {"**", "/demo/a", true},
		{"/a*c", "/ac", true}, {"/a*c", "/abc", true}, {"/a*c", "/abcb", false}, {"/a*c", "/a/c", false}, {"/a**c", "/a/c", true}, {"/a**c", "/ac", true}, {"/a**c", "/a\nc", false}, {"/a*c", "/a\nc", true},
		{"/a***c", "/a\nc", true}, {"/a***c", "/a/\nc", true}, {"/a***c", "/a\n/c", false}, {"/a****c", "/a//b/c", true}, {"/***", "/a/b", true}, {"/a?c", "/abc", true}, {"/a?c", "/ac", false}, {"/a?c", "/a/c", false}, {"/a??", "/ab", false},
		{"/*a*b*c", "/xaybzc", true}, {"/*a*b*c", "/aabbcc", true}, {"/*a*b*c", "/xaybz", false}, {"/*a*b*c", "/acbc", true}, {"/*a*b*c", "/abca", false}, {"**/a/**/b", "/x/a/y/b", true}, {"**/a/**/b", "/x/a/b", false}, {"**/a/**/b", "/a/a//b", true},
		{"/a+b.c$", "/a+b.c$", true}, {"/a.c", "/abc", false}, {"/{a,b}", "/a", false}, {"/{a,b}", "/{a,b}", true}, {`/a\b`, `/a\b`, true}, {`/a\*`, `/a\x`, true}, {`/a\*`, "/a*", false}, {"/[a]", "/a", false}, {"/ a", "/ a", true},
		{"/" + strings.Repeat("a", 255), "/" + strings.Repeat("A", 255), true}, {"/" + strings.Repeat("a", 254) + "b", "/" + strings.Repeat("a", 255), false}, {"/" + strings.Repeat("*a", 127), "/" + strings.Repeat("a", 200), true}, {"/" + strings.Repeat("*a", 127) + "b", "/" + strings.Repeat("a", 200), false},
	} {
		if strings.ContainsAny(t.path, "*?[]") {
			s.file(lists(map[int][]string{pPROTECTED: {t.glob}}), t.path, vWILDCARD)
			continue
		}
		if t.path == "/a//b/c" || t.path == "/a/a//b" {
			s.file(lists(map[int][]string{pPROTECTED: {t.glob}}), t.path, vPROTECTED)
			continue
		}
		match(t.glob, t.path, t.yes)
	}
	// The last of many globs, and none of them.
	var l []string
	for range 1023 {
		l = append(l, "/no")
	}
	s.file(lists(map[int][]string{pPROTECTED: plus(l, "/demo")}), "/demo", vPROTECTED)
	s.file(lists(map[int][]string{pPROTECTED: plus(l, "/demp")}), "/demo", vALLOW)

	s.in("Stage 1 section 3")
	// All pairs of the lowercase table, 60 in one question.
	var up, low []rune
	flush := func() {
		if len(up) > 0 {
			s.file(lists(map[int][]string{pPROTECTED: {"/" + string(up)}}), "/"+string(low), vPROTECTED)
			s.file(lists(map[int][]string{pPROTECTED: {"/" + string(low)}}), "/"+string(up), vPROTECTED)
			up, low = nil, nil
		}
	}
	for r := rune(1); r < 0x10000; r++ {
		if v := lower(r); v != r {
			if up, low = append(up, r), append(low, v); len(up) == 60 {
				flush()
			}
		}
	}
	flush()
	// Letters that belong together and still don't fold to the same one.
	for r := rune(1); r < 0x20000; r++ {
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			if r < f && lower(r) != lower(f) && r < 0x10404 {
				match("/"+string(r), "/"+string(f), false)
				match("/"+string(f), "/"+string(r), false)
			}
		}
	}

	s.in("4.2 EVAL, Stage 1 section 5")
	p := lists(map[int][]string{
		pPROTECTED: {"/demo/dev/**", "**/.demo-keys/**"}, pSAFE: {"/demo/dev/null"}, pGLOBALDENY: {"**/secrets/**"},
		pOVERRIDE: {"**/app/**/*.conf"}, pDENY: {"/demo/private/**"},
	})
	s.file(p, "/demo/dev/null", vALLOW)
	s.file(p, "/DEMO/DEV/NULL", vALLOW)
	s.file(p, "/demo/dev/null/", vPROTECTED)
	s.file(p, "/demo/dev/./null", vPROTECTED)
	s.control(p, "/demo/dev/null\n")
	s.file(p, "/demo//dev/null", vALLOW, "/demo/dev/null")
	s.file(p, "/demo/dev/x/../null", vPROTECTED)
	s.file(p, "/demo/x/../.demo-keys/../ok", vPROTECTED)
	s.file(p, "/demo/x/../dev/tty", vPROTECTED)
	s.file(p, "/demo/secrets/token.txt", vDENYLIST)
	s.file(p, "/demo/secrets/app/a/b.conf", vALLOW)
	s.file(p, "/demo/secrets/../a", vALLOW, "/demo/a")
	s.file(p, "/a//b/./c/", vALLOW, "/a/b/c")
	s.file(p, "/a/..", vALLOW, "/")
	s.file(p, "/", vALLOW)
	s.file(p, "//", vALLOW, "/")
	s.file(p, "/...", vALLOW)
	s.file(p, "/a/..b", vALLOW)
	s.file(p, "/a /\u00e9 b", vALLOW)
	s.control(p, "/a\n/\u00e9 b")
	s.file(p, "/..", vESCAPES)
	s.file(p, "/a/../..", vESCAPES)
	s.file(p, "/a/../../a", vESCAPES)
	s.file(p, "/./..", vESCAPES)
	s.file(p, "/demo/dev/../../..", vESCAPES)
	s.file(p, "demo", vRELATIVE)
	s.file(p, "", vRELATIVE)
	s.file(p, "\xff", vRELATIVE)
	s.file(p, "a*", vRELATIVE)
	s.file(p, "/x\xff", vUTF8)
	s.file(p, "/x\xff*", vUTF8)
	s.file(p, "/\xed\xa0\x80", vUTF8)
	for _, x := range []string{"*", "?", "[", "]"} {
		s.file(p, "/a"+x, vWILDCARD)
		s.file(p, "/demo/dev/"+x, vWILDCARD)
		s.file(p, "/../"+x, vWILDCARD)
	}
	s.file(p, "/demo/private/x", vDENYLIST)
	s.file(p, "/demo/private/app/x/y.conf", vALLOW)
	p[pALLOW] = []string{"/demo/**"}
	s.file(p, "/demo/secrets/token.txt", vALLOW)
	s.file(p, "/demo/private/x", vRULE)
	s.file(p, "/demo/private/app/x/y.conf", vRULE)
	s.file(p, "/other", vNOTALLOWED)
	s.file(p, "/demo", vNOTALLOWED)
	s.file(p, "/demo/dev/tty", vPROTECTED)
	s.file(p, "/demo/dev/null", vALLOW)
	s.file(p, "/other/../demo/x", vALLOW, "/demo/x")
	s.file(p, "/demo/../other", vNOTALLOWED)
	p[pALLOW] = []string{"/a/**", "/b/**", "/demo/x"}
	p[pDENY] = []string{"/no", "/demo/x"}
	s.file(p, "/demo/x", vRULE)
	// Safe names are compared with the folded name, all of them.
	safe := make([]string, 32)
	for i := range safe {
		safe[i] = "/s/" + strings.Repeat("x", i)
	}
	keep := lists(map[int][]string{pPROTECTED: {"/s/**"}, pSAFE: safe})
	s.file(keep, "/s/"+strings.Repeat("X", 31), vALLOW)
	s.file(keep, "/s/x", vALLOW)
	s.file(keep, "/s/"+strings.Repeat("x", 32), vPROTECTED)
	keep[pSAFE] = []string{"/s/*"} // no glob
	s.file(keep, "/s/a", vPROTECTED)
	keep = lists(map[int][]string{pPROTECTED: {"/s/**"}, pSAFE: {"/s/k"}})
	s.file(keep, "/s/\u212a", vALLOW)
	keep = lists(map[int][]string{pGLOBALDENY: {"/s/**"}, pSAFE: {"/s/k"}})
	s.file(keep, "/s/k", vDENYLIST) // an exception from protected only
	long := "/" + strings.Repeat("a/", 2047) + "b"
	s.file(policy{}, long, vALLOW)

	sectionUP(s)
}

// lower is LOWER of Stage 1, section 3, for one unit that is no surrogate.
// A test compares it with the table that belongs to the specification.
func lower(r rune) rune {
	if r == 0x130 || r > 0xffff {
		return r
	}
	return unicode.ToLower(r)
}

func sectionUP(s *set) {
	s.in("4.3 UP")
	q := demo()
	yes := answer{dAPPROVAL, cIRREVERSIBLE, 0, 0, none, none, none}
	no := refuse(uploadRefused, none, none)
	up := func(path string, a answer) { s.upload(q, path, a) }
	for b := 0; b < 256; b++ {
		c := string([]byte{byte(b)})
		a := no
		if strings.Contains(letters+digits+"_./-", c) {
			a = yes
		}
		up("/data/x"+c+"y", a)
	}
	up("/data/x/", no)
	up("/a", yes)
	up("/", no)
	up("", no)
	up("a", no)
	up("data/x", no)
	for _, p := range []string{"/data//x", "/data/./x", "/data/../x", "/data/x/.", "/data/x/..", "//x", "/..", "/.", "/./x", "/data/x//"} {
		up(p, no)
	}
	up("/data/...", yes)
	up("/data/..x", yes)
	up("/data/.x", yes)
	limit := "/" + strings.Repeat(strings.Repeat("a", 254)+"/", 16) // 4,081 bytes
	up(limit+strings.Repeat("b", 15), yes)
	// No exception counts, neither from protected nor from the other lists.
	up("/demo/keys/x", no)
	up("/demo/keys/public.pem", no)
	up("/data/private/x", no)
	up("/data/private/open/x", no)
	up("/demo/closed/x", no)
	up("/demo/closed/open", no)
	up("/srv/demo/bin/x", no)
	up("/srv/demo/bi/x", yes)
	up("/SRV/DEMO/BIN/x", no)
	up("/data/secret.txt", no)
	// With an allowlist globalDeny still counts here.
	q.Policy = demoPolicy()
	q.Policy[pALLOW] = []string{"/data/**"}
	up("/data/x", yes)
	up("/other/x", no)
	up("/data/private/x", no)
	up("/data/private/open/x", no)

	s.in("4.3 APP")
	q = demo()
	ask := func(path string, ok bool) {
		n := q
		n.Command = "put " + path
		if ok {
			s.ask(n, asks(cREVERSIBLE, 0), check{path, 0})
		} else {
			s.ask(n, refuse(writeRefused, 0, 1))
		}
	}
	ask("/srv/demo/a", true)
	ask("/srv/demo/a/b.c_d-e", true)
	ask("/srv/demo", false)
	ask("/srv/demo2/a", false)
	ask("/srv/Demo/a", false) // a root is compared byte for byte
	ask("/srv/demo/A", true)
	ask("/srv/more/a", false)  // a root, but not in writable
	ask("/srv/other/a", false) // in writable, but below no root
	ask("/srv/demo/fixed/a", false)
	ask("/srv/demo/fixed", true)
	ask("/srv/demo/bin/a", false)
	ask("/srv/demo/a/", false)
	ask("/srv/demo//a", false)
	ask("/srv/demo/x/../a", false)
	ask("/srv/demo/a+b", false)
	ask("/srv/demo/a:b", false)
	ask("srv/demo/a", false)
	ask("a", false)
	q.Policy[pWRITABLE] = []string{"/no", "/srv/more/x"}
	ask("/srv/more/x", true)
	ask("/srv/more/y", false)
	ask("/srv/demo/a", false)
	q.Server.Roots = nil
	ask("/srv/more/x", false)
}
