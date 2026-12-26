//go:build linux

package main

import "strings"

// Questions for section 9 of the specification: the verdict, approvals and the other questions.

func sectionVerdict(s *set) {
	q := demo()
	ask := func(command string, a answer, l ...check) { q.Command = command; s.ask(q, a, l...) }
	yes := func(k int) answer { return asks(cREVERSIBLE, k) }
	always := func(k int) answer { return asks(cIRREVERSIBLE, k) }
	s.in("9.1")
	// A reason of the net comes before one of the table, a reason of the table before one of a path.
	ask("show --nope a secret.txt", refuse(netRefused, 0, 3))
	ask("tree -z /demo/x", refuse(unknownOption, 0, 1, 'z'))
	ask("tree /demo/x /demo/y a b", refuse(tooManyOperands, 0, 4))
	ask("put a -z", refuse(unknownOption, 0, 2, 'z'))
	ask("put a --wipe", refuse(unknownOption, 0, 2))
	ask("wipe /demo/x", refuse(forbiddenEffect, 0, 0))

	s.in("9.2")
	several := func(k int) answer { return refuse(severalWrites, k, none) }
	early := func(k int) answer { return refuse(sendsBeforeWrite, k, none) }
	for _, sep := range []string{"|", ";", "&&"} {
		c := func(l ...string) string { return strings.Join(l, sep) }
		ask(c("say a", "say b", "say c"), reads)
		ask(c("mark", "say b"), yes(0))
		ask(c("say a", "mark", "say b"), yes(1))
		ask(c("say a", "drop", "say b"), always(1))
		// The first refused stage decides, but any secret comes before it.
		ask(c("nope", "wipe"), refuse(unknownVerb, 0, 0))
		ask(c("wipe", "nope"), refuse(forbiddenEffect, 0, 0))
		ask(c("say a", "nope", "wipe", "say b"), refuse(unknownVerb, 1, 0))
		ask(c("nope", "say secret.txt"), refuse(netRefused, 1, 1))
		ask(c("wipe", "say secret.txt", "say x.pem"), refuse(netRefused, 1, 1))
		ask(c("nope", "wipe", "say a", "say b secret.txt"), refuse(netRefused, 3, 2))
		ask(c("say secret.txt", "nope"), refuse(netRefused, 0, 1))
		// Writes before and after.
		ask(c("mark", "nope"), refuse(unknownVerb, 1, 0))
		ask(c("nope", "mark"), refuse(unknownVerb, 0, 0))
		ask(c("mark", "drop", "wipe"), refuse(forbiddenEffect, 2, 0))
		ask(c("mark", "drop", "say secret.txt"), refuse(netRefused, 2, 1))
		ask(c("mark", "mark"), several(1))
		ask(c("mark", "drop"), several(1))
		ask(c("drop", "mark"), several(1))
		ask(c("drop", "say a", "drop", "mark"), several(2))
		ask(c("say a", "mark", "say b", "say c", "drop"), several(4))
		ask(c("show -e", "show -E"), several(1))
		ask(c("put /srv/demo/a", "put /srv/demo/b"), several(1))
		// Sending before a write.
		ask(c("send", "mark"), early(0))
		ask(c("fetch -u", "mark"), early(0))
		ask(c("fetch", "mark"), yes(1))
		ask(c("send", "say a", "drop"), early(0))
		ask(c("send", "mark", "drop"), several(2)) // the second write is looked at first
		ask(c("send", "mark", "nope"), refuse(unknownVerb, 2, 0))
		ask(c("send", "say a"), reads)
		ask(c("sgrp go", "say a", "mark"), early(0))
	}
	ask("say a;send;mark", early(1))
	ask("say a;fetch -u;send;mark", early(1))
	ask("say a;send|say b;say c|mark", early(1))
	ask("mark;send", yes(0))
	ask("mark&&fetch -u;send", yes(0))
	ask("say a;mark;send", yes(1))
	ask("send;put /srv/demo/a", early(0))
	ask("put /srv/demo/a;send", yes(0), check{"/srv/demo/a", 0})
	ask("ship /srv/demo/a", yes(0), check{"/srv/demo/a", 0}) // a write that sends itself
	ask("mark|send", refuse(sendsAfterPipe, 1, none))
	ask(repeated(15, "say", "|")+"|mark", yes(15))
	ask(repeated(15, "say", ";")+";drop", always(15))
	ask("mark;"+repeated(14, "say", ";")+";mark", several(15))
	ask("send;"+repeated(14, "say", ";")+";mark", early(0))
	ask(repeated(14, "say", ";")+";send;mark", early(14))
	ask("nope;"+repeated(14, "say", ";")+";say secret.txt", refuse(netRefused, 15, 1))

	sectionTickets(s)
	sectionRuns(s)
	sectionOthers(s)
}

