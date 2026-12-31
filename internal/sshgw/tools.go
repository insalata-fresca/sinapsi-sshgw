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
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

type Transport interface {
	Execute(context.Context, registry.ServerEntry, string, *int, string) (sshclient.ExecResult, error)
	// ExecuteDispatch runs a write. It calls Dispatch.Before once, on an open
	// channel, and sends nothing if that fails.
	ExecuteDispatch(context.Context, registry.ServerEntry, string, *int, string, sshclient.Dispatch) (sshclient.ExecResult, error)
	ResolveWriteParent(context.Context, registry.ServerEntry, string, bool, *int) (string, error)
	ResolveRealPath(context.Context, registry.ServerEntry, string) (string, error)
	ReadFile(context.Context, registry.ServerEntry, string, *int) (sshclient.ReadResult, error)
	Upload(context.Context, registry.ServerEntry, sshclient.Upload, io.Reader) (sshclient.UploadResult, error)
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
	rules     rules.Snapshot
	approver  Approver
	identity  config.Identity
	client    config.Client
	proposals proposalStore
	opts      config.Options
	slots     chan struct{}
	decider   *core.Decider
}

type serverInfo struct {
	Name     string  `json:"name"`
	Host     *string `json:"host"`
	Port     int     `json:"port"`
	Username *string `json:"username"`
	Readonly bool    `json:"readonly"`
	Mode     string  `json:"authz_mode"`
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
		return *selector, ValidateConnectionName(selector)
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
	s, exists := t.targets[name]
	if cmd == nil {
		return failure("no command specified: pass cmdString (aliases: command, cmd)"), nil
	}
	if !exists {
		return unknownServer(name), nil
	}
	q := s.question(v.Decide, t.rules.TableID)
	q.Command, q.Directory = *cmd, stringValue(args.text["directory"])
	q.Table = t.rules.Table.RowsFor(*cmd)
	var d decision
	if args.namesApproval() {
		d = t.askApproved(ctx, s, args, q)
	} else {
		d = t.ask(ctx, s, q)
	}
	if d.Decision == v.Allow && d.Class != v.Read {
		return t.executeWrite(ctx, s, args, caller, correlation, d, admit)
	}
	if d.Decision == v.Allow {
		if err := admit(); err != nil {
			return nil, err
		}
	}
	e := t.event(s, d, *cmd, correlation, "")
	if t.emit != nil {
		t.emit(e)
	}
	if d.Decision != v.Allow {
		if s.entry.Writable && d.refusedWrite() {
			audit := newWriteEvent(s, args, caller, *cmd, e)
			t.publisher.finishWrite(audit, false, d.reason())
		}
		return d.refusal(), nil
	}
	r, err := t.ssh.Execute(ctx, s.entry, *cmd, args.number["timeout"], q.Directory)
	return s.commandResult(r, err)
}

const decisionUnavailable = "[decision unavailable]"

func filterLines(text string, words []string) string {
	return dropLines(text, func(line string) bool { return blocksOutput(words, line) })
}

