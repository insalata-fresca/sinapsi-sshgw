//go:build stage1oracle

package main

import (
	"encoding/binary"
	"fmt"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1gate"
)

// The expected values below are transcribed from docs/rattle-stage1-spec.md, not
// computed by the reference, so this suite also judges the reference.

func wantEval(verdict byte, canonical string) []byte {
	b := binary.BigEndian.AppendUint16([]byte{0, verdict}, uint16(len(canonical)))
	return append(b, canonical...)
}

func wantLexed(segments ...[]string) []byte {
	b := binary.BigEndian.AppendUint16([]byte{0, 0, 0}, uint16(len(segments)))
	for _, s := range segments {
		b = binary.BigEndian.AppendUint16(b, uint16(len(s)))
		for _, t := range s {
			b = binary.BigEndian.AppendUint16(b, uint16(len(t)))
			b = append(b, t...)
		}
	}
	return b
}

func wantAgg(decision, tier, kind, cause, lexCode byte, decisive uint16) []byte {
	return binary.BigEndian.AppendUint16([]byte{0, decision, tier, kind, cause, lexCode}, decisive)
}

const (
	allow, relative, badUTF8, wildcard, escapes, protected, notListed, denyRule, denylist = 0, 1, 2, 3, 4, 5, 6, 7, 8
	none                                                                                  = 0xFFFF
)

func seg(tokens ...string) []string { return tokens }

