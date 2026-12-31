//go:build linux

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	protocol   = "2025-11-25"
	approved   = "echo hello from the sandbox | tee -a " + noteFile
	altered    = "echo something else | tee -a " + noteFile
	late       = "echo too late | tee -a " + noteFile
	noteLine   = "hello from the sandbox\n"
	guidedTTL  = 600
	minimumTTL = 61 // the contract needs 60 whole seconds, allow for rounding
)

type object = map[string]any

type reply struct {
	OK       bool   `json:"ok"`
	Code     string `json:"code"`
	Error    string `json:"error"`
	Outcome  string `json:"outcome"`
	Stdout   string `json:"stdout"`
	ExitCode *int   `json:"exitCode"`
	Stage    *int   `json:"stage"`
	State    string `json:"approval_state"`

	AuditUnconfirmed  bool `json:"completion_audit_unconfirmed"`
	ResultUnconfirmed bool `json:"approval_result_unconfirmed"`
}

type proposal struct {
	OK      bool      `json:"ok"`
	Status  string    `json:"status"`
	ID      string    `json:"approval_id"`
	URL     string    `json:"url"`
	Expires time.Time `json:"expires_at"`
}

// walk proves the flow with the calls that any MCP client can make. It checks
// each claim against the target, the SSH server log and the audit file.
func (s *sandbox) walk(ctx context.Context) error {
	title("Connect as an MCP client")
	if err := s.connect(ctx); err != nil {
		return err
	}

	title("1. A harmless read runs")
	out, err := s.execute(ctx, "uname -s", "")
	if err != nil {
		return err
	}
	if !out.OK || out.ExitCode == nil || *out.ExitCode != 0 || out.Stdout != "Linux\n" {
		return errors.New("uname -s did not succeed")
	}

	title("2. Protected reads and unapproved writes are refused before SSH")
	if err := s.refusals(ctx); err != nil {
		return err
	}

	// Real expiry takes a minute. In the test it passes during the other steps.
	var expiring proposal
	if s.test {
		title("Approve a write now and let it expire for step 5")
		if expiring, err = s.propose(ctx, late, minimumTTL); err != nil {
			return err
		}
		if err := s.approveInBrowser(expiring); err != nil {
			return err
		}
		if _, err := s.awaitDecision(ctx, expiring.ID); err != nil {
			return err
		}
	}

	title("3. A write needs a person's decision")
	granted, err := s.approvedWrite(ctx)
	if err != nil {
		return err
	}

	title("5. An expired approval is refused")
	if !s.test {
		if expiring, err = s.propose(ctx, late, minimumTTL); err != nil {
			return err
		}
		say("Approve this one or leave it: %s", expiring.URL)
	}
	if err := s.expiry(ctx, expiring); err != nil {
		return err
	}

	want := ""
	if granted {
		want = noteLine
	}
	if err := checkNote(want); err != nil {
		return err
	}
	if granted {
		fmt.Println("\nPASS: read allowed, protected read and unapproved write refused, approved write ran once with intent and completion on disk, expired approval refused")
	} else {
		fmt.Println("\nPASS: read allowed, protected read and unapproved writes refused, expired approval refused. Nothing was written")
	}
	return nil
}

