package sshgw

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/netip"
	"os"
	"regexp"
	"time"

	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

// A stateless MCP hop only knows its TCP peer. Never trust a forwarded
// identity or request ID as the caller.
func peerIP(remote string) string {
	peer, err := netip.ParseAddrPort(remote)
	if err != nil {
		return "unknown"
	}
	return peer.Addr().Unmap().String()
}

var hintID = regexp.MustCompile(`^[A-Za-z0-9_./:@-]{1,128}$`)

// Only bounded identifiers may enter the audit record. No metadata is
// trusted as a principal or used by the authorization gate.
func callerHint(raw json.RawMessage) string {
	var meta map[string]json.RawMessage
	if json.Unmarshal(raw, &meta) != nil {
		return ""
	}
	for _, key := range []string{"caller", "thread_id", "threadId"} {
		var id string
		if json.Unmarshal(meta[key], &id) == nil && hintID.MatchString(id) {
			return id
		}
	}
	return ""
}

var credential = regexp.MustCompile(`(?i)([a-z_][a-z0-9_]*=|'[^']{9}|"[^"]{9}|password|passwd|secret|token|api[-_]?key|bearer|authorization|private[-_ ]?key|--pass|--user\b|(?:^|[\s'"])-[pu]|://[^/\s]+@)`)

// Suppress the entire suffix, including split/quoted values and malformed
// commands. Never interpolate arguments into the reason.
func auditCommand(command string) string {
	if summary, ok := ContentSummary(command); ok {
		command = summary
	}
	if loc := credential.FindStringIndex(command); loc != nil {
		command = command[:loc[0]] + "[redacted]"
	}
	return command
}

// auditText is the command as the write audit shows it. The target of a write
// that carries content stays visible.
func auditText(command string) string {
	logged := auditCommand(command)
	if _, content := ContentSummary(command); !content {
		logged = hideCommand(logged, command)
	}
	return logged
}

type writeEvent struct {
	start  time.Time
	target string
	data   object
}

func (e writeEvent) subjectSuffix() string       { return writeSubjectSuffix + e.target }
func (e writeEvent) envelope(_, _ string) object { return e.data }

func logDroppedWrite(e writeEvent) {
	log.Printf("WRITE_AUDIT_BACKFILL_REQUIRED target=%s ts=%s", e.target, e.data["ts"])
}

// The worker acknowledges only after the sink stores the intent.
// Use a separate immutable snapshot: cancellation can race worker delivery.
type writeIntent struct {
	writeEvent
	ready chan bool
}

// writeCompletion is the record of a write that got its intent stored. The
// worker answers exactly once: true only after the sink confirms it.
type writeCompletion struct {
	writeEvent
	ready chan bool
}

// Both sinks receive the same JSON and may confirm only durable storage.
type auditSink interface {
	record(subject string, data []byte) bool
}

func (p *Publisher) confirmAudit(event brokerEvent, sink auditSink, subject string, data []byte) bool {
	if !sink.record(subject, data) {
		p.dropped(event)
		return false
	}
	// Unreserved refusals are queued without a waiting caller.
	if reply := auditReply(event); reply != nil {
		reply <- true
	}
	return true
}

func auditReply(event brokerEvent) chan<- bool {
	switch e := event.(type) {
	case writeIntent:
		return e.ready
	case writeCompletion:
		return e.ready
	}
	return nil
}

// defaultCompletionWait bounds how long an answer waits for its completion
// record, including a reconnection and the records queued before it.
const defaultCompletionWait = 12 * time.Second

func (e writeEvent) journal() error {
	line, err := json.Marshal(e.data)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(os.Stdout, string(line))
	return err
}

