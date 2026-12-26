//go:build linux

package main

import "strings"

// Questions for section 3 of the specification: the text, its parts and words.

func sectionText(s *set) {
	s.q = demo()
	s.in("3.1")
	// Not UTF-8, each beside a neighbour that is.
	for _, x := range []string{"\xff", "\x80", "\xc3", "\xc0\xaf", "\xc1\xbf", "\xe0\x80\xaf", "\xe0\x9f\xbf", "\xed\xa0\x80", "\xed\xbf\xbf", "\xe2\x82", "\xf0\x80\x80\xaf", "\xf0\x8f\xbf\xbf", "\xf4\x90\x80\x80", "\xf5\x80\x80\x80", "\xf0\x9f\x98"} {
		s.cmd("say a"+x+"b", refuse(invalidUTF8, none, none))
		s.cmd("say a"+x, refuse(invalidUTF8, none, none))
	}
	for _, x := range []string{"\u00a0", "\u07ff", "\u0800", "\ud7ff", "\ue000", "\uffff", "\U00010000", "\U0010ffff", "\U0001f600"} {
		s.cmd("say a"+x+"b", reads)
	}
	s.all(refuse(invalidUTF8, none, none), "\xff", "\x01\xff", " \xff", "say ` \xff", "|\xff")

	// Blank comes before the control characters.
	for _, r := range []rune{9, 10, 11, 12, 13, 32, 0x85, 0xa0, 0x1680, 0x2000, 0x2001, 0x2002, 0x2003, 0x2004, 0x2005, 0x2006, 0x2007, 0x2008, 0x2009, 0x200a, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000} {
		s.cmd(string(r), refuse(blank, none, none))
		s.cmd("  "+string(r), refuse(blank, none, none))
	}
	s.all(refuse(blank, none, none), "", "      ", "\n\t \u0085\u3000")
	for _, r := range []rune{0x180e, 0x200b, 0x2060, 0xfeff} {
		s.cmd(string(r), refuse(unknownVerb, 0, 0))
	}

	// Control characters, everywhere in the text.
	for r := rune(0); r < 0xa0; r++ {
		if r >= 0x20 && r < 0x7f {
			continue
		}
		s.cmd("say a"+string(r)+"b", refuse(controlCharacter, none, none))
		s.cmd("say 'a"+string(r)+"'", refuse(controlCharacter, none, none))
	}
	s.all(refuse(controlCharacter, none, none), "\x00", "\x1c", "\x7f", "\u0080", "\nsay a", "say a\n", "say `\n", "\tsay a")
	s.all(reads, "say a\u00a0b", "  say a  ")
	s.cmd("say\u00a0a", refuse(unknownVerb, 0, 0))
}

func split(detail byte) answer { return refuse(splitError, none, none, detail) }

