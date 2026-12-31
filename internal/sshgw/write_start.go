package sshgw

import (
	"context"
	"errors"
	"log"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

// How a write ended, in its completion record. Only outcomeNotStarted proves
// that the command did not run.
const (
	outcomeNotStarted = "not_started"
	outcomeExited     = "exited"
	outcomeUnknown    = "unknown_remote_outcome"
)

// What happened to the approval of a write. A standing permission has no state.
const (
	approvalUnspent = "unspent"
	approvalRefused = "refused"
	approvalUnknown = "unknown"
	approvalSpent   = "spent"
)

var (
	errRevisionChanged = errors.New("server settings changed since the decision")
	errUseUnclear      = errors.New("approval use unclear")
)

// writeStart holds the last steps of a write: limits, disk check, approval,
// limits again. They run on an open channel, right before the command is sent.
// A process that dies after the use has spent an approval without a run. The
// opposite order could run a command twice.
type writeStart struct {
	tools    *Tools
	target   target
	context  string
	disk     *diskWrite
	step     *approvedStep // nil for a standing permission
	notAfter time.Time     // zero sets no limit
	approval string
	receipt  approver.Receipt // set once the approval is spent
	data     object
}

func (t *Tools) newWriteStart(ctx context.Context, s target, d decision, arrived time.Time, data object) *writeStart {
	w := &writeStart{tools: t, target: s, context: d.q.Context, disk: diskFor(d), step: d.step, data: data}
	if w.step != nil {
		w.notAfter = startLimit(ctx, arrived, t.opts.ApprovedStartWindowMs, w.step.grant.ValidUntil)
		w.setApproval(approvalUnspent)
	}
	return w
}

// startLimit is the earliest of the start window, the end of the approval and
// the deadline of the request.
func startLimit(ctx context.Context, arrived time.Time, windowMs int, validUntil int64) time.Time {
	limit := arrived.Add(time.Duration(windowMs) * time.Millisecond)
	// Compare before converting: a huge value would wrap around as a time.
	if validUntil <= limit.Unix() {
		limit = time.Unix(validUntil, 0)
	}
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(limit) {
		limit = deadline
	}
	return limit
}

func (w *writeStart) setApproval(state string) {
	w.approval = state
	w.data["approval_state"] = state
}

// setup bounds the steps before the connection by the same start limit.
func (w *writeStart) setup(ctx context.Context) (context.Context, context.CancelFunc) {
	if w.notAfter.IsZero() {
		return context.WithCancel(ctx)
	}
	return context.WithDeadline(ctx, w.notAfter)
}

func (w *writeStart) check(ctx context.Context) error {
	if !w.notAfter.IsZero() && !time.Now().Before(w.notAfter) {
		return sshclient.ErrStartExpired
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	current := w.tools.targets[w.target.entry.Name]
	if current.question(v.Decide, w.tools.rules.TableID).Context != w.context {
		return errRevisionChanged
	}
	return nil
}

func (w *writeStart) before(ctx context.Context, read sshclient.ReadDisk) error {
	if err := w.check(ctx); err != nil {
		return err
	}
	if w.disk != nil {
		if !w.disk.preflight(read) {
			return errDiskCheck
		}
		// Reading a table can take time. Recheck before even taking the step.
		if err := w.check(ctx); err != nil {
			return err
		}
	}
	if w.step == nil {
		return nil
	}
	// The step is taken here before the approver hears of it, so that this
	// gateway asks at most once for each step, also when the answer gets lost.
	if !w.tools.proposals.take(w.step.grant) {
		w.setApproval(approvalRefused)
		return ErrUseRefused
	}
	// Set first, so that a panic in the approver does not read as unspent.
	w.setApproval(approvalUnknown)
	eventID, _ := w.data["id"].(string)
	receipt, err := w.tools.approver.Use(ctx, w.step.grant, eventID)
	if errors.Is(err, ErrUseRefused) {
		w.setApproval(approvalRefused)
		return ErrUseRefused
	}
	want := approver.Receipt{ReceiptID: receipt.ReceiptID, ApprovalID: w.step.grant.ApprovalID, Step: w.step.grant.Step, EventID: eventID}
	if err != nil || receipt != want || !approver.ValidID(receipt.ReceiptID) {
		return errUseUnclear
	}
	w.receipt = receipt
	w.data["receipt_id"] = receipt.ReceiptID
	w.setApproval(approvalSpent)
	return w.check(ctx)
}

// finishWait bounds how long an answer waits for the approver to confirm how a
// step ended.
const finishWait = 12 * time.Second

// An acknowledged exit of zero advances a disk write only when the
// postflight also confirmed the exact change.
func (w *writeStart) stepOutcome(r sshclient.ExecResult, audited bool) approver.Outcome {
	switch {
	case !audited || r.Phase != sshclient.Exited || r.ExitSignal != "":
		return approver.Unknown
	case r.ExitCode != 0:
		return approver.Failed
	case w != nil && w.disk != nil && !w.disk.confirmed:
		return approver.Unknown
	}
	return approver.Succeeded
}

// finish reports a spent step to the approver once, and opens the next step only
// after a confirmed success. A client that went away does not stop it. It
// returns false if the approver did not confirm.
func (w *writeStart) finish(ctx context.Context, o approver.Outcome) bool {
	if w == nil || w.receipt.ReceiptID == "" {
		return true
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finishWait)
	defer cancel()
	if err := w.tools.approver.Finish(ctx, w.receipt, o); err != nil {
		log.Printf("APPROVAL_RESULT_UNCONFIRMED approval=%s step=%d outcome=%s", w.receipt.ApprovalID, w.receipt.Step, o)
		return false
	}
	if o == approver.Succeeded {
		w.tools.proposals.confirm(w.step.grant)
	}
	return true
}

// refusedStart reports whether the gateway itself stopped the write. Otherwise
// the connection failed or the client went away.
func refusedStart(err error) bool {
	for _, refusal := range []error{errDiskCheck, ErrUseRefused, errUseUnclear, errRevisionChanged, sshclient.ErrStartExpired} {
		if errors.Is(err, refusal) {
			return true
		}
	}
	return false
}

// startRefusal is a fixed text. A transport error may name the address.
func startRefusal(err error) string {
	var rejected *sshclient.HostKeyRejectedError
	switch {
	case errors.Is(err, errDiskCheck):
		return errDiskCheck.Error()
	case errors.As(err, &rejected):
		return rejected.Error()
	case errors.Is(err, ErrUseRefused):
		return "approval refused by the approver"
	case errors.Is(err, errUseUnclear):
		return "no clear answer from the approver"
	case errors.Is(err, errRevisionChanged):
		return "server settings changed since the decision"
	case errors.Is(err, sshclient.ErrStartExpired):
		return "command start window expired"
	case errors.Is(err, sshclient.ErrExecRefused):
		return "SSH server refused the command"
	case errors.Is(err, context.Canceled):
		return "request canceled before the command started"
	}
	return "SSH session unavailable"
}
