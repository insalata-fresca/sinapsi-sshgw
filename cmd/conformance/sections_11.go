//go:build linux

package main

import (
	"fmt"
	"slices"
	"strings"
)

// Questions for section 11 of the specification: the messages, their status and their limits.

func sectionProtocol(s *set) {
	s.in("11.2")
	// The answer to hello is the same for every number and every 32 bytes.
	for _, n := range []uint64{3, 2, 0, 1, 4, 65535} {
		q := question{Op: opHello, Now: n}
		s.add("hello", q.body(), nil)
		q.ID = [32]byte{255, 31: 1}
		s.add("hello", q.body(), nil)
	}
	h := question{Op: opHello, Now: 3}.body()
	s.add("", h[:1], status(stMalformed))
	s.add("", h[:34], status(stMalformed))
	s.add("", append(h, 0), status(stMalformed))
	for _, q := range fourQuestions() {
		for _, id := range [][32]byte{{}, {0: 255, 31: 255}, {15: 1}} {
			q.ID = id
			s.add("", q.body(), fine(q))
		}
	}

	s.in("11.3 UNKNOWN_OPCODE")
	for op := range 256 {
		if _, ok := opNames[byte(op)]; !ok {
			s.add("", []byte{byte(op)}, status(stOpcode))
			s.add("", append([]byte{byte(op)}, demo().body()[1:]...), status(stOpcode))
		}
	}
	sectionMalformed(s)
	sectionOrder(s)
	sectionPolicyStatus(s)
	sectionLimits(s)
}

// rich returns a small question that uses every field of the messages.
func rich(op byte) question {
	q := question{Op: op, ID: [32]byte{1, 2, 3}, Context: "c", Now: 1, Command: "x", Directory: "/d"}
	q.Table = table{[]string{"/b"}, []node{
		leaf("x y", 0, 1, nSENDS, args(pattern(part{rSOME, ",", []string{"w"}, cLOWER, "b"}), word("v")), fl("-j", 0),
			opt("-o", mEITHER, pattern(part{rONCE, "", []string{"w", "z"}, 0, ""})).need("-j", "p")),
		group("x", nBARE), leaf("z", 0, 0, 0, nil)}}
	for i := range q.Policy {
		q.Policy[i] = []string{"/p", "q"}
	}
	q.Policy[pALLOW] = nil
	q.Server = server{[]string{"n"}, []string{"u"}, []string{"/r"}, 1, [][]string{{"a", "b"}, {"c"}}, []entry{{[]string{"a"}, 1, []string{"-o"}, []string{"g"}}, {[]string{"a"}, 2, nil, nil}}, []string{"/u"}}
	q.Tickets = []ticket{{1, "c", "d", "t", 2, 0}, {2, "", "", "", 0, 1}}
	return q
}