func dropLines(text string, drop func(line string) bool) string {
	var result strings.Builder
	count := 0
	for line := range strings.SplitAfterSeq(text, "\n") {
		if line == "" {
			continue // the end of a text with a final newline
		}
		if drop(strings.TrimRight(line, "\r\n")) {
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
	return outputResult(target.filterCommand(r), err)
}

func (target target) filterCommand(r sshclient.ExecResult) sshclient.ExecResult {
	if target.entry.WriteDenyTokens != nil {
		policy := target.server.Words
		r.Stdout = filterLines(r.Stdout, policy)
		r.Stderr = filterLines(r.Stderr, policy)
	}
	return r
}

// A write with no exit must not read like a failed invocation that is safe
// to repeat. Keep the transport error private and report only what is known.
func (target target) writeResult(r sshclient.ExecResult, err error, approved bool) (any, error) {
	if approved {
		r.Stdout = dropLines(r.Stdout, credentialLines(target.server.Words))
		r.Stderr = dropLines(r.Stderr, credentialLines(target.server.Words))
	} else {
		r = target.filterCommand(r)
	}
	if r.Phase == sshclient.Exited && r.ExitSignal != "" {
		f := outputFailure{Outcome: outcomeExited, ExitSignal: r.ExitSignal, Error: "command ended by signal",
			StdoutTruncated: r.StdoutTruncated, StderrTruncated: r.StderrTruncated, Stdout: r.Stdout, Stderr: sanitized(r.Stderr)}
		if !r.SignalOnly {
			f.ExitCode = &r.ExitCode
		}
		return f, nil
	}
	if err != nil && !errors.Is(err, sshclient.ErrOutputLimitExceeded) && r.Phase == sshclient.Exited {
		return outputFailure{Outcome: outcomeExited, Error: "connection lost after the command ended; output is incomplete", ExitCode: &r.ExitCode,
			StdoutTruncated: true, StderrTruncated: true, Stdout: r.Stdout, Stderr: sanitized(r.Stderr)}, nil
	}
	result, err := outputResult(r, err)
	if err != nil && r.Phase == sshclient.OutcomeUnknown {
		return outputFailure{Outcome: outcomeUnknown, Error: "the command may have run. Check the server before repeating it",
			StdoutTruncated: true, StderrTruncated: true}, nil
	}
	if f, ok := result.(outputFailure); ok {
		if r.Phase == sshclient.Exited {
			f.ExitCode = &r.ExitCode
		} else {
			f.Outcome = outcomeUnknown
		}
		return f, err
	}
	return result, err
}

func outputResult(r sshclient.ExecResult, err error) (any, error) {
	if err != nil && !errors.Is(err, sshclient.ErrOutputLimitExceeded) {
		return transportFailure(err)
	}
	if err != nil || r.StdoutTruncated || r.StderrTruncated {
		return outputFailure{Error: "command output limit exceeded; output is incomplete", StdoutTruncated: r.StdoutTruncated, StderrTruncated: r.StderrTruncated, Stdout: r.Stdout, Stderr: sanitized(r.Stderr)}, nil
	}
	return execOutput{r.ExitCode == 0, r.ExitCode, r.Stdout, sanitized(r.Stderr), auditFlag{}}, nil
}

func (t *Tools) readFile(ctx context.Context, args arguments, admit func() error) (any, error) {
	name, refusal := selectServer(args, "")
	if refusal != "" {
		return failure(refusal), nil
	}
	path := args.text["remotePath"]
	if path == nil {
		return failure("remotePath is required"), nil
	}
	target, exists := t.targets[name]
	if !exists {
		return unknownServer(name), nil
	}
	q := target.question(v.File, t.rules.TableID)
	q.Path = *path
	check := func() decision {
		d := t.ask(ctx, target, q)
		if d.Decision != v.Allow && t.emit != nil {
			t.emit(t.event(target, d, "", "", "sshgw.read_file"))
		}
		return d
	}
	d := check()
	if d.Decision != v.Allow {
		return d.refusal(), nil
	}
	canonical := d.Canonical
	if err := admit(); err != nil {
		return nil, err
	}
	resolved, err := t.ssh.ResolveRealPath(ctx, target.entry, canonical)
	if err != nil {
		return transportFailure(err)
	}
	if resolved == "" {
		return failure("The server could not resolve the file."), nil
	}
	q.Path = resolved
	d = check()
	if d.Decision != v.Allow {
		return d.refusalWithPrefix("symlink target blocked: "), nil
	}
	canonical = d.Canonical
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
	text := Sanitize(s)
	if text == "" {
		return nil
	}
	return &text
}

type toolFailure struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	// Code is set when the approval named in the request cannot be used.
	Code string `json:"code,omitempty"`
	// Outcome also covers a failed lookup before the decision. Only report
	// approval state when the gateway knows what happened to the step.
	Outcome       string `json:"outcome,omitempty"`
	ApprovalState string `json:"approval_state,omitempty"`
	auditFlag
}

func failure(message string) toolFailure { return toolFailure{Error: message} }

func unknownServer(name string) toolFailure { return failure("unknown server '" + name + "'") }

type coreFailure struct {
	OK               bool   `json:"ok"`
	Error            string `json:"error"`
	Stage            uint16 `json:"stage"`
	Word             uint16 `json:"word"`
	RequiresApproval bool   `json:"requiresApproval,omitempty"`
	Code             string `json:"code,omitempty"`
	ApprovalState    string `json:"approval_state,omitempty"`
	auditFlag
}

// auditFlag stands next to a result. A flag appears only when the completion
// record of a write was not acknowledged in time, or when the approver did not
// confirm how an approved step ended. Either one halts the batch.
type auditFlag struct {
	CompletionAuditUnconfirmed bool `json:"completion_audit_unconfirmed,omitempty"`
	ApprovalResultUnconfirmed  bool `json:"approval_result_unconfirmed,omitempty"`
}

type execOutput struct {
	OK       bool    `json:"ok"`
	ExitCode int     `json:"exitCode"`
	Stdout   string  `json:"stdout"`
	Stderr   *string `json:"stderr"`
	auditFlag
}

type outputFailure struct {
	OK              bool    `json:"ok"`
	Error           string  `json:"error"`
	ExitCode        *int    `json:"exitCode,omitempty"` // if the server sent a status
	ExitSignal      string  `json:"exitSignal,omitempty"`
	Outcome         string  `json:"outcome,omitempty"`
	StdoutTruncated bool    `json:"stdout_truncated"`
	StderrTruncated bool    `json:"stderr_truncated"`
	Stdout          string  `json:"stdout"`
	Stderr          *string `json:"stderr"`
	auditFlag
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
