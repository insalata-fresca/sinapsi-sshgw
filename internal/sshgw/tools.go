package sshgw

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

type Transport interface {
	Execute(context.Context, registry.ServerEntry, string, *int, string) (sshclient.ExecResult, error)
	ResolveWriteParent(context.Context, registry.ServerEntry, string, bool, *int) (string, error)
	ResolveRealPath(context.Context, registry.ServerEntry, string) (string, error)
	ReadFile(context.Context, registry.ServerEntry, string, *int) (sshclient.ReadResult, error)
	Upload(context.Context, registry.ServerEntry, sshclient.Upload, io.Reader) (string, error)
}

type target struct {
	entry  registry.ServerEntry
	policy *core.Policy
}

// A token filter can refuse a read on the write path even on a read-only server.
func (t target) auditsWrites() bool {
	return t.entry.Writable || t.entry.WriteDenyTokens != nil
}

func (t target) writePolicy() core.WritePolicy {
	return core.WritePolicy{Allow: t.entry.WriteAllow, DenyTokens: t.entry.WriteDenyTokens, SiteDeniedWords: t.entry.SiteDeniedWords, Units: t.entry.WriteUnits, Roots: t.entry.WriteRoots}
}

// CoreNames reports the selected engine for each operation.
func (t *Tools) CoreNames() map[string]string {
	return t.decider.CoreNames()
}

type Tools struct {
	publisher *Publisher
	uploads   *uploads
	targets   map[string]target
	servers   []serverInfo
	ssh       Transport
	emit      func(DecisionEvent)
	shadow    bool
	opts      config.Options
	slots     chan struct{}
	decider   *core.Decider
	authorize func(context.Context, string, string, core.Policy) core.CommandAnswer
}

type serverInfo struct {
	Name     string  `json:"name"`
	Host     *string `json:"host"`
	Port     int     `json:"port"`
	Username *string `json:"username"`
	Readonly bool    `json:"readonly"`
	Mode     string  `json:"authz_mode"`
}

func NewTools(reg *registry.Registry, ssh Transport, opts config.Options, shadow bool, emit func(DecisionEvent)) (*Tools, error) {
	return NewToolsWithDecider(reg, ssh, opts, shadow, emit, core.Builtin())
}

func NewToolsWithDecider(reg *registry.Registry, ssh Transport, opts config.Options, shadow bool, emit func(DecisionEvent), decider *core.Decider) (*Tools, error) {
	if decider == nil {
		return nil, errors.New("decision core required")
	}
	if client, ok := ssh.(*sshclient.Client); ok {
		client.SetDecider(decider)
	}
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	if reg == nil || ssh == nil {
		return nil, errors.New("registry and SSH transport are required")
	}
	// A mixed registry must never let legacy global shadow mode bypass
	// the write policy or grant writes to its read-only neighbors.
	entries := reg.All()
	for _, entry := range entries {
		if entry.HasWritePolicy() {
			shadow = false
			break
		}
	}
	t := &Tools{
		targets: make(map[string]target), servers: make([]serverInfo, 0), ssh: ssh, opts: opts,
		shadow: shadow, emit: emit, slots: make(chan struct{}, opts.MaxConcurrentCommands),
		decider: decider, authorize: decider.Command,
	}
	for _, entry := range entries {
		policy := &core.Policy{}
		if cfg := entry.ReadFilePolicy; cfg != nil {
			policy.Allow, policy.Deny = cfg.Allow, cfg.Deny
		}
		server := target{entry, policy}
		if err := core.ValidatePolicy(*policy, server.writePolicy()); err != nil {
			return nil, fmt.Errorf("policy for server %q: %w", entry.Name, err)
		}
		t.targets[entry.Name] = server
		t.servers = append(t.servers, serverInfo{entry.Name, entry.DisplayHost(), entry.Port, entry.DisplayUsername(), !shadow && !entry.Writable, modeLabel(shadow)})
	}
	return t, nil
}

