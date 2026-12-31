package sshgw

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

const approvalReason = "This write needs approval and this gateway has no way to give it."

// uploadPaths is a standing permission, not a limit on what could be approved.
const uploadReason = "No standing permission covers this upload and uploads cannot be approved."

// proposeReason answers when an approver is present.
const proposeReason = "This write needs approval. Request it with propose_batch."

var reasons = [256]string{
	v.Understood:         "The request is understood.",
	v.UnknownVerb:        "The command is unknown.",
	v.VerbDirectory:      "The command folder is not listed.",
	v.UnknownSubcommand:  "The subcommand is unknown.",
	v.MissingSubcommand:  "A subcommand is required.",
	v.UnknownOption:      "An option is unknown.",
	v.UnexpectedValue:    "An option takes no value.",
	v.MissingValue:       "An option needs a value.",
	v.ValueForm:          "The option value has the wrong form.",
	v.OptionLikeValue:    "The value looks like an option.",
	v.RepeatedOption:     "An option cannot be repeated.",
	v.DashdashRefused:    "The option terminator is not supported.",
	v.OptionAfterOperand: "An option follows an operand.",
	v.BadArgument:        "An argument does not match the row.",
	v.TooFewOperands:     "There are too few operands.",
	v.TooManyOperands:    "There are too many operands.",
	v.ForbiddenEffect:    "The operation is forbidden.",
	v.SelectorMissing:    "A selector is required.",
	v.SendsAfterPipe:     "A network operation follows a pipe.",
	v.FollowsLinks:       "The walk would follow links.",
	v.NoTarget:           "The walk needs a target.",
	v.NeedsOption:        "A required companion option is missing.",
	v.ValuesDiffer:       "Values that must agree are different.",
	v.ExcludedOption:     "Two options exclude each other.",
	v.InvalidUTF8:        "The text is not valid UTF-8.",
	v.Blank:              "The command is blank.",
	v.ControlCharacter:   "The command contains a control character.",
	v.SplitError:         "The shell syntax is not supported.",
	v.NoStage:            "A command part is empty.",
	v.TooManyWords:       "The command has too many words or stages.",
	v.TooMuchText:        "The command exceeds the text limit.",
	v.NetLimit:           "An argument exceeds the inspection limit.",
	v.NetRefused:         "An argument contains protected text.",
	v.BadDirectory:       "The working folder is invalid.",
	v.DirectoryRefused:   "The working folder is protected.",
	v.ServerWord:         "The server refuses this text.",
	v.PathRelative:       "A relative path needs a working folder.",
	v.PathRefused:        "The file policy refuses this path.",
	v.WalkRefused:        "The walk is outside its allowed folders.",
	v.WriteRefused:       "The file cannot be written.",
	v.WriteNotListed:     "The server does not permit this write.",
	v.WriteInDirectory:   "A write in a working folder must run alone.",
	v.UploadRefused:      "The upload path is refused.",
	v.ParentRefused:      "The write parent is refused.",
	v.SeveralWrites:      "Only one write is allowed.",
	v.RunsUnasked:        "A standing permission covers this write.",
	v.SendsBeforeWrite:   "A network operation precedes the write.",
}

type decision struct {
	v.Answer
	err error
	q   v.Request
	// unlisted marks an upload that no entry permits. The core would ask for
	// an approval, the gateway refuses.
	unlisted bool
	// proposable marks a command that propose_batch can take.
	proposable bool
	// step is the approved step that the caller named. mismatch marks an answer
	// that does not rest on it.
	step     *approvedStep
	mismatch bool
}

// noDecision stands for a question that the core did not answer.
func noDecision(err error, q v.Request) decision {
	return decision{Answer: v.Answer{Stage: v.Absent, Word: v.Absent, Ticket: v.Absent, Class: v.Unknown}, err: err, q: q}
}

// Only write-specific refusals identify a write attempt. An ordinary
// denial or failed exchange is recorded by the decision event alone.
func (d decision) refusedWrite() bool {
	if d.err != nil || d.Decision != v.Deny {
		return false
	}
	switch d.Code {
	case v.WriteRefused, v.WriteNotListed, v.WriteInDirectory, v.SeveralWrites, v.SendsBeforeWrite:
		return true
	}
	return false
}

func (d decision) reason() string {
	if d.err != nil {
		return d.err.Error()
	}
	if d.mismatch {
		return fmt.Sprintf("%s (%s)", errApprovalMismatch, v.CodeName(d.Code))
	}
	reason := reasons[d.Code]
	if d.Decision == v.Approval {
		reason = approvalReason
		if d.proposable {
			reason = proposeReason
		}
	}
	if d.unlisted {
		reason = uploadReason
	}
	return fmt.Sprintf("%s (stage %d, word %d)", reason, d.Stage, d.Word)
}

func (d decision) refusal() any { return d.refusalWithPrefix("") }

