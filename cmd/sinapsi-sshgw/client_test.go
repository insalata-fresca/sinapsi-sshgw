//go:build unix

package main

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// The program refuses the same settings offline and at start, and a started one
// answers nobody without the token.
func TestClientMode(t *testing.T) {
	const token, other = "client-fixture-token", "approver-fixture-token"
	dir := t.TempDir()
	bin := filepath.Join(dir, "gateway")
	if out, err := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatal(err, string(out))
	}
	file := func(name, body string, mode os.FileMode) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	client, approver := file("client", token+"\n", 0600), file("approver", other+"\n", 0600)
	base := []string{"SSHGW_SITE_FILE=" + file("site", emptySite, 0600), "SSHGW_CONFIG_FILE=" + file("servers", `[{"name":"demo","host":"127.0.0.1"}]`, 0600)}
	command := func(ctx context.Context, args []string, env ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Env = append(append([]string{"LISTEN_ADDR=127.0.0.1:0", "SSHGW_CLIENT_TOKEN_FILE=" + client}, base...), env...)
		return cmd
	}
	approving := []string{"SSHGW_APPROVER=http", "SSHGW_APPROVER_URL=http://127.0.0.1:9214", "SSHGW_APPROVER_TOKEN_FILE=" + approver}
	out, err := command(t.Context(), []string{"check"}, append(approving, "SSHGW_CLIENT_CALLER=alice")...).CombinedOutput()
	if err != nil || !strings.Contains(string(out), `client: bearer token, caller "alice"`) || !strings.Contains(string(out), "approver: http") || strings.Contains(string(out), token) {
		t.Fatal(err, string(out))
	}

	for name, tt := range map[string]struct {
		env  []string
		want string
	}{
		"all addresses":            {[]string{"LISTEN_ADDR=:0"}, "127.0.0.1 or ::1"},
		"any IPv4":                 {[]string{"LISTEN_ADDR=0.0.0.0:0"}, "127.0.0.1 or ::1"},
		"name":                     {[]string{"LISTEN_ADDR=localhost:0"}, "127.0.0.1 or ::1"},
		"host setting":             {[]string{"LISTEN_ADDR=", "SSHGW_MCP_HOST=0.0.0.0"}, "127.0.0.1 or ::1"},
		"mixed identity":           {[]string{"SSHGW_IDENTITY_PEER_IP=127.0.0.1"}, "SSHGW_CLIENT_TOKEN_FILE conflicts with SSHGW_IDENTITY_PEER_IP"},
		"shared token":             {append(slices.Clone(approving), "SSHGW_APPROVER_TOKEN_FILE="+client), "must hold different tokens"},
		"approver token as caller": {append(slices.Clone(approving), "SSHGW_CLIENT_CALLER="+other), "SSHGW_CLIENT_CALLER must not contain the approver token"},
		"readable token":           {[]string{"SSHGW_CLIENT_TOKEN_FILE=" + file("open", token, 0644)}, "0600 or 0400"},
		"empty token file":         {[]string{"SSHGW_CLIENT_TOKEN_FILE="}, "SSHGW_CLIENT_TOKEN_FILE"},
		"caller":                   {[]string{"SSHGW_CLIENT_CALLER=a b"}, "SSHGW_CLIENT_CALLER"},
	} {
		t.Run(name, func(t *testing.T) {
			for _, args := range [][]string{{"check"}, {"doctor"}, nil} {
				ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
				cmd := command(ctx, args, tt.env...)
				out, err := cmd.CombinedOutput()
				cancel()
				if err == nil || cmd.ProcessState.ExitCode() != 1 || !strings.Contains(string(out), tt.want) ||
					strings.Contains(string(out), token) || strings.Contains(string(out), other) || strings.Contains(string(out), "listening on") {
					t.Fatal(args, err, string(out))
				}
			}
		})
	}

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	cmd := command(ctx, nil, approving...)
	logs, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	address := ""
	for lines := bufio.NewScanner(logs); address == "" && lines.Scan(); {
		if m := regexp.MustCompile(`listening on (\S+)`).FindStringSubmatch(lines.Text()); m != nil {
			address = m[1]
		}
	}
	if address == "" {
		t.Fatal("the gateway did not start")
	}
	go io.Copy(io.Discard, logs)
	request := func(method, path, body string, authorization ...string) (int, string) {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, method, "http://"+address+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		r.Header["Authorization"] = authorization
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		answer, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, string(answer)
	}
	const list = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`
	for _, authorization := range [][]string{nil, {"Bearer " + other}} {
		if status, answer := request("POST", "/mcp", list, authorization...); status != 401 || strings.Contains(answer, "tools") {
			t.Error(status, answer)
		}
	}
	if status, answer := request("POST", "/mcp", list, "Bearer "+token); status != 200 || !strings.Contains(answer, "propose_batch") {
		t.Error(status, answer)
	}
	if status, _ := request("GET", "/healthz", ""); status != 200 {
		t.Error("health", status)
	}
}
