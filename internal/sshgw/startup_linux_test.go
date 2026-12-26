package sshgw

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
)

func TestCoreGatewayStartup(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "gateway")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/sinapsi-sshgw").CombinedOutput(); err != nil {
		t.Fatalf("build gateway: %v: %s", err, out)
	}
	for name, data := range map[string]string{"registry": "[]", "site": `{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":[]}`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"normal", "compare-unset", "compare-false", "compare-invalid", "leave-start", "typo"} {
		t.Run(mode, func(t *testing.T) { checkGatewayProcess(t, dir, bin, mode) })
	}
}

func checkGatewayProcess(t *testing.T, dir, bin, mode string) {
	path := configure(t, mode, true, 1000)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin)
	cmd.Env = []string{"LISTEN_ADDR=127.0.0.1:0", "SSHGW_CONFIG_FILE=" + filepath.Join(dir, "registry"), "SSHGW_SITE_FILE=" + filepath.Join(dir, "site"),
		"SSHGW_CORE_PATH=" + path, "SSHGW_CORE_SHA256=" + os.Getenv("SSHGW_CORE_SHA256")}
	switch mode {
	case "compare-false":
		cmd.Env = append(cmd.Env, "SSHGW_CORE=external")
	case "compare-invalid":
		cmd.Env = append(cmd.Env, "SSHGW_CORE_COMPARE=false")
	default:
		cmd.Env = append(cmd.Env, "SSHGW_CORE=compare")
	}
	if mode == "leave-start" || mode == "typo" || mode == "compare-invalid" {
		key := "SSHGW_CORE_PATH"
		if mode == "compare-invalid" {
			key = "SSHGW_CORE_COMPARE"
		}
		if mode == "typo" {
			key = "SSHGW_CORES"
			cmd.Env = append(cmd.Env, key+"=external")
		}
		cmd.Env = append(cmd.Env, "SSHGW_CORE_TIMEOUT_MS=250")
		start := time.Now()
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), key) || time.Since(start) > 3*time.Second {
			t.Fatal("expected prompt startup refusal naming", key)
		}
		return
	}
	probe := exec.CommandContext(ctx, bin, "check")
	probe.Env = cmd.Env
	result, err := probe.Output()
	want := "Go and external fixture"
	if mode == "compare-false" {
		want = "external fixture"
	}
	first, _, _ := strings.Cut(string(result), "\n")
	if err != nil || !strings.HasPrefix(first, "decision core: "+want) || strings.Contains(first, "decides alone") != (mode == "compare-false") {
		t.Fatal(first, err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	}()
	reader := bufio.NewReader(stderr)
	compare := mode != "compare-false"
	route := "go+external:fixture"
	if !compare {
		route = "external:fixture"
		warning, err := reader.ReadString('\n')
		if err != nil || !strings.HasSuffix(warning, "decision core fixture decides alone for table, decide, file, upload, parent\n") {
			t.Fatal("missing or incorrect standalone warning", warning, err)
		}
	}
	line, err := reader.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"decide:" + route, "upload:" + route, "Disagreements:0"} {
		if !strings.Contains(line, part) || strings.Contains(line, path) {
			t.Fatal("unexpected startup line", line)
		}
	}
	_, tail, ok := strings.Cut(line, "listening on ")
	addr, _, _ := strings.Cut(tail, " ")
	if !ok || !strings.HasPrefix(addr, "127.0.0.1:") {
		t.Fatal("no loopback listener")
	}
	client := http.Client{Transport: &http.Transport{}, Timeout: 2 * time.Second}
	defer client.CloseIdleConnections()
	res, err := client.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct {
		External core.Health
		Cores    map[string]string
	}
	if json.NewDecoder(res.Body).Decode(&body) != nil || res.StatusCode != 200 || body.External.Compare != compare || body.Cores["file"] != route || body.Cores["decide"] != route {
		t.Fatal(body)
	}
	start := time.Now()
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("slow shutdown")
	}
}
