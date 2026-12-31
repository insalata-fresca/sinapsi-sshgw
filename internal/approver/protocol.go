// Package approver defines the ssh.batch.v2 wire records and digest algorithm.
package approver

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash"
	"net/netip"
	"net/url"
	"strings"
	"unicode/utf8"
)

const (
	Action = "ssh.batch.v2"

	OpenPath   = "/v2/approvals/open"
	LookupPath = "/v2/approvals/lookup"
	UsePath    = "/v2/approvals/use"
	FinishPath = "/v2/approvals/finish"

	MaxBodyBytes       = 512 << 10
	MinLifetimeSeconds = 60
	MaxLifetimeSeconds = 900
	MaxSteps           = 20
	MaxOpenPerCaller   = 16
)

type Proposal struct {
	Action        string         `json:"action"`
	ProposalID    string         `json:"proposal_id"`
	Caller        string         `json:"caller"`
	Server        string         `json:"server"`
	Revision      string         `json:"revision"`
	TableID       string         `json:"tableId"`
	ValidUntil    int64          `json:"valid_until"`
	Steps         []ProposalStep `json:"steps"`
	RequestDigest string         `json:"request_digest"`
}

type ProposalStep struct {
	Index      int    `json:"index"`
	Command    string `json:"command"`
	StepDigest string `json:"step_digest"`
}

type Opened struct {
	ProposalID    string `json:"proposal_id"`
	RequestDigest string `json:"request_digest"`
	ApprovalID    string `json:"approval_id"`
	// ApprovalURL is optional: where a person can decide.
	ApprovalURL string `json:"approval_url,omitempty"`
}

type LookupRequest struct {
	ApprovalID string `json:"approval_id"`
	Step       int    `json:"step"`
	Caller     string `json:"caller"`
}

type Grant struct {
	LookupRequest
	ProposalID    string `json:"proposal_id"`
	RequestDigest string `json:"request_digest"`
	StepDigest    string `json:"step_digest"`
	ValidUntil    int64  `json:"valid_until"`
}

type UseRequest struct {
	Grant
	EventID string `json:"event_id"`
}

type Receipt struct {
	ReceiptID  string `json:"receipt_id"`
	ApprovalID string `json:"approval_id"`
	Step       int    `json:"step"`
	EventID    string `json:"event_id"`
}

type Outcome string

const (
	Succeeded Outcome = "succeeded"
	Failed    Outcome = "failed"
	Unknown   Outcome = "unknown"
)

type FinishRequest struct {
	Receipt
	Outcome Outcome `json:"outcome"`
}

type ErrorResponse struct {
	Error string `json:"error"`
}

// Refusal is the machine code of a definite answer from the approver.
type Refusal string

const (
	NotFound    Refusal = "approval_not_found"
	Expired     Refusal = "approval_expired"
	Pending     Refusal = "approval_pending"
	Denied      Refusal = "approval_denied"
	StepUsed    Refusal = "step_used"
	StepBlocked Refusal = "step_blocked"
	TooManyOpen Refusal = "too_many_open"
)

func (r Refusal) Error() string { return string(r) }

// ValidID reports whether an approval, event or receipt ID has the form of the
// contract.
func ValidID(id string) bool {
	return len(id) > 0 && len(id) <= 256 && !strings.ContainsFunc(id, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._:-", r))
	})
}

// ValidURL reports whether a link to an approval can be shown to a person:
// HTTPS, or HTTP to a literal loopback address, and without user information.
func ValidURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 2048 || u.Hostname() == "" || u.User != nil {
		return false
	}
	addr, err := netip.ParseAddr(u.Hostname())
	return u.Scheme == "https" || u.Scheme == "http" && err == nil && addr.IsLoopback()
}

// ValidScope reports whether a caller, server or revision has the form of the
// contract.
func ValidScope(text string) bool {
	return len(text) > 0 && len(text) <= 256 && utf8.ValidString(text) &&
		!strings.ContainsFunc(text, func(r rune) bool { return r < ' ' || r == 0x7f })
}

// StepDigest hashes the exact UTF-8 bytes of the command.
func StepDigest(command string) string {
	sum := sha256.Sum256([]byte(command))
	return hex.EncodeToString(sum[:])
}

// RequestDigest hashes a v2 proposal. The caller must validate the proposal
// structure and check each step digest against its command separately.
func RequestDigest(p Proposal) (string, error) {
	if p.Action != Action || p.ValidUntil <= 0 || len(p.Steps) < 1 || len(p.Steps) > MaxSteps {
		return "", errors.New("invalid proposal record")
	}
	proposalID := digestField(p.ProposalID, 16)
	tableID := digestField(p.TableID, sha256.Size)
	if proposalID == nil || tableID == nil {
		return "", errors.New("invalid proposal ID or table ID")
	}
	h := sha256.New()
	h.Write([]byte(Action + "\x00"))
	h.Write(proposalID)
	writeString(h, p.Caller)
	writeString(h, p.Server)
	writeString(h, p.Revision)
	h.Write(tableID)
	h.Write(binary.BigEndian.AppendUint64(nil, uint64(p.ValidUntil)))
	h.Write(binary.BigEndian.AppendUint32(nil, uint32(len(p.Steps))))
	for index, step := range p.Steps {
		digest := digestField(step.StepDigest, sha256.Size)
		if step.Index != index || digest == nil {
			return "", errors.New("invalid step index or digest")
		}
		h.Write(binary.BigEndian.AppendUint32(nil, uint32(step.Index)))
		h.Write(digest)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func digestField(value string, size int) []byte {
	if len(value) != size*2 || value != strings.ToLower(value) {
		return nil
	}
	decoded, err := hex.DecodeString(value)
	if err != nil {
		return nil
	}
	return decoded
}

func writeString(h hash.Hash, value string) {
	h.Write(binary.BigEndian.AppendUint32(nil, uint32(len(value))))
	h.Write([]byte(value))
}
