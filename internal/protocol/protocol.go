// Package protocol encodes and decodes the messages of spec/protocol.md.
// Decoders accept exactly one spelling of a message: no extra bytes, no
// value out of range, no list above its limit.
package protocol

import (
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

const Version = 2

type Op byte

const (
	OpPaths    Op = 0x01
	OpWords    Op = 0x02
	OpVerdict  Op = 0x03
	OpCommands Op = 0x04
	OpWrites   Op = 0x05
	OpNames    Op = 0x06
	OpUploads  Op = 0x07
	OpParents  Op = 0x08
	OpHello    Op = 0x10
)

// Ops lists every question a core can answer, without hello.
var Ops = []Op{OpPaths, OpWords, OpVerdict, OpCommands, OpWrites, OpNames, OpUploads, OpParents}

var opNames = map[Op]string{
	OpPaths: "paths", OpWords: "words", OpVerdict: "verdict", OpCommands: "commands", OpWrites: "writes",
	OpNames: "names", OpUploads: "uploads", OpParents: "parents", OpHello: "hello",
}

func (o Op) String() string {
	if name, ok := opNames[o]; ok {
		return name
	}
	return "unknown"
}

type Status byte

const (
	StatusOK            Status = 0x00
	StatusMalformed     Status = 0x01
	StatusUnknownOpcode Status = 0x02
	StatusLimit         Status = 0x03
	StatusBadPolicy     Status = 0x04
	StatusClassCount    Status = 0x05
)

const (
	MaxStage1Frame = 65536
	MaxFrame       = 262144

	MaxCommand = 24576
	MaxPath    = 12288 // directories and paths, except in OpPaths
	MaxText    = 4096
	MaxEntries = 1024
	MaxStages  = 64
	MaxWords   = 512

	// Limits of Stage 1, section 7.3.
	MaxStage1Path  = 4096
	MaxStage1Glob  = 256
	MaxStage1Globs = 256
	MaxStage1Safe  = 32

	NoStage = 0xFFFF
)

var (
	ErrMalformed = errors.New("malformed core message")
	ErrLimit     = errors.New("core message above a limit")
)

// FrameLimit is the largest request body for an operation.
func FrameLimit(op Op) int {
	if op == OpPaths || op == OpWords || op == OpVerdict {
		return MaxStage1Frame
	}
	return MaxFrame
}

// writer collects the first error, so that a caller checks once.
type writer struct {
	b   []byte
	err error
}

func (w *writer) u8(v byte)    { w.b = append(w.b, v) }
func (w *writer) u16(v int)    { w.count(v, 0xFFFF) }
func (w *writer) u32(v uint32) { w.b = binary.BigEndian.AppendUint32(w.b, v) }

func (w *writer) count(v, limit int) {
	if v < 0 || v > limit || v > 0xFFFF {
		w.err = ErrLimit
		v = 0
	}
	w.b = binary.BigEndian.AppendUint16(w.b, uint16(v))
}

func (w *writer) flag(v bool) {
	if v {
		w.u8(1)
	} else {
		w.u8(0)
	}
}

func (w *writer) bytes(s string, limit int) {
	w.count(len(s), limit)
	if w.err == nil {
		w.b = append(w.b, s...)
	}
}

func (w *writer) list(values []string, entries, limit int) {
	w.count(len(values), entries)
	for _, v := range values {
		if w.err != nil {
			return
		}
		w.bytes(v, limit)
	}
}

func (w *writer) stages(stages [][]string) {
	w.count(len(stages), MaxStages)
	words := 0
	for _, stage := range stages {
		words += len(stage)
		if words > MaxWords {
			w.err = ErrLimit
		}
		if len(stage) == 0 {
			w.err = ErrMalformed
		}
		if w.err != nil {
			return
		}
		w.list(stage, MaxWords, MaxCommand)
	}
}

func (w *writer) done(limit int) ([]byte, error) {
	if w.err != nil {
		return nil, w.err
	}
	if len(w.b) > limit {
		return nil, ErrLimit
	}
	return w.b, nil
}

type reader struct {
	b   []byte
	err error
}

func (r *reader) take(n int) []byte {
	if r.err != nil {
		return nil
	}
	if n > len(r.b) {
		r.err = ErrMalformed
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

func (r *reader) u32() uint32 {
	if b := r.take(4); b != nil {
		return binary.BigEndian.Uint32(b)
	}
	return 0
}

func (r *reader) flag() bool { return r.enum(1) == 1 }

func (r *reader) enum(highest byte) byte {
	v := r.u8()
	if v > highest {
		r.err = ErrMalformed
		return 0
	}
	return v
}

// A limit never hides a malformed message: reading goes on, and a later
// ErrMalformed replaces ErrLimit.
func (r *reader) over(n, limit int) bool {
	return r.err == nil && n > limit
}

func (r *reader) text(limit int, over *bool) string {
	n := r.u16()
	*over = *over || r.over(n, limit)
	return string(r.take(n))
}

func (r *reader) list(entries, limit int, over *bool) []string {
	n := r.u16()
	*over = *over || r.over(n, entries)
	var out []string
	for i := 0; i < n && r.err == nil; i++ {
		out = append(out, r.text(limit, over))
	}
	return out
}

func (r *reader) stages(over *bool) [][]string {
	n := r.u16()
	*over = *over || r.over(n, MaxStages)
	words := 0
	var out [][]string
	for i := 0; i < n && r.err == nil; i++ {
		stage := r.list(MaxWords, MaxCommand, over)
		if len(stage) == 0 {
			r.err = ErrMalformed
		}
		words += len(stage)
		*over = *over || words > MaxWords
		out = append(out, stage)
	}
	return out
}

func (r *reader) done(over bool) error {
	switch {
	case r.err != nil:
		return r.err
	case len(r.b) != 0:
		return ErrMalformed
	case over:
		return ErrLimit
	}
	return nil
}

// Refusal is a response without a payload.
func Refusal(s Status) []byte { return []byte{byte(s)} }

// StatusFor maps a decoding error to the status a core answers with.
func StatusFor(err error) Status {
	if errors.Is(err, ErrLimit) {
		return StatusLimit
	}
	return StatusMalformed
}

// StatusError is a valid response that is not OK.
type StatusError struct{ Status Status }

func (e StatusError) Error() string {
	switch e.Status {
	case StatusMalformed:
		return "core refused: malformed question"
	case StatusUnknownOpcode:
		return "core refused: unknown operation"
	case StatusLimit:
		return "core refused: limit exceeded"
	case StatusBadPolicy:
		return "core refused: invalid rule list"
	case StatusClassCount:
		return "core refused: wrong number of classes"
	}
	return "core refused: unknown status"
}

func response(body []byte) (*reader, error) {
	if len(body) == 0 {
		return nil, ErrMalformed
	}
	if s := Status(body[0]); s != StatusOK {
		if len(body) != 1 || s > StatusClassCount {
			return nil, ErrMalformed
		}
		return nil, StatusError{s}
	}
	return &reader{b: body[1:]}, nil
}

func request(op Op) *writer { return &writer{b: []byte{byte(op)}} }
func answer() *writer       { return &writer{b: []byte{byte(StatusOK)}} }

// Lists are the six rule lists of OpPaths.
type Lists struct {
	Protected, Safe, GlobalDeny, GlobalAllowOverride, Allow, Deny []string
}

func (l Lists) all() [6][]string {
	return [6][]string{l.Protected, l.Safe, l.GlobalDeny, l.GlobalAllowOverride, l.Allow, l.Deny}
}

type PathVerdict byte

const (
	PathAllow PathVerdict = iota
	PathRelative
	PathInvalidUTF8
	PathWildcard
	PathEscapesRoot
	PathProtected
	PathNotAllowlisted
	PathDenyRule
	PathDenylist
)

// PathsRequest encodes OpPaths. It applies the limits of Stage 1.
func PathsRequest(path string, l Lists) ([]byte, error) {
	w := request(OpPaths)
	w.bytes(path, MaxStage1Path)
	globs := 0
	for i, list := range l.all() {
		if i == 1 {
			w.list(list, MaxStage1Safe, MaxStage1Glob)
			continue
		}
		globs += len(list)
		w.list(list, MaxStage1Globs, MaxStage1Glob)
	}
	if globs > MaxStage1Globs {
		w.err = ErrLimit
	}
	return w.done(MaxStage1Frame)
}

// DecodePaths checks that the canonical path fits the verdict.
func DecodePaths(body []byte) (PathVerdict, string, error) {
	r, err := response(body)
	if err != nil {
		return 0, "", err
	}
	over := false
	v := PathVerdict(r.enum(byte(PathDenylist)))
	canonical := r.text(MaxStage1Path, &over)
	if err := r.done(over); err != nil {
		return 0, "", err
	}
	refused := v >= PathRelative && v <= PathEscapesRoot
	if refused != (canonical == "") || !refused && !canonicalPath(canonical) {
		return 0, "", ErrMalformed
	}
	return v, canonical, nil
}

func canonicalPath(s string) bool {
	if s == "/" {
		return true
	}
	if s == "" || s[0] != '/' || !utf8.ValidString(s) || strings.ContainsAny(s, "*?[]") {
		return false
	}
	for rest := s; rest != ""; {
		end := slices.Index([]byte(rest[1:]), '/')
		segment := rest[1:]
		if end >= 0 {
			segment, rest = rest[1:1+end], rest[1+end:]
		} else {
			rest = ""
		}
		if segment == "" || segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func WordsRequest(command string) ([]byte, error) {
	w := request(OpWords)
	w.bytes(command, MaxCommand)
	return w.done(MaxStage1Frame)
}

// Lexed holds the answer of OpWords. Code 0 means that Stages is valid.
type Lexed struct {
	Code, Detail byte
	Stages       [][]string
}

const maxLexCode = 0x0B

func DecodeWords(body []byte) (Lexed, error) {
	r, err := response(body)
	if err != nil {
		return Lexed{}, err
	}
	over := false
	l := Lexed{Code: r.enum(maxLexCode), Detail: r.u8()}
	if l.Code == 0 {
		l.Stages = r.stages(&over)
	}
	switch l.Code {
	case 2:
		if l.Detail != '$' && l.Detail != '`' {
			return Lexed{}, ErrMalformed
		}
	case 8:
		if strings.IndexByte("<(){}`$\\\n\r", l.Detail) < 0 {
			return Lexed{}, ErrMalformed
		}
	default:
		if l.Detail != 0 {
			r.err = ErrMalformed
		}
	}
	if err := r.done(over); err != nil {
		return Lexed{}, err
	}
	return l, nil
}

type Class byte

const (
	ClassRead Class = iota
	ClassReversible
	ClassIrreversible
	ClassForbidden
	ClassUnknown
	ClassSecret
)

func VerdictRequest(command string, rawSecret bool, classes []Class) ([]byte, error) {
	w := request(OpVerdict)
	w.bytes(command, MaxCommand)
	w.flag(rawSecret)
	w.count(len(classes), MaxStages)
	for _, c := range classes {
		w.u8(byte(c))
	}
	return w.done(MaxStage1Frame)
}

const (
	Deny     = 0
	Approval = 1
	Allow    = 2

	TierRead         = 0
	TierReversible   = 1
	TierIrreversible = 2
	TierUnknown      = 3

	DenyNone           = 0
	DenySecretPath     = 1
	DenyClassification = 2

	CauseStages      = 0
	CauseInvalidUTF8 = 1
	CauseBlank       = 2
	CauseWords       = 3
	CauseNoStages    = 4
)

type Verdict struct {
	Decision, Tier, DenyKind, Cause, LexCode byte
	Decisive                                 int
}

// DecodeVerdict also refuses combinations that no core may answer.
func DecodeVerdict(body []byte) (Verdict, error) {
	r, err := response(body)
	if err != nil {
		return Verdict{}, err
	}
	v := Verdict{r.enum(Allow), r.enum(TierUnknown), r.enum(DenyClassification), r.enum(CauseNoStages), r.enum(maxLexCode), r.u16()}
	if err := r.done(false); err != nil {
		return Verdict{}, err
	}
	stage := v.Decisive != NoStage
	var ok bool
	switch v.Decision {
	case Allow:
		ok = v.Tier == TierRead && v.DenyKind == DenyNone && v.Cause == CauseStages && !stage
	case Approval:
		ok = (v.Tier == TierReversible || v.Tier == TierIrreversible) && v.DenyKind == DenyNone && v.Cause == CauseStages && stage
	case Deny:
		ok = v.Tier == TierUnknown && v.DenyKind != DenyNone && stage == (v.Cause == CauseStages)
		switch v.Cause {
		case CauseInvalidUTF8, CauseBlank, CauseNoStages:
			ok = ok && v.DenyKind == DenyClassification
		case CauseWords:
			ok = ok && (v.LexCode != 11 || v.DenyKind == DenySecretPath)
		}
	}
	if !ok || (v.LexCode != 0) != (v.Cause == CauseWords) || stage && v.Decisive >= MaxStages {
		return Verdict{}, ErrMalformed
	}
	return v, nil
}

// CommandsQuestion asks what each stage does.
type CommandsQuestion struct {
	Command, Directory string
	Allow, Deny        []string
	Stages             [][]string
}

func (q CommandsQuestion) Encode() ([]byte, error) {
	w := request(OpCommands)
	w.bytes(q.Command, MaxCommand)
	w.bytes(q.Directory, MaxPath)
	w.list(q.Allow, MaxEntries, MaxText)
	w.list(q.Deny, MaxEntries, MaxText)
	w.stages(q.Stages)
	return w.done(MaxFrame)
}

func DecodeCommandsQuestion(payload []byte) (CommandsQuestion, error) {
	r, over := &reader{b: payload}, false
	q := CommandsQuestion{
		Command: r.text(MaxCommand, &over), Directory: r.text(MaxPath, &over),
		Allow: r.list(MaxEntries, MaxText, &over), Deny: r.list(MaxEntries, MaxText, &over),
		Stages: r.stages(&over),
	}
	return q, r.done(over)
}

type StageAnswer struct {
	Class  Class
	Reason string
}

type CommandsAnswer struct {
	RawSecret       bool
	RawPath         string
	DirectorySecret bool
	DirectoryReason string
	Stages          []StageAnswer
}

func (a CommandsAnswer) Encode() ([]byte, error) {
	w := answer()
	w.flag(a.RawSecret)
	w.bytes(a.RawPath, 0xFFFF)
	w.flag(a.DirectorySecret)
	w.bytes(a.DirectoryReason, 0xFFFF)
	w.count(len(a.Stages), MaxStages)
	for _, s := range a.Stages {
		w.u8(byte(s.Class))
		w.bytes(s.Reason, 0xFFFF)
	}
	return w.done(MaxFrame)
}

// DecodeCommands needs the number of stages that the question had.
func DecodeCommands(body []byte, stages int) (CommandsAnswer, error) {
	r, err := response(body)
	if err != nil {
		return CommandsAnswer{}, err
	}
	over := false
	a := CommandsAnswer{RawSecret: r.flag(), RawPath: r.text(0xFFFF, &over)}
	a.DirectorySecret, a.DirectoryReason = r.flag(), r.text(0xFFFF, &over)
	n := r.u16()
	if n != stages {
		return CommandsAnswer{}, ErrMalformed
	}
	for i := 0; i < n && r.err == nil; i++ {
		s := StageAnswer{Class(r.enum(byte(ClassSecret))), r.text(0xFFFF, &over)}
		if (s.Class == ClassRead) != (s.Reason == "") {
			return CommandsAnswer{}, ErrMalformed
		}
		a.Stages = append(a.Stages, s)
	}
	if err := r.done(over); err != nil {
		return CommandsAnswer{}, err
	}
	if a.RawSecret != (a.RawPath != "") || a.DirectorySecret != (a.DirectoryReason != "") {
		return CommandsAnswer{}, ErrMalformed
	}
	return a, nil
}

// WritePolicy keeps the difference between a list that is not set (nil) and
// an empty one for Prefixes and Tokens.
type WritePolicy struct {
	Prefixes, Tokens, Units, Roots, SiteWords []string
}

type WritesQuestion struct {
	Command, Directory string
	Read               byte
	Allow, Deny        []string
	Policy             WritePolicy
}

func (q WritesQuestion) Encode() ([]byte, error) {
	w := request(OpWrites)
	w.bytes(q.Command, MaxCommand)
	w.bytes(q.Directory, MaxPath)
	if q.Read > Allow {
		return nil, ErrMalformed
	}
	w.u8(q.Read)
	w.list(q.Allow, MaxEntries, MaxText)
	w.list(q.Deny, MaxEntries, MaxText)
	w.flag(q.Policy.Prefixes != nil)
	w.list(q.Policy.Prefixes, MaxEntries, MaxText)
	w.flag(q.Policy.Tokens != nil)
	w.list(q.Policy.Tokens, MaxEntries, MaxText)
	w.list(q.Policy.Units, MaxEntries, MaxText)
	w.list(q.Policy.Roots, MaxEntries, MaxText)
	w.list(q.Policy.SiteWords, MaxEntries, MaxText)
	return w.done(MaxFrame)
}

func (r *reader) optionalList(over *bool) []string {
	set := r.flag()
	list := r.list(MaxEntries, MaxText, over)
	if !set && list != nil {
		r.err = ErrMalformed
	}
	if set && list == nil {
		list = []string{}
	}
	return list
}

func DecodeWritesQuestion(payload []byte) (WritesQuestion, error) {
	r, over := &reader{b: payload}, false
	q := WritesQuestion{
		Command: r.text(MaxCommand, &over), Directory: r.text(MaxPath, &over), Read: r.enum(Allow),
		Allow: r.list(MaxEntries, MaxText, &over), Deny: r.list(MaxEntries, MaxText, &over),
	}
	q.Policy = WritePolicy{
		Prefixes: r.optionalList(&over), Tokens: r.optionalList(&over), Units: r.list(MaxEntries, MaxText, &over),
		Roots: r.list(MaxEntries, MaxText, &over), SiteWords: r.list(MaxEntries, MaxText, &over),
	}
	return q, r.done(over)
}

type ChangedPath struct {
	Path           string
	AllowDirectory bool
}

type WritesAnswer struct {
	IsWrite    bool
	Refusal    string
	PathsKnown bool
	Paths      []ChangedPath
}

func (a WritesAnswer) Encode() ([]byte, error) {
	w := answer()
	w.flag(a.IsWrite)
	w.bytes(a.Refusal, 0xFFFF)
	w.flag(a.PathsKnown)
	w.count(len(a.Paths), MaxWords)
	for _, p := range a.Paths {
		w.bytes(p.Path, MaxCommand)
		w.flag(p.AllowDirectory)
	}
	return w.done(MaxFrame)
}

func DecodeWrites(body []byte) (WritesAnswer, error) {
	r, err := response(body)
	if err != nil {
		return WritesAnswer{}, err
	}
	over := false
	a := WritesAnswer{IsWrite: r.flag(), Refusal: r.text(0xFFFF, &over), PathsKnown: r.flag()}
	n := r.u16()
	over = over || r.over(n, MaxWords)
	for i := 0; i < n && r.err == nil; i++ {
		a.Paths = append(a.Paths, ChangedPath{r.text(MaxCommand, &over), r.flag()})
	}
	if err := r.done(over); err != nil {
		return WritesAnswer{}, err
	}
	if !a.IsWrite && a.Refusal != "" || a.PathsKnown != (a.IsWrite && a.Refusal == "") || !a.PathsKnown && len(a.Paths) > 0 {
		return WritesAnswer{}, ErrMalformed
	}
	for _, changed := range a.Paths {
		if !strings.HasPrefix(changed.Path, "/") {
			return WritesAnswer{}, ErrMalformed
		}
	}
	return a, nil
}

const (
	NameCredential = 1 << iota
	NamePackageFile
	NameRecordStore
	NameDeniedWord
)

func NamesRequest(path string, words []string) ([]byte, error) {
	w := request(OpNames)
	w.bytes(path, MaxPath)
	w.list(words, MaxEntries, MaxText)
	return w.done(MaxFrame)
}

func DecodeNamesQuestion(payload []byte) (path string, words []string, err error) {
	r, over := &reader{b: payload}, false
	path, words = r.text(MaxPath, &over), r.list(MaxEntries, MaxText, &over)
	return path, words, r.done(over)
}

func NamesAnswer(found byte) []byte { return []byte{byte(StatusOK), found} }

func DecodeNames(body []byte) (byte, error) {
	r, err := response(body)
	if err != nil {
		return 0, err
	}
	found := r.enum(NameCredential | NamePackageFile | NameRecordStore | NameDeniedWord)
	return found, r.done(false)
}

type UploadsQuestion struct {
	Path               string
	Allow, Deny, Words []string
}

func (q UploadsQuestion) Encode() ([]byte, error) {
	w := request(OpUploads)
	w.bytes(q.Path, MaxPath)
	w.list(q.Allow, MaxEntries, MaxText)
	w.list(q.Deny, MaxEntries, MaxText)
	w.list(q.Words, MaxEntries, MaxText)
	return w.done(MaxFrame)
}

func DecodeUploadsQuestion(payload []byte) (UploadsQuestion, error) {
	r, over := &reader{b: payload}, false
	q := UploadsQuestion{r.text(MaxPath, &over), r.list(MaxEntries, MaxText, &over), r.list(MaxEntries, MaxText, &over), r.list(MaxEntries, MaxText, &over)}
	return q, r.done(over)
}

type ParentsQuestion struct {
	File, Parent string
	Roots, Words []string
}

func (q ParentsQuestion) Encode() ([]byte, error) {
	w := request(OpParents)
	w.bytes(q.File, MaxPath)
	w.bytes(q.Parent, MaxPath)
	w.list(q.Roots, MaxEntries, MaxText)
	w.list(q.Words, MaxEntries, MaxText)
	return w.done(MaxFrame)
}

func DecodeParentsQuestion(payload []byte) (ParentsQuestion, error) {
	r, over := &reader{b: payload}, false
	q := ParentsQuestion{r.text(MaxPath, &over), r.text(MaxPath, &over), r.list(MaxEntries, MaxText, &over), r.list(MaxEntries, MaxText, &over)}
	return q, r.done(over)
}

// FlagAnswer answers OpUploads and OpParents.
func FlagAnswer(allowed bool) []byte {
	w := answer()
	w.flag(allowed)
	return w.b
}

func DecodeFlag(body []byte) (bool, error) {
	r, err := response(body)
	if err != nil {
		return false, err
	}
	allowed := r.flag()
	return allowed && r.err == nil && len(r.b) == 0, r.done(false)
}

type Hello struct {
	Protocol      int
	Name, Version string
	Rules         [32]byte
	MaxFrame      uint32
	Ops           []Op
}

func HelloRequest(rules [32]byte) []byte {
	w := request(OpHello)
	w.u16(Version)
	return append(w.b, rules[:]...)
}

func DecodeHelloQuestion(payload []byte) (version int, rules [32]byte, err error) {
	r := &reader{b: payload}
	version = r.u16()
	copy(rules[:], r.take(32))
	return version, rules, r.done(false)
}

func (h Hello) Encode() ([]byte, error) {
	if err := h.valid(); err != nil {
		return nil, err
	}
	w := answer()
	w.u16(h.Protocol)
	w.bytes(h.Name, 64)
	w.bytes(h.Version, 64)
	w.b = append(w.b, h.Rules[:]...)
	w.u32(h.MaxFrame)
	w.u16(len(h.Ops))
	for _, op := range h.Ops {
		w.u8(byte(op))
	}
	return w.done(MaxFrame)
}

func (h Hello) valid() error {
	if !label(h.Name) || !label(h.Version) || len(h.Ops) == 0 || h.MaxFrame < MaxStage1Frame || h.MaxFrame > MaxFrame {
		return ErrMalformed
	}
	last := Op(0)
	for _, op := range h.Ops {
		if op <= last || !slices.Contains(Ops, op) {
			return ErrMalformed
		}
		last = op
		if op > OpVerdict && (h.Rules == [32]byte{} || h.MaxFrame != MaxFrame) {
			return ErrMalformed // These need rules of their own and large frames.
		}
	}
	return nil
}

func label(s string) bool {
	if len(s) < 1 || len(s) > 64 {
		return false
	}
	for _, c := range []byte(s) {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '_' || c == '+' || c == '-') {
			return false
		}
	}
	return true
}

func DecodeHello(body []byte) (Hello, error) {
	r, err := response(body)
	if err != nil {
		return Hello{}, err
	}
	over := false
	h := Hello{Protocol: r.u16(), Name: r.text(64, &over), Version: r.text(64, &over)}
	copy(h.Rules[:], r.take(32))
	h.MaxFrame = r.u32()
	n := r.u16()
	for i := 0; i < n && r.err == nil; i++ {
		h.Ops = append(h.Ops, Op(r.u8()))
	}
	if r.done(over) != nil {
		return Hello{}, ErrMalformed
	}
	return h, h.valid()
}
