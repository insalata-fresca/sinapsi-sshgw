package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshgw"
)

func TestDiffProcess(t *testing.T) {
	if os.Getenv("DIFF_TEST_PROCESS") == "1" {
		os.Args = append([]string{os.Args[0]}, os.Args[3:]...)
		main()
		os.Exit(99)
	}
}

var demoDir = filepath.Join("..", "..", "testdata", "diff-demo")

func demoArgs(old, next, corpus string) []string {
	return []string{"--old-rules", filepath.Join(demoDir, old+"-rules"),
		"--new-rules", filepath.Join(demoDir, next+"-rules"),
		"--old-servers", filepath.Join(demoDir, old+"-servers.json"),
		"--new-servers", filepath.Join(demoDir, next+"-servers.json"),
		"--old-site", filepath.Join(demoDir, old+"-site.json"),
		"--new-site", filepath.Join(demoDir, next+"-site.json"),
		"--corpus", corpus}
}

func runDiffProcess(t *testing.T, want int, args ...string) string {
	t.Helper()
	testArgs := append([]string{"-test.run=^TestDiffProcess$", "--", "diff"}, args...)
	cmd := exec.Command(os.Args[0], testArgs...)
	cmd.Env = append(os.Environ(), "DIFF_TEST_PROCESS=1", "SSHGW_CORE=invalid",
		"SSHGW_MCP_PORT=invalid", "SSHGW_RULES=/does-not-exist")
	output, err := cmd.CombinedOutput()
	got := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		got = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("exit %d, want %d. Output:\n%s", got, want, output)
	}
	return string(output)
}

func writeDiffInput(t *testing.T, body string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "input.jsonl")
	if err := os.WriteFile(name, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return name
}

func readDiffReport(t *testing.T, output string) sshgw.DiffReport {
	t.Helper()
	var report sshgw.DiffReport
	if err := json.Unmarshal([]byte(output), &report); err != nil {
		t.Fatalf("invalid JSON report: %v\n%s", err, output)
	}
	return report
}

