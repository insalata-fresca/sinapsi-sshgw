package commands

import (
	"encoding/binary"
)

const (
	MaxFrameLen = 262144
	OpAnalyze   = 0x01

	StatusOK            = 0x00
	StatusMalformed     = 0x01
	StatusUnknownOpcode = 0x02
	StatusLimitExceeded = 0x03
	StatusBadTable      = 0x04

	ClassRead         = 0
	ClassReversible   = 1
	ClassIrreversible = 2
	ClassForbidden    = 3
	ClassUnknown      = 4

	CodeUnderstood         = 0x00
	CodeUnknownVerb        = 0x01
	CodeVerbDirectory      = 0x02
	CodeUnknownSubcommand  = 0x03
	CodeMissingSubcommand  = 0x04
	CodeUnknownOption      = 0x05
	CodeUnexpectedValue    = 0x06
	CodeMissingValue       = 0x07
	CodeValueForm          = 0x08
	CodeOptionLikeValue    = 0x09
	CodeRepeatedOption     = 0x0A
	CodeDashDashRefused    = 0x0B
	CodeOptionAfterOperand = 0x0C
	CodeBadArgument        = 0x0D
	CodeTooFewOperands     = 0x0E
	CodeTooManyOperands    = 0x0F
	CodeCandidateLimit     = 0x10
	CodeForbiddenEffect    = 0x11
	CodeSelectorMissing    = 0x12
	CodeSendsAfterPipe     = 0x13
	CodeFollowsLinks       = 0x14
	CodeNoTarget           = 0x15

	WordNone uint16 = 0xFFFF

	KindLeaf  uint8 = 0
	KindGroup uint8 = 1

	NodeDashDash      uint8 = 1 << 0
	NodeInterleave    uint8 = 1 << 1
	NodeWordStyle     uint8 = 1 << 2
	NodeStdin         uint8 = 1 << 3
	NodeSends         uint8 = 1 << 4
	NodeRecurses      uint8 = 1 << 5
	NodeNeedsSelector uint8 = 1 << 6
	NodePipeStdin     uint8 = 1 << 7

	ModeNone     uint8 = 0
	ModeAttached uint8 = 1
	ModeSeparate uint8 = 2
	ModeEither   uint8 = 3
	ModeOptional uint8 = 4

	OptRepeatable uint8 = 1 << 0
	OptSends      uint8 = 1 << 1
	OptRecurses   uint8 = 1 << 2
	OptFollows    uint8 = 1 << 3
	OptSelector   uint8 = 1 << 4
	OptFillsFirst uint8 = 1 << 5

	ArgPath   uint8 = 1
	ArgNumber uint8 = 2
	ArgWord   uint8 = 3
	ArgHost   uint8 = 4
	ArgURL    uint8 = 5
	ArgText   uint8 = 6

	ArgTarget uint8 = 1 << 0

	PathRecursive uint8 = 1 << 0

	maxVerbDirs        = 8
	maxVerbDirLen      = 256
	maxNodes           = 512
	maxPathWords       = 4
	maxNodeOptions     = 128
	maxTotalOptions    = 4096
	maxPathWordLen     = 64
	maxOptNameLen      = 64
	maxArgWordLen      = 64
	maxNodeSlots       = 4
	maxArgSepsLen      = 4
	maxArgWords        = 64
	maxTotalArgWords   = 2048
	maxStages          = 16
	maxTotalStageWords = 512
	maxStageWordLen    = 4096
	maxTotalStageBytes = 24576
	maxCandidates      = 64
	maxNodeOperands    = 512
)

type Arg struct {
	Kind  uint8
	Flags uint8
	Seps  string
	Words []string
}

type Option struct {
	Name   string
	Mode   uint8
	Effect uint8
	Flags  uint8
	Arg    Arg
	Index  int
}

type Node struct {
	Path      []string
	Kind      uint8
	Effect    uint8
	Flags     uint8
	Min       uint16
	Max       uint16
	Slots     []Arg
	Options   []Option
	optMap    map[string]*Option
	shortOpts [128]*Option
}

type nodeKey struct {
	n uint8
	p [maxPathWords]string
}

func makeNodeKey(parts []string) nodeKey {
	var k nodeKey
	k.n = uint8(len(parts))
	copy(k.p[:], parts)
	return k
}

type Table struct {
	VerbDirs       []string
	Nodes          []Node
	hasRootVerbDir bool
	verbDirSet     map[string]struct{}
	nodeMap        map[nodeKey]*Node
}

type PathEntry struct {
	Word   uint16
	Offset uint16
	Flags  uint8
}

