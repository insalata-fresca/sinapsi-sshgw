package gate

// Stage 1 request readers and response writers follow the frozen wire format.
// All six path lists belong to the question, including the device exceptions.
import (
	"encoding/binary"
	"regexp"
	"strings"
	"unicode/utf8"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func appendBytes(b []byte, s string) []byte {
	return append(binary.BigEndian.AppendUint16(b, uint16(len(s))), s...)
}

type reader struct {
	b   []byte
	bad bool
}

func (r *reader) take(n int) []byte {
	if r.bad || n > len(r.b) {
		r.bad = true
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *reader) u8() byte {
	if b := r.take(1); b != nil {
		return b[0]
	}
	return 0
}

func (r *reader) u16() int {
	if b := r.take(2); b != nil {
		return int(binary.BigEndian.Uint16(b))
	}
	return 0
}

func (r *reader) str() string { return string(r.take(r.u16())) }

func (r *reader) list() []string {
	n := r.u16()
	var out []string
	for i := 0; i < n && !r.bad; i++ {
		out = append(out, r.str())
	}
	return out
}

// done reports structural validity, including the absence of trailing bytes.
func (r *reader) done() bool { return !r.bad && len(r.b) == 0 }

func Stage1(body []byte) []byte {
	if len(body) == 0 {
		return p.Refusal(p.StatusUnknownOpcode) // unreachable through framing
	}
	r := &reader{b: body[1:]}
	switch p.Op(body[0]) {
	case p.OpPaths:
		return evaluate(r)
	case p.OpWords:
		return lexCommand(r)
	case p.OpVerdict:
		return aggregate(r)
	}
	return p.Refusal(p.StatusUnknownOpcode)
}

func evaluate(r *reader) []byte {
	path := r.str()
	var lists [6][]string
	for i := range lists {
		lists[i] = r.list()
	}
	if !r.done() {
		return p.Refusal(p.StatusMalformed)
	}
	globLists := [][]string{lists[0], lists[2], lists[3], lists[4], lists[5]}
	total, over := 0, len(path) > p.MaxStage1Path || len(lists[1]) > p.MaxStage1Safe
	for _, list := range globLists {
		total += len(list)
		for _, g := range list {
			over = over || len(g) > p.MaxStage1Glob
		}
	}
	for _, s := range lists[1] {
		over = over || len(s) > p.MaxStage1Glob
	}
	if over || total > p.MaxStage1Globs {
		return p.Refusal(p.StatusLimit)
	}
	for _, list := range globLists {
		for _, g := range list {
			if !utf8.ValidString(g) {
				return p.Refusal(p.StatusBadPolicy)
			}
		}
	}
	for _, s := range lists[1] {
		if strings.IndexFunc(s, func(c rune) bool { return c < 0x20 || c > 0x7E || (c >= 'A' && c <= 'Z') }) >= 0 {
			return p.Refusal(p.StatusBadPolicy)
		}
	}
	var compiled [5][]*regexp.Regexp
	for i, list := range globLists {
		c, err := compileGlobs(list)
		if err != nil {
			return p.Refusal(p.StatusBadPolicy)
		}
		compiled[i] = c
	}
	policy := ReadFilePolicy{allow: compiled[3], deny: compiled[4]}
	safe := set(lists[1]...)
	canonical, v := policy.evaluate(path, compiled[0], safe, compiled[1], compiled[2])
	return appendBytes([]byte{byte(p.StatusOK), byte(v)}, canonical)
}

var PathReasons = [...]string{
	p.PathAllow:          "",
	p.PathRelative:       "remotePath must be an absolute path",
	p.PathInvalidUTF8:    "remotePath contains invalid UTF-8",
	p.PathWildcard:       "remotePath must not contain wildcard characters",
	p.PathEscapesRoot:    "remotePath escapes root or contains unresolved '..'",
	p.PathProtected:      "path blocked by read_file secret denylist",
	p.PathNotAllowlisted: "path not in read_file allowlist for this server",
	p.PathDenyRule:       "path blocked by read_file deny rule",
	p.PathDenylist:       "path blocked by read_file secret denylist",
}

func overOutputCaps(segments [][]string) bool {
	tokens := 0
	for _, s := range segments {
		tokens += len(s)
	}
	return len(segments) > p.MaxStages || tokens > p.MaxWords
}

func lexCommand(r *reader) []byte {
	command := r.str()
	if !r.done() {
		return p.Refusal(p.StatusMalformed)
	}
	if len(command) > p.MaxCommand {
		return p.Refusal(p.StatusLimit)
	}
	l := Words(command)
	code, detail, segments := l.Code, l.Detail, l.Stages
	out := []byte{byte(p.StatusOK), code, detail}
	if code != 0 {
		return out
	}
	if overOutputCaps(segments) {
		return p.Refusal(p.StatusLimit)
	}
	out = binary.BigEndian.AppendUint16(out, uint16(len(segments)))
	for _, s := range segments {
		out = binary.BigEndian.AppendUint16(out, uint16(len(s)))
		for _, token := range s {
			out = appendBytes(out, token)
		}
	}
	return out
}

func aggregate(r *reader) []byte {
	command := r.str()
	raw := r.u8()
	classBytes := r.take(r.u16())
	if !r.done() || raw > 1 {
		return p.Refusal(p.StatusMalformed)
	}
	classes := make([]p.Class, len(classBytes))
	for i, c := range classBytes {
		if c > byte(p.ClassSecret) {
			return p.Refusal(p.StatusMalformed)
		}
		classes[i] = p.Class(c)
	}
	if len(command) > p.MaxCommand || len(classes) > p.MaxStages {
		return p.Refusal(p.StatusLimit)
	}
	l := Words(command)
	if utf8.ValidString(command) && !isBlank(command) && l.Code == 0 && len(l.Stages) > 0 {
		if overOutputCaps(l.Stages) {
			return p.Refusal(p.StatusLimit)
		}
		if len(classes) != len(l.Stages) {
			return p.Refusal(p.StatusClassCount)
		}
	} else if len(l.Stages) == 0 {
		classes = nil
	}
	v := Aggregate(command, raw == 1, l.Code, classes)
	out := []byte{byte(p.StatusOK), v.Decision, v.Tier, v.DenyKind, v.Cause, v.LexCode}
	return binary.BigEndian.AppendUint16(out, uint16(v.Decisive))
}