func TestDiffDemo(t *testing.T) {
	args := demoArgs("old", "new", filepath.Join(demoDir, "questions.jsonl"))
	want, err := os.ReadFile(filepath.Join(demoDir, "expected.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if got := runDiffProcess(t, 0, args...); got != string(want) {
		t.Fatalf("text differs from expected report:\n%s", got)
	}
	if got := runDiffProcess(t, 3, append(args, "--fail-on", "widening")...); got != string(want) {
		t.Fatalf("widening changes the report:\n%s", got)
	}
	jsonOutput := runDiffProcess(t, 3, append(args, "--format", "json", "--fail-on", "any")...)
	report := readDiffReport(t, jsonOutput)
	if report.Questions.Weighted != 1204 || report.Questions.Distinct != 200 ||
		len(report.Servers) != 1 || report.Servers[0].Changed.Weighted != 5 ||
		len(report.Changes) != 3 || report.Changes[0].Kind != "wider" ||
		len(report.Unexercised) != 1 || report.Unexercised[0] != "uname" {
		t.Fatalf("unexpected report: %s", jsonOutput)
	}
	for _, text := range []string{"--utc", "demo-rolling-", "192.0.2.33", "/var/log/demo/"} {
		if strings.Contains(jsonOutput, text) || strings.Contains(string(want), text) {
			t.Fatalf("report disclosed corpus text %q", text)
		}
	}
}

func TestDiffExitAndDetails(t *testing.T) {
	const command = "curl http://192.0.2.33/private-fixture"
	corpus := writeDiffInput(t, fmt.Sprintf(`{"host":"web-1.invalid","op":"decide","command":%q,"count":7}`+"\n"+
		`{"host":"web-1.invalid","op":"decide","command":%q,"directory":"","count":3}`+"\n", command, command))
	args := demoArgs("old", "new", corpus)
	path := filepath.Join(t.TempDir(), "details.jsonl")
	out := runDiffProcess(t, 0, append(args, "--fail-on", "widening", "--details", path)...)
	if strings.Contains(out, command) || !strings.Contains(out, "(1 distinct)") {
		t.Fatalf("unexpected output: %s", out)
	}
	runDiffProcess(t, 3, append(args, "--fail-on", "any")...)
	runDiffProcess(t, 0, append(demoArgs("old", "old", corpus), "--fail-on", "any")...)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("details mode %o", info.Mode().Perm())
	}
	var detail struct {
		Command string `json:"command"`
		Count   uint64 `json:"count"`
		Hash    string `json:"question_sha256"`
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(body, &detail); err != nil || detail.Command != command || detail.Count != 10 ||
		detail.Hash != "19163ee1dda6175f2d140a5380321bd994f3f570b2a0610c638a54912373a792" {
		t.Fatalf("unexpected details: %s (%v)", body, err)
	}
	runDiffProcess(t, 1, append(args, "--details", path)...)
	after, err := os.ReadFile(path)
	if err != nil || string(body) != string(after) {
		t.Fatalf("existing details file changed: %v", err)
	}
	for _, suffix := range []string{`,"private-value":"do not print"`, `,"op":"file"`, `,"count":0`} {
		bad := writeDiffInput(t, `{"host":"web-1.invalid","op":"decide","command":"do not print"`+suffix+"}\n")
		output := runDiffProcess(t, 1, demoArgs("old", "new", bad)...)
		if strings.Contains(output, "do not print") || strings.Contains(output, "private-value") {
			t.Fatalf("input error leaked raw text: %s", output)
		}
	}
}

func TestDiffReplayAndMissingHosts(t *testing.T) {
	ok := `{"host":"web-1.invalid","op":"file","path":"/var/log/demo/a"`
	dup := `{"host":"web-1.invalid","op":"upload","path":"/var/tmp/demo/b"`
	missing := `{"host":"web-1.invalid","op":"decide","command":"uname"`
	absent := `{"host":"absent.invalid","op":"decide","command":"example"`
	corpus := writeDiffInput(t,
		ok+`,"count":11}`+"\n"+dup+`,"count":3}`+"\n"+missing+"}\n"+absent+`,"count":13}`+"\n")
	oldAnswer := fmt.Sprintf(`,"decision":"allow","code":"LEGACY_ALLOWED","engine":{"commit":%q,"config_sha256":%q}}`+"\n",
		strings.Repeat("a", 40), strings.Repeat("b", 64))
	baseline := writeDiffInput(t, ok+oldAnswer+dup+oldAnswer+dup+oldAnswer)
	args := demoArgs("old", "new", corpus)[2:]
	args = append(args, "--old-decisions", baseline, "--format", "json", "--fail-on", "any")
	report := readDiffReport(t, runDiffProcess(t, 3, args...))
	if !report.IncludesEngine || len(report.Servers) != 2 || report.Servers[0].Missing != "both" ||
		report.Servers[0].Questions.Weighted != 13 || report.Servers[1].Irreproducible.Weighted != 4 ||
		report.Servers[1].Irreproducible.Distinct != 2 || report.Servers[1].Matrix[2][2].Weighted != 11 ||
		report.Servers[1].SameDecision.Weighted != 11 || len(report.Changes) != 1 ||
		report.Changes[0].Kind != "code/class" {
		t.Fatalf("unexpected historical report: %+v", report)
	}

	empty := writeDiffInput(t, "[]")
	for _, tc := range []struct {
		side string
		flag int
	}{{"old", 5}, {"new", 7}} {
		args := demoArgs("old", "new", corpus)
		args[tc.flag] = empty
		report := readDiffReport(t, runDiffProcess(t, 0, append(args, "--format", "json")...))
		if len(report.Servers) != 2 || report.Servers[1].Missing != tc.side || report.Servers[1].Questions.Weighted != 15 {
			t.Fatalf("incorrect missing hosts: %+v", report.Servers)
		}
	}
}
