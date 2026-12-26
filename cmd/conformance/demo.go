//go:build linux

package main

import (
	"maps"
	"slices"
	"strings"
)

// An item is one question with the answer that has to come back.
type item struct {
	kind    string // "text" for the questions written by hand, and so on
	section string // the place in the specification
	note    string
	body    []byte
	want    []byte
}

// A set collects the questions that are written by hand from the text.
type set struct {
	items   []item
	section string
	q       question
}

func (s *set) in(section string) { s.section = section }

func (s *set) add(note string, body, want []byte) {
	s.items = append(s.items, item{"text", s.section, note, body, want})
}

// status asks a question that has to be refused as a whole.
func (s *set) status(note string, q question, st byte) { s.add(note, q.body(), status(st)) }

// ask sends a decide question.
func (s *set) ask(q question, a answer, checks ...check) {
	s.add("", q.body(), answerBody(q.ID, a, checks, true))
}

// cmd sends a command with the inputs that are set in s.q.
func (s *set) cmd(command string, a answer, checks ...check) {
	q := s.q
	q.Command = command
	s.ask(q, a, checks...)
}

// all sends several commands that have the same answer.
func (s *set) all(a answer, commands ...string) {
	for _, c := range commands {
		s.cmd(c, a)
	}
}

// Answers of decide. A stage or a word is named only where the text names it.
var reads = answer{dALLOW, cREAD, 0, 0, none, none, none}

func refuse(code byte, stage, word int, detail ...byte) answer {
	a := answer{Class: codes[code].class, Code: code, Stage: uint16(stage), Word: uint16(word), Ticket: none}
	if len(detail) > 0 {
		a.Detail = detail[0]
	}
	return a
}

func asks(class byte, stage int) answer {
	return answer{dAPPROVAL, class, 0, 0, uint16(stage), none, none}
}
func approved(class byte, stage, ticket int) answer {
	return answer{dALLOW, class, 0, 0, uint16(stage), none, uint16(ticket)}
}
func unasked(class byte, stage int, entry byte) answer {
	return answer{dALLOW, class, runsUnasked, entry, uint16(stage), none, none}
}

// Short forms for a table.
func words(s string) []string { return strings.Fields(s) }

func leaf(path string, low, high int, flags uint16, slots []arg, o ...option) node {
	return node{Path: words(path), Flags: flags, Min: uint16(low), Max: uint16(high), Slots: slots, Options: o}
}
func group(path string, flags uint16, o ...option) node {
	return node{Path: words(path), Kind: 1, Flags: flags, Options: o}
}
func (n node) eff(e byte) node { n.Effect = e; return n }

func args(a ...arg) []arg   { return a }
func path(flags byte) arg   { return arg{Kind: kPATH, Flags: flags} }
func word(w ...string) arg  { return arg{Kind: kWORD, Words: w} }
func host(w ...string) arg  { return arg{Kind: kHOST, Words: w} }
func url(w ...string) arg   { return arg{Kind: kURL, Words: w} }
func pattern(p ...part) arg { return arg{Kind: kPATTERN, Parts: p} }

var (
	number = arg{Kind: kNUMBER}
	text   = arg{Kind: kTEXT}
	listed = arg{Kind: kLISTED}
)

func (a arg) dash() arg { a.Flags |= aDASH; return a }

func bare(names string) (l []option) {
	for _, n := range words(names) {
		l = append(l, option{Name: n})
	}
	return
}
func opt(name string, mode byte, a arg) option { return option{Name: name, Mode: mode, Arg: a} }
func fl(name string, f byte) option            { return option{Name: name, Flags: f} }
func (o option) with(f byte) option            { o.Flags |= f; return o }
func (o option) eff(e byte) option             { o.Effect = e; return o }
func (o option) need(name string, plain ...string) option {
	o.Needs, o.Plain = name, plain
	return o
}

func plus[T any](l []T, more ...T) []T { return append(slices.Clone(l), more...) }

