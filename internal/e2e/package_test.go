//go:build e2e && linux

package e2e

import (
	"crypto/sha256"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approvertest"
)

// Run only in the disposable demo container. Both executables come from
// freshly extracted archives. The driver never opens the SQLite ledger.
func TestPackagedBatch(t *testing.T) {
	const origin = loopback + "9214"
	startBroker(t)
	TestProvisionJetStream(t)
	js := jetStream(t)
	operator := randomToken()
	must(t, os.Mkdir("/private", 0700))
	writeFile(t, "/private/operator", []byte(operator), 0600, 0)
	client := gatewayClient{&http.Client{Timeout: 20 * time.Second}, loopback + "9204", ""}
	t.Cleanup(client.CloseIdleConnections)
	startWeb := func() func() {
		stop := startPackaged(t, nil, "/approver/sshgw-approver",
			"-origin", origin, "-operator-file", "/private/operator",
			"-token-file", fixtureDir+"approver-token", "-db", "/private/ledger.sqlite")
		waitFor(t, "Approver", func() error {
			r, err := client.Get(origin + "/healthz")
			if err != nil {
				return err
			}
			defer r.Body.Close()
			if r.StatusCode != 200 {
				return fmt.Errorf("health: %s", r.Status)
			}
			return nil
		})
		return stop
	}
	startGateway := func() func() {
		stop := startPackaged(t, []string{
			"LISTEN_ADDR=127.0.0.1:9204",
			"SSHGW_CONFIG_FILE=/fixture/servers.json", "SSHGW_SITE_FILE=/fixture/site.json",
			"SSHGW_CORE=go", "SSHGW_REQUIRE_HOST_KEY_PIN=true",
			"NATS_URL=nats://127.0.0.1:4222", "NATS_CONNECT_TIMEOUT_MS=2000",
			"SSHGW_AUTHZ_NATS_SEED_PATH=/fixture/publisher.seed",
			"SSHGW_AUTHZ_NATS_NKEY=" + file(t, fixtureDir+"publisher.public"), "SSHGW_SUBJECT_PREFIX=e2e",
			"SSHGW_APPROVER=http", "SSHGW_APPROVER_URL=" + origin,
			"SSHGW_APPROVER_TOKEN_FILE=/fixture/approver-token",
			"SSHGW_IDENTITY_PEER_IP=127.0.0.1", "SSHGW_IDENTITY_CALLER_HEADER=X-Fixture-Caller",
			"SSHGW_IDENTITY_ROLE_HEADER=X-Fixture-Role", "SSHGW_IDENTITY_ROLE=fixture",
		}, "/gateway/sinapsi-sshgw")
		initialize(t, client)
		return stop
	}
	stopWeb := startWeb()
	stopGateway := startGateway()
	commands := []string{appendCommand("one"), appendCommand("two")}
	var proposal struct {
		ID     string `json:"approval_id"`
		URL    string `json:"url"`
		Status string `json:"status"`
	}
	call(t, client, "propose_batch", object{"server": targetName, "commands": commands}, &proposal)
	path := "/approvals/" + proposal.ID
	if proposal.ID == "" || proposal.URL != origin+path || proposal.Status != "approval_required" {
		t.Fatal("missing proposal or wrong review URL")
	}
	browser := approvertest.NewBrowser(origin)
	page := func() string { return browser.Page(t, path, nil, 200) }
	login := func() {
		if !strings.Contains(page(), `name="credential"`) {
			t.Fatal("expected sign-in form")
		}
		browser.Page(t, path, url.Values{"credential": {operator}}, 303)
	}
	login()
	review := page()
	text := html.UnescapeString(review)
	if strings.Index(text, commands[0]) < 0 || strings.Index(text, commands[0]) >= strings.Index(text, commands[1]) ||
		!strings.Contains(review, `name="decision" value="approved"`) {
		t.Fatal("missing or out-of-order steps on the review form")
	}
	form := approvertest.DecisionForm(t, review, "approved")
	browser.Page(t, path, form, 303)
	if !strings.Contains(page(), "Approved · waiting for the gateway") || nextAuditSequence(t, js) != 1 {
		t.Fatal("approval did not leave both steps pending")
	}
	assertFile(t, targetDir+"commands", "")
	assertFile(t, lines, "")
	t.Log("Web sign-in and approval complete, no dispatch or audit records")
	if early := step(t, client, proposal.ID, 1, commands[1]); early.OK || early.Code != "step_blocked" {
		t.Fatal("second step was not blocked")
	}
	for i, command := range commands {
		before := file(t, targetDir+"commands")
		first := uint64(2*i + 1)
		out := step(t, client, proposal.ID, i, command)
		if !out.OK || out.ExitCode == nil || *out.ExitCode != 0 || out.AuditUnconfirmed || out.ResultUnconfirmed {
			t.Fatalf("step %d did not finish with confirmed success", i)
		}
		assertFile(t, lines, []string{"one\n", "one\ntwo\n"}[i])
		dispatched := assertCommand(t, before, command, "set -- '"+lines+"' '"+targetDir+"files';")
		intent, completion := auditPair(t, js, first, targetName, "exited")
		if !intent.Before(dispatched) || completion.Before(dispatched) {
			t.Fatal("dispatch outside audited interval")
		}
		for seq := first; seq <= first+1; seq++ {
			record := auditRecord(t, js, seq)
			if record["approval_id"] != proposal.ID || record["seq_index"] != float64(i) ||
				record["request_digest"] != form.Get("digest") || record["caller"] != "e2e" ||
				record["cmd_sha256"] != fmt.Sprintf("%x", sha256.Sum256([]byte(command))) ||
				(seq == first+1 && record["exit_code"] != float64(0)) {
				t.Fatalf("audit record %d does not match approved step %d", seq, i)
			}
		}
		stopWeb()
		stopWeb = startWeb()
		login()
		status := page()
		if strings.Count(status, "<span>succeeded</span>") != i+1 ||
			!strings.Contains(status, fmt.Sprintf("Step %d</strong><span>succeeded</span>", i)) {
			t.Fatalf("missing durable success for step %d", i)
		}
		t.Logf("step %d exit 0, matching JetStream intent/completion %d/%d, Web succeeded after restart", i, first, first+1)
	}
	before := file(t, targetDir+"commands")
	stopGateway()
	startGateway()
	if old := step(t, client, proposal.ID, 0, commands[0]); old.OK || old.Code != "approval_not_found" {
		t.Fatal("restarted gateway accepted a previous proposal")
	}
	assertFile(t, targetDir+"commands", before)
	assertFile(t, lines, "one\ntwo\n")
	t.Log("gateway restart requires a new proposal, fixture unchanged")
}

func startPackaged(t *testing.T, env []string, binary string, args ...string) func() {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Env = append([]string{"PATH=/usr/bin:/bin"}, env...)
	cmd.Stderr = os.Stderr
	must(t, cmd.Start())
	stop := sync.OnceFunc(func() {
		must(t, cmd.Process.Signal(os.Interrupt))
		must(t, cmd.Wait())
	})
	t.Cleanup(stop)
	return stop
}
