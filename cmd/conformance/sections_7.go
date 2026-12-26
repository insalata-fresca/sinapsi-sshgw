//go:build linux

package main

import "strings"

// Questions for section 7 of the specification: reading a stage.

func sectionReading(s *set) {
	s.q = demo()
	at := func(code byte, word int, detail ...byte) answer { return refuse(code, 0, word, detail...) }

	s.in("7.1")
	s.all(reads, "say", "/usr/bin/say a", "/opt/demo/bin/say a", "say a|/usr/bin/say b")
	s.all(at(unknownVerb, 0), "nope", "Say", "SAY", "sa", "says", "-say", "--", "-", "''", "orphan x", "x", "/usr/bin/nope", "/usr/bin/", "/usr/bin/Say", "grp.", "'say '", "list")
	s.all(at(verbDirectory, 0), "/bin/say", "say/", "./say", "usr/bin/say", "/usr/bin//say", "/usr/bin/../bin/say", "//usr/bin/say", "/USR/bin/say", "/usr/bin/x/say", "/say", "/", "/nope/nope", "/usr/say", "bin/say", "/usr/bi/say", "/opt/demo/bin/x/")
	q := s.q
	try := func(dirs []string, command string, a answer) {
		q.Table.VerbDirs = dirs
		q.Command = command
		s.ask(q, a)
	}
	try([]string{"/"}, "/say", reads)
	try([]string{"/"}, "say", reads)
	try([]string{"/"}, "//say", at(verbDirectory, 0))
	try([]string{"/"}, "/usr/bin/say", at(verbDirectory, 0))
	try([]string{"/"}, "/", at(unknownVerb, 0))
	try(nil, "say", reads)
	try(nil, "/say", at(verbDirectory, 0))
	try([]string{"/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h"}, "/h/say", reads)
	try([]string{"/a", "/b", "/c", "/d", "/e", "/f", "/g", "/h"}, "/i/say", at(verbDirectory, 0))
	s.cmd("say a;/bin/say", refuse(verbDirectory, 1, 0))
	s.cmd("say a|nope", refuse(unknownVerb, 1, 0))

	s.in("7.2")
	s.all(reads, "strict a", "strict a b", "strict -a b", "strict -n 5 b", "strict -", "strict a -", "strict - a", "show a -a b", "show -- -a", "show -a -- -a", "show a -- b", "show -- --", "show -- a --", "show a --", "show --")
	s.all(at(optionAfterOperand, 2), "strict a -a", "strict a --", "strict a -zz", "strict a --nope", "strict a -a b", "strict - -a")
	s.cmd("strict a b --", at(optionAfterOperand, 3))
	s.cmd("strict -- a", at(dashdashRefused, 1))
	s.cmd("strict -a -- a", at(dashdashRefused, 2))
	s.cmd("strict --", at(dashdashRefused, 1))
	s.cmd("show -- a b c d", at(tooManyOperands, 5))
	// Groups.
	s.all(reads, "grp list", "grp list a", "grp -g list -a", "grp set add a", "grp -g set -g add -a a", "grp set deep do", "bare", "bare -b", "bare go", "bare go a", "bare -b go")
	s.all(at(missingSubcommand, none), "grp", "grp -g", "grp set", "grp -g set", "grp set deep", "grp set -g")
	s.all(at(unknownSubcommand, 1), "grp nope", "grp LIST", "grp lis", "grp ''", "grp -", "bare x", "bare -", "grp add a", "grp nope --x", "grp do")
	s.cmd("orphan", at(unknownVerb, 0)) // only [orphan, x] is in the table
	s.cmd("grp set nope", at(unknownSubcommand, 2))
	s.cmd("grp set list", at(unknownSubcommand, 2))
	s.cmd("grp set deep nope", at(unknownSubcommand, 3))
	s.cmd("grp list -g", at(unknownOption, 2, 'g'))
	s.cmd("grp -a list", at(unknownOption, 1, 'a'))
	s.cmd("grp set -a add a", at(unknownOption, 2, 'a'))
	s.cmd("grp list a -a", at(optionAfterOperand, 3))
	s.cmd("grp --", at(dashdashRefused, 1))
	s.cmd("grp -- list", at(dashdashRefused, 1))
	s.cmd("grp set -- add a", at(dashdashRefused, 2)) // DASHDASH doesn't help a group
	s.cmd("grp list --", at(dashdashRefused, 2))
	s.cmd("bare --", at(dashdashRefused, 1))
	s.cmd("grp set add a -a", at(optionAfterOperand, 4)) // INTERLEAVE of the group doesn't count for the leaf
	s.cmd("grp set add -- a", at(dashdashRefused, 3))
	// LITERAL.
	s.all(reads, "say -- --x -y - --", "say -a=b", "say --", "grp lit -g --", "grp -g lit -g", "one --")
	s.cmd("grp lit a b c", at(tooManyOperands, 4))
	s.cmd("one -- a", at(tooManyOperands, 2))
	s.cmd("one", at(tooFewOperands, none))

	s.in("7.3 long form")
	s.all(reads, "show --all", "show --num=5", "show --num 5", "show --num=-5", "show --sep x", "show --att=x", "show --att=", "show --att=a=b", "show --att==", "show --opt", "show --opt=j", "show --opt j", "show --neg -5", "show --neg 5", "show --rep 1 --rep=2 --rep 3", "show --all --opt -a")
	s.all(at(unknownOption, 1), "show --al", "show --alll", "show --ALL", "show --a", "show --nope", "show --nope=1", "show --=x", "show ---", "show --num5", "show --all,x", "show '--all '", "show --é", "show --n=5", "show ---all")
	s.all(at(unexpectedValue, 1), "show --all=", "show --all=x", "show --all==")
	s.all(at(valueForm, 1), "show --sep=x", "show --sep=", "show --sep=nope", "show --neg=5")
	s.all(at(missingValue, 1), "show --num", "show --sep", "show --att", "show --att x", "show --neg")
	s.all(at(badArgument, 1), "show --num=", "show --num=x", "show --num=5=6", "show --opt=", "show --opt=x", "show --rep=x")
	s.all(at(badArgument, 2), "show --num x", "show --num ''", "show --num -", "show --sep X", "show --sep ''", "show --neg -x", "show --neg --", "show --neg --all")
	s.all(at(optionLikeValue, 2), "show --num -5", "show --num --", "show --sep -x", "show --num --all")
	s.all(at(repeatedOption, 2), "show --all --all", "show --num=1 --num=2", "show --num=1 --num=x", "show --all --all=x", "show --num=1 --num", "show --opt --opt=x")
	s.cmd("show --num 1 --num 2", at(repeatedOption, 3))
	s.cmd("show --sep x --sep=x", at(repeatedOption, 3))
	s.cmd("show --all a --all", at(repeatedOption, 3))
	s.cmd("show a b --rep 1 --num", at(missingValue, 5))
	// WORD_STYLE: one dash is enough for the long form.
	s.all(reads, "wordy -name x", "wordy -print", "wordy -x 5", "wordy -x=5", "wordy --long=5", "wordy -- -x", "wordy -")
	s.all(at(unknownOption, 1), "wordy -x5", "wordy -px", "wordy -prin", "wordy -printx", "wordy -n", "wordy --x=5", "wordy --print", "wordy -Print", "wordy -=")
	s.cmd("wordy -name=x", at(valueForm, 1))
	s.cmd("wordy -print=", at(unexpectedValue, 1))
	s.cmd("wordy -name", at(missingValue, 1))
	s.cmd("wordy -x=y", at(badArgument, 1))
	s.cmd("wordy -name y", at(badArgument, 2))
	s.cmd("wordy -name -x", at(optionLikeValue, 2))
	s.cmd("wordy -x -5", at(optionLikeValue, 2))
	s.cmd("wordy -print -print", at(repeatedOption, 2))
	s.cmd("wordy -name x -name x", at(repeatedOption, 3))

	s.in("7.3 cluster form")
	s.all(reads, "show -a", "show -ab", "show -bab", "show -bb -b", "show -n5", "show -n 5", "show -an5", "show -abn 5", "show -n-5", "show -n+5", "show -N -5", "show -N-5", "show -s x", "show -as x", "show -tx", "show -t-", "show -tab", "show -att", "show -t'a=b'", "show -o", "show -oj", "show -o j", "show -ao", "show -aoj", "show -fx", "show -f x", "show -bn5 -a", "show -bo -a")
	for _, t := range []struct {
		w string
		b byte
	}{{"-z", 'z'}, {"-az", 'z'}, {"-abzq", 'z'}, {"-A", 'A'}, {"-a-", '-'}, {"-a=", '='}, {"-a=x", '='}, {"-=", '='}, {"-,", ','}, {"-1", '1'}, {"-é", 0xc3}, {"-aé", 0xc3}, {"-ba\U0001f600", 0xf0}, {"-all", 'l'}, {"-b'x'", 'x'}, {"-b' '", ' '}} {
		s.cmd("show "+t.w, at(unknownOption, 1, t.b))
	}
	s.all(at(repeatedOption, 1), "show -aa", "show -aba", "show -aaz", "show -aba=")
	s.all(at(repeatedOption, 2), "show -a -a", "show -a -ba", "show -n5 -n5", "show -n5 -n", "show -n5 -n=", "show -n5 -nx", "show -o -oj")
	s.cmd("show -s x -s x", at(repeatedOption, 3))
	s.cmd("show -s x -sx", at(repeatedOption, 3))
	s.all(at(valueForm, 1), "show -sx", "show -s=x", "show -s=", "show -n=5", "show -n=", "show -t=x", "show -o=j", "show -an=5", "show -asx", "show -N=5", "show -o=")
	s.all(at(missingValue, 1), "show -n", "show -an", "show -s", "show -t", "show -t x", "show -at", "show -N", "show -f")
	s.all(at(badArgument, 1), "show -nx", "show -n5x", "show -n5a", "show -ox", "show -oa", "show -ojk", "show -n-", "show -N--5")
	s.all(at(badArgument, 2), "show -n x", "show -n ''", "show -n -", "show -s z", "show -N -x", "show -N --", "show -N -a", "show -as z")
	s.all(at(optionLikeValue, 2), "show -n -5", "show -n --", "show -n -a", "show -s -x", "show -f -x", "show -f --", "show -an -5")
	s.cmd("show a -z", at(unknownOption, 2, 'z'))
	// The first problem from left to right counts.
	s.cmd("show -z -aa", at(unknownOption, 1, 'z'))
	s.cmd("show -aa -z", at(repeatedOption, 1))
	s.cmd("show '' -z", at(unknownOption, 2, 'z')) // operands are judged after the walk
	s.cmd("show -n x -z", at(badArgument, 2))
	s.cmd("show a b c d -z", at(unknownOption, 5, 'z'))
	s.cmd("show a b c d --", at(tooManyOperands, 4))

	s.in("7.4")
	s.all(reads, "two a", "two a b", "two a b b b", "four a b c d", "four a b c d d d", "ffirst a b", "ffirst a b b", "ffirst -e x b", "ffirst -e x b b", "ffirst b -ex", "ffirst -q b", "ffirst -q -e x b b", "ffirst -z a b", "ffirst -e '' b")
	s.all(at(tooFewOperands, none), "two", "strict", "strict -a", "four a b c", "ffirst", "ffirst a", "ffirst b", "ffirst -e x", "ffirst -q", "ffirst -q -e x", "ffirst -z a", "four x x x", "grp set add")
	s.cmd("two a b b b b", at(tooManyOperands, 5))
	s.cmd("two b b b b b b", at(tooManyOperands, 5))
	s.cmd("strict a b c d", at(tooManyOperands, 3))
	s.cmd("strict -a -n 5 a b c", at(tooManyOperands, 6))
	s.cmd("show a -a b -b c d", at(tooManyOperands, 6))
	s.cmd("show a b c -a d e", at(tooManyOperands, 5))
	s.cmd("ffirst a b b b", at(tooManyOperands, 4))
	s.cmd("ffirst -e x b b b", at(tooManyOperands, 5))
	s.cmd("ffirst b -q b b", at(tooManyOperands, 4))
	s.cmd("two b", at(badArgument, 1))
	s.cmd("two a a", at(badArgument, 2))
	s.cmd("two b a", at(badArgument, 1))
	s.cmd("two a b b a", at(badArgument, 4))
	s.cmd("two a b a a", at(badArgument, 3))
	s.cmd("four a b c a", at(badArgument, 4))
	s.cmd("four a b c d d c", at(badArgument, 6))
	s.cmd("four a b d d", at(badArgument, 3))
	s.cmd("ffirst b b", at(badArgument, 1))
	s.cmd("ffirst a a", at(badArgument, 2))
	s.cmd("ffirst -e x a", at(badArgument, 3))
	s.cmd("ffirst -q b a", at(badArgument, 3))
	s.cmd("ffirst -z b b", at(badArgument, 2))
	big := s.q
	big.Table.Nodes = []node{leaf("x", 0, 512, 0, args(word("a"), word("b")))}
	big.Command = "x a " + repeated(254, "b", " ")
	s.ask(big, reads)
	big.Command = "x a " + repeated(253, "b", " ") + " a"
	s.ask(big, at(badArgument, 255))

	s.in("7.5")
	s.all(reads, "needy -k p", "needy -kp", "needy -k q -j", "needy -j -k q", "needy -jkq", "needy -l -j", "needy -jl", "needy -mp", "needy -m -j", "needy -mq -j", "needy -r p -r p", "needy -r q -r p -j", "needy a -j -l", "needy -j", "ngrp -j go", "ngrp -jl go", "ngrp go -lj", "ngrp -j go -lj")
	s.all(at(needsOption, none), "needy -k q", "needy -kq", "needy -l", "needy -m", "needy -mq", "needy -r q", "needy -r p -r q", "needy -r q -r p", "needy -k p -l", "needy -l -k p", "needy a -l", "ngrp -l go", "ngrp -j go -l", "ngrp -l go -j", "ngrp go -l")
	s.cmd("needy -l a b", at(tooManyOperands, 3))
	s.cmd("needy -l -z", at(unknownOption, 2, 'z'))
	s.cmd("needy -k z", at(badArgument, 2))
	s.cmd("ngrp -l", at(missingSubcommand, none))
	plain := s.q
	plain.Table.Nodes = []node{leaf("x", 0, 0, 0, nil, fl("-j", 0), opt("-k", mEITHER, text).need("-j", "a", "b", "", "last"), fl("-p", 0).need("-l"), fl("-l", 0).need("-p"),
		opt("-m", mOPTIONAL, text).need("-j", ""))} // no value isn't an empty value
	for _, t := range []struct {
		c string
		a answer
	}{{"x -k last", reads}, {"x -k ''", reads}, {"x -kb", reads}, {"x -k las", at(needsOption, none)}, {"x -kB", at(needsOption, none)}, {"x -p", at(needsOption, none)}, {"x -pl", reads}, {"x -m", at(needsOption, none)}, {"x -m -j", reads}, {"x -ma", at(needsOption, none)}} {
		plain.Command = t.c
		s.ask(plain, t.a)
	}

	s.in("7.6 effect")
	s.all(at(forbiddenEffect, 0), "wipe", "wipe a")
	s.all(at(forbiddenEffect, 1), "show --wipe", "show -aW", "show -W --wipe", "grp bad")
	s.all(at(forbiddenEffect, 2), "show a --wipe", "grp -g bad", "show -a -bW", "show -e -W", "show a -W --wipe")
	s.cmd("show --num 5 -W", at(forbiddenEffect, 3))
	s.cmd("wipe a b", at(tooManyOperands, 2))
	s.cmd("show -W -z", at(unknownOption, 2, 'z'))
	s.cmd("show -W ''", at(badArgument, 2))
	three := s.q
	three.Table.Nodes = []node{group("g", 0, fl("-w", 0).eff(3)).eff(3), leaf("g x", 0, 0, 0, nil, fl("-w", 0).eff(3)).eff(3), group("h", 0, fl("-w", 0).eff(3)), leaf("h x", 0, 0, nSELECTOR, nil).eff(3), leaf("h y", 0, 0, 0, nil, fl("-j", 0), fl("-w", 0).eff(3).need("-j"))}
	for _, t := range []struct {
		c string
		a answer
	}{{"g x", at(forbiddenEffect, 0)}, {"h -w x", at(forbiddenEffect, 1)}, {"h x", at(forbiddenEffect, 1)}, {"h y -w", at(needsOption, none)}, {"h y -w -j", at(forbiddenEffect, 2)}} {
		three.Command = t.c
		s.ask(three, t.a)
	}
	// The highest effect counts.
	s.cmd("show -e", asks(cREVERSIBLE, 0))
	s.cmd("show -E", asks(cIRREVERSIBLE, 0))
	s.cmd("show -eE", asks(cIRREVERSIBLE, 0))
	s.cmd("show -Ee a", asks(cIRREVERSIBLE, 0))
	s.cmd("mark", asks(cREVERSIBLE, 0))
	s.cmd("drop", asks(cIRREVERSIBLE, 0))
	eff := s.q
	eff.Table.Nodes = []node{group("g", 0).eff(2), leaf("g x", 0, 0, 0, nil).eff(1), leaf("g y", 0, 0, 0, nil), group("h", nBARE).eff(1), leaf("h x", 0, 0, 0, nil, fl("-a", 0).eff(2))}
	for c, class := range []byte{cIRREVERSIBLE, cIRREVERSIBLE, cREVERSIBLE, cREVERSIBLE, cIRREVERSIBLE} {
		eff.Command = []string{"g x", "g y", "h", "h x", "h x -a"}[c]
		s.ask(eff, asks(class, 0))
	}

	s.in("7.6 selector")
	s.all(reads, "pick -n 1", "pick -an1 x", "pgrp -s go", "pgrp go -t", "pgrp -s go -t")
	s.all(at(selectorMissing, none), "pick", "pick -a x", "pgrp go")
	s.cmd("pick -n x", at(badArgument, 2))

	s.in("7.6 sending")
	s.all(reads, "send", "send a|say b", "fetch -u|say a", "say a|fetch", "say a;send b", "say a && send b", "say a|say b;send c|say d", "sgrp go", "say a;fetch -u")
	pipe := func(stage int) answer { return refuse(sendsAfterPipe, stage, none) }
	s.all(pipe(1), "say a|send", "say a|fetch -u", "say a|sgrp go", "send|send a", "say a|send|nope")
	s.cmd("say a|say b|send", pipe(2))
	s.cmd("say a;say b|send", pipe(2))
	s.cmd("say a|say b;say c|say d|fetch -u x", pipe(4))
	s.cmd("say a|psend", refuse(selectorMissing, 1, none))

	s.in("7.6 walks")
	s.all(reads, "walk -r /demo/log", "walk -r /demo/log/a", "walk /demo/other", "walk -L /demo/other", "walk", "walk -", "walk -L", "say a|walk -r", "say a|walk -rL", "say a|walk -r -", "say a|walk -Lr -", "say a|walk", "walk -r -d /demo/log", "tree /demo/log", "tree /demo/log /demo/log/a", "say a;tree /demo/log", "say a|tree /demo/log", "say a|walk -r /demo/log", "walk -r -p /demo/other /demo/log", "say a|walk -r -p /demo/other")
	s.all(at(followsLinks, none), "walk -rL /demo/log", "walk -rL", "walk -L -r /demo/other", "tree -L /demo/log", "tree -L", "walk -rL -", "walk -L -r -d /demo/log")
	s.all(at(noTarget, none), "walk -r", "walk -r -", "tree", "walk -r -p /demo/log", "walk -r - -")
	s.all(refuse(noTarget, 1, none), "say a;walk -r", "say a|tree", "say a&&walk -r -", "say a|tgrp go")
	s.all(refuse(followsLinks, 1, none), "say a|walk -rL /demo/log", "say a|walk -rL -d /demo/log", "say a|tree -L", "say a;walk -rL")
	s.cmd("tgrp go", at(noTarget, none))
	s.cmd("tgrp go /demo/log", reads)
	s.cmd("say a|say b|walk -r", reads)
	s.cmd("say a|say b;walk -r", refuse(noTarget, 2, none))

	s.in("7 order")
	// Sending is judged before the walk, the selector before sending, the effect before both.
	o := s.q
	o.Table.Nodes = append(o.Table.Nodes[:1:1], leaf("x", 0, 0, nRECURSES, nil, fl("-e", 0).eff(3), fl("-s", oSENDS), fl("-S", oSELECTOR), fl("-L", oFOLLOWS), fl("-j", 0), fl("-n", 0).need("-j")), leaf("y", 0, 0, nRECURSES|nSENDS|nSELECTOR, nil, fl("-e", 0).eff(3), fl("-S", oSELECTOR)))
	for _, t := range []struct {
		c string
		a answer
	}{{"say|x -esL", refuse(forbiddenEffect, 1, 1)}, {"say|x -sL", pipe(1)}, {"say|x -L", refuse(followsLinks, 1, none)}, {"say|x", refuse(noTarget, 1, none)}, {"say|x -esLn", refuse(needsOption, 1, none)}, {"say|y -e", refuse(forbiddenEffect, 1, 1)}, {"say|y", refuse(selectorMissing, 1, none)}, {"say|y -S", pipe(1)}, {"y -S", at(noTarget, none)}} {
		o.Command = t.c
		s.ask(o, t.a)
	}
	s.cmd("say "+strings.Repeat("-", 5), reads)
	sectionChain(s)
}