// demo returns the invented tools, lists and server that most questions use.
func demo() question {
	q := question{Op: opDecide, Context: "demo-1", Now: 1000}
	for i := range q.ID {
		q.ID[i] = byte(i + 1)
	}
	q.Policy = demoPolicy()
	q.Server = server{
		Units: []string{"demo.service", "other", "sshd.service"},
		Roots: []string{"/srv/demo", "/srv/more"},
	}
	q.Table = demoTable()
	return q
}

func demoPolicy() (p policy) {
	p[pPROTECTED] = []string{"/demo/keys/**", "**/.hidden/**", "**/secret.txt", "**/*.pem"}
	p[pSAFE] = []string{"/demo/keys/public.pem"}
	p[pGLOBALDENY] = []string{"**/private/**"}
	p[pOVERRIDE] = []string{"**/private/open/**", "/demo/closed/open"}
	p[pDENY] = []string{"/demo/closed/**"}
	p[pWALK] = []string{"/demo/log", "/demo/log/**"}
	p[pWRITABLE] = []string{"/srv/demo/**", "/srv/other/**"}
	p[pNOWRITE] = []string{"/srv/demo/fixed/**"}
	p[pWRITEWALK] = []string{"/srv/demo/tree/**"}
	p[pNOUPLOAD] = []string{"/srv/demo/bin/**"}
	p[pUNITDENY] = []string{"ssh*"}
	return
}

