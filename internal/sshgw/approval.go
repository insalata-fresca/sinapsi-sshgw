package sshgw

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// Approver owns the durable record of approvals, by the contract in
// spec/approver-http-v2.md. Every call must return when ctx ends.
type Approver interface {
	// Open registers a proposal. It approves nothing.
	Open(ctx context.Context, p approver.Proposal) (approver.Opened, error)
	// Lookup returns the grant for exactly this step and caller, or an error. It
	// reserves nothing. An approver.Refusal names the reason.
	Lookup(ctx context.Context, approvalID string, step int, caller string) (approver.Grant, error)
	// Use claims the step atomically, once for each approval and step. Its error
	// wraps ErrUseRefused only if this call certainly did not claim the step. Any
	// other error leaves that open, and the gateway never asks again.
	Use(ctx context.Context, g approver.Grant, eventID string) (approver.Receipt, error)
	// Finish reports how a claimed step ended.
	Finish(ctx context.Context, r approver.Receipt, o approver.Outcome) error
}

// ErrUseRefused is a definite no from the approver.
var ErrUseRefused = approver.ErrUseRefused

// approvalError refuses a request that names an approval, before the approval
// is used. Its code is part of the answer.
type approvalError struct{ code, text string }

func (e *approvalError) Error() string { return e.code + ": " + e.text }

const codeApprovalMismatch = "approval_mismatch"

var (
	errNoApprover       = &approvalError{"approval_unavailable", "This gateway has no way to approve a command."}
	errApprovalPair     = &approvalError{"invalid_request", "approvalId and seq_index belong together."}
	errCallerRefused    = &approvalError{"caller_refused", "The caller identity is missing or not accepted."}
	errApprovalMismatch = &approvalError{codeApprovalMismatch, "The approval does not cover this command on this server."}
	errApprovalNotFound = &approvalError{string(approver.NotFound), "No such approval and step for this caller. After a gateway restart, propose the commands again."}
	errApprovalExpired  = &approvalError{string(approver.Expired), "The approval has expired."}
	errApprovalPending  = &approvalError{string(approver.Pending), "Nobody has decided on this approval yet."}
	errApprovalDenied   = &approvalError{string(approver.Denied), "The approval was denied."}
	errStepUsed         = &approvalError{string(approver.StepUsed), "This step was already claimed. An approval covers one attempt."}
	errStepBlocked      = &approvalError{string(approver.StepBlocked), "The step before this one has no confirmed success. If it ran, read the state of the server and propose the rest again."}
	errStoreFull        = &approvalError{string(approver.TooManyOpen), "Too many proposals are open. Use them or let them expire."}
	errCarriesToken     = &approvalError{"invalid_request", "The command contains a credential of this gateway. Leave it out."}
	errBatchTooLarge    = &approvalError{"invalid_request", "The commands are too large for one proposal."}
	errApproverUnclear  = &approvalError{"approver_unavailable", "The approver gave no usable answer."}
)

func invalidProposal(format string, args ...any) error {
	return &approvalError{"invalid_request", fmt.Sprintf(format, args...)}
}

var lookupRefusals = map[approver.Refusal]*approvalError{
	approver.NotFound:    errApprovalNotFound,
	approver.Expired:     errApprovalExpired,
	approver.Pending:     errApprovalPending,
	approver.Denied:      errApprovalDenied,
	approver.StepUsed:    errStepUsed,
	approver.StepBlocked: errStepBlocked,
}

// EnableClient is called before serving requests and before EnableApprovals.
// From then on every MCP request needs the token of this client.
func (t *Tools) EnableClient(c config.Client) error {
	if !c.Enabled() || t.approver != nil || t.identity != (config.Identity{}) {
		return errors.New("client authentication needs a token and excludes a trusted identity peer")
	}
	t.client = c
	return nil
}

// EnableApprovals is called before serving requests. Without identity settings
// or an authenticated client nobody could be told apart, so an approver alone
// is refused.
func (t *Tools) EnableApprovals(a Approver, id config.Identity) error {
	if a == nil {
		return errors.New("approver required")
	}
	if !t.client.Enabled() {
		if err := id.Validate(); err != nil {
			return err
		}
	} else if id != (config.Identity{}) {
		return errors.New("client authentication excludes a trusted identity peer")
	}
	t.approver, t.identity = a, id
	return nil
}

// carriesToken reports whether a text contains the credential of the client or
// the one for the approver. Such a request is refused before anything records
// or sends it.
func (t *Tools) carriesToken(text string) bool {
	a, ok := t.approver.(interface{ CarriesToken(string) bool })
	return ok && a.CarriesToken(text) || t.client.CarriesToken(text)
}

// requestCarriesToken looks at every text that an event, a log, the approver or
// a server could receive. propose looks at the commands of a batch itself.
func (t *Tools) requestCarriesToken(a arguments, correlation string) bool {
	for _, text := range a.text {
		if text != nil && t.carriesToken(*text) {
			return true
		}
	}
	return t.carriesToken(a.callerHint) || t.carriesToken(correlation)
}

// authenticate returns the caller of an MCP request and http.StatusOK, or the
// status that refuses it. With a client token, the address alone admits nobody.
func (t *Tools) authenticate(r *http.Request) (string, int) {
	switch {
	case t == nil:
		return "", http.StatusOK // serves no server and runs nothing
	case !t.client.Enabled():
		return callerIdentity(t.identity, r), http.StatusOK
	}
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !peer.Addr().Unmap().IsLoopback() {
		return "", http.StatusForbidden
	}
	// A repeated header is ambiguous, so it is no credential.
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return "", http.StatusUnauthorized
	}
	scheme, token, _ := strings.Cut(values[0], " ")
	if !strings.EqualFold(scheme, "Bearer") || !t.client.Verify(token) {
		return "", http.StatusUnauthorized
	}
	return t.client.Caller(), http.StatusOK
}