func sectionTickets(s *set) {
	s.in("9.3 tickets")
	q := demo()
	q.Command = "put /srv/demo/a"
	c := check{"/srv/demo/a", 0}
	t := ticket{1, q.Context, "", q.Command, q.Now + 1, 0}
	other := func(f func(*ticket)) ticket { n := t; f(&n); return n }
	try := func(a answer, l ...ticket) { q.Tickets = l; s.ask(q, a, c) }
	ask := asks(cREVERSIBLE, 0)
	try(approved(cREVERSIBLE, 0, 0), t)
	wrong := []ticket{
		other(func(t *ticket) { t.Kind = 2 }), other(func(t *ticket) { t.Used = 1 }), other(func(t *ticket) { t.Expires = q.Now }), other(func(t *ticket) { t.Expires = q.Now - 1 }), other(func(t *ticket) { t.Expires = 0 }),
		other(func(t *ticket) { t.Context = "demo-2" }), other(func(t *ticket) { t.Context = "" }), other(func(t *ticket) { t.Context = "demo-1 " }), other(func(t *ticket) { t.Context = "Demo-1" }), other(func(t *ticket) { t.Context = "demo-" }),
		other(func(t *ticket) { t.Directory = "/" }), other(func(t *ticket) { t.Directory = "/demo" }),
		other(func(t *ticket) { t.Text = "" }), other(func(t *ticket) { t.Text += " " }), other(func(t *ticket) { t.Text = "put  /srv/demo/a" }), other(func(t *ticket) { t.Text = "put '/srv/demo/a'" }), other(func(t *ticket) { t.Text = "PUT /srv/demo/a" }), other(func(t *ticket) { t.Text = "put /srv/demo/b" }), other(func(t *ticket) { t.Text = "put /srv/demo/" }),
	}
	for _, w := range wrong {
		try(ask, w)
		try(approved(cREVERSIBLE, 0, 1), w, t)
	}
	try(ask, wrong...)
	try(approved(cREVERSIBLE, 0, len(wrong)), plus(wrong, t)...)
	try(approved(cREVERSIBLE, 0, 0), t, t)
	try(approved(cREVERSIBLE, 0, 0), other(func(t *ticket) { t.Expires = 1<<64 - 1 }))
	full := make([]ticket, 64)
	for i := range full {
		full[i] = wrong[i%len(wrong)]
	}
	try(ask, full...)
	full[63] = t
	try(approved(cREVERSIBLE, 0, 63), full...)
	// The time is a number of 64 bits.
	for _, n := range [][2]uint64{{1 << 32, 1}, {1 << 63, 1}, {1<<64 - 1, 1<<64 - 1}, {1<<64 - 1, 1<<64 - 2}, {0, 0}, {1<<40 + 5, 1 << 40}} {
		q.Now = n[0]
		try(ask, other(func(t *ticket) { t.Expires = n[1] }))
	}
	for _, n := range [][2]uint64{{0, 1}, {1<<64 - 2, 1<<64 - 1}, {1, 1 << 32}, {1<<63 - 1, 1 << 63}, {5, 1 << 40}} {
		q.Now = n[0]
		try(approved(cREVERSIBLE, 0, 0), other(func(t *ticket) { t.Expires = n[1] }))
	}
	// In a folder.
	q = demo()
	q.Command = "drop"
	q.Directory = "/demo"
	in := ticket{1, q.Context, "/demo", "drop", q.Now + 9, 0}
	q.Tickets = []ticket{in}
	s.ask(q, approved(cIRREVERSIBLE, 0, 0))
	q.Tickets[0].Directory = ""
	s.ask(q, asks(cIRREVERSIBLE, 0))
	q.Tickets = []ticket{{1, "/demo", q.Context, "drop", q.Now + 9, 0}, {1, "drop", "/demo", q.Context, q.Now + 9, 0}}
	s.ask(q, asks(cIRREVERSIBLE, 0))
	// The context can hold any bytes.
	q = demo()
	q.Context, q.Command = "\x00\xff", "say a;mark"
	q.Tickets = []ticket{{1, "\x00\xfe", "", q.Command, q.Now + 9, 0}, {1, "\x00\xff", "", q.Command, q.Now + 9, 0}}
	s.ask(q, approved(cREVERSIBLE, 1, 1))
	// A ticket changes no refusal and isn't named for a command that only reads.
	for _, c := range []struct {
		c string
		a answer
	}{{"say a", reads}, {"nope", refuse(unknownVerb, 0, 0)}, {"mark;mark", refuse(severalWrites, 1, none)}, {"send;mark", refuse(sendsBeforeWrite, 0, none)}, {"wipe", refuse(forbiddenEffect, 0, 0)}, {"put /demo/x", refuse(writeRefused, 0, 1)}, {"say secret.txt", refuse(netRefused, 0, 1)}, {"", refuse(blank, none, none)}} {
		q.Command = c.c
		q.Tickets = []ticket{{1, q.Context, "", c.c, q.Now + 9, 0}}
		s.ask(q, c.a)
	}
}

