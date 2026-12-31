package sshgw

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// maxProposals bounds the memory of the store. The approver limits how many
// proposals one caller can have open.
const maxProposals = 128

// proposalStore keeps what the gateway proposed until it expires. It is in
// memory on purpose: after a restart every earlier approval is unknown and has
// to be proposed again.
type proposalStore struct {
	mu         sync.Mutex
	byApproval map[string]*storedProposal
	opening    int
}

type storedProposal struct {
	approver.Proposal
	taken []bool
	// confirmed marks a step with exit code 0, an acknowledged completion record
	// and a result that the approver confirmed.
	confirmed []bool
}

// available refuses a step that was taken, and one whose predecessor is not
// confirmed. A step that failed or stayed unclear so ends the batch.
func (p *storedProposal) available(step int) error {
	switch {
	case p.taken[step]:
		return errStepUsed
	case step > 0 && !p.confirmed[step-1]:
		return errStepBlocked
	}
	return nil
}

// approvedStep is one step as the gateway proposed it. Its text comes from the
// store and never from the request it is compared with.
type approvedStep struct {
	grant   approver.Grant
	context string
	command string
}

func (s *approvedStep) ticket() v.Ticket {
	return v.Ticket{Kind: v.CommandTicket, Context: s.context, Text: s.command, Expires: uint64(s.grant.ValidUntil)}
}

func serverContext(server, revision string) string { return server + ":" + revision }

// reserve holds a place before the approver is asked, so that no approval can
// exist that the gateway has no room for.
func (s *proposalStore) reserve(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, p := range s.byApproval {
		if p.ValidUntil <= now.Unix() {
			delete(s.byApproval, id)
		}
	}
	if len(s.byApproval)+s.opening >= maxProposals {
		return false
	}
	s.opening++
	return true
}

func (s *proposalStore) release() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opening--
}

// add stores a proposal under its approval ID. It never replaces another one.
func (s *proposalStore) add(approvalID string, p approver.Proposal) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byApproval[approvalID] != nil {
		return false
	}
	if s.byApproval == nil {
		s.byApproval = make(map[string]*storedProposal)
	}
	s.byApproval[approvalID] = &storedProposal{Proposal: p, taken: make([]bool, len(p.Steps)), confirmed: make([]bool, len(p.Steps))}
	return true
}

// find returns the exact step of one caller. Another caller gets the same
// answer as for an approval that does not exist.
func (s *proposalStore) find(approvalID string, step int, caller string, now time.Time) (*approvedStep, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.byApproval[approvalID]
	switch {
	case p == nil || p.Caller != caller || step < 0 || step >= len(p.Steps):
		return nil, errApprovalNotFound
	case p.ValidUntil <= now.Unix():
		return nil, errApprovalExpired
	}
	if err := p.available(step); err != nil {
		return nil, err
	}
	return &approvedStep{
		grant: approver.Grant{
			LookupRequest: approver.LookupRequest{ApprovalID: approvalID, Step: step, Caller: caller},
			ProposalID:    p.ProposalID,
			RequestDigest: p.RequestDigest,
			StepDigest:    p.Steps[step].StepDigest,
			ValidUntil:    p.ValidUntil,
		},
		context: serverContext(p.Server, p.Revision),
		command: p.Steps[step].Command,
	}, nil
}

// take claims a step for one request. It is never given back, whatever the
// approver answers afterwards.
func (s *proposalStore) take(g approver.Grant) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.byApproval[g.ApprovalID]
	if p == nil || p.ProposalID != g.ProposalID || p.available(g.Step) != nil {
		return false
	}
	p.taken[g.Step] = true
	return true
}

// confirm opens the step after this one.
func (s *proposalStore) confirm(g approver.Grant) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p := s.byApproval[g.ApprovalID]; p != nil && p.ProposalID == g.ProposalID {
		p.confirmed[g.Step] = true
	}
}

func newProposalID() string {
	var id [16]byte
	rand.Read(id[:]) // never fails: crypto/rand ends the program instead
	return hex.EncodeToString(id[:])
}
