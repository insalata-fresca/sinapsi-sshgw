// Package approvertest provides an in-memory HTTP approver for local tests.
// Construct a fresh fixture for each test that needs an independent ledger.
package approvertest

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approverapi"
)

type StandIn struct {
	token string
	now   func() time.Time

	mu       sync.Mutex
	batches  map[string]*batch
	proposal map[string]struct{}
}

type batch struct {
	proposal approver.Proposal
	decision decision
	steps    []step
}

type decision uint8

const (
	pending decision = iota
	approved
	denied
)

type step struct {
	receipt approver.Receipt
	outcome approver.Outcome
}

// New constructs a handler with a fixture bearer token. A nil clock uses
// time.Now. A custom clock must be safe to call concurrently.
func New(token string, now func() time.Time) *StandIn {
	if token == "" || strings.ContainsFunc(token, func(ch rune) bool {
		return ch <= ' ' || ch > '~' || ch == ','
	}) {
		panic("approvertest: invalid fixture token")
	}
	if now == nil {
		now = time.Now
	}
	return &StandIn{
		token: token, now: now,
		batches: make(map[string]*batch), proposal: make(map[string]struct{}),
	}
}

// Decide resolves a pending approval. It is a test control outside HTTP.
func (s *StandIn) Decide(approvalID string, approve bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.batches[approvalID]
	if b == nil || b.decision != pending || b.proposal.ValidUntil <= s.now().Unix() {
		return false
	}
	b.decision = denied
	if approve {
		b.decision = approved
	}
	return true
}

func (s *StandIn) Open(p approver.Proposal) (approver.Opened, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().Unix()
	if p.ValidUntil < now+approver.MinLifetimeSeconds || p.ValidUntil > now+approver.MaxLifetimeSeconds {
		return approver.Opened{}, approver.Refusal("invalid_request")
	}
	if _, exists := s.proposal[p.ProposalID]; exists {
		return approver.Opened{}, approver.Refusal("duplicate_proposal")
	}
	open := 0
	for _, b := range s.batches {
		if b.proposal.Caller == p.Caller && b.proposal.ValidUntil > now && b.isOpen() {
			open++
		}
	}
	if open >= approver.MaxOpenPerCaller {
		return approver.Opened{}, approver.Refusal("too_many_open")
	}
	id := newID()
	for s.batches[id] != nil {
		id = newID()
	}
	s.batches[id] = &batch{proposal: p, steps: make([]step, len(p.Steps))}
	s.proposal[p.ProposalID] = struct{}{}
	return approver.Opened{ProposalID: p.ProposalID, RequestDigest: p.RequestDigest, ApprovalID: id,
		ApprovalURL: "https://approver.example.test/approvals/" + id}, nil
}

func (b *batch) isOpen() bool {
	if b.decision == denied {
		return false
	}
	for _, step := range b.steps {
		switch step.outcome {
		case "":
			return true
		case approver.Failed, approver.Unknown:
			return false
		}
	}
	return false
}

func (s *StandIn) Lookup(req approver.LookupRequest) (approver.Grant, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, grant, problem := s.findGrant(req)
	return grant, problem
}

// findGrant requires s.mu. Use calls it again in the same critical section as
// the claim, since a grant from Lookup may have become unavailable.
func (s *StandIn) findGrant(req approver.LookupRequest) (*step, approver.Grant, error) {
	b := s.batches[req.ApprovalID]
	switch {
	case b == nil || b.proposal.Caller != req.Caller || req.Step >= len(b.steps):
		return nil, approver.Grant{}, approver.Refusal("approval_not_found")
	case b.proposal.ValidUntil <= s.now().Unix():
		return nil, approver.Grant{}, approver.Refusal("approval_expired")
	case b.decision == pending:
		return nil, approver.Grant{}, approver.Refusal("approval_pending")
	case b.decision == denied:
		return nil, approver.Grant{}, approver.Refusal("approval_denied")
	case b.steps[req.Step].receipt.ReceiptID != "":
		return nil, approver.Grant{}, approver.Refusal("step_used")
	case req.Step > 0 && b.steps[req.Step-1].outcome != approver.Succeeded:
		return nil, approver.Grant{}, approver.Refusal("step_blocked")
	}
	return &b.steps[req.Step], approver.Grant{
		LookupRequest: req,
		ProposalID:    b.proposal.ProposalID,
		RequestDigest: b.proposal.RequestDigest,
		StepDigest:    b.proposal.Steps[req.Step].StepDigest,
		ValidUntil:    b.proposal.ValidUntil,
	}, nil
}

func (s *StandIn) Use(req approver.UseRequest) (approver.Receipt, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	step, grant, problem := s.findGrant(req.LookupRequest)
	if problem != nil {
		return approver.Receipt{}, problem
	}
	if req.Grant != grant {
		return approver.Receipt{}, approver.Refusal("approval_mismatch")
	}
	step.receipt = approver.Receipt{
		ReceiptID: newID(), ApprovalID: req.ApprovalID, Step: req.Step, EventID: req.EventID,
	}
	return step.receipt, nil
}

func (s *StandIn) Finish(req approver.FinishRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.batches[req.ApprovalID]
	if b == nil || req.Step >= len(b.steps) || b.steps[req.Step].receipt != req.Receipt {
		return approver.Refusal("receipt_not_found")
	}
	step := &b.steps[req.Step]
	if step.outcome != "" && step.outcome != req.Outcome {
		return approver.Refusal("finish_conflict")
	}
	step.outcome = req.Outcome
	return nil
}

func newID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}

func (s *StandIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	approverapi.Handler{Store: s, Token: s.token}.ServeHTTP(w, r)
}
