package sshgw

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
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
	policy *gate.ReadFilePolicy
}

func (t target) writePolicy() gate.WritePolicy {
	return gate.WritePolicy{Allow: t.entry.WriteAllow, DenyTokens: t.entry.WriteDenyTokens, SiteDeniedWords: t.entry.SiteDeniedWords, Units: t.entry.WriteUnits, Roots: t.entry.WriteRoots}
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
	authorize func(*gate.ReadFilePolicy, string) (gate.Result, error)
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
		authorize: func(policy *gate.ReadFilePolicy, cmd string) (gate.Result, error) {
			return gate.NewAuthorizer(policy).Authorize(cmd), nil
		},
	}
	for _, entry := range entries {
		var cfg *gate.PolicyConfig
		if p := entry.ReadFilePolicy; p != nil {
			cfg = &gate.PolicyConfig{Allow: p.Allow, Deny: p.Deny}
		}
		policy, err := gate.NewReadFilePolicy(cfg)
		if err != nil {
			return nil, fmt.Errorf("read_file policy for server %q: %w", entry.Name, err)
		}
		t.targets[entry.Name] = target{entry, policy}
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
	directory := args.text["directory"]
	if cmd == nil {
		refusal = "no command specified: pass cmdString (aliases: command, cmd)"
	} else if refusal = gate.ValidateCommand(cmd); refusal == "" {
		refusal = gate.ValidateDirectory(directory)
	}
	if refusal != "" {
		if target.entry.Writable {
			return t.executeWrite(ctx, target, args, caller, "[invalid command]", "invalid command or working directory", admit)
		}
		return failure(refusal), nil
	}
	if !exists {
		return unknownServer(name), nil
	}
	if target.policy == nil {
		return nil, errors.New("read_file policy unavailable")
	}
	v, err := t.authorize(target.policy, *cmd)
	v = gate.NewAuthorizer(target.policy).CheckDirectory(*cmd, stringValue(directory), v)
	if target.entry.Writable || (target.entry.WriteDenyTokens != nil && v.Decision == gate.DecisionAllow) {
		if err != nil {
			return t.executeWrite(ctx, target, args, caller, *cmd, "read authorization failed", admit)
		}
		policy := target.writePolicy()
		write, reason := gate.NewAuthorizer(target.policy).Writable(*cmd, stringValue(directory), v, policy)
		if write {
			return t.executeWrite(ctx, target, args, caller, *cmd, reason, admit)
		}
	}
	if err != nil {
		return nil, err
	}
	var label string
	switch v.Decision {
	case gate.DecisionAllow:
		label = "allow"
	case gate.DecisionRequiresApproval:
		label = "requiresApproval"
	case gate.DecisionDeny:
		if v.Deny != gate.DenySecretPath && v.Deny != gate.DenyClassification {
			return nil, errors.New("unclassified denial")
		}
		label = "deny"
	default:
		return nil, errors.New("unknown authorization verdict")
	}
	block := v.Decision != gate.DecisionAllow && (!t.shadow || v.Deny == gate.DenySecretPath)
	if !block {
		if err := admit(); err != nil {
			return nil, err
		}
	}
	if t.emit != nil {
		logged := *cmd
		if summary, content := gate.ContentSummary(logged); content {
			logged = summary
		} else if target.entry.Writable {
			logged = auditCommand(logged)
		}
		t.emit(DecisionEvent{label, v.Reason, name, logged, correlation, gate.TierLabel(v.Tier), t.shadow, &block})
	}
	if block {
		if v.Decision == gate.DecisionRequiresApproval {
			return approvalFailure{false, v.Reason, true}, nil
		}
		return failure(v.Reason), nil
	}

	r, err := t.ssh.Execute(ctx, target.entry, *cmd, args.number["timeout"], stringValue(directory))
	return target.commandResult(r, err)
}

func filterLines(text string, p gate.WritePolicy) string {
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
	if refusal := gate.ValidatePath(path, "remotePath"); refusal != "" {
		return failure(refusal), nil
	}
	target, exists := t.targets[name]
	if !exists {
		return unknownServer(name), nil
	}
	policy := target.writePolicy()
	if gate.SensitivePath(*path) || gate.RecordStore(*path) {
		return failure("path blocked by read_file secret denylist"), nil
	}
	if (target.entry.Writable || len(policy.DenyTokens) > 0) && policy.Blocks(*path) {
		return failure("server denied file path"), nil
	}
	canonical, refusal := target.policy.Evaluate(*path)
	if refusal != "" {
		return failure(refusal), nil
	}

	if err := admit(); err != nil {
		return nil, err
	}
	resolved, err := t.ssh.ResolveRealPath(ctx, target.entry, canonical)
	if err != nil {
		return transportFailure(err)
	}
	if resolved != "" && resolved != canonical {
		if gate.SensitivePath(resolved) || gate.RecordStore(resolved) {
			return failure("symlink target blocked: path blocked by read_file secret denylist"), nil
		}
		if (target.entry.Writable || len(policy.DenyTokens) > 0) && policy.Blocks(resolved) {
			return failure("server denied resolved file path"), nil
		}
		canonical, refusal = target.policy.Evaluate(resolved)
		if refusal != "" {
			return failure("symlink target blocked: " + refusal), nil
		}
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
