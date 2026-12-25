package gate

import (
	"unicode/utf8"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func Words(command string) p.Lexed {
	segs, code, detail, _ := split(command, false)
	l := p.Lexed{Code: code, Detail: detail}
	for _, s := range segs {
		l.Stages = append(l.Stages, s.argv)
	}
	return l
}

// Aggregate also checks the relationship between a command and its classes.
// A nil class list is valid on a lexer refusal.
func Aggregate(command string, raw bool, code byte, classes []p.Class) p.Verdict {
	v := p.Verdict{Decision: p.Deny, Tier: p.TierUnknown, DenyKind: p.DenyClassification, Decisive: p.NoStage}
	switch {
	case !utf8.ValidString(command):
		v.Cause = p.CauseInvalidUTF8
	case isBlank(command):
		v.Cause = p.CauseBlank
	case code != 0:
		v.Cause = p.CauseWords
		v.LexCode = code
		if code == 11 || raw {
			v.DenyKind = p.DenySecretPath
		}
	case len(classes) == 0:
		v.Cause = p.CauseNoStages
	default:
		v = p.Verdict{Decision: p.Allow, Decisive: p.NoStage}
		for i, c := range classes {
			switch c {
			case p.ClassSecret:
				return p.Verdict{Decision: p.Deny, Tier: p.TierUnknown, DenyKind: p.DenySecretPath, Decisive: i}
			case p.ClassForbidden, p.ClassUnknown:
				if v.Decision != p.Deny {
					v = p.Verdict{Decision: p.Deny, Tier: p.TierUnknown, DenyKind: p.DenyClassification, Decisive: i}
				}
			case p.ClassReversible, p.ClassIrreversible:
				if v.Decision != p.Deny {
					v.Decision = p.Approval
					v.Decisive = i
					v.Tier = max(v.Tier, byte(c))
				}
			}
		}
	}
	return v
}

func (a *Authorizer) Commands(q p.CommandsQuestion) p.CommandsAnswer {
	raw := a.blockedRawPath(q.Command)
	priorSecret := false
	out := p.CommandsAnswer{RawSecret: raw != "", RawPath: raw}
	for i, stage := range q.Stages {
		r := a.authorizeSegment(stage, i)
		class := p.ClassForbidden
		switch {
		case r.Decision == DecisionAllow:
			class = p.ClassRead
		case r.Decision == DecisionRequiresApproval:
			class = p.Class(r.Tier)
		case r.Deny == DenySecretPath:
			class = p.ClassSecret
			priorSecret = true
		}
		out.Stages = append(out.Stages, p.StageAnswer{Class: class, Reason: r.Reason})
	}
	if q.Directory != "" {
		// A join against the server deny list only matters if no earlier
		// secret refusal has priority. A built-in directory rule always wins.
		if len(q.Stages) == 0 {
			code := Words(q.Command).Code
			priorSecret = code == 11 || code != 0 && raw != ""
		}
		if !utf8.ValidString(q.Command) || isBlank(q.Command) {
			priorSecret = false
		}
		var dir Result
		if priorSecret {
			dir = CheckDirectory(q.Command, q.Directory, Result{})
		} else {
			dir = a.CheckDirectory(q.Command, q.Directory, Result{})
		}
		out.DirectorySecret = dir.Deny == DenySecretPath
		out.DirectoryReason = dir.Reason
	}
	return out
}

// WriteLimit covers commands that only split in the write grammar.
func WriteLimit(command string) bool {
	segments, reason := lexMode(command, true)
	if reason != "" {
		return false
	}
	words := 0
	for _, stage := range segments {
		words += len(stage.argv)
	}
	return len(segments) > p.MaxStages || words > p.MaxWords
}