func sectionRuns(s *set) {
	q := demo()
	a, b := check{"/srv/demo/a", 0}, check{"/srv/demo/b", 0}
	ask := func(command string, w answer, l ...check) { q.Command = command; s.ask(q, w, l...) }
	e := func(words_ string, effect byte, options string, args ...string) entry {
		return entry{words(words_), effect, words(options), args}
	}
	set := func(l ...entry) { q.Server.Runs = l }
	yes, no := unasked(cREVERSIBLE, 0, 0), asks(cREVERSIBLE, 0)

	s.in("9.3 runs")
	set(e("put", 1, "", "/srv/demo/a"))
	ask("put /srv/demo/a", yes, a)
	ask("put /srv/demo/b", no, b)
	ask("say a|put /srv/demo/a", unasked(cREVERSIBLE, 1, 0), a)
	ask("say a;put /srv/demo/a;send", unasked(cREVERSIBLE, 1, 0), a)
	ask("put /srv/demo/a;mark", refuse(severalWrites, 1, none))
	ask("send;put /srv/demo/a", refuse(sendsBeforeWrite, 0, none))
	ask("say a", reads)
	// The first entry that covers, and the ticket before it.
	set(e("put", 1, "", "/x"), e("mark", 1, ""), e("put", 1, "", "/srv/demo/*"), e("put", 2, "", "**"))
	ask("put /srv/demo/a", unasked(cREVERSIBLE, 0, 2), a)
	ask("put /srv/demo/tree/a", unasked(cREVERSIBLE, 0, 3), check{"/srv/demo/tree/a", 0})
	q.Tickets = []ticket{{1, q.Context, "", "put /srv/demo/a", q.Now + 1, 0}}
	ask("put /srv/demo/a", approved(cREVERSIBLE, 0, 0), a)
	ask("put /srv/demo/b", unasked(cREVERSIBLE, 0, 2), b)
	q.Tickets[0].Used = 1
	ask("put /srv/demo/a", unasked(cREVERSIBLE, 0, 2), a)
	q.Tickets = nil
	full := make([]entry, 64)
	for i := range full {
		full[i] = e("put", 1, "", "/x")
	}
	set(full...)
	ask("put /srv/demo/a", no, a)
	full[63] = e("put", 1, "", "/srv/demo/a")
	ask("put /srv/demo/a", unasked(cREVERSIBLE, 0, 63), a)

	s.in("8.1 covers 1")
	for _, w := range []string{"pu", "PUT", "put x", "x put", "del", "puts"} {
		set(e(w, 2, "", "**"))
		ask("put /srv/demo/a", no, a)
	}
	for _, w := range []string{"gw", "gw set", "set go", "go", "gw set go x", "gw go set"} {
		set(e(w, 2, ""))
		ask("gw set go", no)
	}
	set(e("gw set go", 1, ""))
	ask("gw set go", yes)
	set(e("put", 1, "", "**"))
	ask("/usr/bin/put /srv/demo/a", yes, a)

	s.in("8.1 covers 2")
	set(e("drop", 1, ""))
	ask("drop", asks(cIRREVERSIBLE, 0))
	set(e("drop", 2, ""))
	ask("drop", unasked(cIRREVERSIBLE, 0, 0))
	set(e("show", 1, "-e -E"), e("show", 1, "-e"), e("show", 2, "-e -E"))
	ask("show -e", unasked(cREVERSIBLE, 0, 1))
	ask("show -eE", unasked(cIRREVERSIBLE, 0, 2))
	ask("show -E", asks(cIRREVERSIBLE, 0))

	s.in("8.1 covers 3")
	set(e("put", 1, "-a", "**"))
	ask("put -a /srv/demo/a", yes, a)
	ask("put /srv/demo/a -a", yes, a)
	ask("put /srv/demo/a", no, a)
	ask("put -av /srv/demo/a", no, a)
	ask("put -v /srv/demo/a", no, a)
	set(e("put", 1, "-v -a -v", "**"))
	ask("put -av /srv/demo/a", yes, a)
	ask("put -a /srv/demo/a -v", yes, a)
	ask("put -a /srv/demo/a", no, a)
	set(e("put", 1, "-a -A", "**"))
	ask("put -a /srv/demo/a", no, a)
	set(e("put", 1, "a", "**"))
	ask("put -a /srv/demo/a", no, a)
	set(e("gw set go", 1, "-g"), e("gw set go", 1, ""))
	ask("gw -g set go", no) // an option on an earlier node
	set(e("show", 1, "-e -b"))
	ask("show -ebbb -b", yes) // repeats don't count
	set(e("show", 1, "-e --rep", "1", "2"))
	ask("show -e --rep 1 --rep=2", yes)
	ask("show --rep 1 --rep=2 -e", yes)
	ask("show -e --rep 2 --rep=1", no)

	s.in("8.1 covers 4")
	set(e("put", 1, "", "/srv/demo/a", "/srv/demo/b"))
	ask("put /srv/demo/a /srv/demo/b", yes, a, b)
	ask("put /srv/demo/b /srv/demo/a", no, b, a)
	ask("put /srv/demo/a", no, a) // fewer values than globs
	ask("put /srv/demo/a /srv/demo/b /srv/demo/b", yes, a, b, b)
	ask("put /srv/demo/a /srv/demo/b /srv/demo/a", no, a, b, a)
	set(e("put", 1, ""))
	ask("put /srv/demo/a", no, a)
	set(e("mark", 1, ""))
	ask("mark", yes)
	ask("mark a", no)
	ask("mark ''", no) // an empty value is a value
	set(e("mark", 1, "", "*"))
	ask("mark", no)
	ask("mark ''", yes)
	ask("mark a", yes)
	ask("mark a/b", no)
	set(e("mark", 1, "", "-"))
	ask("mark -", yes)
	ask("mark a", no)
	// The values of options count in word order, together with the operands.
	set(e("put", 1, "-m", "x", "/srv/demo/a"))
	ask("put -m x /srv/demo/a", yes, a)
	ask("put -mx /srv/demo/a", yes, a)
	ask("put /srv/demo/a -m x", no, a)
	ask("put -m y /srv/demo/a", no, a)
	ask("put -m '' /srv/demo/a", no, a)
	set(e("put", 1, "-m", "/srv/demo/a", "x"))
	ask("put /srv/demo/a -m x", yes, a)
	set(e("put", 1, "-c", "/srv/demo/a"), e("put", 1, "-c", "x", "/srv/demo/a"))
	ask("put -c /srv/demo/a", yes, a) // an option without a value adds nothing
	ask("put -cx /srv/demo/a", unasked(cREVERSIBLE, 0, 1), a)
	folders := []check{{"/srv/demo/a", 1}, {"/srv/demo/b", 1}}
	set(e("copy", 2, "-t", "/srv/demo/a", "/srv/demo/b"))
	ask("copy -t /srv/demo/a /srv/demo/b", unasked(cIRREVERSIBLE, 0, 0), folders...)
	ask("copy /srv/demo/b -t /srv/demo/a", asks(cIRREVERSIBLE, 0), folders[1], folders[0])
	set(e("put", 1, "", "/srv/demo/*"))
	ask("put /srv/demo/a /srv/demo/b /srv/demo/a /srv/demo/b", yes, a, b, a, b)
	ask("put /srv/demo/a /srv/demo/b /srv/demo/a /srv/demo/tree/b", no, a, b, a, check{"/srv/demo/tree/b", 0})

	s.in("8.1 EXACT")
	exact := func(glob, value string, fits bool) {
		set(e("mark", 1, "", glob))
		w := no
		if fits {
			w = yes
		}
		ask("mark '"+value+"'", w)
	}
	for _, t := range []struct{ g, v string }{{"a", "a"}, {"*", "a"}, {"a*c", "abbc"}, {"**", "a/b"}, {"a/**/b", "a/x/y/b"}, {"?", "é"}, {"??", "\U0001f600"}, {"a?c", "a*c"}, {"K", "K"}, {"***", "a/b"}, {"[a]", "[a]"}, {`\*`, `\x`}, {"A*", "Ab"}, {"*@auto-*", "x@auto-1"}} {
		exact(t.g, t.v, true)
	}
	for _, t := range []struct{ g, v string }{{"a", "A"}, {"A", "a"}, {"a", "aa"}, {"a", ""}, {"*", "a/b"}, {"?", "/"}, {"?", ""}, {"?", "\U0001f600"}, {"K", "k"}, {"k", "K"}, {"é", "É"}, {"a\n", "a"}, {"a*", "Ab"}, {"[a]", "a"}, {"/a/**", "/a"}, {"a?", "a"}} {
		exact(t.g, t.v, false)
	}
	set(e("mark", 1, "", strings.Repeat("a", 255)+"*"))
	ask("mark "+strings.Repeat("a", 300), yes)
	ask("mark "+strings.Repeat("a", 254), no)
	long := make([]string, 32)
	for i := range long {
		long[i] = "b"
	}
	long[31] = "c"
	q.Table.Nodes = []node{leaf("x", 0, 512, 0, args(text)).eff(1)}
	set(e("x", 1, "", long...))
	ask("x "+repeated(31, "b", " ")+" c", yes)
	ask("x "+repeated(31, "b", " ")+" c c c", yes)
	ask("x "+repeated(31, "b", " ")+" c c b", no)
	ask("x "+repeated(32, "b", " "), no)
	ask("x "+repeated(31, "b", " "), no)
	set(e("x", 1, "", "b", "**"))
	ask("x b "+repeated(254, "c", " "), yes)
	set(e("x", 1, "", "b"))
	ask("x "+repeated(254, "b", " ")+" c", no)
}

