package sshgw

import (
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approverserver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/approvertest"
)

// Exercise the normal gateway policy, audit and approval paths. Only the
// transport and the broker ACKs are synthetic. There is no SSH listener.
func TestWebApprovalThroughGateway(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "private")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(nil)
	cfg := approverserver.Config{Database: filepath.Join(dir, "ledger"), TokenFile: filepath.Join(dir, "machine"),
		OperatorFile: filepath.Join(dir, "operator"), Origin: "http://" + srv.Listener.Addr().String()}
	const operator = "operator-test-credential"
	for path, value := range map[string]string{cfg.TokenFile: httpToken, cfg.OperatorFile: operator} {
		if err := os.WriteFile(path, []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	app, err := approverserver.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	srv.Config.Handler = app
	srv.Start()
	defer srv.Close()
	client, err := approver.NewHTTP(srv.URL, cfg.TokenFile)
	if err != nil {
		t.Fatal(err)
	}
	tools, transport := approvalGateway(t, touchServer, client)
	tools.SetWritePublisher(nil)
	out := proposeBatch(t, tools, batch(noteCommand, otherCommand))
	id, _ := out["approval_id"].(string)
	path := "/approvals/" + id
	if id == "" || out["url"] != srv.URL+path {
		t.Fatal(out)
	}
	browser := approvertest.NewBrowser(srv.URL)
	browser.Page(t, path, url.Values{"credential": {operator}}, 303)
	form := approvertest.DecisionForm(t, browser.Page(t, path, nil, 200), "approved")
	browser.Page(t, path, form, 303)
	if len(transport.calls) != 0 {
		t.Fatal("approval ran a command")
	}
	args := approvedArgs(id, 0, noteCommand)
	restarted, f := approvalGateway(t, touchServer, client)
	if reply := callApproved(t, restarted, args); reply["code"] != "approval_not_found" || len(f.calls) != 0 {
		t.Fatal(reply)
	}
	if reply := callFrom(t, tools, testPeer, identityHeaders("someone-else", "operator"), args); reply["ok"] == true {
		t.Fatal(reply)
	}
	if reply := callApproved(t, tools, approvedArgs(id, 1, otherCommand)); reply["ok"] == true {
		t.Fatal(reply)
	}
	if reply := callApproved(t, tools, approvedArgs(id, 0, otherCommand)); reply["code"] != "approval_mismatch" {
		t.Fatal(reply)
	}
	if reply := callApproved(t, tools, args); reply["error"] != "write audit unavailable" || len(transport.calls) != 0 {
		t.Fatal(reply)
	}
	if _, err := client.Lookup(t.Context(), id, 0, testCaller); err != nil {
		t.Fatal("audit failure spent grant", err)
	}
	tools.SetWritePublisher(ackingPublisher(t))
	for i, command := range []string{noteCommand, otherCommand} {
		if reply := callApproved(t, tools, approvedArgs(id, i, command)); reply["ok"] != true || len(transport.calls) != i+1 ||
			transport.command != command {
			t.Fatal(reply)
		}
	}
	if reply := callApproved(t, tools, args); reply["code"] != "step_used" || len(transport.calls) != 2 {
		t.Fatal(reply)
	}
}
