//go:build linux

package main

import "strings"

// Questions for section 8 of the specification: the limits of the server.

func sectionServer(s *set) {
	s.q = demo()
	s.in("8.1 BAD_SERVER")
	// Every operation that gets a server checks it.
	try := func(isBad bool, change func(*server)) {
		for _, q := range fourQuestions() {
			change(&q.Server)
			if isBad {
				s.status("", q, stServer)
			} else {
				s.add("", q.body(), fine(q))
			}
		}
	}
	str := func(isBad bool, l ...string) {
		for _, v := range l {
			try(isBad, func(x *server) { x.Words = []string{"zz", v} })
			try(isBad, func(x *server) { x.Units = []string{"zz", v} })
		}
	}
	str(true, "", "\xff", "a\x80")
	str(false, "ééé", "zz", "\x01\x02", "q q")
	for _, v := range []string{"", "/", "a", "a/b", "/a/", "//a", "/a//b", "/a/.", "/a/../b", "/..", "/.", "\xff"} {
		try(true, func(x *server) { x.Roots = []string{"/data", v} })
	}
	for _, v := range []string{"/a", "/a/b", "/...", "/a b", "/é", "/a*", "/\xff"} {
		try(false, func(x *server) { x.Roots = []string{"/data", v} })
	}
	for only := byte(0); only < 2; only++ {
		try(only == 0, func(x *server) { x.Only, x.Writes = only, [][]string{{"a"}} })
		try(true, func(x *server) { x.Only, x.Writes = only, [][]string{{"a"}, {}} })
		try(true, func(x *server) { x.Only, x.Writes = only, [][]string{{"a"}, {"b", "c", "d", ""}} })
		try(false, func(x *server) { x.Only, x.Writes = only, nil })
	}
	try(false, func(x *server) { x.Only, x.Writes = 1, [][]string{{"a", "b", "c", "\xff"}, {"a"}, {"a"}} })
	good := entry{[]string{"a", "b"}, 1, []string{"-o", "x"}, []string{"*", "a"}}
	run := func(isBad bool, change func(*entry)) {
		try(isBad, func(x *server) {
			r := good
			change(&r)
			x.Runs = []entry{good, r}
		})
	}
	run(false, func(r *entry) {})
	run(false, func(r *entry) { r.Effect = 2 })
	run(false, func(r *entry) { r.Options, r.Args = nil, nil })
	run(false, func(r *entry) { r.Words = words("a b c d") })
	for _, e := range []byte{0, 3, 4, 255} {
		run(true, func(r *entry) { r.Effect = e })
	}
	run(true, func(r *entry) { r.Words = nil })
	for _, v := range []string{"", "\xff"} {
		run(true, func(r *entry) { r.Words = []string{"a", v} })
		run(true, func(r *entry) { r.Options = []string{"-a", v} })
		run(true, func(r *entry) { r.Args = []string{"a", v} })
		try(true, func(x *server) { x.Uploads = []string{"/a", v} })
	}
	try(false, func(x *server) { x.Uploads = []string{"a", "**", "é"} })

	sectionDenied(s)
	sectionDirectory(s)
	sectionPathArguments(s)
	sectionWrites(s)
}

// fourQuestions are one plain question for each operation with a server.
// The checks on the inputs have to be the same in all of them.
func fourQuestions() []question {
	id := [32]byte{4, 5, 6}
	return []question{
		{Op: opDecide, ID: id, Command: "say a", Table: table{Nodes: []node{leaf("say", 0, 9, 0, args(text))}}},
		{Op: opFile, ID: id, Command: "/data/x"},
		{Op: opUpload, ID: id, Command: "/data/x", Directory: "size 1"},
		{Op: opParent, ID: id, Command: "/data/x", Directory: "/data"},
	}
}

// fine is the answer to one of the four questions when nothing is wrong with the inputs.
func fine(q question) []byte {
	switch q.Op {
	case opDecide:
		return answerBody(q.ID, reads, nil, true)
	case opFile:
		return fileBody(q.ID, reads, q.Command)
	case opUpload:
		return answerBody(q.ID, answer{dAPPROVAL, cIRREVERSIBLE, 0, 0, none, none, none}, nil, false)
	}
	return answerBody(q.ID, refuse(parentRefused, none, none), nil, false) // /data/x is below no root
}

