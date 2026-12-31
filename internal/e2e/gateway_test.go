//go:build e2e && linux

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
)

const (
	loopback = "http://127.0.0.1:"
	protocol = "2025-11-25"
)

type object = map[string]any

func TestProvisionJetStream(t *testing.T) {
	js := jetStream(t)
	_, err := js.AddStream(&nats.StreamConfig{
		Name: auditName, Subjects: []string{auditTopic + ">"}, Storage: nats.FileStorage,
	})
	must(t, err)
}

type gatewayClient struct {
	*http.Client
	url, uploadURL string
}

func TestGateway(t *testing.T) {
	stopBroker := startBroker(t)
	waitFor(t, "OpenSSH", func() error {
		conn, err := net.DialTimeout("tcp", "127.0.0.1:2222", time.Second)
		if err != nil {
			return err
		}
		return conn.Close()
	})
	approver := startApprover(t)
	httpClient := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{}}
	t.Cleanup(httpClient.CloseIdleConnections)
	client := gatewayClient{httpClient, loopback + "9204", loopback + "9206/upload"}
	var uploadOnly gatewayClient
	initialize(t, client)
	js := jetStream(t)
	goOnly := os.Getenv("E2E_CORE") == "go"
	if goOnly {
		uploadOnly = gatewayClient{httpClient, loopback + "9207", loopback + "9208/upload"}
		initialize(t, uploadOnly)
		testRestart(t, client, approver)
	}

	t.Run("01_read_allowed_and_refused", func(t *testing.T) {
		const allowed = "cat " + targetDir + "allowed.txt"
		const restricted = "cat " + targetDir + "restricted.txt"
		before := file(t, targetDir+"commands")
		out := execute(t, client, targetName, allowed)
		if !out.OK || out.ExitCode == nil || *out.ExitCode != 0 || out.Stdout != "read fixture\n" {
			t.Fatalf("allowed read did not exit successfully: %+v", out)
		}
		assertCommand(t, before, allowed, "")

		before = file(t, targetDir+"commands")
		out = execute(t, client, targetName, restricted)
		if out.OK || out.Error == "" || out.Stdout != "" || out.Stage == nil {
			t.Fatalf("restricted read did not return a policy refusal: %+v", out)
		}
		assertFile(t, targetDir+"commands", before)
	})

	t.Run("02_standing_write", func(t *testing.T) {
		const command = "echo recorded | tee -a " + targetDir + "files/writes"
		writes := file(t, targetDir+"files/writes")
		before := file(t, targetDir+"commands")
		start := nextAuditSequence(t, js)
		out := execute(t, client, targetName, command)
		if !out.OK || out.ExitCode == nil || *out.ExitCode != 0 || out.AuditUnconfirmed {
			t.Fatalf("standing write did not exit with confirmed audit: %+v", out)
		}
		assertFile(t, targetDir+"files/writes", writes+"recorded\n")
		// A file write performs a read-only parent check before dispatch.
		dispatched := assertCommand(t, before, command, "set -- '"+targetDir+"files/writes' '"+targetDir+"files';")
		intent, completion := auditPair(t, js, start, targetName, "exited")
		if !intent.Before(dispatched) || completion.Before(dispatched) {
			t.Fatalf("expected stored intent, target dispatch, stored completion in order: %s, %s, %s",
				intent, dispatched, completion)
		}
	})

	t.Run("03_without_approval", func(t *testing.T) {
		before := file(t, targetDir+"commands")
		writes := file(t, lines)
		out := execute(t, client, targetName, appendCommand("unapproved"))
		if out.OK || out.Code != "approval_required" || !out.RequiresApproval {
			t.Fatalf("write without approval: %+v", out)
		}
		assertFile(t, targetDir+"commands", before)
		assertFile(t, lines, writes)
	})

	testApproved(t, client, approver, js)
	testCuts(t, client, approver, js)
	if goOnly {
		testStartLimits(t, client, approver, js)
		testIdentity(t, client, approver)
		testUnavailable(t, client, approver, js)
		testLateApproval(t, client, approver, js)
		t.Run("15_unconfirmed", func(t *testing.T) { testUnconfirmed(t, client, approver, js) })
		t.Run("18_upload", func(t *testing.T) { testUploads(t, client, approver, js) })

		t.Run("19_wrong_host_key", func(t *testing.T) {
			// Use a standing write without a file-parent preflight to exercise
			// rejection at the audited dispatch boundary.
			before := file(t, targetDir+"commands")
			writes := file(t, targetDir+"files/writes")
			start := nextAuditSequence(t, js)
			out := execute(t, client, wrongKey, "systemctl restart fixture.service")
			if out.OK || out.Outcome != "not_started" || !strings.Contains(out.Error, "host-key verification failed") || out.AuditUnconfirmed {
				t.Fatalf("wrong host key did not stop dispatch: %+v", out)
			}
			assertFile(t, targetDir+"commands", before)
			assertFile(t, targetDir+"files/writes", writes)
			auditPair(t, js, start, wrongKey, "not_started")
		})

		t.Run("http_approver_contract", func(t *testing.T) {
			before := file(t, targetDir+"commands")
			start := nextAuditSequence(t, js)
			var out struct {
				OK     bool   `json:"ok"`
				Status string `json:"status"`
				ID     string `json:"approval_id"`
			}
			call(t, client, "propose_batch", object{
				"server": targetName, "commands": []string{"touch " + targetDir + "files/approval"},
			}, &out)
			if !out.OK || out.Status != "approval_required" || !approver.Decide(out.ID, false) {
				t.Fatalf("gateway did not open an approval in the HTTP stand-in: %+v", out)
			}
			assertFile(t, targetDir+"commands", before)
			if nextAuditSequence(t, js) != start {
				t.Fatal("proposal unexpectedly created write audit records")
			}
		})

		testExecReplies(t, client, js)
	}
	// The observer connection also goes away during this outage.
	testOutage(t, client, uploadOnly, approver, js, stopBroker)
}