func demoTable() table {
	return table{VerbDirs: []string{"/usr/bin", "/opt/demo/bin"}, Nodes: []node{
		// Every word is text.
		leaf("say", 0, 512, nLITERAL, args(text)),
		leaf("one", 1, 1, nLITERAL, args(text)),
		// All modes, short and long.
		leaf("show", 0, 3, nDASHDASH|nINTERLEAVE|nSTDIN, args(path(0)), slices.Concat(bare("-a --all"), []option{
			fl("-b", oREPEAT), opt("-n", mEITHER, number), opt("-s", mSEPARATE, word("x", "y")),
			opt("-t", mATTACHED, text), opt("-o", mOPTIONAL, word("j", "k")), opt("-f", mEITHER, path(0)),
			opt("-N", mEITHER, number.dash()), opt("--num", mEITHER, number), opt("--sep", mSEPARATE, word("x", "y")),
			opt("--att", mATTACHED, text), opt("--opt", mOPTIONAL, word("j", "k")), opt("--neg", mSEPARATE, number.dash()),
			opt("--rep", mEITHER, number).with(oREPEAT), fl("--wipe", 0).eff(3), fl("-W", 0).eff(3),
			fl("-e", 0).eff(1), fl("-E", 0).eff(2)})...),
		leaf("strict", 1, 2, 0, args(text), slices.Concat(bare("-a"), []option{opt("-n", mEITHER, number)})...),
		leaf("wordy", 0, 1, nDASHDASH|nWORDSTYLE, args(text), slices.Concat(bare("-print"), []option{
			opt("-name", mSEPARATE, word("x")), opt("-x", mEITHER, number), opt("--long", mEITHER, number)})...),
		// Groups.
		group("grp", 0, bare("-g")...),
		leaf("grp list", 0, 1, 0, args(text), bare("-a")...),
		leaf("grp lit", 0, 2, nLITERAL, args(text)),
		leaf("grp bad", 0, 0, 0, nil).eff(3),
		group("grp set", nINTERLEAVE|nDASHDASH, bare("-g")...),
		leaf("grp set add", 1, 1, 0, args(text), bare("-a")...),
		group("grp set deep", 0),
		leaf("grp set deep do", 0, 0, 0, nil),
		group("bare", nBARE, bare("-b")...),
		leaf("bare go", 0, 1, 0, args(text)),
		leaf("orphan x", 0, 0, 0, nil),
		// Slots.
		leaf("two", 1, 4, 0, args(word("a"), word("b"))),
		leaf("four", 4, 6, 0, args(word("a"), word("b"), word("c"), word("d"))),
		leaf("ffirst", 2, 3, nINTERLEAVE, args(word("a"), word("b")), opt("-e", mEITHER, text).with(oFIRST), fl("-q", oFIRST), fl("-z", 0)),
		// Options that need another one.
		leaf("needy", 0, 1, nINTERLEAVE, args(text), fl("-j", 0), opt("-k", mEITHER, word("p", "q")).need("-j", "p"),
			fl("-l", 0).need("-j"), opt("-m", mOPTIONAL, word("p", "q")).need("-j", "p"),
			opt("-r", mSEPARATE, word("p", "q")).need("-j", "p").with(oREPEAT)),
		group("ngrp", 0, fl("-j", 0), fl("-l", 0).need("-j")),
		leaf("ngrp go", 0, 0, 0, nil, fl("-j", 0), fl("-l", 0).need("-j")),
		// Checks on a reading.
		leaf("wipe", 0, 1, 0, args(text)).eff(3),
		leaf("pick", 0, 1, nSELECTOR, args(text), fl("-a", 0), opt("-n", mEITHER, number).with(oSELECTOR)),
		group("pgrp", nSELECTOR, fl("-s", oSELECTOR)),
		leaf("pgrp go", 0, 0, 0, nil, fl("-t", oSELECTOR)),
		leaf("send", 0, 1, nSENDS, args(text)),
		leaf("fetch", 0, 1, 0, args(text), fl("-u", oSENDS)),
		group("sgrp", nSENDS),
		leaf("sgrp go", 0, 0, 0, nil),
		leaf("psend", 0, 0, nSENDS|nSELECTOR, nil),
		leaf("walk", 0, 2, nPIPE|nSTDIN, args(path(aTARGET)), fl("-r", oRECURSES), fl("-L", oFOLLOWS), opt("-d", mEITHER, path(aTARGET)), opt("-p", mEITHER, path(0))),
		leaf("tree", 0, 3, nRECURSES, args(path(aTARGET)), fl("-L", oFOLLOWS)),
		group("tgrp", nRECURSES|nPIPE),
		leaf("tgrp go", 0, 1, 0, args(path(aTARGET))),
		// Writes.
		leaf("put", 1, 4, nINTERLEAVE, args(path(aWRITE)), fl("-a", 0), fl("-v", 0), opt("-m", mEITHER, text), opt("-c", mOPTIONAL, text)).eff(1),
		leaf("del", 1, 4, 0, args(path(aWRITE)), fl("-f", 0)).eff(2),
		leaf("copy", 2, 2, nINTERLEAVE, args(path(aWRITE), path(aWRITE|aFOLDER)), opt("-t", mEITHER, path(aWRITE|aFOLDER)).with(oFIRST).eff(2)).eff(2),
		leaf("rtree", 1, 2, nRECURSES, args(path(aWRITE|aTARGET))).eff(2),
		leaf("ship", 1, 1, nSENDS, args(path(aWRITE))).eff(1),
		leaf("mark", 0, 1, 0, args(text)).eff(1),
		leaf("drop", 0, 1, 0, args(text)).eff(2),
		group("gw", 0, fl("-g", 0)),
		group("gw set", 0),
		leaf("gw set go", 0, 1, 0, args(text)).eff(1),
		leaf("unit", 1, 1, nDASHDASH, args(listed)).eff(2),
		// One leaf for each kind.
		leaf("kpath", 1, 1, nDASHDASH, args(path(0))),
		leaf("knumber", 1, 1, nDASHDASH, args(number)),
		leaf("kword", 1, 1, nDASHDASH, args(word("alpha", "beta", "a b", "last"))),
		leaf("knone", 1, 1, nDASHDASH, args(word())),
		leaf("khost", 1, 1, nDASHDASH, args(host("@", "+"))),
		leaf("kurl", 1, 1, nDASHDASH, args(url("http", "https", "FTP"))),
		leaf("ktext", 1, 1, nDASHDASH, args(text)),
		leaf("klisted", 1, 1, nDASHDASH, args(listed)),
	}}
}

func sorted(l map[string]answer) []string { return slices.Sorted(maps.Keys(l)) }