func sectionDenied(s *set) {
	s.in("8.1 DENIED")
	q := demo()
	try := func(deny []string, denied bool, l ...string) {
		q.Server.Words = deny
		for _, w := range l {
			q.Command = "say b '" + w + "'"
			if denied {
				s.ask(q, refuse(serverWord, 0, 2))
			} else {
				s.ask(q, reads)
			}
		}
	}
	// Numbers.
	try([]string{"731"}, true, "731", "0731", "00000731", "a731b", "x-731", "731.", "1 731", "7310 731", "731 7310", "10.731.0.1", "/a/731/b", "node731", "731x5", "5x731", "1.731")
	try([]string{"731"}, false, "7310", "1731", "73 1", "732", "71", "7031", "73a1", "", "a", "0", "73100", "10731")
	try([]string{"731"}, true, "é", "a b", "٧٣١", "\U0001d7cf")
	try([]string{"00731"}, true, "731", "0731", "a731")
	try([]string{"00731"}, false, "7310", "00")
	try([]string{"0"}, true, "0", "000", "a0b", "5 0", "x00")
	try([]string{"0"}, false, "10", "5", "", "a", "01")
	try([]string{"000"}, true, "0", "00")
	try([]string{"000"}, false, "1000", "a")
	try([]string{"7", "731"}, true, "731", "7", "07", "x7y")
	try([]string{"18446744073709551617"}, true, "18446744073709551617", "018446744073709551617")
	try([]string{"18446744073709551617"}, false, "1", "18446744073709551616", "18446744073709551618")
	try([]string{strings.Repeat("9", 256)}, true, strings.Repeat("0", 300)+strings.Repeat("9", 256))
	try([]string{strings.Repeat("9", 256)}, false, strings.Repeat("9", 257), strings.Repeat("9", 255))
	// Everything else.
	try([]string{"Beta"}, true, "beta", "BETA", "xbetay", "be beta", "/a/Beta.d")
	try([]string{"Beta"}, false, "bet", "be ta", "eta", "é", "béta")
	try([]string{"b7"}, true, "ab75", "B7")
	try([]string{"b7"}, false, "b07", "7", "é")
	try([]string{"Ék"}, true, "xéky", "éK", "ÉK")
	try([]string{"Ék"}, false, "ek", "èk")
	try([]string{"١"}, true, "a١") // no ASCII digit, so it is compared as text
	try([]string{"١"}, false, "1", "٢")
	try([]string{"a*b", " "}, true, "a*b", "a b", " ")
	try([]string{"a*b"}, false, "axb", "ab")
	try([]string{"\U0001f600"}, true, "x\U0001f600y")
	try([]string{"\U0001f600"}, false, "\U0001f601", "\U0001fa00")
	try([]string{"İ"}, true, "İ")
	try([]string{"İ"}, false, "i", "I", "ı")
	many := make([]string, 256)
	for i := range many {
		many[i] = "none"
	}
	many[255] = "last"
	try(many, true, "xlastx")
	many = append([]string(nil), many...)
	many[255] = "77"
	try(many, true, "x77x")
	try([]string{strings.Repeat("a", 256)}, true, "x"+strings.Repeat("A", 256))
	try([]string{strings.Repeat("a", 256)}, false, strings.Repeat("a", 255))
	// Which word, word 0 included, and before every other reason of a stage.
	q.Server.Words = []string{"stop"}
	for _, t := range []struct {
		c string
		a answer
	}{
		{"stop", refuse(serverWord, 0, 0)}, {"/x/stop", refuse(serverWord, 0, 0)}, {"nope stop", refuse(serverWord, 0, 1)}, {"nope", refuse(unknownVerb, 0, 0)},
		{"say a stop b stop", refuse(serverWord, 0, 2)}, {"say secret.txt stop", refuse(serverWord, 0, 2)}, {"say " + strings.Repeat("=", 65) + " stop", refuse(serverWord, 0, 2)},
		{"say a|say stop", refuse(serverWord, 1, 1)}, {"say a;stop", refuse(serverWord, 1, 0)}, {"say " + repeated(254, "a", " ") + " stop", refuse(serverWord, 0, 255)},
		{"say ` stop", refuse(splitError, none, none, 8)}, {"show --all --all stop", refuse(serverWord, 0, 3)}, {"show --num=stop", refuse(serverWord, 0, 1)}, {"say st op", reads}, {"say st'o'p", refuse(serverWord, 0, 1)},
		{"say a 2>/dev/null b", reads},
	} {
		q.Command = t.c
		s.ask(q, t.a)
	}
	q.Server.Words = []string{"2"} // the number of a stream is no word
	q.Command = "say a 2>/dev/null b"
	s.ask(q, reads)
	q.Command = "say a 2 >/dev/null b"
	s.ask(q, refuse(serverWord, 0, 2))
}