func (p *Publisher) beginWrite(ctx context.Context, e writeEvent) bool {
	if p == nil || ctx.Err() != nil {
		return false
	}
	intent := writeIntent{writeEvent: writeEvent{e.start, e.target, maps.Clone(e.data)}, ready: make(chan bool, 1)}
	intent.data["phase"] = "intent"
	intent.data["decision"] = "allow"
	p.enqueue(intent)
	wait, cancel := context.WithTimeout(ctx, p.timeout+2*time.Second)
	defer cancel()
	select {
	case <-wait.Done():
		return false
	case ok := <-intent.ready:
		if !ok || ctx.Err() != nil || intent.journal() != nil {
			return false
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closed || len(p.queue)+p.reserved >= cap(p.queue) {
		return false
	}
	p.reserved++
	return true
}

// finishWrite records how a write ended. With a reserved slot it waits for the
// acknowledgement and reports whether the completion is confirmed. It takes no
// request context: a client that went away must not end the wait. Without a
// slot nothing ran, the record is only queued and the result is false.
func (p *Publisher) finishWrite(e writeEvent, reserved bool, reason string) bool {
	if reason != "" || !reserved {
		e.data["decision"] = "deny"
		e.data["bytes_out"] = 0
		e.data["reason"] = reason
	}
	e.data["ts"] = time.Now().UTC().Format(time.RFC3339Nano)
	e.data["duration_ms"] = time.Since(e.start).Milliseconds()
	if e.journal() != nil {
		log.Printf("WRITE_AUDIT_JOURNAL_FAILED id=%s", e.data["id"])
	}
	if p == nil {
		logDroppedWrite(e)
		return false
	}
	if !reserved {
		p.enqueue(e)
		return false
	}
	completion := writeCompletion{writeEvent: e, ready: make(chan bool, 1)}
	p.enqueueReserved(completion)
	limit := p.completionWait
	if limit <= 0 {
		limit = defaultCompletionWait
	}
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case confirmed := <-completion.ready:
		return confirmed
	case <-timer.C:
		// The worker still owns the record and logs it if it gets lost.
		return false
	}
}

func (p *Publisher) enqueueReserved(e writeCompletion) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reserved--
	if p.closed {
		p.dropped(e)
		return
	}
	// All other producers account for reserved slots under the same lock.
	p.queue <- e
}

// These join a transport error when the end of a write was not confirmed.
var (
	errCompletionUnconfirmed = errors.New("completion_audit_unconfirmed")
	errApprovalUnconfirmed   = errors.New("approval_result_unconfirmed")
)

// mark adds the flags to an answer without changing its exit code.
func (f auditFlag) mark(result any, err error) (any, error) {
	if f == (auditFlag{}) {
		return result, err
	}
	if err == nil {
		switch r := result.(type) {
		case execOutput:
			r.auditFlag = f
			return r, nil
		case outputFailure:
			r.auditFlag = f
			return r, nil
		case coreFailure:
			r.auditFlag = f
			return r, nil
		case toolFailure:
			r.auditFlag = f
			return r, nil
		}
	}
	if f.CompletionAuditUnconfirmed {
		err = errors.Join(err, errCompletionUnconfirmed)
	}
	if f.ApprovalResultUnconfirmed {
		err = errors.Join(err, errApprovalUnconfirmed)
	}
	return result, err
}

func (t *Tools) hasWritableServer() bool {
	for _, target := range t.targets {
		if target.entry.Writable {
			return true
		}
	}
	return false
}

// needsAuditStream reports whether this deployment can change a server, by a
// command or by an upload. A server for uploads only is not Writable.
func (t *Tools) needsAuditStream() bool {
	return t.hasWritableServer() || t.uploads != nil && len(t.uploads.checked) > 0
}

// SetWritePublisher is called before Run and before serving requests.
func (t *Tools) SetWritePublisher(p *Publisher) {
	t.publisher = p
	if p != nil {
		p.auditEnabled = t.needsAuditStream()
	}
}

func newWriteEvent(target target, args arguments, caller, command string, e DecisionEvent) writeEvent {
	start := time.Now()
	raw := stringValue(firstValue(args.text["cmdString"], args.text["command"], args.text["cmd"]))
	event := writeEvent{start, target.entry.Name, object{
		"rules_sha256": e.TableID, "id": uuid(), "peer": caller, "cmd_sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(raw))),
		"ts": start.UTC().Format(time.RFC3339Nano), "caller": caller, "target": target.entry.Name,
		"command": auditText(command),
	}}
	e.fields(event.data)
	if e.Command == decisionUnavailable {
		event.data["command"] = decisionUnavailable
	}
	event.data["revision"] = target.revision
	if args.identity != "" {
		event.data["caller"] = args.identity
	}
	if args.callerHint != "" {
		event.data["caller_hint"] = args.callerHint
		event.data["caller_hint_trust"] = "unverified"
	}
	return event
}

