package core

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

type Policy = gate.PolicyConfig
type WritePolicy = gate.WritePolicy
type Result = gate.Result

const (
	Allow          = gate.DecisionAllow
	Deny           = gate.DecisionDeny
	Approval       = gate.DecisionRequiresApproval
	Secret         = gate.DenySecretPath
	Classification = gate.DenyClassification
)

func TierLabel(r Result) string { return gate.TierLabel(r.Tier) }

// ValidatePolicy checks the same wire encodings used by the gateway before
// accepting a server. Some operations combine the site and server lists.
func ValidatePolicy(cfg Policy, w WritePolicy) error {
	lists := gate.Lists(cfg)
	if _, err := p.PathsRequest("/", lists); err != nil {
		builtins := len(lists.Protected) + len(lists.GlobalDeny) + len(lists.GlobalAllowOverride)
		return fmt.Errorf("readFilePolicy.allow and deny: at most %d globs combined (%d built in), %d bytes each, %d bytes per paths request: %w", p.MaxStage1Globs-builtins, builtins, p.MaxStage1Glob, p.MaxStage1Frame, err)
	}
	if _, err := gate.NewReadFilePolicy(&cfg); err != nil {
		return err
	}
	words := slices.Concat(w.SiteDeniedWords, w.DenyTokens)
	for _, q := range []struct {
		op     p.Op
		encode func() ([]byte, error)
	}{
		{p.OpCommands, (p.CommandsQuestion{Command: "ls", Stages: [][]string{{"ls"}}, Allow: cfg.Allow, Deny: cfg.Deny}).Encode},
		{p.OpWrites, writeQuestion("ls", "", Allow, cfg, w).Encode},
		{p.OpNames, func() ([]byte, error) { return p.NamesRequest("/", words) }},
		{p.OpUploads, (p.UploadsQuestion{Path: "/", Allow: cfg.Allow, Deny: cfg.Deny, Words: words}).Encode},
		{p.OpParents, (p.ParentsQuestion{File: "/a", Parent: "/", Roots: w.Roots, Words: words}).Encode},
	} {
		if _, err := q.encode(); err != nil {
			return fmt.Errorf("%s: at most %d entries per list (deniedWords and writeDenyTokens combined for names, uploads and parents), %d bytes per entry, %d bytes per request: %w", q.op, p.MaxEntries, p.MaxText, p.FrameLimit(q.op), err)
		}
	}
	return nil
}

type CommandAnswer struct {
	Result
	Rules [32]byte
	Err   error
}

func refusal(err error) error {
	if errors.Is(err, ErrBusy) {
		return ErrBusy
	}
	if d, ok := err.(disagreement); ok {
		return d
	}
	if errors.Is(err, ErrDisagree) {
		return ErrDisagree
	}
	return ErrRefused
}

func failed(err error) CommandAnswer {
	reason := commandRefusal(err)
	return CommandAnswer{Result: Result{Decision: Deny, Tier: gate.TierUnknown, Deny: Classification, Reason: reason}, Rules: rules.Digest, Err: refusal(err)}
}

func commandRefusal(err error) string {
	if errors.Is(err, p.ErrLimit) || errors.Is(err, p.StatusError{Status: p.StatusLimit}) {
		return fmt.Sprintf("command exceeds a limit (%d stages, %d words)", p.MaxStages, p.MaxWords)
	}
	return refusal(err).Error()
}

// Words may omit quoting and separators. Consume each command byte at most once.
func wordsFit(command string, stages [][]string) bool {
	for _, stage := range stages {
		for _, word := range stage {
			for i := 0; i < len(word); i++ {
				n := strings.IndexByte(command, word[i])
				if n < 0 {
					return false
				}
				command = command[n+1:]
			}
		}
	}
	return true
}

// The wire decoder checks individual fields. Only check consistency across
// answers here. The core chooses the decisive stage and any higher write tier.
func verdictFits(command string, l p.Lexed, classes []p.Class, rawSecret bool, v p.Verdict) bool {
	if len(classes) != len(l.Stages) {
		return false
	}
	// Stage 1 section 6.4 rejects invalid and blank input before consulting
	// any classes. Only a stage verdict can depend on those classes.
	switch {
	case !utf8.ValidString(command):
		return v.Decision == p.Deny && v.Cause == p.CauseInvalidUTF8
	case strings.TrimSpace(command) == "":
		return v.Decision == p.Deny && v.Cause == p.CauseBlank
	case l.Code != 0:
		if (rawSecret || l.Code == 11) && v.DenyKind != p.DenySecretPath {
			return false
		}
		return v.Decision == p.Deny && v.Cause == p.CauseWords && v.LexCode == l.Code
	case len(classes) == 0:
		return v.Decision == p.Deny && v.Cause == p.CauseNoStages
	}
	if v.Cause != p.CauseStages || v.LexCode != 0 {
		return false
	}
	highest := slices.Max(classes)
	if highest == p.ClassSecret && (v.Decision != p.Deny || v.DenyKind != p.DenySecretPath) {
		return false
	}
	if v.Decision == p.Allow {
		return highest == p.ClassRead
	}
	if v.Decisive < 0 || v.Decisive >= len(classes) {
		return false
	}
	deciding := classes[v.Decisive]
	switch v.Decision {
	case p.Approval:
		return highest <= p.ClassIrreversible && v.Tier >= byte(highest) && (deciding == p.ClassReversible || deciding == p.ClassIrreversible)
	case p.Deny:
		if v.DenyKind == p.DenySecretPath {
			return deciding == p.ClassSecret
		}
		return deciding == p.ClassForbidden || deciding == p.ClassUnknown
	}
	return false
}