type StageResult struct {
	Class  uint8
	Code   uint8
	Detail uint8
	Word   uint16
	Paths  []PathEntry
}

// Process is the pure core function from one request body to one response body.
func Process(body []byte) []byte {
	if len(body) == 0 {
		return []byte{StatusMalformed}
	}
	if body[0] != OpAnalyze {
		return []byte{StatusUnknownOpcode}
	}

	d := decoder{buf: body, pos: 1}
	table, stages, ok := d.decodeRequest()
	if !ok {
		return []byte{StatusMalformed}
	}
	if d.limitExceeded {
		return []byte{StatusLimitExceeded}
	}
	if !validateTable(&table) {
		return []byte{StatusBadTable}
	}

	results := make([]StageResult, len(stages))
	for i, stage := range stages {
		results[i] = evalStage(&table, stage, i)
	}
	return encodeOK(results)
}

type decoder struct {
	buf             []byte
	pos             int
	limitExceeded   bool
	totalOptions    int
	totalArgWords   int
	totalStageWords int
	totalStageBytes int
}

func (d *decoder) readU8() (uint8, bool) {
	if d.pos >= len(d.buf) {
		return 0, false
	}
	v := d.buf[d.pos]
	d.pos++
	return v, true
}

func (d *decoder) readU16() (uint16, bool) {
	if d.pos+2 > len(d.buf) {
		return 0, false
	}
	v := binary.BigEndian.Uint16(d.buf[d.pos : d.pos+2])
	d.pos += 2
	return v, true
}

func (d *decoder) readBytes(maxLen int) (string, bool) {
	n, ok := d.readU16()
	if !ok {
		return "", false
	}
	nn := int(n)
	if d.pos+nn > len(d.buf) {
		return "", false
	}
	raw := d.buf[d.pos : d.pos+nn]
	d.pos += nn
	if nn > maxLen {
		d.limitExceeded = true
	}
	if d.limitExceeded {
		return "", true
	}
	return string(raw), true
}

func (d *decoder) readArg() (Arg, bool) {
	var a Arg
	kind, ok := d.readU8()
	if !ok || kind < ArgPath || kind > ArgText {
		return a, false
	}
	flags, ok := d.readU8()
	if !ok || (flags&0xFE) != 0 {
		return a, false
	}
	seps, ok := d.readBytes(maxArgSepsLen)
	if !ok {
		return a, false
	}
	wCount, ok := d.readU16()
	if !ok {
		return a, false
	}
	wc := int(wCount)
	if wc > maxArgWords || d.totalArgWords+wc > maxTotalArgWords {
		d.limitExceeded = true
	}
	d.totalArgWords += wc
	var words []string
	if !d.limitExceeded && wc > 0 {
		words = make([]string, 0, wc)
	}
	for i := 0; i < wc; i++ {
		w, ok := d.readBytes(maxArgWordLen)
		if !ok {
			return a, false
		}
		if !d.limitExceeded {
			words = append(words, w)
		}
	}
	if !d.limitExceeded {
		a = Arg{Kind: kind, Flags: flags, Seps: seps, Words: words}
	}
	return a, true
}