// callerIdentity returns the caller that the trusted peer vouches for, or
// nothing. A header from any other address is only text.
func callerIdentity(id config.Identity, r *http.Request) string {
	peer, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil || !id.Peer.IsValid() || peer.Addr().Unmap() != id.Peer {
		return ""
	}
	// A repeated header could carry the value of the client beside the value of
	// the peer. A comma is the other way to write a repeated header.
	callers, roles := r.Header.Values(id.CallerHeader), r.Header.Values(id.RoleHeader)
	if len(callers) != 1 || len(roles) != 1 || roles[0] != id.Role ||
		strings.Contains(callers[0], ",") || !approver.ValidScope(callers[0]) {
		return ""
	}
	return callers[0]
}

// openProposal registers commands for one caller and server and stores them
// under the approval ID. It judges no command and nothing runs. Its errors are
// fixed texts that a caller may see.
func (t *Tools) openProposal(ctx context.Context, caller, server string, commands []string, lifetime time.Duration) (approver.Proposal, approver.Opened, error) {
	fail := func(err error) (approver.Proposal, approver.Opened, error) {
		return approver.Proposal{}, approver.Opened{}, err
	}
	if t.approver == nil {
		return fail(errNoApprover)
	}
	if !approver.ValidScope(caller) {
		return fail(errCallerRefused)
	}
	s, exists := t.targets[server]
	if !exists {
		return fail(invalidProposal("unknown server %q", server))
	}
	if lifetime < approver.MinLifetimeSeconds*time.Second || lifetime > approver.MaxLifetimeSeconds*time.Second {
		return fail(invalidProposal("an approval lasts %d to %d seconds", approver.MinLifetimeSeconds, approver.MaxLifetimeSeconds))
	}
	now := time.Now()
	p := approver.Proposal{
		Action: approver.Action, ProposalID: newProposalID(), Caller: caller, Server: server, Revision: s.revision,
		TableID: t.rules.ID(), ValidUntil: now.Add(lifetime).Unix(),
	}
	for i, command := range commands {
		if command == "" || !utf8.ValidString(command) {
			return fail(invalidProposal("step %d is empty or not valid UTF-8", i))
		}
		p.Steps = append(p.Steps, approver.ProposalStep{Index: i, Command: command, StepDigest: approver.StepDigest(command)})
	}
	var err error
	if p.RequestDigest, err = approver.RequestDigest(p); err != nil {
		return fail(err)
	}
	if !t.proposals.reserve(now) {
		return fail(errStoreFull)
	}
	defer t.proposals.release()
	// The approver gets its own copy of the steps.
	sent := p
	sent.Steps = append([]approver.ProposalStep(nil), p.Steps...)
	opened, err := t.approver.Open(ctx, sent)
	switch {
	case errors.Is(err, approver.TooManyOpen):
		return fail(errStoreFull)
	case errors.Is(err, approver.ErrCarriesToken):
		return fail(errCarriesToken)
	case errors.Is(err, approver.ErrBodyTooLarge):
		return fail(errBatchTooLarge)
	case err != nil:
		return fail(errApproverUnclear)
	}
	if opened.ApprovalURL != "" && !approver.ValidURL(opened.ApprovalURL) {
		return fail(errApproverUnclear)
	}
	if opened.ProposalID != p.ProposalID || opened.RequestDigest != p.RequestDigest ||
		!approver.ValidID(opened.ApprovalID) || !t.proposals.add(opened.ApprovalID, p) {
		return fail(errApproverUnclear)
	}
	return sent, opened, nil
}

// namesApproval reports whether the caller asks for an approved step. Half of
// the pair counts too: it must not run on a standing permission instead.
func (a arguments) namesApproval() bool {
	return a.text["approvalId"] != nil || a.number["seq_index"] != nil
}

// askApproved asks the core with exactly one ticket, the one that the caller
// names. Only ALLOW by this ticket counts. A read, a standing permission or any
// other answer refuses: there is no second candidate.
func (t *Tools) askApproved(ctx context.Context, s target, args arguments, q v.Request) decision {
	step, err := t.lookupStep(ctx, args)
	if err != nil {
		log.Printf("gateway refusal server=%q reason=%q", s.entry.Name, err)
		return noDecision(err, q)
	}
	q.Tickets = []v.Ticket{step.ticket()}
	d := t.ask(ctx, s, q)
	d.step = step
	if d.err == nil && (d.Decision != v.Allow || d.Ticket != 0) {
		d.Decision, d.mismatch = v.Deny, true
	}
	return d
}

func (t *Tools) lookupStep(ctx context.Context, args arguments) (*approvedStep, error) {
	id, index := stringValue(args.text["approvalId"]), args.number["seq_index"]
	switch {
	case t.approver == nil:
		return nil, errNoApprover
	case id == "" || index == nil:
		return nil, errApprovalPair
	case args.identity == "":
		return nil, errCallerRefused
	}
	step, err := t.proposals.find(id, *index, args.identity, time.Now())
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithDeadline(ctx, startLimit(ctx, args.arrived, t.opts.ApprovedStartWindowMs, step.grant.ValidUntil))
	defer cancel()
	grant, err := t.approver.Lookup(ctx, id, *index, args.identity)
	if err != nil {
		var refusal approver.Refusal
		if errors.As(err, &refusal) && lookupRefusals[refusal] != nil {
			return nil, lookupRefusals[refusal]
		}
		return nil, errApproverUnclear
	}
	if grant != step.grant {
		return nil, errApprovalMismatch
	}
	return step, nil
}
