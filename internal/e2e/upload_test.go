//go:build e2e && linux

package e2e

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

type uploadTicket struct {
	OK               bool   `json:"ok"`
	Ticket           string `json:"ticket"`
	RequiresApproval bool   `json:"requiresApproval"`
	Error            string `json:"error"`
}

func ticket(t *testing.T, c gatewayClient, server, path, data string) uploadTicket {
	t.Helper()
	var out uploadTicket
	call(t, c, "upload", object{"server": server, "remotePath": path, "size": len(data), "sha256": digest(data)}, &out)
	return out
}

func digest(data string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(data))) }

func testUploads(t *testing.T, c gatewayClient, a *testApprover, js nats.JetStreamContext) {
	const path = uploadDir + "note"
	const data = "complete\n"
	t.Run("good", func(t *testing.T) {
		checkUpload(t, c, js, targetName, path, data, data, 200, "committed")
		assertFile(t, path, data)
	})
	t.Run("wrong_hash", func(t *testing.T) {
		checkUpload(t, c, js, targetName, path, data, "tampered\n", 400, "not_committed")
		assertFile(t, path, data)
	})
	t.Run("empty", func(t *testing.T) {
		checkUpload(t, c, js, targetName, path, "", "", 200, "committed")
		assertFile(t, path, "")
	})
	t.Run("unlisted", func(t *testing.T) {
		before, opens := file(t, targetDir+"commands"), a.opens.Load()
		start := nextAuditSequence(t, js)
		out := ticket(t, c, targetName, lines, data)
		if out.OK || out.Ticket != "" || out.RequiresApproval || !strings.Contains(out.Error, "uploads cannot be approved") ||
			opens != a.opens.Load() || start != nextAuditSequence(t, js) {
			t.Fatal("unlisted path did not end in a refusal without approval or dispatch")
		}
		assertFile(t, targetDir+"commands", before)
	})
	t.Run("cut_before_last", func(t *testing.T) {
		const old = "prior content\n"
		checkUpload(t, c, js, targetName, path, old, old, 200, "committed")
		payload := strings.Repeat("a", 128<<10)
		checkUpload(t, c, js, relay, path, payload, payload, 502, "not_committed")
		assertFile(t, path, old)
	})
	t.Run("cut_after_last", func(t *testing.T) {
		checkUpload(t, c, js, relay, path, data, data, 502, "unknown_remote_outcome")
		assertFile(t, path, data)
	})
	t.Run("empty_cut_after_metadata", func(t *testing.T) {
		const emptyPath = uploadDir + "empty"
		checkUpload(t, c, js, relay, emptyPath, "", "", 502, "unknown_remote_outcome")
		assertFile(t, emptyPath, "")
	})
}

func checkUpload(t *testing.T, c gatewayClient, js nats.JetStreamContext, server, path, declared, sent string, status int, outcome string) {
	t.Helper()
	grant := ticket(t, c, server, path, declared)
	if !grant.OK || len(grant.Ticket) != 64 {
		t.Fatalf("expected upload ticket: %s", grant.Error)
	}
	var start uint64
	if js != nil {
		start = nextAuditSequence(t, js)
	}
	var body io.Reader = strings.NewReader(sent)
	if server == relay {
		body = interruptedUpload(t, path, sent, outcome == "not_committed")
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, c.uploadURL, body)
	must(t, err)
	req.Header.Set("Authorization", "Bearer "+grant.Ticket)
	resp, err := c.Do(req)
	must(t, err)
	defer resp.Body.Close()
	var out struct {
		OK          bool   `json:"ok"`
		ID          string `json:"id"`
		Outcome     string `json:"outcome"`
		Error       string `json:"error"`
		Unconfirmed bool   `json:"completion_audit_unconfirmed"`
	}
	must(t, json.NewDecoder(resp.Body).Decode(&out))
	if resp.StatusCode != status || out.OK != (status == 200) || out.Outcome != outcome || out.Unconfirmed || out.ID == "" {
		t.Fatalf("upload HTTP %d: %+v, want %d %s", resp.StatusCode, out, status, outcome)
	}
	if js == nil {
		if out.Error != "write audit unavailable" {
			t.Fatalf("expected audit failure: %+v", out)
		}
		return
	}
	auditPair(t, js, start, server, outcome)
	intent := auditRecord(t, js, start)
	if intent["id"] != out.ID || intent["path"] != path || intent["size"] != float64(len(declared)) || intent["sha256"] != digest(declared) {
		t.Fatal("intent does not match the redeemed ticket")
	}
}

// Relay one SSH connection. Before the last byte, withhold the second half of
// the PUT until OpenSSH stages the first half. After the last byte, hold the
// shell open until the complete file appears. Neither cut depends on timing.
func interruptedUpload(t *testing.T, path, data string, before bool) io.Reader {
	t.Helper()
	listener := relayListener(t)
	var body io.Reader = strings.NewReader(data)
	gate, release := io.Pipe()
	if before {
		mid := len(data) / 2
		body = io.MultiReader(strings.NewReader(data[:mid]), gate, strings.NewReader(data[mid:]))
	} else {
		const hold = targetDir + "hold-exit"
		writeFile(t, hold, nil, 0o644, 0)
		t.Cleanup(func() { must(t, os.Remove(hold)) })
	}
	done := make(chan error, 1)
	t.Cleanup(func() {
		listener.Close()
		must(t, <-done)
	})
	go func() {
		defer release.Close()
		client, err := listener.Accept()
		if err != nil {
			done <- err
			return
		}
		defer client.Close()
		target, err := net.DialTimeout("tcp4", "127.0.0.1:2222", time.Second)
		if err != nil {
			done <- err
			return
		}
		defer target.Close()
		go io.Copy(client, target)
		go io.Copy(target, client)
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if before {
				files, _ := filepath.Glob(uploadDir + ".sshgw-*.tmp")
				for _, tmp := range files {
					if b, err := os.ReadFile(tmp); err == nil && string(b) == data[:len(data)/2] {
						done <- nil
						return
					}
				}
			} else if b, err := os.ReadFile(path); err == nil && string(b) == data {
				done <- nil
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		done <- fmt.Errorf("did not reach the requested upload cut")
	}()
	return body
}