func (d *decoder) readNode() (Node, bool) {
	var node Node
	pCount, ok := d.readU16()
	if !ok || pCount == 0 {
		return node, false
	}
	pc := int(pCount)
	if pc > maxPathWords {
		d.limitExceeded = true
	}
	var path []string
	if !d.limitExceeded {
		path = make([]string, 0, pc)
	}
	for i := 0; i < pc; i++ {
		w, ok := d.readBytes(maxPathWordLen)
		if !ok {
			return node, false
		}
		if !d.limitExceeded {
			path = append(path, w)
		}
	}

	kind, ok := d.readU8()
	if !ok || kind > KindGroup {
		return node, false
	}
	effect, ok := d.readU8()
	if !ok || effect > ClassForbidden {
		return node, false
	}
	flags, ok := d.readU8()
	if !ok {
		return node, false
	}
	minOp, ok := d.readU16()
	if !ok {
		return node, false
	}
	maxOp, ok := d.readU16()
	if !ok {
		return node, false
	}

	sCount, ok := d.readU16()
	if !ok {
		return node, false
	}
	sc := int(sCount)
	if sc > maxNodeSlots {
		d.limitExceeded = true
	}
	var slots []Arg
	if !d.limitExceeded && sc > 0 {
		slots = make([]Arg, 0, sc)
	}
	for i := 0; i < sc; i++ {
		arg, ok := d.readArg()
		if !ok {
			return node, false
		}
		if !d.limitExceeded {
			slots = append(slots, arg)
		}
	}

	oCount, ok := d.readU16()
	if !ok {
		return node, false
	}
	oc := int(oCount)
	if oc > maxNodeOptions || d.totalOptions+oc > maxTotalOptions {
		d.limitExceeded = true
	}
	d.totalOptions += oc
	var opts []Option
	if !d.limitExceeded && oc > 0 {
		opts = make([]Option, 0, oc)
	}
	for i := 0; i < oc; i++ {
		name, ok := d.readBytes(maxOptNameLen)
		if !ok {
			return node, false
		}
		mode, ok := d.readU8()
		if !ok || mode > ModeOptional {
			return node, false
		}
		optEff, ok := d.readU8()
		if !ok || optEff > ClassForbidden {
			return node, false
		}
		optFlags, ok := d.readU8()
		if !ok || (optFlags&0xC0) != 0 {
			return node, false
		}
		var optArg Arg
		if mode != ModeNone {
			optArg, ok = d.readArg()
			if !ok {
				return node, false
			}
		}
		if !d.limitExceeded {
			opts = append(opts, Option{
				Name:   name,
				Mode:   mode,
				Effect: optEff,
				Flags:  optFlags,
				Arg:    optArg,
				Index:  i,
			})
		}
	}

	if !d.limitExceeded {
		node = Node{
			Path:    path,
			Kind:    kind,
			Effect:  effect,
			Flags:   flags,
			Min:     minOp,
			Max:     maxOp,
			Slots:   slots,
			Options: opts,
		}
	}
	return node, true
}

func (d *decoder) decodeRequest() (Table, [][]string, bool) {
	var table Table

	vdCount, ok := d.readU16()
	if !ok {
		return table, nil, false
	}
	vdc := int(vdCount)
	if vdc > maxVerbDirs {
		d.limitExceeded = true
	}
	if !d.limitExceeded && vdc > 0 {
		table.VerbDirs = make([]string, 0, vdc)
	}
	for i := 0; i < vdc; i++ {
		s, ok := d.readBytes(maxVerbDirLen)
		if !ok {
			return table, nil, false
		}
		if !d.limitExceeded {
			table.VerbDirs = append(table.VerbDirs, s)
		}
	}

	nCount, ok := d.readU16()
	if !ok {
		return table, nil, false
	}
	nc := int(nCount)
	if nc > maxNodes {
		d.limitExceeded = true
	}
	if !d.limitExceeded && nc > 0 {
		table.Nodes = make([]Node, 0, nc)
	}
	for i := 0; i < nc; i++ {
		node, ok := d.readNode()
		if !ok {
			return table, nil, false
		}
		if !d.limitExceeded {
			table.Nodes = append(table.Nodes, node)
		}
	}

	stCount, ok := d.readU16()
	if !ok {
		return table, nil, false
	}
	stc := int(stCount)
	if stc > maxStages {
		d.limitExceeded = true
	}
	var stages [][]string
	if !d.limitExceeded && stc > 0 {
		stages = make([][]string, 0, stc)
	}
	for i := 0; i < stc; i++ {
		wCount, ok := d.readU16()
		if !ok || wCount == 0 {
			return table, nil, false
		}
		wc := int(wCount)
		if d.totalStageWords+wc > maxTotalStageWords {
			d.limitExceeded = true
		}
		d.totalStageWords += wc
		var words []string
		if !d.limitExceeded {
			words = make([]string, 0, wc)
		}
		for j := 0; j < wc; j++ {
			wLen, ok := d.readU16()
			if !ok {
				return table, nil, false
			}
			wl := int(wLen)
			if d.pos+wl > len(d.buf) {
				return table, nil, false
			}
			raw := d.buf[d.pos : d.pos+wl]
			d.pos += wl
			if wl > maxStageWordLen {
				d.limitExceeded = true
			}
			d.totalStageBytes += wl
			if d.totalStageBytes > maxTotalStageBytes {
				d.limitExceeded = true
			}
			if !d.limitExceeded {
				words = append(words, string(raw))
			}
		}
		if !d.limitExceeded {
			stages = append(stages, words)
		}
	}

	if d.pos != len(d.buf) {
		return table, nil, false
	}
	return table, stages, true
}