func (d *Decider) Command(ctx context.Context, command, directory string, cfg Policy) CommandAnswer {
	var l p.Lexed
	err := d.ask(ctx, func(b []byte) error {
		var err error
		l, err = p.DecodeWords(b)
		if err == nil && !wordsFit(command, l.Stages) {
			return p.ErrMalformed
		}
		return err
	})(p.WordsRequest(command))
	if err != nil {
		return failed(err)
	}
	q := p.CommandsQuestion{Command: command, Directory: directory, Allow: cfg.Allow, Deny: cfg.Deny, Stages: l.Stages}
	var a p.CommandsAnswer
	err = d.ask(ctx, func(b []byte) error {
		var err error
		a, err = p.DecodeCommands(b, len(l.Stages))
		if directory == "" && a.DirectorySecret {
			return p.ErrMalformed
		}
		return err
	})(q.Encode())
	if err != nil {
		return failed(err)
	}
	classes := make([]p.Class, len(a.Stages))
	for i, s := range a.Stages {
		classes[i] = s.Class
	}
	var v p.Verdict
	err = d.ask(ctx, func(b []byte) error {
		var err error
		v, err = p.DecodeVerdict(b)
		if err == nil && !verdictFits(command, l, classes, a.RawSecret, v) {
			return p.ErrMalformed
		}
		return err
	})(p.VerdictRequest(command, a.RawSecret, classes))
	if err != nil {
		return failed(err)
	}
	r := Result{Decision: gate.Decision(v.Decision), Tier: gate.Tier(v.Tier), Deny: gate.DenyKind(v.DenyKind)}
	switch v.Cause {
	case p.CauseBlank:
		r.Reason = "empty command"
	case p.CauseInvalidUTF8:
		r.Reason = "command contains invalid UTF-8"
	case p.CauseNoStages:
		r.Reason = "no command segments"
	case p.CauseWords:
		r.Reason = gate.LexReason(l.Code, l.Detail)
		if r.Reason == "" {
			return failed(p.ErrMalformed)
		}
		if l.Code != 11 && a.RawSecret {
			r.Reason = fmt.Sprintf("reads a secret-policy-blocked path ('%s')", a.RawPath)
		}
	case p.CauseStages:
		if v.Decisive != p.NoStage {
			r.Reason = a.Stages[v.Decisive].Reason
		}
	}
	if a.DirectorySecret {
		r = Result{Decision: Deny, Tier: gate.TierUnknown, Deny: Secret, Reason: a.DirectoryReason}
	}
	return CommandAnswer{Result: r, Rules: rules.Digest}
}

var PathLimitReason = fmt.Sprintf("path exceeds a limit (%d bytes)", p.MaxStage1Path)

type PathAnswer struct {
	Canonical, Refusal string
	QuestionSHA256     string
	Found              byte
	Rules              [32]byte
}

// Path applies the read_file policy. Found also carries the extra name
// checks for the gateway before and after resolving a symlink.
func (d *Decider) Path(ctx context.Context, file string, cfg Policy, words []string) PathAnswer {
	return d.path(ctx, file, cfg, words, false)
}