func sectionMalformed(s *set) {
	s.in("11.3 MALFORMED")
	for _, op := range []byte{opTable, opDecide, opFile, opUpload, opParent} {
		b := rich(op).body()
		for n := 1; n < len(b); n++ {
			s.add("cut", b[:n], status(stMalformed))
		}
		s.add("one byte more", append(slices.Clone(b), 0), status(stMalformed))
		s.add("one byte more", append(slices.Clone(b), b...), status(stMalformed))
		// A list that says that it has more entries than there are bytes.
		s.add("long list", append(slices.Clone(b[:33]), 0xff, 0xff), status(stMalformed))
		s.add("long string", append(slices.Clone(b[:33]), 0, 1, 0xff, 0xff, 'a'), status(stMalformed))
	}
	bad := func(note string, change func(*question), ops ...byte) {
		for _, op := range ops {
			q := rich(op)
			change(&q)
			s.status(note, q, stMalformed)
		}
	}
	tables := []byte{opTable, opDecide}
	servers := []byte{opDecide, opFile, opUpload, opParent}
	for _, v := range []byte{2, 3, 128, 255} {
		bad("node kind", func(q *question) { q.Table.Nodes[2].Kind = v }, tables...)
		bad("only", func(q *question) { q.Server.Only = v }, servers...)
		bad("used", func(q *question) { q.Tickets[1].Used = v }, opDecide, opUpload)
	}
	for _, v := range []byte{4, 5, 128, 255} {
		bad("node effect", func(q *question) { q.Table.Nodes[2].Effect = v }, tables...)
		bad("option effect", func(q *question) { q.Table.Nodes[0].Options[1].Effect = v }, tables...)
		bad("repeat", func(q *question) { q.Table.Nodes[0].Options[1].Arg.Parts[0].Repeat = v }, tables...)
		bad("repeat", func(q *question) { q.Table.Nodes[0].Slots[0].Parts[0].Repeat = v }, tables...)
	}
	for _, v := range []byte{5, 6, 255} {
		bad("mode", func(q *question) { q.Table.Nodes[0].Options[1].Mode = v }, tables...)
	}
	for _, v := range []byte{0, 9, 10, 255} {
		bad("arg kind", func(q *question) { q.Table.Nodes[0].Options[1].Arg.Kind = v }, tables...)
		bad("arg kind", func(q *question) { q.Table.Nodes[0].Slots[1].Kind = v }, tables...)
	}
	for _, v := range []byte{0, 3, 255} {
		bad("ticket kind", func(q *question) { q.Tickets[1].Kind = v }, opDecide, opUpload)
	}
	for bit := range 16 {
		if bit >= 10 {
			bad("node flags", func(q *question) { q.Table.Nodes[2].Flags |= 1 << bit }, tables...)
		}
		if bit == 6 || bit == 7 {
			bad("option flags", func(q *question) { q.Table.Nodes[0].Options[0].Flags |= 1 << bit }, tables...)
		}
		if bit >= 4 && bit < 8 {
			bad("arg flags", func(q *question) { q.Table.Nodes[0].Slots[1].Flags |= 1 << bit }, tables...)
			bad("arg flags", func(q *question) { q.Table.Nodes[0].Options[1].Arg.Flags |= 1 << bit }, tables...)
		}
		if bit >= 3 && bit < 8 {
			bad("part class", func(q *question) { q.Table.Nodes[0].Slots[0].Parts[0].Class |= 1 << bit }, tables...)
			bad("part class", func(q *question) { q.Table.Nodes[0].Slots[0].Parts[0].Class = 1 << bit }, tables...)
		}
	}
	bad("node flags", func(q *question) { q.Table.Nodes[2].Flags = 1 << 10 }, tables...)
	bad("option flags", func(q *question) { q.Table.Nodes[0].Options[0].Flags = 1 << 6 }, tables...)
	bad("arg flags", func(q *question) { q.Table.Nodes[0].Slots[1].Flags = 1 << 4 }, tables...)
	bad("lead", func(q *question) { q.Table.Nodes[0].Slots[0].Parts[0].Lead = ",," }, tables...)
	bad("lead", func(q *question) { q.Table.Nodes[0].Options[1].Arg.Parts[0].Lead = strings.Repeat(",", 65) }, tables...)
	bad("node path", func(q *question) { q.Table.Nodes[2].Path = nil }, tables...)
	bad("node path", func(q *question) { q.Table.Nodes = []node{{}} }, tables...)
	// The effect of an entry of runs is no such value (it gives BAD_SERVER).
	q := rich(opFile)
	q.Server.Runs[0].Effect = 255
	s.status("", q, stServer)
	// The same questions without a mistake.
	q = rich(opTable)
	s.add("", q.body(), tableBody(q.ID, 3))
	q = rich(opFile)
	s.add("", q.body(), fileBody(q.ID, refuse(pathRefused, none, none, vRELATIVE), ""))
	q = rich(opUpload)
	s.add("", q.body(), answerBody(q.ID, refuse(uploadRefused, none, none), nil, false))
	q = rich(opParent)
	s.add("", q.body(), answerBody(q.ID, refuse(parentRefused, none, none), nil, false))
	q = rich(opDecide)
	s.ask(q, reads) // the tool x is BARE and only reads
}