func sectionDirectory(s *set) {
	s.in("8.2")
	q := demo()
	q.Command = "say" // without a word the net has nothing to judge
	try := func(a answer, l ...string) {
		for _, d := range l {
			q.Directory = d
			s.ask(q, a)
		}
	}
	bad := refuse(badDirectory, none, none)
	try(reads, "/", "/a", "/a/b", "/a-b_c.d,e:f=g@h%i+j^k", "/...", "/a/..b", "/é", "/a b", "/\U0001f600", "/demo", "/demo/keys", "/"+strings.Repeat("a", 1023))
	try(bad, "a", "a/b", "./a", " ", "/a/", "//", "//a", "/a//b", "/a/.", "/a/..", "/a/../b", "/..", "/.", "/./a", "/\xff", "/a\x80", "/\xed\xa0\x80", "\xff", "~", "~/a")
	for _, c := range " ;&|$`\"'<>(){}[]*?~\\!#" {
		try(bad, "/a"+string(c)+"b", "/"+string(c), "/a/"+string(c))
	}
	for r := rune(0); r < 0xa0; r++ {
		if r < 0x20 || r >= 0x7f {
			try(bad, "/a"+string(r)+"b")
		}
	}
	for _, c := range letters + digits + "%+,-.:=@^_" {
		try(reads, "/a"+string(c)+"b")
	}
	secret := refuse(directoryRefused, none, none)
	try(secret, "/demo/keys/a", "/a/.hidden/b", "/x.pem", "/a/private/b", "/demo/closed/x", "/DEMO/KEYS/A", "/a/secret.txt")
	try(reads, "/demo/closed", "/a/private", "/a/private/open/b", "/demo/closed/open", "/a/.hidden", "/demo/keys/public.pem")
	// A word of the server comes before the lists, a bad folder before both.
	q.Server.Words = []string{"731", "beta"}
	denied := refuse(serverWord, none, none)
	try(denied, "/node731", "/a/beta", "/demo/keys/beta", "/a/0731", "/é")
	try(bad, "/beta/", "beta", "/be ta/beta")
	try(reads, "/be/ta", "/7310")
	try(secret, "/demo/keys/a")
	// The folder comes before the text.
	for _, c := range []string{"", "say `", "say \xff", "nope", "say beta"} {
		q.Command = c
		try(bad, "/a/")
		try(denied, "/beta")
		try(secret, "/demo/keys/a")
	}
	// The allowlist doesn't count for the folder itself.
	q = demo()
	q.Command = "say"
	q.Policy = lists(map[int][]string{pALLOW: {"/data/**"}, pDENY: {"/data/x"}, pGLOBALDENY: {"/gone"}})
	try(reads, "/other", "/data", "/data/y")
	try(secret, "/data/x", "/gone")
}