func (d decision) refusalWithPrefix(prefix string) any {
	msg := prefix + d.reason()
	if d.err != nil {
		f := failureOf(d.err, msg)
		// A lookup cannot claim the step. Report that this attempt never
		// started, without guessing about any earlier use of the same ID.
		if d.err == errApproverUnclear || d.err == errApprovalExpired {
			f.Outcome = outcomeNotStarted
		}
		return f
	}
	f := coreFailure{Error: msg, Stage: d.Stage, Word: d.Word, RequiresApproval: d.Decision == v.Approval}
	if d.Decision == v.Approval && d.proposable {
		f.Code = statusRequired
	}
	if d.mismatch {
		f.Code, f.ApprovalState = codeApprovalMismatch, approvalUnspent
	}
	return f
}

// failureOf adds the code of a refused approval.
func failureOf(err error, msg string) toolFailure {
	f := failure(msg)
	var refused *approvalError
	if errors.As(err, &refused) {
		f.Code = refused.code
	}
	return f
}

// ask never adds a ticket. Only a request that names an approval carries one.
func (t *Tools) ask(ctx context.Context, s target, q v.Request) decision {
	if q.Op == v.Decide || q.Op == v.Upload {
		q.Now = uint64(time.Now().Unix())
	}
	r, err := t.decider.Ask(ctx, q)
	d := decision{Answer: r.Answer, err: err, q: q}
	switch {
	case err != nil:
		d = noDecision(err, q)
		log.Printf("gateway refusal server=%q reason=%s", s.entry.Name, err)
	case r.Decision == v.Deny:
		log.Printf("core refusal server=%q code=%s stage=%d word=%d", s.entry.Name, v.CodeName(r.Code), r.Stage, r.Word)
	case r.Decision == v.Approval:
		// An approved command has no working folder.
		d.proposable = t.approver != nil && q.Op == v.Decide && q.Directory == ""
		logApproval(s, q, r.Answer, d.proposable)
	}
	return d
}

// Diagnostics never grant permission. Ask the frozen interpreter which row
// was reached. For a matching effect, probe with unrestricted argument text
// (zero or one repeating pattern) to separate conditions 3 and 4.
func logApproval(s target, q v.Request, a v.Answer, proposable bool) {
	state := "unavailable"
	if proposable {
		state = "required"
	}
	row := "upload"
	var failures []string
	if q.Op == v.Decide {
		row = "unknown"
		_, stages := v.Explain(q)
		if int(a.Stage) < len(stages) && len(stages[a.Stage].Chain) > 0 {
			chain := stages[a.Stage].Chain
			words := chain[len(chain)-1].Path
			row = strings.Join(words, " ")
			for i, entry := range q.Server.Runs {
				if !slices.Equal(words, entry.Words) {
					continue
				}
				condition := 2
				if entry.Effect >= a.Class {
					condition = 3
					probe := q
					empty := entry
					empty.Args = nil
					entry.Args = []string{"**"}
					probe.Server.Runs = []v.RunEntry{empty, entry}
					if answer, _ := v.Explain(probe); answer.Code == v.RunsUnasked {
						condition = 4
					}
				}
				failures = append(failures, fmt.Sprintf("index=%d condition=%d", i, condition))
			}
		}
	}
	message := "no such entry"
	if len(failures) > 0 {
		message = "entry does not fit: " + strings.Join(failures, ", ")
	}
	log.Printf("approval %s server=%q revision=%s row=%q effect=%d %s", state, s.entry.Name, s.revision, row, a.Class, message)
}

func (t *Tools) event(s target, d decision, command, correlation, tool string) DecisionEvent {
	block := d.Decision != v.Allow
	e := DecisionEvent{Tool: tool, Verdict: [...]string{"deny", "requiresApproval", "allow"}[d.Decision], Reason: d.reason(), Server: s.entry.Name, Command: command, Original: command, CorrelationID: correlation,
		Tier: [...]string{"read", "write-reversible", "write-irreversible", "forbidden", "unknown", "secret"}[d.Class], Enforced: &block, QuestionSHA256: core.QuestionSHA256(d.err), Answer: d.Answer, Core: t.decider.Name(), TableID: t.rules.ID()}
	if d.err != nil {
		e.Command, e.Original = decisionUnavailable, ""
	} else if summary, ok := ContentSummary(command); ok && command != "" {
		e.Command, e.Original = summary, summary
	} else if s.entry.Writable {
		e.Command = auditCommand(command)
	}
	return e
}

// permission records what allows a write: a standing permission or the approved
// step. Nothing is used yet.
func (t *Tools) permission(s target, d decision, data object) error {
	if d.Code == v.RunsUnasked {
		if d.q.Op == v.Upload {
			data["permission"] = s.entry.UploadPaths[d.Detail]
		} else {
			data["permission"] = s.entry.WriteRuns[d.Detail]
		}
		return nil
	}
	if t.approver == nil || d.step == nil {
		return core.ErrRefused
	}
	data["permission"] = "ticket"
	data["ticket"] = d.Ticket
	data["approval_id"], data["seq_index"] = d.step.grant.ApprovalID, d.step.grant.Step
	data["proposal_id"], data["request_digest"] = d.step.grant.ProposalID, d.step.grant.RequestDigest
	return nil
}