func sectionOrder(s *set) {
	s.in("11.3 order")
	defects := []struct {
		st     byte
		change func(*question)
	}{
		{stMalformed, func(q *question) { q.Server.Only = 7 }},
		{stLimit, func(q *question) { q.Command = strings.Repeat("x", 9000) }},
		{stTable, func(q *question) { q.Table.Nodes[2].Min = 9 }},
		{stPolicy, func(q *question) { q.Policy[pUNITDENY] = []string{"\xff"} }},
		{stServer, func(q *question) { q.Server.Uploads = []string{""} }},
	}
	for _, op := range []byte{opDecide, opFile, opUpload, opParent} {
		for mix := 1; mix < 1<<len(defects); mix++ {
			q, want := rich(op), byte(0)
			for i, d := range defects {
				if mix>>i&1 == 1 && (d.st != stTable || op == opDecide) {
					d.change(&q)
					if want == 0 {
						want = d.st
					}
				}
			}
			if want != 0 {
				s.status("", q, want)
			}
		}
	}
	// The other way round in the message: the smaller status stands last.
	late := []struct {
		st   byte
		q    question
		tail string
	}{{stMalformed, rich(opUpload), "x"}, {stLimit, rich(opUpload), ""}}
	for _, l := range late {
		l.q.Policy[pPROTECTED] = []string{"\xff"}
		l.q.Server.Words = []string{""}
		l.q.Directory = strings.Repeat("d", 1025)
		s.add("", append(l.q.body(), l.tail...), status(l.st))
	}
	q := rich(opDecide)
	q.Table.VerbDirs = []string{"x"}
	q.Table.Nodes = append(q.Table.Nodes, node{Path: words("a b c d e")})
	s.status("", q, stLimit)
	q = rich(opDecide)
	q.Table.Nodes[2].Path[0] = strings.Repeat("a", 65)
	q.Tickets[1].Kind = 9
	s.status("", q, stMalformed)
	q = rich(opTable)
	q.Table.VerbDirs = []string{"x"}
	s.add("", append(q.body(), 0), status(stMalformed))
	s.status("", q, stTable)
	q.Table.VerbDirs = []string{"x", strings.Repeat("y", 257)}
	s.status("", q, stLimit)
	// All of them come before the question itself.
	q = rich(opDecide)
	q.Command, q.Directory = "", "x"
	q.Server.Roots = []string{"/"}
	s.status("", q, stServer)
	q.Policy[pSAFE] = []string{"A"}
	s.status("", q, stPolicy)
}

func sectionPolicyStatus(s *set) {
	s.in("11.3 BAD_POLICY")
	try := func(list int, value string, isBad bool) {
		for _, q := range fourQuestions() {
			q.Policy[list] = []string{"/no", value}
			if list == pALLOW {
				q.Policy[list][0] = "/data/**"
			}
			if isBad {
				s.status("", q, stPolicy)
			} else {
				s.add("", q.body(), fine(q))
			}
		}
	}
	for l := range pLISTS {
		for _, v := range []string{"\xff", "/a\x80", "/\xed\xa0\x80", "\xc0\xaf", "/a/**\xe2\x82"} {
			try(l, v, true)
		}
		if l == pSAFE {
			continue
		}
		for _, v := range []string{"", "A", "é", "\x00\n", "[x]"} {
			try(l, v, false)
		}
	}
	for b := range 256 {
		try(pSAFE, "a"+string([]byte{byte(b)}), b < 0x20 || b > 0x7e || b >= 'A' && b <= 'Z')
	}
	try(pSAFE, "", false)
	try(pSAFE, "é", true)
	// The last entry of a long list.
	q := fourQuestions()[0]
	l := make([]string, 1024)
	for i := range l {
		l[i] = "/no"
	}
	l[1023] = "\xff"
	q.Policy[pNOUPLOAD] = l
	s.status("", q, stPolicy)
}

func fill(n int, v string) []string {
	l := make([]string, n)
	for i := range l {
		l[i] = v
	}
	return l
}

