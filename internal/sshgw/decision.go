package sshgw

import (
	"context"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// Approver owns the durable ticket ledger. Tickets must return a snapshot.
// Use must atomically reject an expired or already consumed ticket and mark
// a successful one used before returning. The public gateway has no approver.
type Approver interface {
	Tickets(server string, question v.Request) []v.Ticket
	Use(ticket v.Ticket) error
}

const approvalReason = "This write needs approval and this gateway has no way to give it."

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
	reason := reasons[d.Code]
	if d.Decision == v.Approval {
		reason = approvalReason
	}
	return fmt.Sprintf("%s (stage %d, word %d)", reason, d.Stage, d.Word)
}

func (d decision) refusal() any { return d.refusalWithPrefix("") }

func (d decision) refusalWithPrefix(prefix string) any {
	msg := prefix + d.reason()
	if d.err != nil {
		return failure(msg)
	}
	return coreFailure{Error: msg, Stage: d.Stage, Word: d.Word, RequiresApproval: d.Decision == v.Approval}
}

func (t *Tools) ask(ctx context.Context, s target, q v.Request) decision {
	if q.Op == v.Decide || q.Op == v.Upload {
		q.Now = uint64(time.Now().Unix())
		if t.approver != nil {
			q.Tickets = slices.Clone(t.approver.Tickets(s.entry.Name, q))
		}
	}
	r, err := t.decider.Ask(ctx, q)
	d := decision{r.Answer, err, q}
	switch {
	case err != nil:
		d.Answer = v.Answer{Stage: v.Absent, Word: v.Absent, Ticket: v.Absent, Class: v.Unknown}
		log.Printf("gateway refusal server=%q reason=%s", s.entry.Name, err)
	case r.Decision == v.Deny:
		log.Printf("core refusal server=%q code=%s stage=%d word=%d", s.entry.Name, v.CodeName(r.Code), r.Stage, r.Word)
	case r.Decision == v.Approval:
		logApproval(s, q, r.Answer)
	}
	return d
}

// Diagnostics never grant permission. Ask the frozen interpreter which row
// was reached. For a matching effect, probe with unrestricted argument text
// (zero or one repeating pattern) to separate conditions 3 and 4.
func logApproval(s target, q v.Request, a v.Answer) {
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
	log.Printf("approval unavailable server=%q revision=%s row=%q effect=%d %s", s.entry.Name, s.revision, row, a.Class, message)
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

func (t *Tools) authorizeWrite(s target, d decision, data object) error {
	if d.Code == v.RunsUnasked {
		if d.q.Op == v.Upload {
			data["permission"] = s.entry.UploadPaths[d.Detail]
		} else {
			data["permission"] = s.entry.WriteRuns[d.Detail]
		}
		return nil
	}
	if t.approver == nil || int(d.Ticket) >= len(d.q.Tickets) {
		return core.ErrRefused
	}
	ticket := d.q.Tickets[d.Ticket]
	if err := t.approver.Use(ticket); err != nil {
		return core.ErrRefused
	}
	data["permission"] = "ticket"
	data["ticket"] = d.Ticket
	return nil
}