// Admit before invoking a transport-bearing tool. The caller holds the slot
// through response delivery so slow readers retain bounded output.
func (t *Tools) admit(ctx context.Context, timeout *int) (func(), error) {
	ms := t.opts.CommandTimeoutMs
	if timeout != nil {
		ms = min(max(*timeout, 1), config.MaxCommandTimeoutMs)
	}
	wait, cancel := context.WithTimeout(ctx, time.Duration(ms)*time.Millisecond)
	defer cancel()
	select {
	case t.slots <- struct{}{}:
		if err := wait.Err(); err != nil {
			<-t.slots
			return nil, err
		}
		return func() { <-t.slots }, nil
	case <-wait.Done():
		return nil, wait.Err()
	}
}

func selectServer(args arguments, fallback string) (string, string) {
	selector := firstValue(args.text["connectionName"], args.text["server"])
	if selector != nil {
		return *selector, gate.ValidateConnectionName(selector)
	}
	if fallback == "" {
		return "", "no server specified: pass connectionName (or server)"
	}
	return fallback, ""
}

func (t *Tools) execute(ctx context.Context, args arguments, correlation, caller string, admit func() error) (any, error) {
	name, refusal := selectServer(args, "default")
	if refusal != "" {
		return failure(refusal), nil
	}
	cmd := firstValue(args.text["cmdString"], args.text["command"], args.text["cmd"])
	target, exists := t.targets[name]
	auditRefusal := func(command, reason string, cause error) {
		if target.auditsWrites() {
			event := newWriteEvent(target, args, caller, command)
			if cause != nil {
				t.markCoreRefusal(event, command, cause)
			}
			t.publisher.finishWrite(event, false, reason)
		}
	}
	directory := args.text["directory"]
	if cmd == nil {
		refusal = "no command specified: pass cmdString (aliases: command, cmd)"
	} else if refusal = gate.ValidateCommand(cmd); refusal == "" {
		refusal = gate.ValidateDirectory(directory)
	}
	if refusal != "" {
		const invalid = "invalid command or working directory"
		if target.entry.Writable {
			auditRefusal("[invalid command]", invalid, nil)
			return failure(invalid), nil
		}
		return failure(refusal), nil
	}
	if !exists {
		return unknownServer(name), nil
	}
	if target.policy == nil {
		return nil, errors.New("read_file policy unavailable")
	}
	coreRefusal := func(reason string, cause error) (any, error) {
		t.emitCoreRefusal(target, *cmd, correlation, reason, cause)
		auditRefusal(*cmd, reason, cause)
		return failure(reason), nil
	}
	v := t.authorize(ctx, *cmd, stringValue(directory), *target.policy)
	if v.Err != nil {
		if v.Err == core.ErrRefused || v.Err == core.ErrBusy || errors.Is(v.Err, core.ErrDisagree) {
			if v.Reason == "" {
				v.Reason = v.Err.Error()
			}
			return coreRefusal(v.Reason, v.Err)
		}
		const failed = "read authorization failed"
		if target.entry.Writable || target.auditsWrites() && v.Decision == core.Allow {
			auditRefusal(*cmd, failed, nil)
			return failure(failed), nil
		}
		return nil, v.Err
	}
	if target.auditsWrites() && (target.entry.Writable || v.Decision == core.Allow) {
		w := t.decider.Writes(ctx, *cmd, stringValue(directory), v, *target.policy, target.writePolicy())
		if w.Err != nil {
			return coreRefusal(w.Refusal, w.Err)
		}
		if w.Refusal != "" {
			auditRefusal(*cmd, t.eventReason(protocol.OpWrites, w.Refusal, *cmd), nil)
			return failure(w.Refusal), nil
		}
		if w.IsWrite {
			return t.executeWrite(ctx, target, args, caller, correlation, *cmd, w.Paths, admit)
		}
	}
	var label string
	switch v.Decision {
	case core.Allow:
		label = "allow"
	case core.Approval:
		label = "requiresApproval"
	case core.Deny:
		if v.Deny != core.Secret && v.Deny != core.Classification {
			return nil, errors.New("unclassified denial")
		}
		label = "deny"
	default:
		return nil, errors.New("unknown authorization verdict")
	}
	block := v.Decision != core.Allow && (!t.shadow || v.Deny == core.Secret)
	if !block {
		if err := admit(); err != nil {
			return nil, err
		}
	}
	if t.emit != nil {
		event := DecisionEvent{
			Verdict: label, Reason: t.eventReason(protocol.OpCommands, v.Reason, *cmd), Server: name,
			Command: *cmd, Original: *cmd, CorrelationID: correlation,
			Tier: core.TierLabel(v.Result), Shadow: t.shadow, Enforced: &block,
		}
		if summary, content := gate.ContentSummary(*cmd); content {
			// A summary leaves the content out: known verbs, fixed flags, eligible target paths.
			event.Command, event.Original = summary, summary
		} else if target.entry.Writable {
			event.Command = auditCommand(*cmd)
		}
		t.emit(event)
	}
	if block {
		if v.Decision == core.Approval {
			return approvalFailure{false, v.Reason, true}, nil
		}
		return failure(v.Reason), nil
	}

	r, err := t.ssh.Execute(ctx, target.entry, *cmd, args.number["timeout"], stringValue(directory))
	return target.commandResult(r, err)
}

