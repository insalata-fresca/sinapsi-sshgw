//go:build stage1oracle

package main

import (
	"math/rand/v2"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/stage1gate"
)

// generator draws requests from a PCG stream, which is stable across Go releases.
type generator struct{ *rand.Rand }

func newGenerator(seed uint64) generator {
	return generator{rand.New(rand.NewPCG(seed, 0x5354414745312121))}
}

func (g generator) pick(s []string) string { return s[g.IntN(len(s))] }

func (g generator) chance(percent int) bool { return g.IntN(100) < percent }

var (
	words = []string{"demo", "dev", "null", "app", "secrets", "private", ".demo-keys", "logs", "a", "b",
		"x.conf", "id_rsa", ".ssh", "etc", "shadow", "Demo", "NULL", "K.KEY", "k.key", "\u212Aey", "\u212A",
		"\u0130", "i", "I", "\u0131", "\u00C9t\u00E9", "\u03A3", "\u03C2", "\u1E9E", "\U0001F600", "\U00010400",
		"\U00010428", "a b", "a\n", "\nb", "\t", "x", "~", "#", "$", `\`, "[", "]", "{", "nul\n", "\x00", "-", "%2e"}
	invalidUTF8 = []string{"\xff", "\xc0\xaf", "\xed\xa0\x80", "\xf4\x90\x80\x80", "\xe2\x82", "\x80"}
)

func (g generator) segment() string {
	switch {
	case g.chance(8):
		return "."
	case g.chance(8):
		return ".."
	case g.chance(6):
		return ""
	}
	return g.pick(words)
}

func (g generator) path() string {
	var b strings.Builder
	if !g.chance(4) {
		b.WriteByte('/')
	}
	n := g.IntN(6)
	for i := range n {
		if i > 0 {
			b.WriteByte('/')
		}
		b.WriteString(g.segment())
	}
	if g.chance(10) {
		b.WriteByte('/')
	}
	if g.chance(6) {
		b.WriteByte('\n')
	}
	if g.chance(5) {
		b.WriteString(g.pick(invalidUTF8))
	}
	if g.chance(4) {
		b.WriteString(g.pick([]string{"*", "?", "[", "]"}))
	}
	return b.String()
}

// glob derives a rule from the path, so that rules often match or nearly match.
func (g generator) glob(path string) string {
	if g.chance(25) {
		return g.pick([]string{"**", "*", "?", "??", "**/*", "/demo/**", "/demo/*", "**/secrets/**", "**/*.key",
			"**/*.conf", "**/.demo-keys/**", "/demo/dev/**", "***", "****", "", "/", "**\n", "**/\u212A*", "**/i",
			"**/\u0130", "/demo/?", "/demo/??", "**/[a]*", `**\**`, "**/\U00010400", "**/\U00010428"})
	}
	runes := []rune(strings.ToValidUTF8(path, "?"))
	if g.chance(50) { // canonical spelling
		var stack []string
		for _, s := range strings.Split(string(runes), "/") {
			switch s {
			case "", ".":
			case "..":
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			default:
				stack = append(stack, s)
			}
		}
		runes = []rune("/" + strings.Join(stack, "/"))
	}
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		switch r := runes[i]; {
		case g.chance(6):
			b.WriteString("*")
		case g.chance(5):
			b.WriteString("**")
			i += g.IntN(6)
		case g.chance(5):
			b.WriteString("?")
		case g.chance(2):
			b.WriteString("??")
		case g.chance(5):
			b.WriteString(strings.ToUpper(string(r)))
		case r == 'k' && g.chance(30):
			b.WriteRune('\u212A')
		case g.chance(1):
		default:
			b.WriteRune(r)
		}
	}
	if g.chance(5) {
		b.WriteByte('\n')
	}
	out := b.String()
	if len(out) > stage1.MaxGlob {
		return "**"
	}
	return out
}

func (g generator) globs(path string, percent int) (out []string) {
	if !g.chance(percent) {
		return nil
	}
	for range 1 + g.IntN(3) {
		out = append(out, g.glob(path))
	}
	return out
}

func (g generator) evaluate() []byte {
	path := g.path()
	p := gate.Stage1Policy{
		Protected:           g.globs(path, 30),
		GlobalDeny:          g.globs(path, 35),
		GlobalAllowOverride: g.globs(path, 25),
		Allow:               g.globs(path, 30),
		Deny:                g.globs(path, 30),
	}
	if g.chance(20) {
		key := strings.ToLower(path)
		if g.chance(30) {
			key = strings.TrimSuffix(key, "/")
		}
		if strings.IndexFunc(key, func(r rune) bool { return r < 0x20 || r > 0x7E }) < 0 && len(key) <= stage1.MaxGlob {
			p.Safe = []string{key}
			p.Protected = append(p.Protected, g.glob(path))
		}
	}
	if g.chance(2) {
		p.Deny = append(p.Deny, g.pick(invalidUTF8))
	}
	if g.chance(2) {
		p.Safe = append(p.Safe, g.pick([]string{"/A", "a\n", "\u00E9"}))
	}
	if g.chance(1) {
		p.Allow = append(p.Allow, strings.Repeat("a", stage1.MaxGlob+1))
	}
	return stage1.EvaluateRequest(path, p)
}

var (
	plain = []string{"ls", "cat", "grep", "wc", "a", "-l", "/var/log/x", "f.txt", "x=1", "]", "a#b", "\u00E9", "\xff",
		"\x00", "-", "1", "22"}
	syntax = []string{" ", " ", " ", "\t", "|", "|", "'", `"`, "''", `""`, `"a b"`, `'a|;$'`, `"\\"`, `"\$"`, `\"`,
		`\`, ">", ">>", "2>", "1>", ">&", ">&1", "2>&1", "&>", "&", "&&", "||", ";", "<", "(", ")", "{", "}", "`",
		"$", "\n", "\r", "#", "~", "=~", "*", "?", "[", "/dev/null", "/dev/nul", "/dev/nulll", "2>/dev/null",
		">/dev/null", ">/dev/null|", "> \t/dev/null", "&>/dev/null", "x>", "$(", `"a\"b"`, `"\"`, " #c", " # ", "\"`\"", "\u2003", "\u00A0", "\u200B"}
)