func (d *Decider) path(ctx context.Context, file string, cfg Policy, words []string, readFile bool) PathAnswer {
	if len(file) > p.MaxStage1Path {
		return PathAnswer{Refusal: PathLimitReason, Rules: rules.Digest}
	}
	fail := func(err error) PathAnswer {
		return PathAnswer{Refusal: refusal(err).Error(), QuestionSHA256: QuestionSHA256(err), Rules: rules.Digest}
	}
	// Name refusals precede path syntax and glob checks in the tool.
	out := PathAnswer{Rules: rules.Digest}
	names := func(file string, words []string) (found byte, err error) {
		err = d.ask(ctx, func(b []byte) error {
			var e error
			found, e = p.DecodeNames(b)
			return e
		})(p.NamesRequest(file, words))
		return
	}
	if readFile {
		found, err := names(file, words)
		if err != nil {
			return fail(err)
		}
		out.Found = found
		if found&(p.NameCredential|p.NameRecordStore) != 0 {
			out.Refusal = gate.PathReasons[p.PathProtected]
			return out
		}
		if found&p.NameDeniedWord != 0 {
			out.Refusal = "server denied file path"
			return out
		}
	}
	var v p.PathVerdict
	var canonical string
	err := d.ask(ctx, func(b []byte) error {
		var err error
		v, canonical, err = p.DecodePaths(b)
		if canonical != "" && canonical != path.Clean(file) {
			return p.ErrMalformed
		}
		return err
	})(p.PathsRequest(file, gate.Lists(cfg)))
	if err != nil {
		return fail(err)
	}
	out.Canonical, out.Refusal = canonical, gate.PathReasons[v]
	if canonical == "" {
		return out
	}
	if !readFile {
		out.Found, err = names(file, words)
		if err != nil {
			return fail(err)
		}
	}
	if canonical != file {
		found, err := names(canonical, nil)
		if err != nil {
			return fail(err)
		}
		out.Found |= found & p.NamePackageFile
	}
	if out.Found&p.NamePackageFile != 0 {
		out.Refusal = gate.PathReasons[p.PathProtected]
	}
	return out
}

// ReadFile adds the gateway disclosure and server word checks to Path.
func (d *Decider) ReadFile(ctx context.Context, file string, cfg Policy, words []string, resolved bool) PathAnswer {
	a := d.path(ctx, file, cfg, words, true)
	if resolved && a.Refusal != "" && a.Refusal != ErrBusy.Error() {
		if a.Found&p.NameDeniedWord != 0 && a.Found&(p.NameCredential|p.NameRecordStore) == 0 {
			a.Refusal = "server denied resolved file path"
		} else {
			a.Refusal = "symlink target blocked: " + a.Refusal
		}
	}
	return a
}

type WriteAnswer struct {
	p.WritesAnswer
	Rules [32]byte
	Err   error
}

func writeQuestion(command, dir string, decision gate.Decision, cfg Policy, w WritePolicy) p.WritesQuestion {
	return p.WritesQuestion{Command: command, Directory: dir, Read: byte(decision), Allow: cfg.Allow, Deny: cfg.Deny, Policy: p.WritePolicy{Prefixes: w.Allow, Tokens: w.DenyTokens, Units: w.Units, Roots: w.Roots, SiteWords: w.SiteDeniedWords}}
}

func (d *Decider) Writes(ctx context.Context, command, dir string, read CommandAnswer, cfg Policy, w WritePolicy) WriteAnswer {
	fail := func(err error) WriteAnswer {
		return WriteAnswer{p.WritesAnswer{IsWrite: true, Refusal: commandRefusal(err)}, rules.Digest, refusal(err)}
	}
	if read.Err != nil || read.Rules != rules.Digest {
		return fail(read.Err)
	}
	q := writeQuestion(command, dir, read.Decision, cfg, w)
	var a p.WritesAnswer
	err := d.ask(ctx, func(b []byte) error {
		var err error
		a, err = p.DecodeWrites(b)
		if err != nil {
			return err
		}
		if a.Refusal == "" && (a.IsWrite != (read.Decision != Allow) || a.IsWrite && !a.PathsKnown) {
			return p.ErrMalformed
		}
		if a.PathsKnown {
			// An omitted path would skip its parent check on the server.
			paths, known := w.MutationPaths(command)
			if !known || !slices.EqualFunc(paths, a.Paths, func(x gate.MutationPath, y p.ChangedPath) bool { return p.ChangedPath(x) == y }) {
				return p.ErrMalformed
			}
		}
		return nil
	})(q.Encode())
	if err != nil {
		return fail(err)
	}
	return WriteAnswer{a, rules.Digest, nil}
}

type FlagAnswer struct {
	Allowed bool
	Rules   [32]byte
	Err     error
}

func (d *Decider) flag(ctx context.Context, b []byte, err error) FlagAnswer {
	var ok bool
	err = d.ask(ctx, func(b []byte) error {
		var e error
		ok, e = p.DecodeFlag(b)
		return e
	})(b, err)
	if err != nil {
		return FlagAnswer{Rules: rules.Digest, Err: refusal(err)}
	}
	return FlagAnswer{Allowed: ok, Rules: rules.Digest}
}
func (d *Decider) Upload(ctx context.Context, file string, cfg Policy, w WritePolicy) FlagAnswer {
	b, err := (p.UploadsQuestion{Path: file, Allow: cfg.Allow, Deny: cfg.Deny, Words: slices.Concat(w.SiteDeniedWords, w.DenyTokens)}).Encode()
	return d.flag(ctx, b, err)
}
func (d *Decider) Parent(ctx context.Context, file, parent string, w WritePolicy) FlagAnswer {
	b, err := (p.ParentsQuestion{File: file, Parent: parent, Roots: w.Roots, Words: slices.Concat(w.SiteDeniedWords, w.DenyTokens)}).Encode()
	return d.flag(ctx, b, err)
}
