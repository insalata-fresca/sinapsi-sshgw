//go:build approversmoke

package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approvertest"
)

// TestApproverProcess also accepts an already built candidate via the
// SSHGW_SMOKE_APPROVER_BINARY environment variable.
func TestApproverProcess(t *testing.T) {
	ctx := t.Context()
	dir := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	binary := os.Getenv("SSHGW_SMOKE_APPROVER_BINARY")
	if binary == "" {
		binary = filepath.Join(dir, "sshgw-approver")
		build := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", binary, ".")
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		build.Stderr = os.Stderr
		if err := build.Run(); err != nil {
			t.Fatal(err)
		}
	}
	machineFile, operatorFile := filepath.Join(dir, "machine"), filepath.Join(dir, "operator")
	machine, operator := rand.Text(), rand.Text()
	for file, value := range map[string]string{machineFile: machine, operatorFile: operator} {
		if err := os.WriteFile(file, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	base := "http://" + addr
	listener.Close()
	start := func() *exec.Cmd {
		cmd := exec.CommandContext(ctx, binary, "-db", filepath.Join(dir, "ledger.sqlite"), "-origin", base,
			"-listen", addr, "-operator-file", operatorFile, "-token-file", machineFile)
		var logs bytes.Buffer
		cmd.Stdout, cmd.Stderr = &logs, &logs
		cmd.Env = []string{}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if cmd.ProcessState == nil {
				cmd.Process.Kill()
				cmd.Wait()
			}
			for _, sensitive := range []string{machine, operator, "synthetic step", "fixture-caller"} {
				if strings.Contains(logs.String(), sensitive) {
					t.Error("process logged sensitive fixture data")
				}
			}
		})
		health := &http.Client{Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
			res, err := health.Get(base + "/healthz")
			if err == nil {
				res.Body.Close()
				if res.StatusCode == 200 {
					return cmd
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("loopback health failed")
		return nil
	}
	process := start()
	client, err := approver.NewHTTP(base, machineFile)
	if err != nil {
		t.Fatal(err)
	}
	var id [16]byte
	rand.Read(id[:])
	p := approver.Proposal{ProposalID: hex.EncodeToString(id[:]), Action: approver.Action, Caller: "fixture-caller",
		Server: "fixture", Revision: "synthetic", TableID: strings.Repeat("a", 64), ValidUntil: time.Now().Unix() + 300}
	for i, command := range []string{"first synthetic step", "second synthetic step"} {
		p.Steps = append(p.Steps, approver.ProposalStep{Index: i, Command: command, StepDigest: approver.StepDigest(command)})
	}
	p.RequestDigest, err = approver.RequestDigest(p)
	if err != nil {
		t.Fatal(err)
	}
	opened, err := client.Open(ctx, p)
	if err != nil {
		t.Fatal(err)
	}
	path := "/approvals/" + opened.ApprovalID
	if opened.ApprovalURL != base+path {
		t.Fatal("incorrect review URL")
	}
	browser := approvertest.NewBrowser(base)
	browser.Page(t, path, url.Values{"credential": {operator}}, 303)
	browser.Page(t, path, approvertest.DecisionForm(t, browser.Page(t, path, nil, 200), "approved"), 303)
	grant, err := client.Lookup(ctx, opened.ApprovalID, 0, p.Caller)
	if err != nil {
		t.Fatal(err)
	}
	receipt, err := client.Use(ctx, grant, "fixture-event")
	if err != nil {
		t.Fatal(err)
	}
	// Stop the child immediately, without a graceful shutdown or checkpoint.
	if err = process.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	process.Wait()
	start()
	if page := browser.Page(t, path, nil, 200); !strings.Contains(page, "Sign in") {
		t.Fatal("session survived restart")
	}
	if _, err := client.Use(ctx, grant, "fixture-event"); !errors.Is(err, approver.StepUsed) {
		t.Fatal("claim lost", err)
	}
	if _, err := client.Lookup(ctx, opened.ApprovalID, 1, p.Caller); !errors.Is(err, approver.StepBlocked) {
		t.Fatal("advanced early", err)
	}
	if err = client.Finish(ctx, receipt, approver.Succeeded); err != nil {
		t.Fatal(err)
	}
	if _, err = client.Lookup(ctx, opened.ApprovalID, 1, p.Caller); err != nil {
		t.Fatal(err)
	}
}