const decisionUnavailable = "[decision unavailable]"

// eventReason returns the reason as an event may show it. Only a reason that Go
// wrote or confirmed is known to quote the command. An external core that decides
// alone can write any text, so its reason is hidden with any part of the command.
func (t *Tools) eventReason(op protocol.Op, reason, command string) string {
	if reason != "" && t.decider.Alone(op) && auditText(command) != command {
		return hiddenText
	}
	return hideReason(reason, command)
}

func (t *Tools) emitCoreRefusal(target target, cmd, correlation, reason string, cause error) {
	if t.emit != nil {
		block := true
		event := DecisionEvent{
			Verdict: "deny", Reason: reason, Server: target.entry.Name, Command: decisionUnavailable,
			CorrelationID: correlation, Tier: "unknown", Shadow: t.shadow, Enforced: &block, QuestionSHA256: core.QuestionSHA256(cause),
		}
		if t.decider.Health() == nil {
			event.Command = auditCommand(cmd)
			if _, content := gate.ContentSummary(cmd); !content {
				event.Original = cmd
			}
		}
		t.emit(event)
	}
}

func (t *Tools) emitFileDisagreement(target target, tool, digest string) {
	if t.emit == nil || digest == "" {
		return
	}
	block := true
	t.emit(DecisionEvent{
		Tool: tool, Verdict: "deny", Reason: core.ErrDisagree.Error(), Server: target.entry.Name,
		Command: decisionUnavailable, Shadow: t.shadow, Enforced: &block, QuestionSHA256: digest,
	})
}

func filterLines(text string, p core.WritePolicy) string {
	var result strings.Builder
	count := 0
	for line := range strings.SplitAfterSeq(text, "\n") {
		if p.Blocks(strings.TrimRight(line, "\r\n")) {
			count++
			continue
		}
		result.WriteString(line)
	}
	if count == 0 {
		return text
	}
	if result.Len() > 0 && !strings.HasSuffix(result.String(), "\n") {
		result.WriteByte('\n')
	}
	fmt.Fprintf(&result, "[filtered: %d lines matching protected tokens]", count)
	return result.String()
}

func (target target) commandResult(r sshclient.ExecResult, err error) (any, error) {
	if target.entry.WriteDenyTokens != nil {
		policy := target.writePolicy()
		r.Stdout = filterLines(r.Stdout, policy)
		r.Stderr = filterLines(r.Stderr, policy)
	}
	if errors.Is(err, sshclient.ErrOutputLimitExceeded) || r.StdoutTruncated || r.StderrTruncated {
		return outputFailure{false, "command output limit exceeded; output is incomplete", r.StdoutTruncated, r.StderrTruncated, r.Stdout, sanitized(r.Stderr)}, nil
	}
	if err != nil {
		return transportFailure(err)
	}
	return execOutput{r.ExitCode == 0, r.ExitCode, r.Stdout, sanitized(r.Stderr)}, nil
}

