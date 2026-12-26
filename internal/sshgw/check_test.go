package sshgw

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
)

func TestCheckCommand(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "gateway")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/sinapsi-sshgw").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	settings := filepath.Join(dir, "servers")
	site, err := filepath.Abs("../../site.json.example")
	if err != nil {
		t.Fatal(err)
	}
	run := func(reg string, pass bool, env []string, want ...string) {
		t.Helper()
		if err := os.WriteFile(settings, []byte(reg), 0600); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, "check")
		cmd.Env = append([]string{"SSHGW_SITE_FILE=" + site, "SSHGW_CONFIG_FILE=" + settings}, env...)
		out, err := cmd.CombinedOutput()
		if (err == nil) != pass || !pass && cmd.ProcessState.ExitCode() != 1 || strings.Contains(string(out), "listening on") {
			t.Fatal(string(out), err)
		}
		for _, w := range want {
			if !strings.Contains(string(out), w) {
				t.Errorf("missing %q in %s", w, out)
			}
		}
	}
	t.Run("upgrade examples", func(t *testing.T) { checkUpgradeExamples(t, run, site, settings) })
	const good = `[{"name":"reports","host":"demo.invalid"},{"name":"app","writable":true,"writeAllow":["touch"],"writeUnits":[],"writeRoots":["/srv/demo"]},{"name":"cache","writable":true,"writeAllow":["apt clean"],"writeUnits":[],"writeRoots":[],"writeRuns":[{"command":"apt clean","options":[],"effect":2,"args":[]}]}]`
	run(good, true, nil, "decision core: built-in Go", "reports", "reads only", "no host key pin", "app", "no command can write", "cache", "without asking", "apt clean", "00-policy.txt", "10-text.txt", "20-system.txt", "30-services.txt", "sha256=", "tableId")
	for _, setting := range []string{"SSHGW_REQUIRE_HOST_KEY_PINS=true", "SSHGW_CROE=compare", "SSHGW_RULE=", "SSHGW_AUTHZ_MODE=shadw"} {
		name, _, _ := strings.Cut(setting, "=")
		run(good, false, []string{setting}, name)
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		cmd := exec.CommandContext(ctx, bin)
		cmd.Env = []string{"LISTEN_ADDR=127.0.0.1:0", "SSHGW_SITE_FILE=" + site, "SSHGW_CONFIG_FILE=" + settings, setting}
		out, err := cmd.CombinedOutput()
		cancel()
		if err == nil || cmd.ProcessState.ExitCode() != 1 || !strings.Contains(string(out), name) || strings.Contains(string(out), "listening on") {
			t.Fatal(name, err, string(out))
		}
	}
	run(good, false, []string{"SSHGW_AUTHZ_MODE=shadow", "SSHGW_CORE_COMPARE=false"}, "SSHGW_AUTHZ_MODE", "enforce", "SSHGW_CORE_COMPARE", "SSHGW_CORE=compare")
	run(`[{"name":"one","writeRoots":["relative"]},{"name":"two","uploadPaths":[""]}]`, false, nil, "one", "writeRoots", "two", "uploadPaths", "BAD_SERVER")
	run(`[{"name":"demo","uploadPaths":["/srv/other/*"],"writeRoots":["/srv/demo"]}]`, false, nil, "demo", "uploadPaths[0]", "writeRoots")
	run(good, false, []string{"SSHGW_RULES="}, "SSHGW_RULES")
	run(good, false, []string{"SSHGW_REQUIRE_HOST_KEY_PIN=true"}, "reports", "app", "cache", "hostKeyFingerprint")
	run(`[{"name":"ok"},{"name":"bad","writeRoots":["relative"]}]`, false, nil, `server "ok": reads only`, `server "bad": invalid`, "writeRoots")
	run(`[{"name":"one","writable":true},{"name":"two","writable":true}]`, false, nil, "one", "two", "writeRoots", "writeUnits")
}

func TestGrantChecks(t *testing.T) {
	for _, run := range []registry.WriteRun{
		{Command: "demo missing", Effect: 2, Options: []string{}, Args: []string{}},
		{Command: "touch", Effect: 2, Options: []string{"--unknown"}, Args: []string{"**"}},
		{Command: "touch", Effect: 1, Options: []string{}, Args: []string{"**"}},
		{Command: "touch", Effect: 2, Options: []string{}, Args: []string{}},
	} {
		raw, _ := json.Marshal([]object{{"name": "demo", "writeRuns": []registry.WriteRun{run}}})
		reg, err := testSite(t).ParseJSON(raw)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = testGateway(t, reg, &fakeTransport{}, config.Defaults(), false, nil); err == nil || !strings.Contains(err.Error(), "demo") || !strings.Contains(err.Error(), "writeRuns[0]") {
			t.Fatal(err)
		}
	}
}

func TestQuestionRows(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default","writeAllow":["touch"],"writeDenyTokens":["demo"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	ops := make(chan v.Request, 4)
	d := core.NewDecider(testEngine(func(_ context.Context, b []byte) ([]byte, error) {
		q, status := v.DecodeRequest(b)
		if status != v.OK {
			return nil, core.ErrRefused
		}
		ops <- q
		return v.Core(b), nil
	}))
	tools, err := NewToolsWithDecider(reg, &fakeTransport{}, config.Defaults(), false, nil, d)
	if err != nil {
		t.Fatal(err)
	}
	callTool(t, tools, "execute-command", `{"cmd":"ls ; /bin/echo hi"}`)
	callTool(t, tools, "execute-command", `{"cmd":"ls '"}`)
	if len(ops) != 4 {
		t.Fatal(len(ops))
	}
	for _, op := range []byte{v.TableOp, v.File, v.Decide, v.Decide} {
		q := <-ops
		if q.Op != op || q.TableID != tools.rules.TableID {
			t.Fatal("wrong operation or table")
		}
		if op == v.TableOp && len(q.Table.Nodes) != len(tools.rules.Table.Nodes) {
			t.Fatal("partial table at startup")
		}
		if op != v.TableOp && (!q.Server.Only || len(q.Server.Writes) != 0 || len(q.Server.Words) != 1) {
			t.Fatal("wrong server lists")
		}
		if op == v.Decide {
			want := tools.rules.Table.RowsFor(q.Command)
			if len(want.Nodes) != len(q.Table.Nodes) {
				t.Fatal("wrong rows")
			}
			for i, n := range q.Table.Nodes {
				if strings.Join(n.Path, " ") != strings.Join(want.Nodes[i].Path, " ") {
					t.Fatal("wrong row")
				}
			}
		}
	}
}