// sectionChain puts each effect and each flag on every node of a chain, and on an option of every node.
func sectionChain(s *set) {
	s.in("6 and 7.6, every node of the chain")
	q := demo()
	say, mark := q.Table.Nodes[0], leaf("mark", 0, 0, 0, nil).eff(1)
	chain := func() []node {
		return []node{group("g", 0, fl("-o", 0)), group("g m", 0, fl("-o", 0)), leaf("g m l", 0, 1, 0, args(path(aTARGET)), fl("-o", 0)), say, mark}
	}
	ask := func(n []node, command string, a answer) {
		q.Table.Nodes, q.Command = n, command
		s.ask(q, a)
	}
	with := []string{"g -o m l", "g m -o l", "g m l -o"}
	for place := range 3 {
		for _, byOption := range []bool{false, true} {
			c, at := "g m l", place
			if byOption {
				c, at = with[place], place+1
			}
			end := len(words(c))
			for e := byte(1); e <= 3; e++ {
				n := chain()
				if byOption {
					n[place].Options[0].Effect = e
				} else {
					n[place].Effect = e
				}
				if e == 3 {
					ask(n, c, refuse(forbiddenEffect, 0, at))
				} else {
					ask(n, c, asks(e, 0))
					ask(n, "mark;"+c, refuse(severalWrites, 1, none))
				}
				if byOption { // without the option its effect doesn't count
					ask(n, "g m l", reads)
				}
			}
			set := func(nodeFlag uint16, optionFlag byte) []node {
				n := chain()
				if byOption {
					n[place].Options[0].Flags = optionFlag
				} else {
					n[place].Flags |= nodeFlag
				}
				return n
			}
			n := set(nSENDS, oSENDS)
			ask(n, c, reads)
			ask(n, "say|"+c, refuse(sendsAfterPipe, 1, none))
			ask(n, "say;"+c+";mark", refuse(sendsBeforeWrite, 1, none))
			ask(n, "say;mark;"+c, asks(cREVERSIBLE, 1))
			n = set(nRECURSES, oRECURSES)
			ask(n, c, refuse(noTarget, 0, none))
			ask(n, c+" /demo/log", reads)
			ask(n, c+" /demo/x", refuse(walkRefused, 0, end))
			if byOption {
				ask(n, "g m l /demo/x", reads)
				n = set(0, oFOLLOWS)
				ask(n, c+" /demo/x", reads)
				n[2].Flags = nRECURSES
				ask(n, c+" /demo/log", refuse(followsLinks, 0, none))
				ask(n, "g m l /demo/log", reads)
			}
			n = set(nSELECTOR, 0)
			if byOption {
				continue
			}
			ask(n, c, refuse(selectorMissing, 0, none))
			for other := range 3 {
				ask(n, with[other], refuse(selectorMissing, 0, none))
				n[other].Options[0].Flags = oSELECTOR
				ask(n, with[other], reads)
				ask(n, c, refuse(selectorMissing, 0, none))
				n[other].Options[0].Flags = 0
			}
			// These count only on the node that carries them.
			for _, f := range []uint16{nDASHDASH, nINTERLEAVE, nWORDSTYLE, nSTDIN, nPIPE} {
				if place == 2 {
					break
				}
				n = chain()
				n[place].Flags = f
				n[2].Flags = nRECURSES
				ask(n, "g m l -- /demo/log", refuse(dashdashRefused, 0, 3))
				ask(n, "g m l /demo/log -o", refuse(optionAfterOperand, 0, 4))
				ask(n, "g m l -oo", refuse(repeatedOption, 0, 3))
				ask(n, "g m l -", refuse(badArgument, 0, 3))
				ask(n, "say|g m l", refuse(noTarget, 1, none))
			}
		}
	}
}