func sectionSplit(s *set) {
	s.q = demo()
	s.in("3.2 CUT")
	// Parts, and separators that belong to a word.
	s.all(reads, "say a;say b", "say a ; say b", "say a&&say b", "say a && say b | say c", "say a|say b;say c|say d",
		"say ';'", `say ";"`, "say '&&' a", `say "a;b&&c"`, "say 'a\\';say b", `say "a\\";say b`, `say "a\;b"`,
		"say 'a\";b'", `say "a';b"`, "say a'b;c'd ; say 'e;f'", "say '';say \"\"")
	s.cmd("say a;nope", refuse(unknownVerb, 1, 0))
	s.cmd("say a&&nope", refuse(unknownVerb, 1, 0))
	s.cmd("say a|say b;say c|nope d", refuse(unknownVerb, 3, 0))
	s.cmd("say 'a\\';nope", refuse(unknownVerb, 1, 0))
	s.cmd(`say "a\\";nope`, refuse(unknownVerb, 1, 0))
	s.cmd(`say "\\\\";nope`, refuse(unknownVerb, 1, 0))
	s.cmd(`say "a\q;b"`, reads)
	s.cmd(`say "a\";nope`, split(1))
	s.cmd(`say "a\";nope"`, split(1))
	s.cmd(`say "a;nope`, split(9))
	s.cmd(`say 'a;nope`, split(9))

	// Parts without a stage.
	s.all(refuse(noStage, none, none), ";", "&&", ";;", "say a;", "say a ; ", ";say a", "&&say a", "say a;;say b", "say a; ;say b",
		"say a&&", "say a&&&&say b", "say a;&&say b", "2>/dev/null", "say a;2>/dev/null", ">/dev/null;say a", "say a&&>/dev/null", " ;say `", "say a;;say `")
	// The first part with one of the two problems decides.
	s.cmd("say `;;", split(8))
	s.cmd("say a|;;", split(0x0a))
	s.cmd(";say a|", refuse(noStage, none, none))
	s.cmd("say a;say b||c;", split(5))
	s.cmd("say a;say b;say (", split(8))
	s.cmd("say (;say b||c", split(8))
	s.cmd("say b||c;say (", split(5))

	// Three forms that shells read in different ways.
	s.all(split(3), "say a &>/dev/null", "say a&>/dev/null", "say a &>>/dev/null", "say a &>&1", "&>", "say a;say b &>/dev/null", ";&>/dev/null", "say ` &>", "say a 1 &>/dev/null|")
	s.all(split(6), "say a 12>/dev/null", "say a 123>/dev/null", "say a12>/dev/null", "12>/dev/null", "say a 00>&1", "say a;say 22>&1", ";12>x", "say '' 12>&1 `")
	s.all(split(0x0b), ":~", ":~/x", ":~;", "say a:~", "say a=b:~/x", "say a:~x", "say :~", "a:~", "say ` a:~", ";a:~", "say a;say b:~/x", "say a'b':~")
	// The first of them counts.
	s.cmd("say a:~ &>/dev/null", split(0x0b))
	s.cmd("say a:~ 12>/dev/null", split(0x0b))
	s.cmd("say a &>/dev/null b:~", split(3))
	s.cmd("say a &>/dev/null 12>/dev/null", split(3))
	s.cmd("say a 12>/dev/null &>/dev/null", split(6))
	s.cmd("say a 12>/dev/null ; b:~", split(6))
	// Neighbours of the three forms.
	s.all(reads, "say '&>' a", `say "&>/dev/null"`, "say '12>x'", "say 'a:~'", `say "a:~"`, "say 'a:'~/x", "say a':'~x", "say a:'~'", "say a:b~", "say a~", "say a:b~c:d", "say 12 >/dev/null", "say 1 2>/dev/null", "say 12 2>&1")
	s.all(refuse(noStage, none, none), "1>/dev/null", "say a&&>/dev/null")

	s.in("3.2 LEX")
	// Every number of one digit is a stream, and no word.
	for _, n := range digits {
		s.cmd("one a "+string(n)+">/dev/null", reads)
		s.cmd("one a "+string(n)+">&"+string(n), reads)
		s.cmd("one a >&"+string(n)+string(n), reads)
	}
	for _, n := range "/:a-+" { // the neighbours of the digits, and other signs
		s.cmd("say "+string(n)+">/dev/null", split(6))
		s.cmd("say a >&"+string(n), split(6))
	}
	s.all(reads, `say "a\\"`, `say "\\"`)
	// The codes of the lexer, as far as they can be reached.
	s.all(split(1), `say "a\"`, `say "\"`, `say "a\\\"`, `say "a\"b"`, `say "\""`)
	s.all(split(2), `say "$a"`, "say \"`a\"", `say "a\q$"`)
	s.all(split(3), "say a & say b", "say a &", "& say a", "say a &&& say b", "say a&b", "say a & > /dev/null")
	s.all(split(5), "| say a", "say a||say b", "say a | | say b", "|", "||", "say a;|say b", "2>/dev/null|say a")
	s.all(split(6), "say >x", "say a > /dev/nul", "say a >/dev/nullx", "say a >/dev/null/x", "say a>/dev/null", "say a >", "say a >>", "say 2>&", "say 2>&x", "say 2>&1x", "say 2>&1&", "say '1'>/dev/null",
		"say \"\">/dev/null", "say a >'/dev/null'", "say a >/DEV/NULL", "say a > > /dev/null", "say a >&-", "say a >| /dev/null", "say a 1>2", "say x>&1", "say a >>&1", "say a 2>&1>/dev/null")
	s.all(split(7), "# a", "say #a", "say a #", "say a;#b", "say a|#", "say ''  #")
	s.all(split(8), "say (", "say )", "say {", "say }", "say a}", "say <x", "say $a", "say a$", "say `a`", `say a\b`, `say \;`, "say <(a)", "say a<b", "{ say a", "say a;{ say b")
	s.all(split(9), "say 'a", `say "a`, `say "a'`, "say '", `say a"`, `say "a\\`, `say "a\`)
	s.all(split(0x0a), "say a|", "say a | ", "say a|say b|", "say *|", "say a|2>/dev/null", "say a;say b|")
	s.all(split(0x0b), "say *", "say a*b", "say ?", "say a?", "say [", "say [a]", "say ~", "say ~x", "say a=~", "say a=~/x", "say '' ~", "say ''=~", "say 'a'=~", "say a;say ~")
	// A path expansion is reported only when nothing else is wrong.
	s.cmd("say * (", split(8))
	s.cmd("say * 'a", split(9))
	s.cmd("say ~;", split(0x0b))
	s.cmd("say * a>b", split(6))
	s.all(reads, "say a#b", "say ''#", "say a]", "say ]", "say 'x'~", "say '*' \"?\" '['", "say '~'", "say \"=\"'~'", "say '$a' '`' '('", "say a'=~'", "say '\\'", "say % ! ^ , + @ . / _ - :")
	s.all(reads, "say a 2>/dev/null", "say a >/dev/null", "say a >>/dev/null", "say a > /dev/null", "say a 2>&1", "say a >&2", "say a 2>&12", "say a 2>&1 b", "say a >/dev/null|say b", "say a 2>&1|say b", "say 2>&1;say b", "say a 2>/dev/null&&say b",
		"say a >/dev/null 2>&1", ">/dev/null say a", "2>&1 say a", "say a 2> /dev/null", "say a >&0")

	// What the words are. Each stage gets a tool that takes exactly these words.
	exactly := func(command string, stages ...[]string) { s.ask(exact(command, stages...), reads) }
	exactly(`a "\\" b`, []string{"a", `\`, "b"})
	exactly(`a"\q"`, []string{`a\q`})
	exactly(`a "\q" "\\\\"`, []string{"a", `\q`, `\\`})
	exactly(`a"b"c '' d`, []string{"abc", "", "d"})
	exactly(`a ""`, []string{"a", ""})
	exactly(`a "" ''`, []string{"a", "", ""})
	exactly(`a ''b''`, []string{"a", "b"})
	exactly(`""#`, []string{"#"})
	exactly(`a#b`, []string{"a#b"})
	exactly(`cat f 2>/dev/null | wc`, []string{"cat", "f"}, []string{"wc"})
	exactly(`cat f 2>/dev/null g`, []string{"cat", "f", "g"})
	exactly(`cat f 2 >/dev/null g`, []string{"cat", "f", "2", "g"})
	exactly(`a >>/dev/null|b`, []string{"a"}, []string{"b"})
	exactly(`a >&2 b`, []string{"a", "b"})
	exactly(`'x'~`, []string{"x~"})
	exactly(`a 'b  c'  d`, []string{"a", "b  c", "d"})
	exactly(`a 'b"c' "d'e"`, []string{"a", `b"c`, "d'e"})
	exactly(`a '\'`, []string{"a", `\`})
	exactly(`a '\\'`, []string{"a", `\\`})
	exactly(`a b|c d;e f&&g h|i`, []string{"a", "b"}, []string{"c", "d"}, []string{"e", "f"}, []string{"g", "h"}, []string{"i"})
	exactly(`a "b;c"'d&&e'f`, []string{"a", "b;cd&&ef"})
	exactly("a \u00e9 \U0001f600", []string{"a", "\u00e9", "\U0001f600"})
}

// exact returns a question with a tool for each stage that fits only these words.
func exact(command string, stages ...[]string) question {
	q := demo()
	q.Command = command
	q.Table.Nodes = nil
	for _, w := range stages {
		var l []arg
		for _, v := range w[1:] {
			if v == "" {
				l = append(l, pattern(part{Repeat: rMAYBE, Words: []string{"zzz"}}))
				continue
			}
			l = append(l, word(v))
		}
		q.Table.Nodes = append(q.Table.Nodes, leaf(w[0], len(l), len(l), 0, l))
	}
	return q
}

func repeated(n int, s, sep string) string { return strings.Repeat(s+sep, n-1) + s }

func sectionSize(s *set) {
	s.q = demo()
	s.in("3.3")
	many := refuse(tooManyWords, none, none)
	much := refuse(tooMuchText, none, none)
	// 16 stages, over all parts.
	s.cmd(repeated(16, "say", "|"), reads)
	s.cmd(repeated(17, "say", "|"), many)
	s.cmd(repeated(16, "say", ";"), reads)
	s.cmd(repeated(17, "say", ";"), many)
	s.cmd(repeated(8, "say|say", "&&"), reads)
	s.cmd(repeated(8, "say|say", "&&")+";say", many)
	s.cmd(repeated(15, "say", "|")+"|nope", refuse(unknownVerb, 15, 0))
	s.cmd(repeated(15, "say", ";")+";nope", refuse(unknownVerb, 15, 0))
	s.cmd(repeated(16, "say", "|")+"|nope", many)
	// 256 words, word 0 of each stage included.
	s.cmd("say "+repeated(255, "a", " "), reads)
	s.cmd("say "+repeated(256, "a", " "), many)
	s.cmd("say "+repeated(127, "a", " ")+"|say "+repeated(127, "a", " "), reads)
	s.cmd("say "+repeated(127, "a", " ")+"|say "+repeated(128, "a", " "), many)
	s.cmd("say "+repeated(127, "a", " ")+";say "+repeated(127, "a", " "), reads)
	s.cmd("say "+repeated(128, "a", " ")+";say "+repeated(127, "a", " "), many)
	s.cmd("say "+repeated(255, "''", " "), reads)
	s.cmd("say "+repeated(256, "''", " "), many)
	s.cmd("say "+repeated(255, "a", " ")+" 2>&1", reads)
	// A word of 4,096 bytes.
	long := strings.Repeat("a", 4096)
	s.cmd("say "+long, reads)
	s.cmd("say "+long+"a", many)
	s.cmd("say '"+long+"'", reads)
	s.cmd("say '"+long+"'b", many)
	s.cmd(long, refuse(unknownVerb, 0, 0))
	s.cmd(long+"a", many)
	s.cmd("say b;say c|say d "+long+"a", many)
	s.cmd("say "+strings.Repeat("\u00e9", 2048), reads)
	s.cmd("say "+strings.Repeat("\u00e9", 2048)+"a", many)

	// The load. A word "a" in a folder of 1,018 bytes has the load 1 + 3 + 1,018 + 1 + 1 = 1,024.
	folder := "/" + strings.Repeat("d", 1017)
	in := s.q
	in.Directory = folder
	ask := func(q question, command string, a answer) { q.Command = command; s.ask(q, a) }
	ask(in, "say "+repeated(32, "a", " "), reads)
	ask(in, "say "+repeated(31, "a", " ")+" aa", much)
	ask(in, "say "+repeated(33, "a", " "), much)
	ask(in, "say "+repeated(16, "a", " ")+"|say "+repeated(16, "a", " "), reads)
	ask(in, "say "+repeated(16, "a", " ")+"|say "+repeated(15, "a", " ")+" aa", much)
	ask(in, "say "+repeated(16, "a", " ")+";say "+repeated(16, "a", " ")+" ''", reads)
	ask(in, "say "+repeated(16, "a", " ")+";say "+repeated(17, "a", " "), much)
	// A word that starts with "/" doesn't get the folder: 1,021 bytes have the load 1,024.
	ask(in, "say "+repeated(31, "a", " ")+" /"+strings.Repeat("b", 1020), reads)
	ask(in, "say "+repeated(31, "a", " ")+" /"+strings.Repeat("b", 1021), much)
	// Without a folder a word of n times "=" has n candidates, and at most 65 of them count.
	// 170 of them: the first 65 have 170 to 106 bytes, that is 65 x 138 + 65 x 3 = 9,165.
	eq := strings.Repeat("=", 170)
	three := "say " + eq + " " + eq + " " + eq + " " // 27,495, so 5,273 are left
	ask(s.q, three+"/"+strings.Repeat("b", 4095)+" /"+strings.Repeat("b", 1170), refuse(netLimit, 0, 1))
	ask(s.q, three+"/"+strings.Repeat("b", 4095)+" /"+strings.Repeat("b", 1171), much)
	// Word 0 has no load.
	ask(in, long+" "+repeated(32, "a", " "), refuse(unknownVerb, 0, 0))
	// Several places in one word: "a=b" has the candidates "a=b" and "b".
	// 8 + 1,020 + ... : (3+3+1018+1+3) + (1+3+1018+1+1) = 2,052 for each word. 15 of them are 30,780.
	ask(in, "say "+repeated(15, "a=b", " ")+" a /"+strings.Repeat("b", 960), reads)
	ask(in, "say "+repeated(15, "a=b", " ")+" a /"+strings.Repeat("b", 961), much)
	// The address of a URL is no candidate: "a://b" counts once, 5 + 3 + 1,018 + 1 + 5 = 1,032.
	ask(in, "say "+repeated(30, "a://b", " ")+" a /"+strings.Repeat("b", 780), reads)
	ask(in, "say "+repeated(30, "a://b", " ")+" a /"+strings.Repeat("b", 781), much)
	// Too many words comes first.
	ask(in, "say "+repeated(256, "a", " "), many)
	ask(in, repeated(17, "say a a a", "|"), many)
	// Both come before the net and the reading.
	ask(in, "nope /demo/keys/a "+repeated(33, "a", " "), much)
	ask(in, "nope /demo/keys/a "+repeated(255, "a", " "), many)
}
