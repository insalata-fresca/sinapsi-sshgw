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

	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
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
	if summary, ok := gate.ContentSummary(command); ok {
		command = summary
	}
	if loc := credential.FindStringIndex(command); loc != nil {
		command = command[:loc[0]] + "[redacted]"
	}
	return command
}

type writeEvent struct {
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
	intent := writeIntent{writeEvent: writeEvent{e.target, maps.Clone(e.data)}, ready: make(chan bool, 1)}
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

func (p *Publisher) finishWrite(e writeEvent, reserved bool) {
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

func (t *Tools) executeWrite(ctx context.Context, target target, args arguments, caller, command, reason string, admit func() error) (any, error) {
	start := time.Now()
	raw := stringValue(firstValue(args.text["cmdString"], args.text["command"], args.text["cmd"]))
	event := writeEvent{target.entry.Name, object{
		"id": uuid(), "peer": caller, "cmd_sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(raw))),
		"ts": start.UTC().Format(time.RFC3339Nano), "caller": caller, "target": target.entry.Name,
		"command": auditCommand(command),
	}}
	if args.callerHint != "" {
		event.data["caller_hint"] = args.callerHint
		event.data["caller_hint_trust"] = "unverified"
	}
	reserved := false
	defer func() {
		if reason != "" || !reserved {
			event.data["decision"] = "deny"
			event.data["bytes_out"] = 0
			event.data["reason"] = reason
		}
		event.data["ts"] = time.Now().UTC().Format(time.RFC3339Nano)
		event.data["duration_ms"] = time.Since(start).Milliseconds()
		t.publisher.finishWrite(event, reserved)
	}()
	if reason != "" {
		return failure(reason), nil
	}
	if err := admit(); err != nil {
		reason = "command admission failed"
		return nil, err
	}
	if !t.publisher.beginWrite(ctx, event) {
		reason = "write audit unavailable"
		return failure(reason), nil
	}
	reserved = true
	policy := target.writePolicy()
	files, ok := policy.MutationPaths(command)
	if !ok {
		reason = "file mutation policy unavailable"
		return failure(reason), nil
	}
	for _, file := range files {
		parent, err := t.ssh.ResolveWriteParent(ctx, target.entry, file.Path, file.AllowDirectory, args.number["timeout"])
		if err != nil || !policy.VerifiedParent(file.Path, parent) {
			reason = "file mutation parent verification failed"
			return failure(reason), nil
		}
	}
	event.data["phase"] = "completion"
	event.data["bytes_out"] = 0
	event.data["decision"] = "allow"
	event.data["exit_code"] = -1
	r, err := t.ssh.Execute(ctx, target.entry, command, args.number["timeout"], stringValue(args.text["directory"]))
	if err == nil {
		event.data["exit_code"] = r.ExitCode
	}
	event.data["bytes_out"] = len(r.Stdout) + len(r.Stderr)
	return target.commandResult(r, err)
}