// sectionFileControl is step 2 of the operation file.
func sectionFileControl(s *set) {
	s.in("9.5 file, control characters")
	q := demo()
	q.Op = opFile
	file := func(path string, a answer, canonical string) {
		q.Command = path
		s.add("", q.body(), fileBody(q.ID, a, canonical))
	}
	no := refuse(controlCharacter, none, none)
	bad := func(l ...string) {
		for _, p := range l {
			file(p, no, "")
		}
	}
	good := func(l ...string) {
		for _, p := range l {
			file(p, reads, p)
		}
	}
	// All 65 of them: alone, in front of the path, in it and behind it.
	for r := rune(0); r < 0xa0; r++ {
		if r >= 0x20 && r < 0x7f {
			continue
		}
		c := string(r)
		bad(c, c+"/data/x", "/"+c+"data/x", "/data/a"+c+"b", "/data/"+c+"/x", "/data/x"+c)
	}
	// Their neighbours, and signs that hold one of their bytes in UTF-8.
	good("/data/a b", "/data/a~", "/data/a\u00a0b", "/data/a\u00adb", "/data/a\u2028b", "/data/a\u2029b", "/data/a\u200eb", "/data/a\ufeffb", "/data/a\u00c0", "/data/\u0100", "/data/\u00df", "/data/\u0105", "/data/\u2085", "/data/\U0001f600", "/data/ ")
	// Before the words of the server, for text and for numbers.
	q.Server.Words = []string{"stop", "731"}
	bad("/data/stop\n", "\nstop", "/data/\x00stop", "/data/st\nop", "/data/731\x7f", "/data/a\u0085", "/data/\u00e9\n")
	file("/data/stop", refuse(serverWord, none, none), "")
	file("/data/\u00e9", refuse(serverWord, none, none), "")
	file("/data/st\u2028op", refuse(serverWord, none, none), "") // a byte above 0x7F and a number in the list
	q.Server.Words = nil
	// After the test for UTF-8, wherever the wrong bytes stand.
	utf8 := func(verdict byte, l ...string) {
		for _, p := range l {
			file(p, refuse(pathRefused, none, none, verdict), "")
		}
	}
	utf8(vUTF8, "/a\n\xff", "/\xffa\n", "/\xc2\n", "/a\x80", "/a\x85", "/a\x9f", "/\x00\xed\xa0\x80", "/demo/keys/\n\xff", "/a\n\xc2")
	utf8(vRELATIVE, "\n\xff", "\xff\n", "\x00/a\xff", "\x80", "\x85/a")
	// Before every verdict on the path.
	bad("a\n", "\n/a", "/a*\n", "/a[\x1b", "/..\n", "/../\n", "/a/../../\t", "/a\n/../b", "/a\n/..", "/a/./\r", "//\n")
	bad("/demo/keys/a\nb", "/demo/keys/\n", "/demo/keys/a\n", "/demo/keys/a\n\n", "/demo/keys/\na", "/demo/keys\n/a", "/demo/\nkeys/a", "/demo/keys/public.pem\n", "/a/.hidden/x\ny", "/a\nb/.hidden/x", "/a\n/secret.txt", "/a/private/x\ny", "/demo/closed/x\ny", "/DEMO/KEYS/a\u0085b")
	file("/demo/keys/a", refuse(pathRefused, none, none, vPROTECTED), "")
	q.Policy = lists(map[int][]string{pALLOW: {"/data/*", "/data/a\nb"}, pSAFE: {"/data/x"}})
	bad("/data/a\nb", "/data/x\n", "/other\n")
	good("/data/x")
	q.Policy = policy{}
	bad("/data/a\nb", "\t", "\n\n")
	file("", refuse(pathRefused, none, none, vRELATIVE), "") // nothing is no control character
	// The last byte of the longest path. One more byte is a limit, whatever it holds.
	long := "/" + strings.Repeat("d", 4094)
	good(long + "d")
	bad(long+"\n", long[1:]+"\u009f", "\x01"+long)
	q.Command = long + "d\n"
	s.status("", q, stLimit)
	// The other operations have their own code for it.
	q = demo()
	for _, p := range []string{"/srv/demo/a\n", "/srv/demo/\u0085", "\x00"} {
		s.upload(q, p, refuse(uploadRefused, none, none))
		o := q
		o.Op, o.Command, o.Directory = opParent, p, "/srv/demo"
		s.add("", o.body(), answerBody(o.ID, refuse(parentRefused, none, none), nil, false))
	}
}

