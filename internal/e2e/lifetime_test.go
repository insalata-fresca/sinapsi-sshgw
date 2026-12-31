//go:build e2e && linux

package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nats-io/nats.go"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
)

func testUnavailable(t *testing.T, c gatewayClient, a *testApprover, js nats.JetStreamContext) {
	t.Run("16_offline", func(t *testing.T) {
		id := approve(t, c, a, delayed)
		before, uses := file(t, lines), a.uses.Load()
		must(t, a.server.Close())
		out := step(t, c, id, 0, delayed)
		if out.OK || out.Code != "approver_unavailable" || out.Outcome != "not_started" || a.uses.Load() != uses {
			t.Fatalf("approver offline: %+v", out)
		}
		assertFile(t, lines, before)
	})
	a.listen(t)
	t.Run("16_lost_receipt", func(t *testing.T) {
		id := approve(t, c, a, delayed)
		before, uses, start := file(t, lines), a.uses.Load(), nextAuditSequence(t, js)
		claimed := make(chan bool, 1)
		a.intercept(t, approver.UsePath, func(w http.ResponseWriter, r *http.Request) {
			reply := httptest.NewRecorder()
			a.StandIn.ServeHTTP(reply, r)
			claimed <- reply.Code == http.StatusOK
			panic(http.ErrAbortHandler) // close without writing the recorded receipt
		})
		out := step(t, c, id, 0, delayed)
		if out.OK || out.Outcome != "not_started" || out.ApprovalState != "unknown" || a.uses.Load() != uses+1 || !<-claimed {
			t.Fatalf("lost Use reply: %+v", out)
		}
		auditPair(t, js, start, targetName, "not_started")
		if auditRecord(t, js, start+1)["approval_state"] != "unknown" {
			t.Fatal("missing unknown claim state")
		}
		if out := step(t, c, id, 0, delayed); out.OK || out.Code != "step_used" || a.uses.Load() != uses+1 {
			t.Fatalf("repeated Use after lost receipt: %+v", out)
		}
		assertFile(t, lines, before)
	})
}

func testLateApproval(t *testing.T, c gatewayClient, a *testApprover, js nats.JetStreamContext) {
	// Prepare case 7 first so no client makes any request between the late
	// decision and expiry. Use 61 seconds to allow for Unix second rounding.
	var earlier struct {
		ID      string    `json:"approval_id"`
		Expires time.Time `json:"expires_at"`
	}
	call(t, c, "propose_batch", object{"server": targetName, "commands": []string{delayed}, "ttl_seconds": 61}, &earlier)
	if !a.Decide(earlier.ID, true) || earlier.Expires.IsZero() {
		t.Fatal("could not prepare expiry check")
	}
	before, uses, start := file(t, lines), a.uses.Load(), nextAuditSequence(t, js)
	t.Run("06_late_approval", func(t *testing.T) {
		type opened struct {
			id    string
			until int64
		}
		pending := make(chan opened, 1)
		a.intercept(t, approver.OpenPath, func(w http.ResponseWriter, r *http.Request) {
			var body bytes.Buffer
			r.Body = io.NopCloser(io.TeeReader(r.Body, &body))
			reply := httptest.NewRecorder()
			a.StandIn.ServeHTTP(reply, r)
			var p approver.Proposal
			var o approver.Opened
			if reply.Code == http.StatusCreated && json.Unmarshal(body.Bytes(), &p) == nil && json.Unmarshal(reply.Body.Bytes(), &o) == nil {
				pending <- opened{o.ApprovalID, p.ValidUntil}
			}
			<-r.Context().Done()
		})
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		req := toolRequest(t, c, "propose_batch", object{"server": targetName, "commands": []string{appendCommand("late")}, "ttl_seconds": 61})
		if err := exchange(c, req.WithContext(ctx), new(object)); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected client timeout: %v", err)
		}
		select {
		case p := <-pending:
			if !a.Decide(p.id, true) {
				t.Fatal("late approval failed")
			}
			// Wait beyond both real expiries. A late decision must never
			// schedule a command, even after the HTTP client has gone away.
			until := time.Unix(p.until, 0)
			if until.Before(earlier.Expires) {
				t.Fatal("unexpected proposal expiry")
			}
			time.Sleep(time.Until(until.Add(100 * time.Millisecond)))
		default:
			t.Fatal("no proposal before timeout")
		}
		if a.uses.Load() != uses || nextAuditSequence(t, js) != start {
			t.Fatal("approval alone attempted a write")
		}
		assertFile(t, lines, before)
	})
	t.Run("07_past_deadline", func(t *testing.T) {
		out := step(t, c, earlier.ID, 0, delayed)
		if out.OK || out.Code != "approval_expired" || out.Outcome != "not_started" || a.uses.Load() != uses {
			t.Fatalf("expired approval: %+v", out)
		}
		assertFile(t, lines, before)
	})
}
