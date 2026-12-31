// Package approverapi validates the v2 wire protocol for both ledger implementations.
package approverapi

import (
	"bytes"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/jsontext"
)

// Store receives validated requests. Only contract refusals are safe to disclose.
type Store interface {
	Open(approver.Proposal) (approver.Opened, error)
	Lookup(approver.LookupRequest) (approver.Grant, error)
	Use(approver.UseRequest) (approver.Receipt, error)
	Finish(approver.FinishRequest) error
}

type Handler struct {
	Store Store
	Token string
}

const invalidRequest = approver.Refusal("invalid_request")

func (s Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	authorization := r.Header.Values("Authorization")
	if s.Token == "" || len(authorization) != 1 || subtle.ConstantTimeCompare([]byte(authorization[0]), []byte("Bearer "+s.Token)) != 1 {
		fail(w, approver.Refusal("unauthorized"))
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		fail(w, approver.Refusal("method_not_allowed"))
		return
	}
	contentTypes := r.Header.Values("Content-Type")
	if len(contentTypes) != 1 {
		fail(w, approver.Refusal("unsupported_media_type"))
		return
	}
	media, _, err := mime.ParseMediaType(contentTypes[0])
	if err != nil || media != "application/json" {
		fail(w, approver.Refusal("unsupported_media_type"))
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, approver.MaxBodyBytes))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			fail(w, approver.Refusal("body_too_large"))
		} else {
			fail(w, invalidRequest)
		}
		return
	}

	switch r.URL.Path {
	case approver.OpenPath:
		var p approver.Proposal
		fields := object(raw, "action", "proposal_id", "caller", "server", "revision", "tableId", "valid_until", "steps", "request_digest")
		var steps []json.RawMessage
		if fields == nil || json.Unmarshal(fields["steps"], &steps) != nil || len(steps) > approver.MaxSteps {
			fail(w, invalidRequest)
			return
		}
		for _, step := range steps {
			if object(step, "index", "command", "step_digest") == nil {
				fail(w, invalidRequest)
				return
			}
		}
		if json.Unmarshal(raw, &p) != nil {
			fail(w, invalidRequest)
			return
		}
		if err := s.validate(p); err != nil {
			fail(w, err)
			return
		}
		reply, problem := s.Store.Open(p)
		send(w, http.StatusCreated, reply, problem)

	case approver.LookupPath:
		var req approver.LookupRequest
		if !decode(raw, &req, "approval_id", "step", "caller") || !validLookup(req) {
			fail(w, invalidRequest)
			return
		}
		reply, problem := s.Store.Lookup(req)
		send(w, http.StatusOK, reply, problem)

	case approver.UsePath:
		var req approver.UseRequest
		if !decode(raw, &req, "approval_id", "step", "caller", "proposal_id", "request_digest", "step_digest", "valid_until", "event_id") ||
			!validLookup(req.LookupRequest) || !approver.ValidID(req.EventID) || strings.Contains(req.EventID, s.Token) || !lowerHex(req.ProposalID, 16) ||
			!lowerHex(req.RequestDigest, 32) || !lowerHex(req.StepDigest, 32) || req.ValidUntil <= 0 {
			fail(w, invalidRequest)
			return
		}
		reply, problem := s.Store.Use(req)
		send(w, http.StatusOK, reply, problem)

	case approver.FinishPath:
		var req approver.FinishRequest
		if !decode(raw, &req, "receipt_id", "approval_id", "step", "event_id", "outcome") ||
			!approver.ValidID(req.ReceiptID) || !approver.ValidID(req.ApprovalID) || !approver.ValidID(req.EventID) ||
			req.Step < 0 || req.Step >= approver.MaxSteps ||
			(req.Outcome != approver.Succeeded && req.Outcome != approver.Failed && req.Outcome != approver.Unknown) {
			fail(w, invalidRequest)
			return
		}
		if problem := s.Store.Finish(req); problem != nil {
			fail(w, problem)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)

	default:
		fail(w, approver.Refusal("route_not_found"))
	}
}

func decode(raw []byte, dst any, keys ...string) bool {
	return object(raw, keys...) != nil && json.Unmarshal(raw, dst) == nil
}

// object validates the exact shape and decoded key names before encoding/json
// can accept case variants, collapse duplicates or replace lone surrogates.
func object(raw []byte, keys ...string) map[string]json.RawMessage {
	d := json.NewDecoder(bytes.NewReader(raw))
	start, err := d.Token()
	if err != nil || start != json.Delim('{') {
		return nil
	}
	fields := make(map[string]json.RawMessage, len(keys))
	for d.More() {
		token, err := d.Token()
		key, ok := token.(string)
		if err != nil || !ok || !slices.Contains(keys, key) || fields[key] != nil {
			return nil
		}
		var value json.RawMessage
		if d.Decode(&value) != nil || bytes.Equal(value, []byte("null")) ||
			(value[0] == '"' && !jsontext.ValidString(value)) {
			return nil
		}
		fields[key] = value
	}
	end, err := d.Token()
	if err != nil || end != json.Delim('}') || len(fields) != len(keys) {
		return nil
	}
	if _, err := d.Token(); err != io.EOF {
		return nil
	}
	return fields
}

func send(w http.ResponseWriter, status int, reply any, problem error) {
	if problem != nil {
		fail(w, problem)
		return
	}
	writeJSON(w, status, reply)
}

func fail(w http.ResponseWriter, problem error) {
	code, ok := problem.(approver.Refusal)
	if !ok || code.HTTPStatus() == 0 {
		writeJSON(w, http.StatusServiceUnavailable, approver.ErrorResponse{Error: "unavailable"})
		return
	}
	writeJSON(w, code.HTTPStatus(), approver.ErrorResponse{Error: string(code)})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func validLookup(req approver.LookupRequest) bool {
	return approver.ValidID(req.ApprovalID) && approver.ValidScope(req.Caller) && req.Step >= 0 && req.Step < approver.MaxSteps
}

func (s Handler) validate(p approver.Proposal) error {
	if p.Action != approver.Action {
		return approver.Refusal("unsupported_action")
	}
	if strings.Contains(p.ProposalID, s.Token) || strings.Contains(p.RequestDigest, s.Token) || strings.Contains(p.TableID, s.Token) ||
		strings.Contains(p.Caller, s.Token) || strings.Contains(p.Server, s.Token) || strings.Contains(p.Revision, s.Token) ||
		!lowerHex(p.ProposalID, 16) || !lowerHex(p.TableID, 32) || !lowerHex(p.RequestDigest, 32) ||
		!approver.ValidScope(p.Caller) || !approver.ValidScope(p.Server) || !approver.ValidScope(p.Revision) ||
		len(p.Steps) < 1 || len(p.Steps) > approver.MaxSteps {
		return invalidRequest
	}
	for i, step := range p.Steps {
		if step.Index != i || step.Command == "" || strings.Contains(step.Command, s.Token) || strings.Contains(step.StepDigest, s.Token) ||
			!lowerHex(step.StepDigest, 32) {
			return invalidRequest
		}
		if step.StepDigest != approver.StepDigest(step.Command) {
			return approver.Refusal("digest_mismatch")
		}
	}
	digest, err := approver.RequestDigest(p)
	if err != nil || p.RequestDigest != digest {
		return approver.Refusal("digest_mismatch")
	}

	return nil
}

func lowerHex(value string, size int) bool {
	if len(value) != size*2 {
		return false
	}
	_, err := hex.DecodeString(value)
	return err == nil && value == strings.ToLower(value)
}
