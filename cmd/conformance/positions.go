//go:build linux

package main

import (
	"fmt"

	"strings"
)

// Questions in which the last entry that a limit allows, or the last byte of the
// longest string, decides the answer. Accepting a full list isn't enough, it has to be used.

func sectionLast(s *set) {
	a := strings.Repeat
	s.in("11.4 last entry: table")
	q := demo()
	ask := func(q question, command string, w answer, l ...check) { q.Command = command; s.ask(q, w, l...) }
	at := func(code byte, word int, detail ...byte) answer { return refuse(code, 0, word, detail...) }
	rows := func(last ...node) question {
		n := q
		n.Table.Nodes = nil
		for i := range 1024 - len(last) {
			n.Table.Nodes = append(n.Table.Nodes, leaf(fmt.Sprintf("n%d", i), 0, 0, 0, nil))
		}
		n.Table.Nodes = append(n.Table.Nodes, last...)
		return n
	}
	n := rows(leaf("last", 0, 1, 0, args(text)))
	ask(n, "last a", reads)
	ask(n, "n1022", reads)
	ask(n, "n1023", at(unknownVerb, 0))
	n = rows(group("last", 0), leaf("last a", 0, 0, 0, nil), group("last b", 0), group("last b c", 0), leaf("last b c d", 0, 0, 0, nil).eff(2))
	ask(n, "last a", reads)
	ask(n, "last b c d", asks(cIRREVERSIBLE, 0))
	n = rows(leaf("last b c d", 0, 0, 0, nil), leaf("last b c", 0, 0, 0, nil), group("last b", 0), leaf("last a", 0, 0, 0, nil), group("last", 0)) // in any order
	ask(n, "last a", reads)
	ask(n, "last b c", reads)
	ask(n, "last b c d", at(tooManyOperands, 3))

	var many []option
	for i := range 255 {
		many = append(many, option{Name: fmt.Sprintf("--o%d", i)})
	}
	row := func(n node) question { x := q; x.Table.Nodes = []node{n}; return x }
	for _, o := range []option{fl("--last", 0).eff(1), fl("-l", 0).eff(1)} {
		n = row(leaf("x", 0, 0, 0, nil, plus(many, o)...))
		ask(n, "x "+o.Name, asks(cREVERSIBLE, 0))
		ask(n, "x --o0 --o254", reads)
		ask(n, "x "+o.Name+" "+o.Name, at(repeatedOption, 2))
	}
	n = row(leaf("x", 0, 0, 0, nil, plus([]option{fl("-a", 0).need("--o254")}, many...)...))
	ask(n, "x -a", at(needsOption, none))
	ask(n, "x --o254 -a", reads)
	ask(n, "x -a --o253", at(needsOption, none))

	for _, t := range []struct {
		kind             func(...string) arg
		last, hit, other string
	}{{word, "last", "last", "lasu"}, {host, "last@", "last@demo", "lasu@demo"}, {url, "last", "last://demo", "lasu://demo"}} {
		list := t.kind(plus(fill(127, "no"), t.last)...)
		n = row(leaf("x", 1, 1, 0, args(list), opt("-o", mEITHER, list)))
		ask(n, "x "+t.hit, reads)
		ask(n, "x -o "+t.hit+" "+t.hit, reads)
		ask(n, "x "+t.other, at(badArgument, 1))
	}
	n = row(leaf("x", 0, 0, 0, nil, fl("-j", 0), opt("-o", mEITHER, text).need("-j", plus(fill(127, "no"), "last")...)))
	ask(n, "x -olast", reads)
	ask(n, "x -olasu", at(needsOption, none))
	n = row(leaf("x", 0, 4, 0, args(word("a"), word("b"), word("c"), path(aWRITE|aFOLDER))).eff(1))
	ask(n, "x a b c /srv/demo/a", asks(cREVERSIBLE, 0), check{"/srv/demo/a", 1})
	ask(n, "x a b c /demo/x", at(writeRefused, 4))
	n = q
	n.Table.VerbDirs = plus(fill(7, "/a"), "/"+a("b", 255))
	ask(n, "/"+a("b", 255)+"/say a", reads)
	ask(n, "/"+a("b", 254)+"/say a", at(verbDirectory, 0))
	ask(n, "/"+a("b", 256)+"/say a", at(verbDirectory, 0))

	s.in("11.4 last byte: table")
	long := a("n", 63)
	n = row(leaf(long+"a", 0, 0, 0, nil))
	ask(n, long+"a", reads)
	ask(n, long+"b", at(unknownVerb, 0))
	ask(n, long, at(unknownVerb, 0))
	name := "--" + a("n", 61)
	n = row(leaf("x", 0, 0, 0, nil, fl(name+"a", 0), fl(name+"b", 0).eff(1), fl("-c", 0).need(name+"a")))
	ask(n, "x "+name+"a", reads)
	ask(n, "x "+name+"b", asks(cREVERSIBLE, 0))
	ask(n, "x "+name+"c", at(unknownOption, 1))
	ask(n, "x -c "+name+"a", reads)
	ask(n, "x -c "+name+"b", at(needsOption, none))
	n = row(leaf("x", 1, 2, 0, args(word(long+"a", long+"b"), pattern(part{Repeat: rONCE, Words: []string{long + "a"}}))))
	ask(n, "x "+long+"b", reads)
	ask(n, "x "+long+"c", at(badArgument, 1))
	ask(n, "x "+long+"a "+long+"a", reads)
	ask(n, "x "+long+"a "+long+"b", at(badArgument, 2))

	s.in("11.4 last entry: policy")
	lead := func(l int, last string) question {
		n := q
		n.Policy[l] = plus(fill(1023, "/no"), last)
		return n
	}
	// Each list with the entry that counts in the last place, and with a neighbour of it.
	for _, t := range []struct {
		list       int
		hit, miss  string
		command    string
		with, less answer
		c          []check
	}{
		{pPROTECTED, "/t/a", "/t/b", "show /t/a", at(netRefused, 1), reads, nil},
		{pGLOBALDENY, "/t/*", "/t", "show /t/a", at(netRefused, 1), reads, nil},
		{pDENY, "/T/a", "/t/a/*", "show /t/a", at(netRefused, 1), reads, nil},
		{pOVERRIDE, "/demo/closed/a", "/demo/closed/b", "show /demo/closed/a", reads, at(netRefused, 1), nil},
		{pALLOW, "/t/**", "/u/**", "show /t/a", reads, at(netRefused, 1), nil},
		{pWALK, "/t", "/u", "tree /t", reads, at(walkRefused, 1), nil},
		{pWRITABLE, "/srv/more/*", "/srv/mor/*", "put /srv/more/a", asks(cREVERSIBLE, 0), at(writeRefused, 1), []check{{"/srv/more/a", 0}}},
		{pNOWRITE, "/srv/demo/a", "/srv/demo/b", "put /srv/demo/a", at(writeRefused, 1), asks(cREVERSIBLE, 0), []check{{"/srv/demo/a", 0}}},
		{pNOUPLOAD, "/srv/demo/a", "/srv/demo/b", "put /srv/demo/a", at(writeRefused, 1), asks(cREVERSIBLE, 0), []check{{"/srv/demo/a", 0}}},
		{pWRITEWALK, "/srv/demo/a", "/srv/demo/b", "rtree /srv/demo/a", asks(cIRREVERSIBLE, 0), at(walkRefused, 1), []check{{"/srv/demo/a", 0}}},
		{pUNITDENY, "oth*", "oter", "unit other", at(badArgument, 1), asks(cIRREVERSIBLE, 0), nil},
	} {
		for _, hit := range []bool{true, false} {
			g, w := t.hit, t.with
			if !hit {
				g, w = t.miss, t.less
			}
			c := t.c
			if w.Decision == dDENY {
				c = nil
			}
			ask(lead(t.list, g), t.command, w, c...)
		}
	}
	// The last byte of the longest glob, and the last byte of the longest entry of safe.
	deep := "/t/" + a("d", 252)
	n = q
	n.Policy[pPROTECTED] = []string{deep + "a"}
	ask(n, "show "+deep+"a", at(netRefused, 1))
	ask(n, "show "+deep+"b", reads)
	n.Policy[pPROTECTED], n.Policy[pSAFE] = []string{"/t/*"}, []string{deep + "a"}
	ask(n, "show "+deep+"a", reads)
	ask(n, "show "+deep+"b", at(netRefused, 1))

	s.in("11.4 last entry: server")
	n = q
	n.Server.Units = plus(fill(255, "no"), "last.service")
	ask(n, "unit last.service", asks(cIRREVERSIBLE, 0))
	ask(n, "unit last", at(badArgument, 1))
	unit := a("u", 128)
	n.Server.Units = []string{unit[1:] + "a.service", unit[1:] + "b.service"}
	ask(n, "unit "+unit[1:]+"b.service", asks(cIRREVERSIBLE, 0))
	ask(n, "unit "+unit[1:]+"c.service", at(badArgument, 1))
	n = q
	n.Server.Roots = plus(fill(255, "/no"), "/srv/demo")
	ask(n, "put /srv/demo/a", asks(cREVERSIBLE, 0), check{"/srv/demo/a", 0})
	n.Server.Roots = fill(256, "/srv/no")
	ask(n, "put /srv/demo/a", at(writeRefused, 1))
	root := "/srv/demo/" + a("r", 246)
	n.Server.Roots = []string{root}
	ask(n, "put "+root+"/a", asks(cREVERSIBLE, 0), check{root + "/a", 0})
	ask(n, "put "+root[:255]+"s/a", at(writeRefused, 1))
	n = q
	n.Table.Nodes = []node{group("a", 0), group("a b", 0), group("a b c", 0), leaf("a b c d", 0, 0, 0, nil).eff(1), leaf("a b c e", 0, 0, 0, nil).eff(1)}
	n.Server.Only, n.Server.Writes = 1, [][]string{words("a b c d")}
	ask(n, "a b c d", asks(cREVERSIBLE, 0))
	ask(n, "a b c e", refuse(writeNotListed, 0, none))
	n.Server.Only, n.Server.Writes, n.Server.Runs = 0, nil, []entry{{words("a b c d"), 1, nil, nil}}
	ask(n, "a b c d", unasked(cREVERSIBLE, 0, 0))
	ask(n, "a b c e", asks(cREVERSIBLE, 0))
	// 32 options in one entry.
	n = row(leaf("x", 0, 0, 0, nil, many[:33]...).eff(1))
	var names []string
	for _, o := range many[:32] {
		names = append(names, o.Name)
	}
	n.Server.Runs = []entry{{[]string{"x"}, 1, names, nil}}
	ask(n, "x "+strings.Join(names, " "), unasked(cREVERSIBLE, 0, 0))
	ask(n, "x "+strings.Join(names[:31], " "), asks(cREVERSIBLE, 0))
	ask(n, "x "+strings.Join(names[1:], " "), asks(cREVERSIBLE, 0))
	ask(n, "x "+strings.Join(names, " ")+" "+many[32].Name, asks(cREVERSIBLE, 0))
	n.Server.Runs[0].Options = plus(names[:31], many[32].Name)
	ask(n, "x "+strings.Join(names, " "), asks(cREVERSIBLE, 0))
	// The last byte of the longest glob of an entry.
	value := a("v", 255)
	n = q
	n.Server.Runs = []entry{{[]string{"mark"}, 1, nil, []string{value + "a"}}}
	ask(n, "mark "+value+"a", unasked(cREVERSIBLE, 0, 0))
	ask(n, "mark "+value+"b", asks(cREVERSIBLE, 0))

	s.in("11.4 last byte: question")
	// A ticket and the question differ only in the last byte of their longest strings.
	n = q
	n.Context, n.Directory = a("c", 1024), "/"+a("d", 1023)
	n.Command = "drop" + a(" ", 8187) + "a"
	t := ticket{1, n.Context, n.Directory, n.Command, n.Now + 1, 0}
	n.Tickets = []ticket{t}
	s.ask(n, approved(cIRREVERSIBLE, 0, 0))
	for i := range 3 {
		n.Tickets = []ticket{t}
		f := []*string{&n.Tickets[0].Context, &n.Tickets[0].Directory, &n.Tickets[0].Text}[i]
		*f = (*f)[:len(*f)-1] + "x"
		s.ask(n, asks(cIRREVERSIBLE, 0))
	}
	up := question{Op: opUpload, ID: q.ID, Now: 5, Context: a("c", 1024), Directory: a("s", 1024), Command: "/" + a("p", 4095)}
	t = ticket{2, up.Context, up.Directory, up.Command, 6, 0}
	yes := answer{dALLOW, cIRREVERSIBLE, 0, 0, none, none, 63}
	no := answer{dAPPROVAL, cIRREVERSIBLE, 0, 0, none, none, none}
	up.Tickets = append(make([]ticket, 63), t)
	for i := range 63 {
		up.Tickets[i] = ticket{Kind: 2}
	}
	s.upload(up, up.Command, yes)
	for i := range 3 {
		up.Tickets = []ticket{t}
		f := []*string{&up.Tickets[0].Context, &up.Tickets[0].Directory, &up.Tickets[0].Text}[i]
		*f = (*f)[:len(*f)-1] + "x"
		s.upload(up, up.Command, no)
	}
	// The last folder and the last file name that fit into a path.
	par := question{Op: opParent, ID: q.ID, Policy: q.Policy, Server: q.Server}
	par.Policy[pWRITABLE] = []string{"/srv/**"}
	par.Command, par.Directory = "/srv/demo/"+a("d", 4084)+"/a", "/srv/demo/"+a("d", 4084)
	s.add("", par.body(), answerBody(par.ID, reads, nil, false))
	par.Directory = par.Directory[:len(par.Directory)-1] + "e"
	s.add("", par.body(), answerBody(par.ID, refuse(parentRefused, none, none), nil, false))
	par.Directory = par.Directory[:len(par.Directory)-1]
	s.add("", par.body(), answerBody(par.ID, refuse(parentRefused, none, none), nil, false))

	s.in("5 last candidate")
	// Every one of the 64 candidates is judged. The one that counts stands first, in the middle and last.
	n = q
	for _, k := range []int{1, 2, 32, 62, 63} {
		ask(n, "say "+a("a=", k)+"secret.txt"+a("=a", 63-k), refuseOrRead(k == 63))
		ask(n, "say "+a("a:", k)+"/demo/keys/x"+a("=a", 63-k), at(netRefused, 1))
	}
	ask(n, "say "+a("a@", 63)+"secret.tx", reads)
	ask(n, "say "+a("a@", 64)+"secret.txt", at(netLimit, 1))
	ask(n, "say -abcdef"+a("=a", 55)+"=secret.txt", at(netRefused, 1))
	n.Directory = "/demo"
	ask(n, "say "+a("a=", 63)+"keys/x", at(netRefused, 1))
	ask(n, "say "+a("a=", 63)+"key/x", reads)
	// The last word of a command and the last byte of a word.
	ask(q, "say "+repeated(254, "a", " ")+" a=secret.txt", at(netRefused, 255))
	n = q
	n.Policy = lists(map[int][]string{pPROTECTED: {"**/" + a("x", 200) + "y"}})
	ask(n, "say "+a("x", 200)+"y", at(netRefused, 1))
	ask(n, "say "+a("x", 200)+"z", reads)
	ask(n, "say "+a("x", 3800)+"/"+a("x", 200)+"y", at(netRefused, 1))
	ask(n, "say "+a("x", 3800)+"/"+a("x", 200)+"z", reads)

	s.in("9 last stage, second part")
	// Each reason once in the sixteenth stage and once in the second part.
	n = q
	n.Server.Words = []string{"stop"}
	for _, t := range []struct {
		c          string
		code, word int
		detail     byte
	}{{"say a stop", serverWord, 2, 0}, {"say secret.txt", netRefused, 1, 0}, {"say " + a("=", 65), netLimit, 1, 0}, {"nope", unknownVerb, 0, 0}, {"/x/say", verbDirectory, 0, 0}, {"grp", missingSubcommand, none, 0}, {"grp x", unknownSubcommand, 1, 0}, {"show -z", unknownOption, 1, 'z'}, {"show --all=x", unexpectedValue, 1, 0}, {"show --num", missingValue, 1, 0}, {"show -n=1", valueForm, 1, 0}, {"show -n -1", optionLikeValue, 2, 0}, {"show -a -a", repeatedOption, 2, 0}, {"strict --", dashdashRefused, 1, 0}, {"strict a -a", optionAfterOperand, 2, 0}, {"knumber x", badArgument, 1, 0}, {"strict", tooFewOperands, none, 0}, {"strict a b c", tooManyOperands, 3, 0},
		{"wipe", forbiddenEffect, 0, 0}, {"pick", selectorMissing, none, 0}, {"tree -L /demo/log", followsLinks, none, 0}, {"tree", noTarget, none, 0}, {"needy -l", needsOption, none, 0}, {"tree /demo/x", walkRefused, 1, 0}, {"put /demo/x", writeRefused, 1, 0}} {
		for _, sep := range []string{"|", ";", "&&"} {
			ask(n, repeated(15, "say a", sep)+sep+t.c, refuse(byte(t.code), 15, t.word, t.detail))
			ask(n, "say a|say b"+sep+t.c+sep+"say c", refuse(byte(t.code), 2, t.word, t.detail))
		}
		ask(n, "say a|say b;"+t.c, refuse(byte(t.code), 2, t.word, t.detail))
	}
	ask(n, repeated(14, "say a", ";")+";say a|send", refuse(sendsAfterPipe, 15, none))
	ask(n, repeated(15, "say a", ";")+";send", reads)
	ask(n, repeated(15, "say a", "|")+"|walk -r", reads)
	ask(n, repeated(15, "say a", ";")+";walk -r", refuse(noTarget, 15, none))

	s.in("3.2 quotes and a backslash")
	// After a backslash in double quotes the next byte never ends them, for the three forms too.
	for _, t := range []struct {
		form   string
		detail byte
	}{{"&>", 3}, {"12>", 6}, {":~", 0x0b}} {
		s.q = q
		s.cmd(`say "a\"`+t.form+`"`, split(1))
		s.cmd(`say "a\"`+t.form, split(1))
		s.cmd(`say "a\"b" "`+t.form+`"`, split(1))
		s.cmd(`say "a\"b" `+t.form, split(t.detail))
		s.cmd(`say "a\\"`+t.form, split(t.detail))
		s.cmd(`say "a\\`+t.form+`"`, reads)
		s.cmd(`say "a\\\"`+t.form+`"`, split(1))
		s.cmd(`say 'a\'`+t.form, split(t.detail))
		s.cmd(`say 'a\"`+t.form+`'`, reads)
		s.cmd(`say "a\q`+t.form+`"`, reads)
		s.cmd(`say "a'"`+t.form, split(t.detail))
		s.cmd(`say "a'`+t.form+`"`, reads)
	}
}

// refuseOrRead: a name inside a word counts only when nothing stands behind it.
func refuseOrRead(last bool) answer {
	if last {
		return refuse(netRefused, 0, 1)
	}
	return reads
}