func (t *Tools) executeWrite(ctx context.Context, s target, args arguments, caller, correlation string, d decision, admit func() error) (result any, err error) {
	q := d.q
	event := newWriteEvent(s, args, caller, q.Command, t.event(s, d, q.Command, correlation, ""))
	reserved := false
	reason := "write interrupted"
	var run *writeStart
	var r sshclient.ExecResult
	defer func() {
		// The approver hears of the end only after the record had its chance.
		audited := t.publisher.finishWrite(event, reserved, reason)
		result, err = auditFlag{
			CompletionAuditUnconfirmed: reserved && !audited,
			ApprovalResultUnconfirmed:  !run.finish(ctx, run.stepOutcome(r, audited)),
		}.mark(result, err)
	}()
	reject := func(msg string) toolFailure {
		reason = msg
		log.Printf("gateway refusal server=%q reason=%s", s.entry.Name, reason)
		return failure(reason)
	}
	if err := admit(); err != nil {
		reason = "command admission failed"
		return nil, err
	}
	// Parent verification itself uses SSH. File mode requires durable intent
	// even for that connection. Keep the existing broker ordering intact.
	local := t.publisher.LocalAudit()
	checkParents := func() any {
		for _, check := range d.Checks {
			if check.Disk {
				continue
			}
			parent, err := t.ssh.ResolveWriteParent(ctx, s.entry, check.Path, check.Folder, args.number["timeout"])
			if err != nil {
				return reject("file mutation parent verification failed")
			}
			question := s.question(v.Parent, t.rules.TableID)
			question.File, question.Parent = check.Path, parent
			answer := t.ask(ctx, s, question)
			if answer.Decision != v.Allow {
				e := t.event(s, answer, q.Command, correlation, "")
				e.fields(event.data)
				if answer.err != nil {
					event.data["command"] = decisionUnavailable
				}
				if t.emit != nil {
					t.emit(e)
				}
				reason = answer.reason()
				return answer.refusal()
			}
		}
		return nil
	}
	if !local {
		if refused := checkParents(); refused != nil {
			return refused, nil
		}
	}
	if err := t.permission(s, d, event.data); err != nil {
		return reject("approval ticket unavailable"), nil
	}
	run = t.newWriteStart(ctx, s, d, args.arrived, event.data)
	stopped := func(msg string) (any, error) {
		reject(msg)
		event.data["outcome"] = outcomeNotStarted
		return toolFailure{Error: msg, Outcome: outcomeNotStarted, ApprovalState: run.approval}, nil
	}
	if err := run.check(ctx); err != nil {
		return stopped(startRefusal(err))
	}
	// The intent comes first: while it is not stored, nothing connects and the
	// approval stays unspent.
	intentCtx, cancel := run.setup(ctx)
	acked := t.publisher.beginWrite(intentCtx, event)
	cancel()
	if !acked {
		return stopped("write audit unavailable")
	}
	reserved = true
	event.data["phase"] = "completion"
	event.data["decision"] = "allow"
	event.data["outcome"] = outcomeUnknown
	if local {
		if refused := checkParents(); refused != nil {
			event.data["outcome"] = outcomeNotStarted
			return refused, nil
		}
	}
	dispatch := sshclient.Dispatch{NotAfter: run.notAfter, Before: run.before}
	if run.disk != nil {
		dispatch.After = run.disk.postflight
	}
	r, err = t.ssh.ExecuteDispatch(ctx, s.entry, q.Command, args.number["timeout"], q.Directory, dispatch)
	if r.Phase == sshclient.NotStarted && refusedStart(err) {
		return stopped(startRefusal(err))
	}
	reason = ""
	if r.Phase == sshclient.NotStarted {
		msg := startRefusal(err)
		event.data["outcome"], event.data["reason"], event.data["bytes_out"] = outcomeNotStarted, msg, 0
		event.data["exit_code"] = -1
		return toolFailure{Error: msg, Outcome: outcomeNotStarted, ApprovalState: run.approval}, nil
	}
	event.data["bytes_out"] = len(r.Stdout) + len(r.Stderr)
	if r.Phase == sshclient.Exited {
		event.data["outcome"] = outcomeExited
		if !r.SignalOnly {
			event.data["exit_code"] = r.ExitCode
		}
		if r.ExitSignal != "" {
			r.ExitSignal = signalName(r.ExitSignal)
			event.data["exit_signal"] = r.ExitSignal
		}
	} else {
		event.data["exit_code"] = -1
	}
	if run.disk != nil {
		if !run.disk.confirmed || err != nil || r.StdoutTruncated || r.StderrTruncated {
			run.disk.confirmed = false
			event.data["disk_check"] = "unconfirmed"
			return diskFailure(r), nil
		}
		event.data["disk_check"] = "confirmed"
	}
	return s.writeResult(r, err, d.step != nil)
}

// A peer can put arbitrary text in an SSH signal field. Only carry known
// signal names into the audit log and the response.
func signalName(name string) string {
	switch name {
	case "ABRT", "ALRM", "FPE", "HUP", "ILL", "INT", "KILL", "PIPE", "QUIT", "SEGV", "TERM", "USR1", "USR2":
		return name
	}
	return "UNKNOWN"
}