func initialize(t *testing.T, client gatewayClient) {
	t.Helper()
	waitFor(t, "gateway HTTP health", func() error {
		resp, err := client.Get(client.url + "/healthz")
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		var health struct {
			Status   string            `json:"status"`
			Registry bool              `json:"registry_loaded"`
			Cores    map[string]string `json:"cores"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
			return err
		}
		want := map[string]string{"go": "go", "external": "external:core-rattle", "compare": "go+external:core-rattle"}[os.Getenv("E2E_CORE")]
		if resp.StatusCode != http.StatusOK || health.Status != "ok" || !health.Registry || want == "" || health.Cores["decide"] != want {
			return fmt.Errorf("unexpected health response: %s (%+v)", resp.Status, health)
		}
		return nil
	})

	var init struct {
		Protocol string `json:"protocolVersion"`
	}
	mcp(t, client, "initialize", object{
		"protocolVersion": protocol,
		"capabilities":    object{},
		"clientInfo":      object{"name": "sshgw-e2e", "version": "1"},
	}, &init)
	if init.Protocol != protocol {
		t.Fatalf("MCP negotiated %q, want %q", init.Protocol, protocol)
	}
}

type execution struct {
	Code              string `json:"code"`
	RequiresApproval  bool   `json:"requiresApproval"`
	ApprovalState     string `json:"approval_state"`
	ResultUnconfirmed bool   `json:"approval_result_unconfirmed"`
	ExitSignal        string `json:"exitSignal"`
	OK                bool   `json:"ok"`
	ExitCode          *int   `json:"exitCode"`
	Stdout            string `json:"stdout"`
	Error             string `json:"error"`
	Outcome           string `json:"outcome"`
	Truncated         bool   `json:"stdout_truncated"`
	Stage             *int   `json:"stage"`
	AuditUnconfirmed  bool   `json:"completion_audit_unconfirmed"`
}

func execute(t *testing.T, client gatewayClient, target, command string) execution {
	t.Helper()
	var out execution
	call(t, client, "execute-command", object{"connectionName": target, "cmdString": command}, &out)
	return out
}

func call(t *testing.T, client gatewayClient, name string, args object, result any) {
	t.Helper()
	callResult(t, client, name, args, result, false)
}

func callResult(t *testing.T, client gatewayClient, name string, args object, result any, wantError bool) {
	t.Helper()
	req := toolRequest(t, client, name, args)
	must(t, readTool(client, req, result, wantError))
}

func toolRequest(t *testing.T, client gatewayClient, name string, args object) *http.Request {
	t.Helper()
	return request(t, client, "tools/call", object{"name": name, "arguments": args})
}

func readTool(client gatewayClient, req *http.Request, result any, wantError bool) error {
	var out struct {
		IsError bool `json:"isError"`
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := exchange(client, req, &out); err != nil {
		return err
	}
	if out.IsError != wantError || len(out.Content) != 1 || out.Content[0].Type != "text" {
		return fmt.Errorf("unexpected MCP result (isError=%v, content count=%d)", out.IsError, len(out.Content))
	}
	if err := json.Unmarshal([]byte(out.Content[0].Text), result); err != nil {
		return fmt.Errorf("decode MCP content: %w", err)
	}
	return nil
}

func mcp(t *testing.T, client gatewayClient, method string, params object, result any) {
	t.Helper()
	must(t, exchange(client, request(t, client, method, params), result))
}

func request(t *testing.T, client gatewayClient, method string, params object) *http.Request {
	t.Helper()
	payload, err := json.Marshal(object{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	must(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, client.url+"/mcp", bytes.NewReader(payload))
	must(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", protocol)
	req.Header.Set("X-Fixture-Caller", "e2e")
	req.Header.Set("X-Fixture-Role", "fixture")
	return req
}

// Keep transport errors with the caller, including for cancelled and racing requests.
func exchange(client gatewayClient, req *http.Request, result any) error {
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	var reply struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      int             `json:"id"`
		Result  json.RawMessage `json:"result"`
		Error   json.RawMessage `json:"error"`
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &reply) != nil ||
		reply.JSONRPC != "2.0" || reply.ID != 1 || len(reply.Error) != 0 || resp.Header.Get("Mcp-Session-Id") != "" {
		return fmt.Errorf("unexpected HTTP %d MCP response", resp.StatusCode)
	}
	return json.Unmarshal(reply.Result, result)
}

func jetStream(t *testing.T) nats.JetStreamContext {
	t.Helper()
	token := file(t, fixtureDir+"observer-token")
	var conn *nats.Conn
	waitFor(t, "JetStream connection", func() (err error) {
		conn, err = nats.Connect("nats://127.0.0.1:4222", nats.UserInfo("observer", token),
			nats.NoReconnect(), nats.Timeout(time.Second))
		return err
	})
	t.Cleanup(conn.Close)
	js, err := conn.JetStream(nats.MaxWait(3 * time.Second))
	must(t, err)
	return js
}

func nextAuditSequence(t *testing.T, js nats.JetStreamContext) uint64 {
	t.Helper()
	info, err := js.StreamInfo(auditName)
	must(t, err)
	return info.State.LastSeq + 1
}

func auditPair(t *testing.T, js nats.JetStreamContext, first uint64, server, outcome string) (time.Time, time.Time) {
	t.Helper()
	if next := nextAuditSequence(t, js); next != first+2 {
		t.Fatalf("expected exactly two stored audit records, got sequence range [%d, %d)", first, next)
	}
	var records [2]struct {
		ID      string `json:"id"`
		Phase   string `json:"phase"`
		Outcome string `json:"outcome"`
		Target  string `json:"target"`
	}
	var stored [2]time.Time
	for i := range records {
		msg, err := js.GetMsg(auditName, first+uint64(i))
		must(t, err)
		must(t, json.Unmarshal(msg.Data, &records[i]))
		if msg.Subject != auditTopic+server || records[i].Target != server {
			t.Fatalf("unexpected audit subject or target: %q %+v", msg.Subject, records[i])
		}
		stored[i] = msg.Time
	}
	intent, completion := records[0], records[1]
	if intent.ID == "" || intent.ID != completion.ID || intent.Phase != "intent" ||
		completion.Phase != "completion" || completion.Outcome != outcome {
		t.Fatalf("unexpected stored intent or completion: %+v %+v", intent, completion)
	}
	return stored[0], stored[1]
}

func assertCommand(t *testing.T, before, want, preflight string) time.Time {
	t.Helper()
	delta, ok := strings.CutPrefix(file(t, targetDir+"commands"), before)
	if !ok {
		t.Fatal("target command log lost its existing entries")
	}
	if preflight != "" {
		entry, rest, _ := strings.Cut(delta, "\n")
		_, probe, _ := strings.Cut(entry, " ")
		if !strings.HasPrefix(probe, preflight) {
			t.Fatalf("expected target preflight %q, got %q", preflight, entry)
		}
		delta = rest
	}
	stamp, command, found := strings.Cut(delta, " ")
	if !found || command != want+"\n" {
		t.Fatalf("target command log appended %q, want one %q", delta, want)
	}
	nanos, err := strconv.ParseInt(stamp, 10, 64)
	must(t, err)
	return time.Unix(0, nanos)
}

func file(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	must(t, err)
	return string(b)
}

func assertFile(t *testing.T, path, want string) {
	t.Helper()
	if got := file(t, path); got != want {
		t.Fatalf("%s contains %q, want %q", path, got, want)
	}
}

func waitFor(t *testing.T, service string, probe func() error) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		err := probe()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("waiting for %s: %v", service, err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