func validateTable(t *Table) bool {
	if len(t.VerbDirs) > 0 {
		t.verbDirSet = make(map[string]struct{}, len(t.VerbDirs))
	}
	for _, vd := range t.VerbDirs {
		if vd == "/" {
			t.hasRootVerbDir = true
			continue
		}
		if !isValidVerbDir(vd) {
			return false
		}
		t.verbDirSet[vd] = struct{}{}
	}

	t.nodeMap = make(map[nodeKey]*Node, len(t.Nodes))
	for i := range t.Nodes {
		node := &t.Nodes[i]
		for _, pw := range node.Path {
			if !isValidPathWord(pw) {
				return false
			}
		}
		key := makeNodeKey(node.Path)
		if _, exists := t.nodeMap[key]; exists {
			return false
		}
		t.nodeMap[key] = node

		for j := range node.Slots {
			if !validateArg(&node.Slots[j]) {
				return false
			}
		}

		wordStyle := (node.Flags & NodeWordStyle) != 0
		if len(node.Options) > 0 {
			node.optMap = make(map[string]*Option, len(node.Options))
		}
		hasFillsFirst := false
		for j := range node.Options {
			opt := &node.Options[j]
			if !isValidOptionName(opt.Name, wordStyle) {
				return false
			}
			if _, exists := node.optMap[opt.Name]; exists {
				return false
			}
			node.optMap[opt.Name] = opt
			if len(opt.Name) == 2 && opt.Name[0] == '-' && opt.Name[1] < 128 {
				node.shortOpts[opt.Name[1]] = opt
			}
			if (opt.Flags & OptFillsFirst) != 0 {
				hasFillsFirst = true
			}
			if opt.Mode != ModeNone && !validateArg(&opt.Arg) {
				return false
			}
		}

		if node.Kind == KindLeaf {
			if node.Min > node.Max || node.Max > maxNodeOperands {
				return false
			}
			if (len(node.Slots) == 0) != (node.Max == 0) {
				return false
			}
			if hasFillsFirst && len(node.Slots) < 2 {
				return false
			}
		} else {
			if node.Min != 0 || node.Max != 0 || len(node.Slots) != 0 || hasFillsFirst {
				return false
			}
		}
	}
	return true
}

func isValidVerbDir(s string) bool {
	if len(s) < 2 || s[0] != '/' {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 0x21 || s[i] > 0x7E {
			return false
		}
	}
	partStart := 1
	for i := 1; i <= len(s); i++ {
		if i == len(s) || s[i] == '/' {
			part := s[partStart:i]
			if len(part) == 0 || part == "." || part == ".." {
				return false
			}
			partStart = i + 1
		}
	}
	return true
}

func isValidPathWord(s string) bool {
	if len(s) == 0 || s[0] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x21 || c > 0x7E || c == '/' || c == '=' {
			return false
		}
	}
	return true
}

func isASCIIAlphaNum(c byte) bool {
	return (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
}

func isOptChar(c byte) bool {
	return isASCIIAlphaNum(c) || c == '.' || c == '_' || c == '-'
}

func isValidOptionName(name string, wordStyle bool) bool {
	if len(name) >= 2 && name[0] == '-' && name[1] == '-' {
		if len(name) < 3 || len(name) > 64 || name[2] == '-' {
			return false
		}
		for i := 2; i < len(name); i++ {
			if !isOptChar(name[i]) {
				return false
			}
		}
		return true
	}
	if wordStyle {
		if len(name) < 2 || len(name) > 63 || name[0] != '-' || !isASCIIAlphaNum(name[1]) {
			return false
		}
		for i := 2; i < len(name); i++ {
			if !isOptChar(name[i]) {
				return false
			}
		}
		return true
	}
	return len(name) == 2 && name[0] == '-' && isASCIIAlphaNum(name[1])
}

func validateArg(a *Arg) bool {
	if (a.Flags&ArgTarget) != 0 && a.Kind != ArgPath {
		return false
	}
	if len(a.Words) > 0 && a.Kind != ArgWord && a.Kind != ArgURL {
		return false
	}
	for _, w := range a.Words {
		if len(w) == 0 {
			return false
		}
	}
	return true
}

func encodeOK(results []StageResult) []byte {
	size := 1 + 2
	for i := range results {
		size += 1 + 1 + 1 + 2 + 2 + len(results[i].Paths)*5
	}
	out := make([]byte, 0, size)
	out = append(out, StatusOK)
	out = binary.BigEndian.AppendUint16(out, uint16(len(results)))
	for i := range results {
		r := &results[i]
		out = append(out, r.Class, r.Code, r.Detail)
		out = binary.BigEndian.AppendUint16(out, r.Word)
		out = binary.BigEndian.AppendUint16(out, uint16(len(r.Paths)))
		for _, p := range r.Paths {
			out = binary.BigEndian.AppendUint16(out, p.Word)
			out = binary.BigEndian.AppendUint16(out, p.Offset)
			out = append(out, p.Flags)
		}
	}
	return out
}