func sectionLimits(s *set) {
	s.in("11.4 table")
	// Each limit is asked at the limit and one above, for both operations that get a table.
	try := func(build func(n int) table, limit int) {
		for _, op := range []byte{opTable, opDecide} {
			for n := limit; n <= limit+1; n++ {
				q := question{Op: op, ID: [32]byte{9}, Table: build(n), Command: "say"}
				if op == opDecide && len(q.Table.Nodes) < 1024 {
					q.Table.Nodes = append(q.Table.Nodes, leaf("say", 0, 0, 0, nil))
				}
				switch {
				case n > limit:
					s.status("", q, stLimit)
				case op == opTable:
					s.add("", q.body(), tableBody(q.ID, len(q.Table.Nodes)))
				default:
					s.ask(q, reads)
				}
			}
		}
	}
	a := strings.Repeat
	one := func(n node) table { return table{Nodes: []node{n}} }
	x := func(o ...option) node { return leaf("x", 0, 0, 0, nil, o...) }
	numbered := func(n int) (l []option) {
		for i := range n {
			l = append(l, option{Name: fmt.Sprintf("--%x", i)})
		}
		return
	}
	try(func(n int) table { return table{VerbDirs: fill(n, "/a")} }, 8)
	try(func(n int) table { return table{VerbDirs: []string{"/a", "/" + a("a", n-1)}} }, 256)
	try(func(n int) table {
		t := table{Nodes: []node{leaf("say", 0, 0, 0, nil)}}
		for i := 1; i < n; i++ {
			t.Nodes = append(t.Nodes, leaf(fmt.Sprintf("n%d", i), 0, 0, 0, nil))
		}
		return t
	}, 1024)
	try(func(n int) table { return one(node{Path: fill(n, "x")}) }, 4)
	try(func(n int) table { return one(x(numbered(n)...)) }, 256)
	try(func(n int) table {
		t := table{}
		for i := 0; n > 0; i++ {
			t.Nodes = append(t.Nodes, leaf(fmt.Sprintf("n%d", i), 0, 0, 0, nil, numbered(min(n, 256))...))
			n -= 256
		}
		return t
	}, 8192)
	try(func(n int) table { return one(leaf(a("a", n), 0, 0, 0, nil)) }, 64)
	try(func(n int) table { return one(node{Path: []string{"x", "y", "z", a("a", n)}}) }, 64)
	try(func(n int) table { return one(x(option{Name: "--" + a("a", n-2)})) }, 64)
	try(func(n int) table {
		long := "--" + a("a", n-2)
		return one(x(fl("-j", 0).need(long), option{Name: "--" + a("a", 62)}))
	}, 64)
	within := func(build func(n int) arg, limit int) {
		try(func(n int) table { return one(leaf("x", 0, 1, 0, args(build(n)))) }, limit)
		try(func(n int) table { return one(leaf("x", 0, 1, 0, args(text, text, text, build(n)))) }, limit)
		try(func(n int) table { return one(x(fl("-a", 0), opt("-o", mEITHER, build(n)))) }, limit)
	}
	within(func(n int) arg { return word("a", a("a", n)) }, 64)
	within(func(n int) arg { return host(a("a", n)) }, 64)
	within(func(n int) arg { return pattern(part{Words: []string{"a", a("a", n)}}) }, 64)
	within(func(n int) arg { return word(fill(n, "a")...) }, 128)
	within(func(n int) arg { return url(fill(n, "a")...) }, 128)
	within(func(n int) arg { return pattern(part{Class: 1}, part{Words: fill(n, "a")}) }, 128)
	within(func(n int) arg { return pattern(slices.Repeat([]part{{Class: 1}}, n)...) }, 8)
	within(func(n int) arg { return pattern(part{Bytes: a("a", n)}) }, 32)
	try(func(n int) table { return one(leaf("x", 0, 4, 0, slices.Repeat([]arg{text}, n))) }, 4)
	plain := func(l ...string) table { return one(x(fl("-j", 0), opt("-o", mEITHER, text).need("-j", l...))) }
	try(func(n int) table { return plain("a", a("a", n)) }, 64)
	try(func(n int) table { return plain(fill(n, "a")...) }, 128)
	// All strings together: in words, in plain and in the words of a part.
	try(func(n int) table {
		t := table{}
		take := func() []string { k := min(n, 128); n -= k; return fill(k, "a") }
		for i := 0; n > 0; i++ {
			t.Nodes = append(t.Nodes, leaf(fmt.Sprintf("n%d", i), 0, 1, 0, args(arg{Kind: kPATTERN, Parts: []part{{Words: take(), Class: 1}, {Words: take(), Class: 1}}}, word(take()...)),
				fl("-j", 0), opt("-o", mEITHER, word(take()...)).need("-j", take()...)))
		}
		return t
	}, 16384)
	for _, k := range []func(l []string) node{
		func(l []string) node { return leaf("", 0, 1, 0, args(word(l...))) },
		func(l []string) node { return leaf("", 0, 1, 0, args(pattern(part{Words: l, Class: 1}))) },
		func(l []string) node {
			return leaf("", 0, 0, 0, nil, fl("-j", 0), opt("-o", mEITHER, text).need("-j", l...))
		},
	} {
		try(func(n int) table {
			t := table{}
			for i := 0; n > 0; i++ {
				m := k(fill(min(n, 128), "a"))
				m.Path = []string{fmt.Sprintf("n%d", i)}
				t.Nodes = append(t.Nodes, m)
				n -= 128
			}
			return t
		}, 16384)
	}

	s.in("11.4 policy")
	// Each limit of the policy and of the server in all four operations.
	four := func(change func(q *question, n int), limit int) {
		for n := limit; n <= limit+1; n++ {
			for _, q := range fourQuestions() {
				change(&q, n)
				if n > limit {
					s.status("", q, stLimit)
				} else {
					s.add("", q.body(), fine(q))
				}
			}
		}
	}
	for l := range pLISTS {
		v, long := "/no", func(n int) string { return "/" + a("n", n-1) }
		if l == pALLOW {
			v, long = "/data/*", func(n int) string { return "/data/x" + a("*", n-7) }
		}
		limit := 1024
		if l == pSAFE {
			limit = 32
		}
		four(func(q *question, n int) { q.Policy[l] = fill(n, v) }, limit)
		four(func(q *question, n int) { q.Policy[l] = []string{v, long(n)} }, 256)
		if l != pSAFE {
			// 2,048 globs over all lists. The entries of safe are no globs.
			four(func(q *question, n int) {
				q.Policy[pSAFE] = fill(32, "/no")
				other := pPROTECTED
				if l == pPROTECTED {
					other = pUNITDENY
				}
				q.Policy[other] = fill(1024, "/no")
				q.Policy[l] = fill(1000, v)
				third := pWALK
				if l == pWALK {
					third = pDENY
				}
				q.Policy[third] = fill(n-2024, "/no")
			}, 2048)
		}
	}
	s.in("11.4 server")
	four(func(q *question, n int) { q.Server.Words = fill(n, "none") }, 256)
	four(func(q *question, n int) { q.Server.Units = fill(n, "none") }, 256)
	four(func(q *question, n int) { q.Server.Roots = fill(n, "/none") }, 256)
	four(func(q *question, n int) { q.Server.Only, q.Server.Writes = 1, slices.Repeat([][]string{{"none"}}, n) }, 256)
	four(func(q *question, n int) { q.Server.Uploads = fill(n, "/none") }, 256)
	four(func(q *question, n int) { q.Server.Words = []string{"none", a("n", n)} }, 256)
	four(func(q *question, n int) { q.Server.Units = []string{"none", a("n", n)} }, 256)
	four(func(q *question, n int) { q.Server.Roots = []string{"/none", "/" + a("n", n-1)} }, 256)
	four(func(q *question, n int) { q.Server.Uploads = []string{"/none", a("n", n)} }, 256)
	four(func(q *question, n int) { q.Server.Only, q.Server.Writes = 1, [][]string{{"a"}, {"b", a("n", n)}} }, 256)
	four(func(q *question, n int) { q.Server.Only, q.Server.Writes = 1, [][]string{{"a"}, fill(n, "b")} }, 4)
	four(func(q *question, n int) {
		q.Server.Runs = slices.Repeat([]entry{{[]string{"a"}, 1, nil, nil}}, n)
	}, 64)
	e := func(change func(r *entry, n int), limit int) {
		four(func(q *question, n int) {
			r := entry{[]string{"a"}, 1, []string{"-a"}, []string{"a"}}
			change(&r, n)
			q.Server.Runs = []entry{{[]string{"a"}, 1, nil, nil}, r}
		}, limit)
	}
	e(func(r *entry, n int) { r.Words = fill(n, "a") }, 4)
	e(func(r *entry, n int) { r.Options = fill(n, "-a") }, 32)
	e(func(r *entry, n int) { r.Args = fill(n, "a") }, 32)
	e(func(r *entry, n int) { r.Words = []string{"a", a("a", n)} }, 256)
	e(func(r *entry, n int) { r.Options = []string{"-a", a("a", n)} }, 64)
	e(func(r *entry, n int) { r.Args = []string{"a", a("a", n)} }, 256)
	// The globs of runs and uploads don't count for the lists of the policy.
	for _, q := range fourQuestions() {
		q.Policy[pWALK], q.Policy[pNOWRITE] = fill(1024, "/no"), fill(1024, "/no")
		q.Server.Uploads = fill(256, "/no")
		q.Server.Runs = slices.Repeat([]entry{{[]string{"a"}, 1, nil, fill(32, "a")}}, 64)
		s.add("", q.body(), fine(q))
	}

	s.in("11.4 question")
	single := func(op byte, limit int, change func(q *question, n int), want func(q question) []byte) {
		for n := limit; n <= limit+1; n++ {
			for _, q := range fourQuestions() {
				if q.Op != op {
					continue
				}
				change(&q, n)
				if n > limit {
					s.status("", q, stLimit)
				} else {
					s.add("", q.body(), want(q))
				}
			}
		}
	}
	for _, op := range []byte{opDecide, opUpload} {
		t := ticket{Kind: 2, Expires: 9}
		single(op, 64, func(q *question, n int) { q.Tickets = slices.Repeat([]ticket{t}, n) }, fine)
		single(op, 1024, func(q *question, n int) { q.Context = a("c", n) }, fine)
		for kind := byte(1); kind <= 2; kind++ {
			t.Kind = kind
			single(op, 1024, func(q *question, n int) { v := t; v.Context = a("c", n); q.Tickets = []ticket{t, v} }, fine)
			single(op, 1024, func(q *question, n int) { v := t; v.Directory = a("d", n); q.Tickets = []ticket{t, v} }, fine)
			single(op, 8192, func(q *question, n int) { v := t; v.Text = a("t", n); q.Tickets = []ticket{t, v} }, fine)
		}
	}
	single(opDecide, 1024, func(q *question, n int) { q.Directory = "/" + a("d", n-1) }, fine)
	single(opDecide, 8192, func(q *question, n int) { q.Command = "say" + a(" ", n-3) }, fine)
	single(opFile, 4096, func(q *question, n int) { q.Command = "/" + a("d", n-1) }, fine)
	single(opUpload, 4096, func(q *question, n int) { q.Command = "/" + a("d", n-1) }, fine)
	single(opUpload, 1024, func(q *question, n int) { q.Directory = a("d", n) }, fine)
	single(opParent, 4096, func(q *question, n int) { q.Command = "/" + a("d", n-1) }, fine)
	single(opParent, 4096, func(q *question, n int) { q.Directory = "/" + a("d", n-1) }, fine)
	// A write to the longest path, with the longest folder.
	q := demo()
	q.Policy[pWRITABLE], q.Policy[pNOWRITE], q.Policy[pNOUPLOAD] = []string{"/**"}, nil, nil
	q.Op, q.Command, q.Directory = opParent, "/srv/demo/"+a("d", 4083)+"/xy", "/srv/demo/"+a("d", 4083)
	s.add("", q.body(), answerBody(q.ID, reads, nil, false))

	s.in("11.1 the largest body")
	for _, op := range []byte{opFile, opDecide} {
		for _, o := range fourQuestions() {
			if o.Op == op {
				b := largest(o)
				s.add("", b.body(), fine(b))
			}
		}
	}
}

// largest fills the lists of the policy until the body has 262,144 bytes.
func largest(q question) question {
	for l := range pLISTS {
		if l != pSAFE && l != pALLOW {
			q.Policy[l] = nil
		}
	}
	q.Policy[pWALK], q.Policy[pWRITEWALK] = make([]string, 1024), make([]string, 1024)
	left := maxFrame - len(q.body())
	for i := range 2048 {
		l := pWALK
		if i >= 1024 {
			l = pWRITEWALK
		}
		n := min(left, 256)
		q.Policy[l][i%1024] = strings.Repeat("n", n)
		left -= n
	}
	return q
}

// written returns all questions of the sections, with their answers.
func written() []item {
	s := &set{}
	for _, f := range []func(*set){sectionText, sectionSplit, sectionSize, sectionPaths, sectionNet, sectionKinds, sectionPatterns, sectionBadTables, sectionReading, sectionServer, sectionVerdict, sectionProtocol, sectionLast} {
		f(s)
	}
	return s.items
}