func sectionOthers(s *set) {
	id := [32]byte{31: 1}
	s.in("9.5 file")
	file := func(q question, path string, a answer, canonical string) {
		q.Op, q.ID, q.Command = opFile, id, path
		s.add("", q.body(), fileBody(id, a, canonical))
	}
	no := func(v byte) answer { return refuse(pathRefused, none, none, v) }
	denied := refuse(serverWord, none, none)
	q := demo()
	file(q, "/demo/a/../b", reads, "/demo/b")
	file(q, "/demo/keys/a", no(vPROTECTED), "")
	q.Server.Words = []string{"stop", "731"}
	file(q, "/demo/STOP/x", denied, "")
	file(q, "stop", denied, "") // before the verdict
	file(q, "/demo/keys/stop", denied, "")
	file(q, "/stop/../x", denied, "") // the path as it was asked for
	file(q, "/x/0731", denied, "")
	file(q, "/x/é", denied, "")
	file(q, "/x/7310", reads, "/x/7310")
	file(q, "stop\xff", no(vRELATIVE), "") // no UTF-8 comes first
	file(q, "/stop\xff", no(vUTF8), "")
	file(q, "", no(vRELATIVE), "")
	file(q, "/x*", no(vWILDCARD), "")
	file(q, "/sto/p", reads, "/sto/p")

	sectionFileControl(s)

	s.in("9.5 upload")
	q = demo()
	q.Directory = "12 bytes, sha256 0123"
	ask := answer{dAPPROVAL, cIRREVERSIBLE, 0, 0, none, none, none}
	with := func(ticket int) answer { a := ask; a.Decision, a.Ticket = dALLOW, uint16(ticket); return a }
	free := func(i byte) answer { a := ask; a.Decision, a.Code, a.Detail = dALLOW, runsUnasked, i; return a }
	up := func(path string, a answer) { s.upload(q, path, a) }
	refused := refuse(uploadRefused, none, none)
	up("/data/x", ask)
	up("/srv/demo/a", ask)
	good := ticket{2, q.Context, q.Directory, "/data/x", q.Now + 1, 0}
	other := func(f func(*ticket)) ticket { n := good; f(&n); return n }
	wrong := []ticket{other(func(t *ticket) { t.Kind = 1 }), other(func(t *ticket) { t.Used = 1 }), other(func(t *ticket) { t.Expires = q.Now }), other(func(t *ticket) { t.Context = "x" }), other(func(t *ticket) { t.Directory = "" }), other(func(t *ticket) { t.Directory += "4" }), other(func(t *ticket) { t.Text = "/data/y" }), other(func(t *ticket) { t.Text = "/data/x/" }), other(func(t *ticket) { t.Directory, t.Text = t.Text, t.Directory })}
	for _, w := range wrong {
		q.Tickets = []ticket{w}
		up("/data/x", ask)
		q.Tickets = []ticket{w, good, good}
		up("/data/x", with(1))
	}
	q.Tickets = plus(wrong, good)
	up("/data/x", with(len(wrong)))
	// A ticket for a path that is refused changes nothing.
	q.Tickets = []ticket{other(func(t *ticket) { t.Text = "/demo/keys/a" }), other(func(t *ticket) { t.Text = "/srv/demo/bin/a" }), other(func(t *ticket) { t.Text = "/data/stop" })}
	up("/demo/keys/a", refused)
	up("/srv/demo/bin/a", refused)
	up("/data/stop", with(2))
	q.Server.Words = []string{"731", "stop"}
	up("/data/stop", denied)
	up("/srv/demo/bin/stop", refused) // UP comes first
	up("/data/node731", denied)
	up("/data/7310", ask)
	// Without asking: only where a write may go, and only for a pattern that fits.
	q.Server.Words, q.Tickets = nil, nil
	q.Server.Uploads = []string{"/x", "/srv/demo/*.txt", "/srv/**", "/data/**"}
	up("/srv/demo/a.txt", free(1))
	up("/srv/demo/a", free(2))
	up("/srv/demo/tree/a.txt", free(2))
	up("/SRV/demo/a", ask)
	up("/data/x", ask)           // fits a pattern, but isn't below a root
	up("/srv/other/x", ask)      // writable, but no root
	up("/srv/more/x", ask)       // a root, but not writable
	up("/srv/demo/fixed/x", ask) // noWrite
	up("/srv/demo/bin/x", refused)
	q.Tickets = []ticket{other(func(t *ticket) { t.Text = "/srv/demo/a" })}
	up("/srv/demo/a", with(0)) // the ticket is used up first
	up("/srv/demo/b", free(2))
	q.Server.Words = []string{"stop"}
	up("/srv/demo/stop", denied)
	q.Server.Words, q.Tickets = nil, nil
	q.Server.Uploads = []string{"/SRV/demo/a", "/srv/demo/a?"}
	up("/srv/demo/a", ask) // the case counts in this list
	up("/srv/demo/ab", free(1))
	q.Server.Uploads = []string{"/srv/demo/a"}
	up("/srv/demo/a", free(0))
	up("/srv/demo/b", ask)
	l := make([]string, 256)
	for i := range l {
		l[i] = "/no"
	}
	q.Server.Uploads = l
	up("/srv/demo/a", ask)
	q.Server.Uploads = append(l[:255:255], "/srv/demo/a")
	up("/srv/demo/a", free(255))
	q.Server.Runs = []entry{{[]string{"put"}, 2, nil, []string{"**"}}}
	up("/srv/demo/b", ask) // runs is for commands only

	s.in("9.5 parent")
	q = demo()
	parent := func(file, folder string, a answer) {
		q.Op, q.Command, q.Directory = opParent, file, folder
		s.add("", q.body(), answerBody(q.ID, a, nil, false))
	}
	wrongFolder := refuse(parentRefused, none, none)
	parent("/srv/demo/a", "/srv/demo", reads)
	parent("/srv/demo/a/b/c", "/srv/demo/a/b", reads)
	for _, f := range []string{"", "/", "/srv/demo/", "/srv", "/srv/demo/a", "/srv/dem", "/SRV/demo", "srv/demo", "/srv/demo/.", "/srv//demo", "/srv/demo2", "/srv/other", "\xff"} {
		parent("/srv/demo/a", f, wrongFolder)
	}
	for _, f := range [][2]string{{"/data/x", "/data"}, {"/srv/demo/fixed/a", "/srv/demo/fixed"}, {"/srv/demo/bin/a", "/srv/demo/bin"}, {"/srv/demo", "/srv"}, {"/srv/demo/a/", "/srv/demo/a"}, {"/srv/demo/a/../b", "/srv/demo/a/.."}, {"/srv/more/a", "/srv/more"}, {"/srv/other/a", "/srv/other"}, {"", ""}, {"a", ""}, {"/a", ""}, {"/srv/demo/x.pem", "/srv/demo"}} {
		parent(f[0], f[1], wrongFolder)
	}
	q.Server.Words = []string{"stop"}
	parent("/srv/demo/stop", "/srv/demo", denied)
	parent("/srv/demo/stop", "/srv", denied)            // before the folder is compared
	parent("/srv/demo/fixed/stop", "/srv", wrongFolder) // but after APP
	parent("/srv/demo/a", "/stop", wrongFolder)
	parent("/srv/demo/a", "/srv/demo", reads)
}