func repeat(s string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func pipeline(stages, perStage int) string {
	one := strings.TrimSpace(strings.Repeat("a ", perStage))
	return strings.Join(repeat(one, stages), "|")
}

func specCases() []Case {
	var cases []Case
	add := func(name string, request, want []byte) {
		cases = append(cases, Case{name, request, exact(want)})
	}

	base := gate.Stage1Policy{
		Protected:           []string{"/demo/dev/**", "**/.demo-keys/**"},
		Safe:                []string{"/demo/dev/null"},
		GlobalDeny:          []string{"**/secrets/**"},
		GlobalAllowOverride: []string{"**/app/**/*.conf"},
		Deny:                []string{"/demo/private/**"},
	}
	eval := func(p gate.Stage1Policy, path string, verdict byte, canonical string) {
		add(fmt.Sprintf("5.3 %q", path), stage1.EvaluateRequest(path, p), wantEval(verdict, canonical))
	}
	eval(base, "/demo/dev/null", allow, "/demo/dev/null")
	eval(base, "/DEMO/DEV/NULL", allow, "/DEMO/DEV/NULL")
	eval(base, "/demo/dev/null/", protected, "/demo/dev/null")
	eval(base, "/demo/dev/./null", protected, "/demo/dev/null")
	eval(base, "/demo/dev/null\n", protected, "/demo/dev/null\n")
	eval(base, "/demo/x/../.demo-keys/../ok", protected, "/demo/ok")
	eval(base, "/demo/secrets/token.txt", denylist, "/demo/secrets/token.txt")
	eval(base, "/demo/secrets/app/a/b.conf", allow, "/demo/secrets/app/a/b.conf")
	eval(base, "/a//b/./c/", allow, "/a/b/c")
	eval(base, "/a/..", allow, "/")
	eval(base, "/..", escapes, "")
	eval(base, "demo", relative, "")
	eval(base, "", relative, "")
	eval(base, "\xff", relative, "")
	eval(base, "/x\xff", badUTF8, "")
	eval(base, "/a]", wildcard, "")
	listed := base
	listed.Allow = []string{"/demo/**"}
	eval(listed, "/demo/secrets/token.txt", allow, "/demo/secrets/token.txt")
	eval(listed, "/demo/private/x", denyRule, "/demo/private/x")
	eval(listed, "/other", notListed, "/other")
	eval(listed, "/demo/dev/tty", protected, "/demo/dev/tty")

	// Section 4 table, probed through the protected list. The two empty-glob
	// inputs are relative paths, so the protocol cannot reach that row.
	for _, g := range []struct {
		glob, input, canonical string
		match                  bool
	}{
		{"/demo/**", "/demo/a\nb", "/demo/a\nb", false},
		{"/demo/*", "/demo/a\nb", "/demo/a\nb", true},
		{"/demo/**", "/demo/a\n", "/demo/a\n", true},
		{"/demo/**", "/demo/a\n\n", "/demo/a\n\n", false},
		{"/demo/*", "/demo/", "/demo", true},
		{"**/x", "/x", "/x", true},
		{"/demo/?", "/demo/\U0001F600", "/demo/\U0001F600", false},
		{"/demo/??", "/demo/\U0001F600", "/demo/\U0001F600", true},
		{"**/*.key", "/demo/a.\u212Aey", "/demo/a.\u212Aey", true},
		{"/i", "/\u0130", "/\u0130", false},
		{"/DEMO/A", "/demo/a", "/demo/a", true},
	} {
		verdict := byte(allow)
		if g.match {
			verdict = protected
		}
		add(fmt.Sprintf("4 glob %q input %q", g.glob, g.input),
			stage1.EvaluateRequest(g.input, gate.Stage1Policy{Protected: []string{g.glob}}),
			wantEval(verdict, g.canonical))
	}

	lex := func(command string, want []byte) {
		add(fmt.Sprintf("6.2 %q", command), stage1.LexRequest(command), want)
	}
	lexErr := func(command string, code, detail byte) { lex(command, []byte{0, code, detail}) }
	lex(`a "\\" b`, wantLexed(seg("a", `\`, "b")))
	lex(`a"\q"`, wantLexed(seg(`a\q`)))
	lexErr(`a"\$"`, 0x02, '$')
	lexErr("a\"`\"", 0x02, '`')
	lexErr(`a"\""`, 0x01, 0)
	lex(`a"b"c '' d`, wantLexed(seg("abc", "", "d")))
	lex(`""#`, wantLexed(seg("#")))
	lexErr("#a", 0x07, 0)
	lex("a#b", wantLexed(seg("a#b")))
	lex("cat f 2>/dev/null | wc", wantLexed(seg("cat", "f"), seg("wc")))
	lex("a >\t/dev/null", wantLexed(seg("a")))
	lex("a >>/dev/null|b", wantLexed(seg("a"), seg("b")))
	lex("a >&2", wantLexed(seg("a")))
	lex("a &>/dev/null", wantLexed(seg("a")))
	lexErr("a &>&1", 0x03, 0)
	lexErr("a x>/dev/null", 0x06, 0)
	lexErr(`"a">/dev/null`, 0x06, 0)
	lexErr("a 1>2", 0x06, 0)
	lexErr("a >/dev/null;", 0x06, 0)
	lexErr("a >/dev/nul", 0x06, 0)
	lexErr("a >", 0x06, 0)
	lexErr("a||b", 0x05, 0)
	lexErr("| a", 0x05, 0)
	lexErr("a |", 0x0A, 0)
	lexErr("ls * ;", 0x04, 0)
	lexErr("ls *|", 0x0A, 0)
	lexErr("ls ~", 0x0B, 0)
	lexErr("a=~", 0x0B, 0)
	lex("'x'~", wantLexed(seg("x~")))
	lex("ls \xff\xfe", wantLexed(seg("ls", "\xff\xfe")))
	lex("a\x00b", wantLexed(seg("a\x00b")))
	lex("", wantLexed())
	lex("2>/dev/null", wantLexed())
	lexErr("a 'b", 0x09, 0)
	for _, c := range []byte("<(){}`$\\\n\r") {
		lexErr("a "+string([]byte{c}), 0x08, c)
	}

	agg := func(name, command string, raw byte, classes []byte, want []byte) {
		add("6.4 "+name, stage1.AggregateRequest(command, raw, classes), want)
	}
	agg("approval example", "a|b|c", 0, []byte{0, 2, 1}, wantAgg(1, 2, 0, 0, 0, 2))
	agg("secret example", "a|b|c", 0, []byte{4, 1, 5}, wantAgg(0, 3, 1, 0, 0, 2))
	agg("all read", "a|b", 1, []byte{0, 0}, wantAgg(2, 0, 0, 0, 0, none))
	agg("first classification deny", "a|b|c", 0, []byte{3, 4, 2}, wantAgg(0, 3, 2, 0, 0, 0))
	agg("secret after forbidden stops", "a|b|c", 0, []byte{3, 5, 5}, wantAgg(0, 3, 1, 0, 0, 1))
	agg("reversible", "a|b", 0, []byte{1, 0}, wantAgg(1, 1, 0, 0, 0, 0))
	agg("invalid utf8", "a\xff", 1, []byte{0}, wantAgg(0, 3, 2, 1, 0, none))
	agg("blank", " \t\u2003\n", 1, nil, wantAgg(0, 3, 2, 2, 0, none))
	agg("empty", "", 0, nil, wantAgg(0, 3, 2, 2, 0, none))
	agg("expansion is secret", "ls *", 0, nil, wantAgg(0, 3, 1, 3, 0x0B, none))
	agg("lex error", "a;b", 0, []byte{0}, wantAgg(0, 3, 2, 3, 0x04, none))
	agg("lex error with raw hit", "a;b", 1, nil, wantAgg(0, 3, 1, 3, 0x04, none))
	agg("no segments", "2>/dev/null", 1, []byte{0}, wantAgg(0, 3, 2, 4, 0, none))

	// Section 7: statuses, precedence and caps.
	st := func(name string, request []byte, status byte) { add("7 "+name, request, []byte{status}) }
	ok := func(name string, request, want []byte) { add("7 "+name, request, want) }
	cat := func(b []byte, extra ...byte) []byte { return append(append([]byte{}, b...), extra...) }
	cut := func(b []byte) []byte { return b[:len(b)-1] }

	st("opcode 0", []byte{0x00}, 2)
	st("opcode 4 with payload", []byte{0x04, 0xFF, 0xFF, 0xFF}, 2)
	st("opcode ff", []byte{0xFF}, 2)
	for _, op := range []byte{1, 2, 3} {
		st(fmt.Sprintf("opcode %d without payload", op), []byte{op}, 1)
	}
	var empty gate.Stage1Policy
	evalReq := stage1.EvaluateRequest("/a", empty)
	lexReq := stage1.LexRequest("a")
	aggReq := stage1.AggregateRequest("a", 0, []byte{0})
	for _, r := range []struct {
		name string
		b    []byte
	}{{"evaluate", evalReq}, {"lex", lexReq}, {"aggregate", aggReq}} {
		st(r.name+" trailing byte", cat(r.b, 0), 1)
		st(r.name+" truncated", cut(r.b), 1)
	}
	st("length past end", []byte{2, 0xFF, 0xFF, 'a'}, 1)
	st("rawSecretHit 2", stage1.AggregateRequest("a", 2, []byte{0}), 1)
	st("class 6", stage1.AggregateRequest("a", 0, []byte{6}), 1)
	st("class 6 never reached", stage1.AggregateRequest("", 0, []byte{5, 6}), 1)
	st("class 6 beats cap", stage1.AggregateRequest(strings.Repeat("a", 24577), 0, []byte{6}), 1)
	st("trailing beats cap", cat(stage1.LexRequest(strings.Repeat("a", 24577)), 0), 1)

	ok("path 4096", stage1.EvaluateRequest("/"+strings.Repeat("a", 4095), empty), wantEval(allow, "/"+strings.Repeat("a", 4095)))
	st("path 4097", stage1.EvaluateRequest("/"+strings.Repeat("a", 4096), empty), 3)
	st("relative path 4097", stage1.EvaluateRequest(strings.Repeat("a", 4097), empty), 3)
	g256, g257 := strings.Repeat("g", 256), strings.Repeat("g", 257)
	ok("glob 256", stage1.EvaluateRequest("/a", gate.Stage1Policy{Deny: []string{g256}}), wantEval(allow, "/a"))
	for i, p := range []gate.Stage1Policy{
		{Protected: []string{g257}}, {Safe: []string{g257}}, {GlobalDeny: []string{g257}},
		{GlobalAllowOverride: []string{g257}}, {Allow: []string{g257}}, {Deny: []string{g257}},
	} {
		st(fmt.Sprintf("entry 257 in list %d", i), stage1.EvaluateRequest("/a", p), 3)
	}
	spread := gate.Stage1Policy{Protected: repeat("x", 100), GlobalDeny: repeat("x", 100), Deny: repeat("x", 56)}
	ok("256 globs", stage1.EvaluateRequest("/a", spread), wantEval(allow, "/a"))
	spread.GlobalAllowOverride = []string{"x"}
	st("257 globs", stage1.EvaluateRequest("/a", spread), 3)
	ok("32 safe", stage1.EvaluateRequest("/a", gate.Stage1Policy{Safe: repeat("x", 32)}), wantEval(allow, "/a"))
	st("33 safe", stage1.EvaluateRequest("/a", gate.Stage1Policy{Safe: repeat("x", 33)}), 3)
	for _, s := range []string{"/A", "/a\n", "\x7f", "\x1f", "/\u00E9", "\xff"} {
		st(fmt.Sprintf("bad safe %q", s), stage1.EvaluateRequest("/a", gate.Stage1Policy{Safe: []string{s}}), 4)
	}
	st("bad glob", stage1.EvaluateRequest("/a", gate.Stage1Policy{Allow: []string{"\xff"}}), 4)
	st("surrogate glob", stage1.EvaluateRequest("/a", gate.Stage1Policy{Deny: []string{"\xed\xa0\x80"}}), 4)
	st("bad policy beats relative path", stage1.EvaluateRequest("a", gate.Stage1Policy{Protected: []string{"\xc0\xaf"}}), 4)
	st("cap beats bad policy", stage1.EvaluateRequest("/a", gate.Stage1Policy{Protected: []string{"\xff"}, Deny: []string{g257}}), 3)

	long := strings.Repeat("a", 24576)
	ok("command 24576", stage1.LexRequest(long), wantLexed(seg(long)))
	st("command 24577", stage1.LexRequest(long+"a"), 3)
	st("aggregate command 24577", stage1.AggregateRequest(long+"a", 0, nil), 3)
	st("64 classes mismatch", stage1.AggregateRequest("a", 0, make([]byte, 64)), 5)
	st("65 classes", stage1.AggregateRequest("", 0, make([]byte, 65)), 3)
	ok("64 segments", stage1.LexRequest(pipeline(64, 1)), wantLexed(func() (s [][]string) {
		for range 64 {
			s = append(s, seg("a"))
		}
		return s
	}()...))
	st("65 segments", stage1.LexRequest(pipeline(65, 1)), 3)
	st("65 segments aggregate", stage1.AggregateRequest(pipeline(65, 1), 0, nil), 3)
	ok("512 tokens", stage1.LexRequest(pipeline(1, 512)), wantLexed(repeat("a", 512)))
	st("513 tokens", stage1.LexRequest(pipeline(1, 513)), 3)
	st("513 tokens aggregate", stage1.AggregateRequest(pipeline(1, 513), 0, []byte{0}), 3)
	ok("lex error outranks segment cap", stage1.LexRequest(pipeline(65, 1)+";"), []byte{0, 0x04, 0})
	ok("expansion outranks token cap", stage1.LexRequest(pipeline(1, 513)+" *"), []byte{0, 0x0B, 0})
	st("class count short", stage1.AggregateRequest("a|b", 0, []byte{5}), 5)
	st("class count long", stage1.AggregateRequest("a", 0, []byte{0, 0}), 5)

	// Section 10 items 1, 2 and 7.
	both := gate.Stage1Policy{GlobalDeny: []string{"/g/**"}, GlobalAllowOverride: []string{"/g/**", "/d/**"}, Deny: []string{"/d/**"}}
	eval(both, "/g/x", allow, "/g/x")
	eval(both, "/d/x", allow, "/d/x")
	lex("]", wantLexed(seg("]")))
	lexErr("a[", 0x0B, 0)
	return cases
}
