package sshgw

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"maps"
	"net/netip"
	"os"
	"regexp"
	"time"

	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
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

func (e writeEvent) subject() string             { return writeSubject + e.target }
func (e writeEvent) envelope(_, _ string) object { return e.data }

// The worker acknowledges only after JetStream acknowledges the intent.
// Use a separate immutable snapshot: cancellation can race worker delivery.
type writeIntent struct {
	writeEvent
	ready chan bool
}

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

func (p *Publisher) finishWrite(e writeEvent, reserved bool, reason string) {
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
		dropped(e)
		return
	}
	if !reserved {
		p.enqueue(e)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.reserved--
	if p.closed {
		dropped(e)
		return
	}
	// All other producers account for reserved slots under the same lock.
	p.queue <- e
}

func (t *Tools) hasWritableServer() bool {
	for _, target := range t.targets {
		if target.entry.Writable {
			return true
		}
	}
	return false
}

// SetWritePublisher is called before Run and before serving requests.
func (t *Tools) SetWritePublisher(p *Publisher) {
	t.publisher = p
	if p != nil {
		p.auditEnabled = t.hasWritableServer()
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
	if args.callerHint != "" {
		event.data["caller_hint"] = args.callerHint
		event.data["caller_hint_trust"] = "unverified"
	}
	return event
}

func (t *Tools) executeWrite(ctx context.Context, s target, args arguments, caller, correlation string, d decision, admit func() error) (any, error) {
	q := d.q
	event := newWriteEvent(s, args, caller, q.Command, t.event(s, d, q.Command, correlation, ""))
	reserved := false
	reason := "write interrupted"
	defer func() { t.publisher.finishWrite(event, reserved, reason) }()
	reject := func(msg string) (any, error) {
		reason = msg
		log.Printf("gateway refusal server=%q reason=%s", s.entry.Name, reason)
		return failure(reason), nil
	}
	if err := admit(); err != nil {
		reason = "command admission failed"
		return nil, err
	}
	for _, check := range d.Checks {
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
			return answer.refusal(), nil
		}
	}
	if err := t.authorizeWrite(s, d, event.data); err != nil {
		return reject("approval ticket unavailable")
	}
	if !t.publisher.beginWrite(ctx, event) {
		return reject("write audit unavailable")
	}
	reserved = true
	event.data["phase"] = "completion"
	event.data["decision"] = "allow"
	event.data["exit_code"] = -1
	r, err := t.ssh.Execute(ctx, s.entry, q.Command, args.number["timeout"], q.Directory)
	reason = ""
	if err == nil {
		event.data["exit_code"] = r.ExitCode
	}
	event.data["bytes_out"] = len(r.Stdout) + len(r.Stderr)
	return s.commandResult(r, err)
}