func (s *sandbox) connect(ctx context.Context) error {
	status, _, err := s.post(ctx, "", "tools/list", object{})
	if err != nil {
		return err
	}
	if status != http.StatusUnauthorized {
		return fmt.Errorf("a request without a token got status %d", status)
	}
	say("Without the bearer token: 401")
	var hello struct {
		Protocol string `json:"protocolVersion"`
	}
	if err := s.rpc(ctx, "initialize", object{"protocolVersion": protocol, "capabilities": object{},
		"clientInfo": object{"name": "sandbox", "version": "1"}}, &hello); err != nil {
		return err
	}
	var list struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := s.rpc(ctx, "tools/list", object{}, &list); err != nil {
		return err
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	tools := strings.Join(names, ", ")
	if hello.Protocol != protocol || !strings.Contains(tools, "execute-command") || !strings.Contains(tools, "propose_batch") {
		return errors.New("unexpected MCP version or tool list")
	}
	say("With it: MCP %s, tools %s", hello.Protocol, tools)
	return nil
}

func (s *sandbox) refusals(ctx context.Context) error {
	before, err := sshConnections()
	if err != nil {
		return err
	}
	for _, command := range []string{"cat /etc/shadow", "rm -rf " + targetDir} {
		out, err := s.execute(ctx, command, "")
		if err != nil {
			return err
		}
		if out.OK || out.Error == "" || out.Stage == nil || out.Code == "approval_required" {
			return fmt.Errorf("%q was not refused by the policy", command)
		}
	}
	out, err := s.execute(ctx, approved, "")
	if err != nil {
		return err
	}
	if out.OK || out.Code != "approval_required" {
		return errors.New("a write without an approval was not refused")
	}
	after, err := sshConnections()
	if err != nil {
		return err
	}
	if after != before {
		return errors.New("a refused command reached the SSH server")
	}
	say("New SSH connections during these three calls: 0")
	return checkNote("")
}

// approvedWrite reports whether the operator granted the write.
func (s *sandbox) approvedWrite(ctx context.Context) (bool, error) {
	p, err := s.propose(ctx, approved, guidedTTL)
	if err != nil {
		return false, err
	}
	if s.test {
		if err := s.approveInBrowser(p); err != nil {
			return false, err
		}
	} else {
		say("Decide in your browser: %s", p.URL)
		say("Operator credential:    %s", s.fixture.operator)
		say("Waiting for your decision ...")
	}
	if granted, err := s.awaitDecision(ctx, p.ID); err != nil {
		return false, err
	} else if !granted {
		return false, checkNote("")
	}
	say("Approved. The approval alone ran nothing.")
	if err := checkNote(""); err != nil {
		return false, err
	}
	say("A different command under this approval: approval_mismatch")

	out, err := s.execute(ctx, approved, p.ID)
	if err != nil {
		return false, err
	}
	if !out.OK || out.ExitCode == nil || *out.ExitCode != 0 || out.AuditUnconfirmed || out.ResultUnconfirmed {
		return false, errors.New("the approved command did not finish with a confirmed success")
	}
	if err := checkNote(noteLine); err != nil {
		return false, err
	}
	again, err := s.execute(ctx, approved, p.ID)
	if err != nil {
		return false, err
	}
	if again.OK || again.Code != "step_used" {
		return false, fmt.Errorf("a second attempt got %q instead of step_used", again.Code)
	}
	if err := checkNote(noteLine); err != nil {
		return false, err
	}
	say("%s holds exactly one line", noteFile)

	title("4. The receipt is on disk")
	return true, s.checkReceipt(p.ID)
}

// awaitDecision reports whether the operator approved. It asks with a different
// command. The gateway looks the approval up and can never run this text, so
// asking repeatedly is safe. The test has just approved and accepts no other
// answer. Only a person may deny or let the request expire.
func (s *sandbox) awaitDecision(ctx context.Context, approval string) (bool, error) {
	for {
		out, err := s.quietly(ctx, altered, approval)
		if err != nil {
			return false, err
		}
		switch {
		case out.OK:
			return false, errors.New("the approval covered a different command")
		case out.Code == "approval_mismatch":
			return true, nil
		case s.test:
			return false, fmt.Errorf("the approval was submitted, but the gateway answered %q", out.Code)
		case out.Code == "approval_denied" || out.Code == "approval_expired":
			say("%s: nothing ran", out.Code)
			return false, nil
		case out.Code != "approval_pending":
			return false, fmt.Errorf("unexpected answer %q while waiting for the decision", out.Code)
		}
		if err := sleep(ctx, time.Second); err != nil {
			return false, err
		}
	}
}

func (s *sandbox) expiry(ctx context.Context, p proposal) error {
	note, err := os.ReadFile(noteFile)
	if err != nil {
		return err
	}
	wait := time.Until(p.Expires) + 200*time.Millisecond
	say("Waiting %d seconds until it expires ...", int(wait.Seconds())+1)
	if err := sleep(ctx, wait); err != nil {
		return err
	}
	out, err := s.execute(ctx, late, p.ID)
	if err != nil {
		return err
	}
	if out.OK || out.Code != "approval_expired" {
		return errors.New("an expired approval was not refused")
	}
	records, err := auditRecords(p.ID)
	if err != nil {
		return err
	}
	for _, r := range records {
		if r["approval_state"] == "spent" || r["outcome"] == "exited" {
			return errors.New("the audit shows a run under an expired approval")
		}
	}
	return checkNote(string(note))
}

func (s *sandbox) propose(ctx context.Context, command string, ttl int) (proposal, error) {
	var p proposal
	err := s.tool(ctx, "propose_batch", object{"server": serverName, "commands": []string{command}, "ttl_seconds": ttl}, &p, true)
	if err == nil && (!p.OK || p.Status != "approval_required" || p.ID == "" || p.Expires.IsZero() ||
		p.URL != s.webURL+"/approvals/"+p.ID) {
		err = errors.New("the proposal was not registered")
	}
	return p, err
}

func (s *sandbox) execute(ctx context.Context, command, approval string) (reply, error) {
	var out reply
	return out, s.tool(ctx, "execute-command", commandArgs(command, approval), &out, true)
}

func (s *sandbox) quietly(ctx context.Context, command, approval string) (reply, error) {
	var out reply
	return out, s.tool(ctx, "execute-command", commandArgs(command, approval), &out, false)
}

func commandArgs(command, approval string) object {
	args := object{"connectionName": serverName, "cmdString": command}
	if approval != "" {
		args["approvalId"], args["seq_index"] = approval, 0
	}
	return args
}

func (s *sandbox) tool(ctx context.Context, name string, args object, result any, show bool) error {
	params := struct {
		Name      string `json:"name"`
		Arguments object `json:"arguments"`
	}{name, args}
	if show {
		fmt.Printf("  -> tools/call %s\n", compact(params))
	}
	var out struct {
		IsError bool `json:"isError"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := s.rpc(ctx, "tools/call", params, &out); err != nil {
		return err
	}
	if out.IsError || len(out.Content) != 1 {
		return fmt.Errorf("%s returned an error result", name)
	}
	if show {
		fmt.Printf("  <- %s\n", out.Content[0].Text)
	}
	return json.Unmarshal([]byte(out.Content[0].Text), result)
}

func (s *sandbox) rpc(ctx context.Context, method string, params, result any) error {
	status, body, err := s.post(ctx, s.fixture.clientToken, method, params)
	if err != nil {
		return err
	}
	var out struct {
		Result json.RawMessage `json:"result"`
		Error  json.RawMessage `json:"error"`
	}
	if status != http.StatusOK || json.Unmarshal(body, &out) != nil || out.Error != nil || out.Result == nil {
		return fmt.Errorf("%s failed with HTTP %d: %s", method, status, body)
	}
	return json.Unmarshal(out.Result, result)
}

func (s *sandbox) post(ctx context.Context, token, method string, params any) (int, []byte, error) {
	body := compact(object{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.mcpURL+"/mcp", strings.NewReader(body))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", protocol)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := s.http.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	return res.StatusCode, data, err
}

// approveInBrowser makes the requests of a browser: sign in, read the page,
// submit its form. The gateway's token never appears here, and the operator's
// session never reaches the MCP client.
func (s *sandbox) approveInBrowser(p proposal) error {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return err
	}
	browser := &http.Client{Jar: jar, Timeout: 10 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	submit := func(form url.Values) error {
		req, err := http.NewRequest(http.MethodPost, p.URL, strings.NewReader(form.Encode()))
		if err != nil {
			return err
		}
		req.Header.Set("Origin", s.webURL)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res, err := browser.Do(req)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusSeeOther {
			return fmt.Errorf("the approver answered a form with %s", res.Status)
		}
		return nil
	}
	if err := submit(url.Values{"credential": {s.fixture.operator}}); err != nil {
		return err
	}
	res, err := browser.Get(p.URL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	page, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	form := url.Values{"decision": {"approved"}}
	for _, name := range []string{"csrf", "digest"} {
		value := regexp.MustCompile(`name="` + name + `" value="([a-f0-9]{64})"`).FindSubmatch(page)
		if value == nil {
			return errors.New("the review page has no decision form")
		}
		form.Set(name, string(value[1]))
	}
	say("Signed in as the operator and approved %s...", p.ID[:12])
	return submit(form)
}

// auditRecords reads the file as an auditor would, not through the gateway.
func auditRecords(approval string) ([]object, error) {
	raw, err := os.ReadFile(auditFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil // the first write attempt creates it
	}
	if err != nil {
		return nil, err
	}
	if !bytes.HasSuffix(raw, []byte("\n")) {
		return nil, errors.New("the audit file has an incomplete last record")
	}
	var found []object
	for line := range strings.Lines(string(raw)) {
		var record object
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			return nil, fmt.Errorf("audit record: %w", err)
		}
		if record["approval_id"] == approval {
			found = append(found, record)
		}
	}
	return found, nil
}

func (s *sandbox) checkReceipt(approval string) error {
	records, err := auditRecords(approval)
	if err != nil {
		return err
	}
	var pair []object
	for _, r := range records {
		if r["phase"] == "intent" || r["phase"] == "completion" {
			pair = append(pair, r)
		}
	}
	if len(pair) != 2 {
		return fmt.Errorf("expected one intent and one completion, found %d records", len(pair))
	}
	intent, completion := pair[0], pair[1]
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(approved)))
	if intent["phase"] != "intent" || completion["phase"] != "completion" ||
		intent["id"] == nil || intent["id"] != completion["id"] ||
		completion["outcome"] != "exited" || completion["exit_code"] != float64(0) || completion["approval_state"] != "spent" {
		return errors.New("intent and completion do not describe one successful run")
	}
	for _, r := range pair {
		if r["cmd_sha256"] != digest || r["caller"] != "local-operator" || r["target"] != serverName {
			return errors.New("the audit record is bound to another command, caller or server")
		}
		say("%s", r["phase"])
		for _, key := range []string{"ts", "id", "approval_id", "caller", "target", "cmd_sha256", "approval_state", "outcome", "exit_code"} {
			if value, ok := r[key]; ok {
				say("  %-15s %v", key, value)
			}
		}
	}
	say("Both records name the same attempt. These are the main fields of %s", auditFile)
	if s.shell != "" {
		say("Whole file: %s cat %s", s.shell, auditFile)
	}
	return nil
}

func checkNote(want string) error {
	got, err := os.ReadFile(noteFile)
	if err == nil && string(got) != want {
		err = fmt.Errorf("%s holds %q, expected %q", noteFile, got, want)
	}
	return err
}

func sshConnections() (int, error) {
	log, err := os.ReadFile(logFile("sshd"))
	return strings.Count(string(log), "Connection from"), err
}

func (s *sandbox) printClientSettings() {
	fmt.Printf(`
The sandbox keeps running for your own MCP client. Its credentials end with it.

  export SINAPSI_MCP_TOKEN=%s
  MCP endpoint         %s/mcp
  Approval inbox       %s
  Operator credential  %s

Client settings are in README.md. Press Ctrl+C to stop and remove everything.
`, s.fixture.clientToken, s.mcpURL, s.webURL, s.fixture.operator)
}

func compact(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v) // only strings and numbers
	return strings.TrimSpace(buf.String())
}

func title(text string) { fmt.Printf("\n%s\n", text) }

func say(format string, args ...any) { fmt.Printf("  "+format+"\n", args...) }