func (t *Tools) readFile(ctx context.Context, args arguments, admit func() error) (any, error) {
	name, refusal := selectServer(args, "")
	if refusal != "" {
		return failure(refusal), nil
	}
	path := args.text["remotePath"]
	if path != nil && len(*path) > protocol.MaxStage1Path {
		return failure(core.PathLimitReason), nil
	}
	if refusal := gate.ValidatePath(path, "remotePath"); refusal != "" {
		return failure(refusal), nil
	}
	target, exists := t.targets[name]
	if !exists {
		return unknownServer(name), nil
	}
	policy := target.writePolicy()
	var words []string
	if target.entry.Writable || len(policy.DenyTokens) > 0 {
		words = slices.Concat(policy.SiteDeniedWords, policy.DenyTokens)
	}
	if target.policy == nil {
		return failure("read_file policy unavailable"), nil
	}
	answer := t.decider.ReadFile(ctx, *path, *target.policy, words, false)
	if answer.Refusal != "" {
		t.emitFileDisagreement(target, "sshgw.read_file", answer.QuestionSHA256)
		return failure(answer.Refusal), nil
	}
	canonical := answer.Canonical
	if err := admit(); err != nil {
		return nil, err
	}
	resolved, err := t.ssh.ResolveRealPath(ctx, target.entry, canonical)
	if err != nil {
		return transportFailure(err)
	}
	if resolved != "" && resolved != canonical {
		answer = t.decider.ReadFile(ctx, resolved, *target.policy, words, true)
		if answer.Refusal != "" {
			t.emitFileDisagreement(target, "sshgw.read_file", answer.QuestionSHA256)
			return failure(answer.Refusal), nil
		}
		canonical = answer.Canonical
	}
	cap := t.opts.ReadFileDefaultMaxBytes
	if size := args.number["max_bytes"]; size != nil {
		cap = min(max(*size, 1), t.opts.ReadFileHardMaxBytes)
	}
	r, err := t.ssh.ReadFile(ctx, target.entry, canonical, &cap)
	if err != nil {
		return transportFailure(err)
	}
	if r.NotFound {
		return failure("file not found: " + canonical), nil
	}
	if r.IsDirectory {
		return failure("path is a directory: " + canonical), nil
	}
	content, encoding := "", "utf-8"
	if utf8.Valid(r.Bytes) {
		content = string(r.Bytes)
	} else {
		content, encoding = base64.StdEncoding.EncodeToString(r.Bytes), "base64"
	}
	return readOutput{true, canonical, r.TotalSize, len(r.Bytes), r.Truncated, fmt.Sprintf("%x", sha256.Sum256(r.Bytes)), encoding, content}, nil
}

func transportFailure(err error) (any, error) {
	var rejected *sshclient.HostKeyRejectedError
	if errors.As(err, &rejected) {
		return failure(rejected.Error()), nil
	}
	return nil, err
}

func firstValue(values ...*string) *string {
	for _, v := range values {
		if v != nil {
			return v
		}
	}
	return nil
}

func stringValue(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func sanitized(s string) *string {
	text := gate.Sanitize(s)
	if text == "" {
		return nil
	}
	return &text
}

type toolFailure struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

func failure(message string) toolFailure { return toolFailure{false, message} }

func unknownServer(name string) toolFailure { return failure("unknown server '" + name + "'") }

type approvalFailure struct {
	OK               bool   `json:"ok"`
	Error            string `json:"error"`
	RequiresApproval bool   `json:"requiresApproval"`
}

type execOutput struct {
	OK       bool    `json:"ok"`
	ExitCode int     `json:"exitCode"`
	Stdout   string  `json:"stdout"`
	Stderr   *string `json:"stderr"`
}

type outputFailure struct {
	OK              bool    `json:"ok"`
	Error           string  `json:"error"`
	StdoutTruncated bool    `json:"stdout_truncated"`
	StderrTruncated bool    `json:"stderr_truncated"`
	Stdout          string  `json:"stdout"`
	Stderr          *string `json:"stderr"`
}

type readOutput struct {
	OK            bool   `json:"ok"`
	Path          string `json:"path"`
	Size          int64  `json:"size"`
	ReturnedBytes int    `json:"returned_bytes"`
	Truncated     bool   `json:"truncated"`
	SHA256        string `json:"sha256"`
	Encoding      string `json:"encoding"`
	Content       string `json:"content"`
}

func modeLabel(shadow bool) string {
	if shadow {
		return "shadow"
	}
	return "enforce"
}

func nullableInt32(encoded []byte) (*int, error) {
	if string(encoded) == "null" {
		return nil, nil
	}
	n, err := strconv.ParseInt(string(encoded), 10, 32)
	v := int(n)
	return &v, err
}