func sectionPathArguments(s *set) {
	s.in("8.3")
	s.q = demo()
	at := func(code byte, word int, detail ...byte) answer { return refuse(code, 0, word, detail...) }
	// Without a folder and without an allowlist a relative name is left to the net.
	s.all(reads, "show a", "show a/b", "show ../..", "show 'a*'", "show -- -x", "show -fa", "show /demo/x", "show /demo/x/../y")
	all := s.q
	allow := s.q
	allow.Policy[pALLOW] = []string{"/demo/**"}
	ask := func(q question, l map[string]answer) {
		for _, c := range sorted(l) {
			q.Command = c
			s.ask(q, l[c])
		}
	}
	ask(allow, map[string]answer{
		"show /demo/x": reads, "show a": at(pathRelative, 1), "show -f a": at(pathRelative, 2), "show -fa": at(pathRelative, 1), "show -a /demo/x a": at(pathRelative, 3), "show -": reads, "show -f -": reads,
		"show": reads, "say a": reads, "show ./a": at(pathRelative, 1), "show -a - b": at(pathRelative, 3), "say a|show b": refuse(pathRelative, 1, 1), "ktext a": reads,
	})
	// In a folder the name is judged as a path. The candidates of a word end at its
	// eighth byte, or start at its first "/", so the names behind this one are only seen here.
	in := s.q
	in.Directory = "/demo"
	behind := "show -bbbbbbbbbf"
	ask(in, map[string]answer{
		"show a": reads, "show a/../b": reads, "show 'a*'": at(pathRefused, 1, vWILDCARD), "show '[a'": at(pathRefused, 1, vWILDCARD), "show -f 'a?'": at(pathRefused, 2, vWILDCARD), "show ..": reads, "show ../..": at(pathRefused, 1, vESCAPES), "show x ../../a": at(pathRefused, 2, vESCAPES),
		"show -- -a": reads, "show -": reads, "show -a - 'a*'": at(pathRefused, 3, vWILDCARD), "show /demo/x": reads,
		behind + "keys/a": at(pathRefused, 1, vPROTECTED), behind + "keys": reads, behind + "../demo/keys/a": refuse(netRefused, 0, 1), behind + "closed/a": at(pathRefused, 1, vDENYLIST), behind + "closed/open": reads, behind + "private/y": at(pathRefused, 1, vDENYLIST), behind + "x/private/y": refuse(netRefused, 0, 1),
		"show -bbbbbf keys/a": refuse(netRefused, 0, 2),
	})
	in.Policy[pALLOW] = []string{"/demo/**", "/data/x"}
	ask(in, map[string]answer{
		"show a": reads, "show ../a": at(pathRefused, 1, vNOTALLOWED), "show ../data/x": reads, "show ../data/y": at(pathRefused, 1, vNOTALLOWED), "show closed/open": at(pathRefused, 1, vRULE), "show x closed/open": at(pathRefused, 2, vRULE), "show x/private/open/y": reads, behind + "keys/a": refuse(netRefused, 0, 1), // the net sees "/a", which isn't in allow
		"show .": at(pathRefused, 1, vNOTALLOWED), "ktext ../a": reads,
	})
	in.Policy[pALLOW] = nil
	in.Directory = "/"
	ask(in, map[string]answer{"show a": reads, "show ..": at(pathRefused, 1, vESCAPES), "show 'a]'": at(pathRefused, 1, vWILDCARD)})

	s.in("8.3 walks")
	refused := func(w int) answer { return at(walkRefused, w) }
	ask(all, map[string]answer{
		"tree /demo/log": reads, "tree /demo/log/": reads, "tree /demo//log": reads, "tree /demo/./log": reads, "tree /demo/log/a/b": reads, "tree /DEMO/LOG": reads, "tree /demo/log/..a": reads, "tree /demo/log/a..": reads, "tree /demo/log/...": reads,
		"tree /demo": refused(1), "tree /": refused(1), "tree /demo/logs": refused(1), "tree log": refused(1), "tree demo/log": refused(1), "tree ./demo/log": refused(1), "tree /demo/log/..": refused(1), "tree /demo/log/../log": refused(1), "tree /demo/x/../log": refused(1), "tree /demo/log/../log/a": refused(1), "tree /demo/log/a/..": refused(1), "tree /demo/log/a/../": refused(1), "tree /demo/log/a/../b": refused(1), "walk -r -d /demo/log/a/..": refused(3), "tree /demo/log/a/..b": reads, "tree /demo/log/a/b..": reads,
		"tree /demo/log /demo/x": refused(2), "tree /demo/log /demo/log/a x": refused(3), "tree /srv/demo/tree/a": refused(1), "tree .": refused(1),
		"walk -r -d /demo/x": refused(3), "walk -r -d/demo/x": refused(2), "walk -d /demo/x": reads, "walk -d /demo/x -r /demo/log": refused(2), "walk -r - /demo/x": refused(3), "walk -r - /demo/log": reads, "walk -r -p /demo/x /demo/log": reads,
		"say a|walk -r /demo/x": refuse(walkRefused, 1, 2), "tgrp go /demo/x": refused(2), "walk x": reads, "say a|walk -r x": refuse(walkRefused, 1, 2),
	})
	in = s.q
	in.Directory = "/demo"
	ask(in, map[string]answer{"tree log": refused(1), "tree ./log": refused(1), "tree /demo/log": reads, "tree ''": at(badArgument, 1), "tree 'a*'": at(pathRefused, 1, vWILDCARD), "walk log": reads})
	// Only the one list counts, also when the policy allows more.
	allow.Policy[pALLOW] = []string{"/demo/x/**", "/demo/log"}
	ask(allow, map[string]answer{"tree /demo/log": reads, "tree /demo/x/a": refused(1), "tree a": at(pathRelative, 1)})
	nowhere := s.q
	nowhere.Policy[pWALK] = nil
	ask(nowhere, map[string]answer{"tree /demo/log": refused(1), "walk /demo/log": reads, "say a|walk -r": reads})
	// A target that is written needs writeWalk, and the other checks of a write.
	tree := s.q
	ask(tree, map[string]answer{"rtree /demo/log/a": refused(1), "rtree /srv/demo/a": refused(1), "rtree /srv/demo/tree/a /srv/demo/b": refused(2), "rtree /srv/demo/tree/a/../b": refused(1), "rtree /srv/demo/tree/a/b/..": refused(1)})
	tree.Command = "rtree /srv/demo/tree/a /srv/demo/tree/b"
	s.ask(tree, asks(cIRREVERSIBLE, 0), check{"/srv/demo/tree/a", 0}, check{"/srv/demo/tree/b", 0})
	tree.Policy[pWRITEWALK] = []string{"/srv/demo/tree/**", "/demo/log/**"}
	ask(tree, map[string]answer{"rtree /demo/log/a": at(writeRefused, 1), "tree /srv/demo/tree/a": refused(1), "rtree /srv/demo/tree/a/": at(writeRefused, 1)})

	s.in("8.3 writes")
	ask(all, map[string]answer{
		"put a": at(writeRefused, 1), "put /srv/demo/a b": at(writeRefused, 2), "put -a /srv/demo/a /demo/x": at(writeRefused, 3), "put ./a": at(writeRefused, 1), "copy /demo/x /srv/demo/a": at(writeRefused, 1), "copy /srv/demo/a /demo/x": at(writeRefused, 2), "put '/srv/demo/a b'": at(writeRefused, 1),
		"put /srv/demo/a /srv/demo/b /srv/demo/c /demo/x": at(writeRefused, 4), "copy -t /demo/x /srv/demo/a": at(writeRefused, 2), "put -": at(badArgument, 1),
	})
	in = s.q
	in.Directory = "/srv/demo"
	ask(in, map[string]answer{"put a": at(writeRefused, 1), "put 'a*'": at(pathRefused, 1, vWILDCARD), "put ../../..": at(pathRefused, 1, vESCAPES)})
	allow.Policy[pALLOW] = []string{"/srv/demo/x"}
	ask(allow, map[string]answer{"put a": at(pathRelative, 1), "put /srv/demo/a": refuse(netRefused, 0, 1)})
	// The first argument with a problem, in word order, whatever it is.
	in = s.q
	in.Directory = "/demo"
	ask(in, map[string]answer{"copy a 'b*'": at(writeRefused, 1), "copy 'b*' a": at(pathRefused, 1, vWILDCARD), "tree x 'b*'": refused(1), "tree 'b*' x": at(pathRefused, 1, vWILDCARD)})
}

