package sshgw

import (
	"context"
	"fmt"
	"log"
	"slices"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

const (
	proposeTool       = "propose_batch"
	defaultLifetime   = 600 * time.Second
	openWait          = 12 * time.Second
	statusRequired    = "approval_required"
	proposeNextAction = "Nothing has run and an approval runs nothing. After the approval, call execute-command once for each step in order, with the same command, approval_id as approvalId and its seq_index. A step opens only after the one before it succeeded and was confirmed."
)

type proposeOutput struct {
	OK         bool           `json:"ok"`
	Status     string         `json:"status"`
	Server     string         `json:"server"`
	ApprovalID string         `json:"approval_id"`
	URL        string         `json:"url,omitempty"`
	ExpiresAt  string         `json:"expires_at"`
	Steps      []proposedStep `json:"steps"`
	Message    string         `json:"message"`
}

type proposedStep struct {
	Index   int    `json:"seq_index"`
	Command string `json:"command"`
}

// propose asks the core about every command, registers the batch with the
// approver and ends. It waits for no person, connects to no server and leaves
// nothing behind that could run a command later.
func (t *Tools) propose(ctx context.Context, args arguments, correlation string) any {
	refuse := func(err error) any {
		log.Printf("proposal refused: %q", err)
		return failureOf(err, err.Error())
	}
	if args.identity == "" {
		return refuse(errCallerRefused)
	}
	name, refusal := selectServer(args, "")
	if refusal != "" {
		return failure(refusal)
	}
	s, exists := t.targets[name]
	if !exists {
		return unknownServer(name)
	}
	if n := len(args.commands); n < 1 || n > approver.MaxSteps {
		return refuse(invalidProposal("a batch has 1 to %d commands", approver.MaxSteps))
	}
	lifetime := defaultLifetime
	if ttl := args.number["ttl_seconds"]; ttl != nil {
		lifetime = time.Duration(*ttl) * time.Second
	}
	if slices.ContainsFunc(args.commands, t.carriesToken) {
		return refuse(errCarriesToken)
	}
	needed := false
	for i, command := range args.commands {
		q := s.question(v.Decide, t.rules.TableID)
		q.Command, q.Table = command, t.rules.Table.RowsFor(command)
		d := t.ask(ctx, s, q)
		if t.emit != nil {
			t.emit(t.event(s, d, command, correlation, "sshgw."+proposeTool))
		}
		switch {
		case d.Decision == v.Approval:
			needed = true
		case d.Decision != v.Allow:
			return d.refusalWithPrefix(fmt.Sprintf("step %d: ", i))
		case d.Class == v.Read:
			// The core gives a read no ticket, so this step could never succeed.
			return refuse(invalidProposal("step %d only reads and needs no approval, leave it out", i))
		}
	}
	if !needed {
		return refuse(invalidProposal("every command may run without approval, call execute-command without approvalId"))
	}
	ctx, cancel := context.WithTimeout(ctx, openWait)
	defer cancel()
	p, opened, err := t.openProposal(ctx, args.identity, name, args.commands, lifetime)
	if err != nil {
		return refuse(err)
	}
	log.Printf("proposal opened server=%q proposal=%s approval=%s steps=%d", name, p.ProposalID, opened.ApprovalID, len(p.Steps))
	out := proposeOutput{OK: true, Status: statusRequired, Server: name, ApprovalID: opened.ApprovalID, URL: opened.ApprovalURL,
		ExpiresAt: time.Unix(p.ValidUntil, 0).UTC().Format(time.RFC3339), Message: proposeNextAction}
	for _, step := range p.Steps {
		out.Steps = append(out.Steps, proposedStep{step.Index, step.Command})
	}
	return out
}