// command mostly builds well-formed pipelines, then optionally breaks them.
func (g generator) command() string {
	var b strings.Builder
	wild := g.chance(55)
	for stage := range 1 + g.IntN(4) {
		if stage > 0 {
			b.WriteString(g.pick([]string{"|", " | ", "| "}))
		}
		for token := range 1 + g.IntN(4) {
			if token > 0 {
				b.WriteByte(' ')
			}
			switch {
			case g.chance(10):
				b.WriteString("'" + g.pick(words) + "'")
			case g.chance(6):
				b.WriteString(g.pick([]string{"2>/dev/null", ">/dev/null", "2>&1", ">&2", "&>/dev/null", ">> /dev/null"}))
			default:
				b.WriteString(g.pick(plain))
			}
			if wild && g.chance(20) {
				b.WriteString(g.pick(syntax))
			}
		}
	}
	s := b.String()
	if wild && g.chance(20) && len(s) > 0 {
		s = s[:g.IntN(len(s))] // hits the /dev/null and quote boundaries
	}
	return s
}

func (g generator) lexRequest() []byte {
	switch {
	case g.chance(2):
		return stage1.LexRequest(pipeline(62+g.IntN(5), 1))
	case g.chance(2):
		return stage1.LexRequest(pipeline(1+g.IntN(3), 170+g.IntN(90)))
	case g.chance(8):
		tail := "/dev/null"[:g.IntN(10)]
		return stage1.LexRequest(g.pick([]string{"a >", "a 2>", "a &>", "a >>", ">"}) + g.pick([]string{"", " ", "\t"}) +
			tail + g.pick([]string{"", "", "l", " ", "|b", ";", "\n"}))
	}
	return stage1.LexRequest(g.command())
}

func (g generator) aggregate() []byte {
	command := g.command()
	if g.chance(92) { // keep most aggregation cases past the UTF-8 check
		command = strings.ToValidUTF8(command, "\u00e9")
	}
	switch {
	case g.chance(4):
		command += g.pick(invalidUTF8)
	case g.chance(4):
		command = g.pick([]string{"", " ", "\t\n", "\u2028\u3000", "\u180E", "\u200B", "\u0085\u00A0"})
	}
	_, _, segments := gate.Stage1Lex(command)
	n := len(segments)
	if g.chance(6) {
		n = g.IntN(6)
	}
	mode := g.IntN(4)
	classes := make([]byte, n)
	for i := range classes {
		switch mode {
		case 0: // all read
		case 1:
			classes[i] = byte(g.IntN(3)) // read and approval tiers
		case 2:
			classes[i] = byte(g.IntN(5))
		default:
			classes[i] = byte(g.IntN(6))
		}
	}
	var raw byte
	if g.chance(20) {
		raw = 1
	}
	if g.chance(1) {
		raw = 2
	}
	if g.chance(1) {
		classes = append(classes, 6)
	}
	return stage1.AggregateRequest(command, raw, classes)
}

// structured returns one well-formed, or deliberately near-miss, request.
func (g generator) structured() []byte {
	switch n := g.IntN(100); {
	case n < 3:
		b := g.bytes(1 + g.IntN(20))
		if g.chance(70) {
			b[0] = byte(4 + g.IntN(252))
		}
		return b
	case n < 40:
		return g.evaluate()
	case n < 70:
		return g.lexRequest()
	default:
		return g.aggregate()
	}
}

func (g generator) bytes(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(g.IntN(256))
	}
	return b
}

// mutate damages the raw frame body. The result stays a legal frame length.
func (g generator) mutate(b []byte) []byte {
	b = append([]byte{}, b...)
	interesting := []byte{0, 1, 2, 3, 4, 5, 6, 9, 10, 13, '"', '\'', '*', '/', '>', '&', '|', '~', 0x7F, 0x80, 0xC0, 0xED, 0xFF}
	for range 1 + g.IntN(4) {
		if len(b) == 0 {
			break
		}
		i := g.IntN(len(b))
		switch g.IntN(7) {
		case 0:
			b[i] ^= 1 << g.IntN(8)
		case 1:
			b[i] = interesting[g.IntN(len(interesting))]
		case 2:
			b = b[:i]
		case 3:
			b = append(b[:i], append(g.bytes(1+g.IntN(4)), b[i:]...)...)
		case 4:
			b = append(b[:i], b[i+1:]...)
		case 5:
			j := i + g.IntN(min(32, len(b)-i))
			b = append(b[:j], append(append([]byte{}, b[i:j]...), b[j:]...)...)
		default:
			b[i] = byte(g.IntN(256))
		}
	}
	if len(b) == 0 {
		b = []byte{byte(g.IntN(4))}
	}
	return b[:min(len(b), stage1.MaxFrame)]
}

// fuzz returns the i-th differential fuzzing body: structured, mutated or noise.
func (g generator) fuzz() []byte {
	switch n := g.IntN(100); {
	case n < 40:
		return g.structured()
	case n < 92:
		return g.mutate(g.structured())
	case n < 99:
		b := g.bytes(1 + g.IntN(200))
		b[0] = byte(1 + g.IntN(3))
		return b
	default:
		b := g.bytes(1 + g.IntN(stage1.MaxFrame))
		b[0] = byte(1 + g.IntN(3))
		return b
	}
}