func sectionWrites(s *set) {
	s.in("8.4")
	q := demo()
	a, b := check{"/srv/demo/a", 0}, check{"/srv/demo/b", 0}
	ask := func(command string, w answer, l ...check) { q.Command = command; s.ask(q, w, l...) }
	yes, always := asks(cREVERSIBLE, 0), asks(cIRREVERSIBLE, 0)
	ask("put /srv/demo/a", yes, a)
	ask("put /srv/demo/a /srv/demo/b /srv/demo/a", yes, a, b, a)
	ask("put -a -m x /srv/demo/b -c", yes, b)
	ask("del /srv/demo/a", always, a)
	ask("copy /srv/demo/a /srv/demo/b", always, a, check{"/srv/demo/b", 1})
	ask("copy /srv/demo/b -t /srv/demo/a", always, check{"/srv/demo/b", 1}, check{"/srv/demo/a", 1}) // -t fills the first slot
	ask("copy -t/srv/demo/a /srv/demo/b", always, check{"/srv/demo/a", 1}, check{"/srv/demo/b", 1})
	ask("say a|put /srv/demo/a", asks(cREVERSIBLE, 1), a)
	ask("say a;say b|put /srv/demo/a", asks(cREVERSIBLE, 2), a)
	ask("mark", yes)

	notListed := func(stage int) answer { return refuse(writeNotListed, stage, none) }
	only := func(l ...[]string) { q.Server.Only, q.Server.Writes = 1, l }
	only()
	ask("put /srv/demo/a", notListed(0))
	ask("mark", notListed(0))
	ask("say a", reads)
	ask("show -e", notListed(0))
	ask("say a|mark", notListed(1))
	only([]string{"put"})
	ask("put /srv/demo/a", yes, a)
	ask("del /srv/demo/a", notListed(0))
	ask("show -e", notListed(0))
	only([]string{"other"}, []string{"gw", "set"})
	ask("gw set go", yes)
	ask("gw set go a", yes)
	ask("put /srv/demo/a", notListed(0))
	only([]string{"gw"})
	ask("gw set go", yes)
	only([]string{"gw", "set", "go"})
	ask("gw set go", yes)
	only([]string{"gw", "set", "go", "a"})
	ask("gw set go a", notListed(0))
	only([]string{"gw", "go"}, []string{"set"}, []string{"g"}, []string{"GW"}, []string{"gw", "se"})
	ask("gw set go", notListed(0))
	var l [][]string
	for range 255 {
		l = append(l, []string{"no"})
	}
	only(plus(l, []string{"mark"})...)
	ask("mark", yes)
	only(plus(l, []string{"marks"})...)
	ask("mark", notListed(0))
	// The path of a write is judged before the list, and the list before the folder.
	ask("put /demo/x", refuse(writeRefused, 0, 1))
	q.Directory = "/demo"
	ask("say a|mark", notListed(1))
	q.Server.Only, q.Server.Writes = 0, nil
	inFolder := func(stage int) answer { return refuse(writeInDirectory, stage, none) }
	ask("mark", yes)
	ask("put /srv/demo/a", yes, a)
	ask("say a;mark", inFolder(1))
	ask("say a|mark", inFolder(1))
	ask("mark;say a", inFolder(0))
	ask("mark|say a", inFolder(0))
	ask("mark&&mark", inFolder(0))
	ask("say a;say b", reads)
	ask("say a|put /demo/x", refuse(writeRefused, 1, 1))
	q.Directory = ""
	ask("say a;mark", asks(cREVERSIBLE, 1))

	// The net judges a word before the table does, so checks only hold what passed it.
	many := q
	many.Table.Nodes = []node{leaf("x", 0, 512, 0, args(path(aWRITE))).eff(1)}
	many.Command = "x " + repeated(255, "/srv/demo/a", " ")
	var c []check
	for range 255 {
		c = append(c, a)
	}
	s.ask(many, yes, c...)
}
