package sshgw

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

func checkLine(t *testing.T, reg string) (string, error) {
	t.Helper()
	r, err := testSite(t).ParseJSON([]byte(reg))
	if err != nil {
		return "", err
	}
	table, err := rules.Load()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	_, err = Start(r, &fakeTransport{}, config.Defaults(), suiteDecider(t), table, nil, &out)
	return out.String(), err
}

// The check must not promise a write that the core always refuses, and must
// not call a server read-only that takes uploads without asking.
func TestCheckLines(t *testing.T) {
	const server = `[{"name":"demo","writable":true,"writeRoots":["/srv/demo"],"writeUnits":["sshd.service"],`
	for _, tc := range []struct{ name, reg, never string }{
		{"file outside writeRoots", server + `"writeAllow":["touch"],"writeRuns":[{"command":"touch","effect":2,"options":[],"args":["/srv/other/note"]}]}]`, "runs without asking"},
		{"unit that is never restarted", server + `"writeAllow":["systemctl restart"],"writeRuns":[{"command":"systemctl restart","effect":2,"options":[],"args":["sshd.service"]}]}]`, "runs without asking"},
		{"uploads", `[{"name":"demo","writeRoots":["/srv/demo"],"uploadPaths":["/srv/demo/*"]}]`, "reads only"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if out, err := checkLine(t, tc.reg); err != nil || strings.Contains(out, tc.never) {
				t.Error(out)
			}
		})
	}
	t.Run("upload that can't run", func(t *testing.T) {
		out, err := checkLine(t, `[{"name":"demo","uploadPaths":["/srv/demo/note"]}]`)
		if err == nil || !strings.Contains(err.Error(), "writeRoots") || !strings.Contains(err.Error(), "uploadPaths[0]") {
			t.Error(out)
		}
	})
}

// A misspelled limit leaves the server open. writeRuns already refuses unknown fields.
func TestUnknownServerField(t *testing.T) {
	for _, reg := range []string{
		`[{"name":"demo","readFilePolicy":{"alow":["/srv/demo/**"]}}]`,
		`[{"name":"demo","readFilePolcy":{"allow":["/srv/demo/**"]}}]`,
		`[{"name":"demo","writeDenyToken":["other"]}]`,
	} {
		if out, err := checkLine(t, reg); err == nil {
			t.Errorf("accepted: %s", out)
		}
	}
}

func TestGrantSummary(t *testing.T) {
	reg := `[{"name":"demo","writable":true,"writeRoots":["/srv/demo"],"writeUnits":[],"writeDenyTokens":["blocked"],
        "writeAllow":["touch","journalctl","systemctl restart","sed","mkdir"],
        "writeRuns":[
            {"command":"touch","effect":2,"options":[],"args":["/srv/demo/note"]},
            {"command":"touch","effect":2,"options":[],"args":["/srv/demo/blocked"]},
            {"command":"touch","effect":2,"options":[],"args":["/srv/other/note"]},
            {"command":"journalctl","effect":2,"options":["--vacuum-time"],"args":["1d"]},
            {"command":"systemctl restart","effect":2,"options":[],"args":["demo.service"]},
            {"command":"sed","effect":2,"options":["-i"],"args":["s/one/two words/","/srv/demo/note"]},
            {"command":"mkdir","effect":1,"options":["-p"],"args":["/srv/demo/*"]}],
        "uploadPaths":["/srv/demo/note","/srv/demo/blocked","/srv/demo/item?"]}]`
	line, err := checkLine(t, reg)
	if err != nil || strings.Count(line, "\n") != 1 || strings.Count(line, "runs without asking") != 4 || strings.Count(line, patternNotice) != 2 || strings.Count(line, "The server refuses this text.") != 2 || !strings.Contains(line, "The file cannot be written.") || !strings.Contains(line, "An argument does not match the row.") {
		t.Fatal(line, err)
	}
	for _, bad := range []string{"/srv/other/note", "/srv/demox/*", "/srv/demo/../other/note", "/srv/demo"} {
		if _, err := checkLine(t, `[{"name":"demo","writeRoots":["/srv/demo"],"uploadPaths":["`+bad+`"]}]`); err == nil || !strings.Contains(err.Error(), "uploadPaths[0]") {
			t.Fatal(bad, err)
		}
	}
}

// An invalid upload must not hide the checks of other literal entries.
func TestStartupAsksSelectedCore(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"demo","writable":true,"writeRoots":["/srv/demo"],"writeUnits":[],"writeAllow":["touch"],
        "writeRuns":[{"command":"touch","effect":2,"options":[],"args":["/srv/demo/note"]},
            {"command":"touch","effect":2,"options":[],"args":["/srv/demo/*"]},
            {"command":"touch","effect":2,"options":[],"args":["/srv/demo/a?"]}],
        "uploadPaths":["/srv/other/note","/srv/demo/part?","/srv/demo/note"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	table, err := rules.Load()
	if err != nil {
		t.Fatal(err)
	}
	var ops []byte
	d := core.NewDecider(testEngine(func(_ context.Context, body []byte) ([]byte, error) {
		q, status := v.DecodeRequest4(body)
		if status != v.OK {
			return nil, core.ErrRefused
		}
		ops = append(ops, q.Op)
		if q.Op == v.Decide || q.Op == v.Upload {
			return v.EncodeResponse4(q.Op, v.Response{TableID: q.TableID, Answer: v.Answer{Decision: v.Deny, Class: v.Forbidden, Code: v.ServerWord, Stage: v.Absent, Word: v.Absent, Ticket: v.Absent}})
		}
		return v.Core4(body), nil
	}))
	var out bytes.Buffer
	f := &fakeTransport{}
	_, err = Start(reg, f, config.Defaults(), d, table, nil, &out)
	if err == nil || !strings.Contains(err.Error(), "uploadPaths[0]") || !slices.Equal(ops, []byte{v.TableOp, v.File, v.Decide, v.Upload, v.Upload}) || len(f.calls) > 0 ||
		strings.Count(out.String(), reasons[v.ServerWord]) != 3 || strings.Count(out.String(), patternNotice) != 3 {
		t.Fatal(ops, out.String(), err)
	}
}

func TestCheckSpellings(t *testing.T) {
	for _, tc := range []struct {
		row        string
		opts, args []string
		sample     string
	}{
		{"journalctl", []string{"--vacuum-size", "--vacuum-time"}, []string{"7d", "1G"}, "journalctl --vacuum-time=7d --vacuum-size=1G"},
		{"journalctl", []string{"--grep", "--vacuum-time"}, []string{"it's", "1d"}, `journalctl --grep "it's" --vacuum-time=1d`},
		{"journalctl", []string{"--grep", "--vacuum-time"}, []string{`it's "x" $y`, "1d"}, `journalctl --grep 'it'"'"'s "x" $y' --vacuum-time=1d`},
		{"journalctl", []string{"--grep", "--vacuum-time"}, []string{`it's"; touch /srv/demo/note; echo "`, "1d"}, `journalctl --grep 'it'"'"'s"; touch /srv/demo/note; echo "' --vacuum-time=1d`},
		{"journalctl", []string{"--unit", "--vacuum-time"}, []string{"one", "two", "1d"}, "journalctl --unit one --unit two --vacuum-time=1d"},
		{"journalctl", []string{"--boot", "--vacuum-time"}, []string{"1", "1d"}, "journalctl --boot=1 --vacuum-time=1d"},
		{"journalctl", []string{"--vacuum-time"}, []string{"_COMM=demo", "1d"}, "journalctl _COMM=demo --vacuum-time=1d"},
		{"rm", []string{"-f", "-f"}, []string{"/srv/demo/note"}, "rm -f /srv/demo/note"},
		{"cp", []string{}, []string{"/srv/demo/note"}, "cp /srv/demo/note /srv/demo/note"},
	} {
		t.Run(tc.sample, func(t *testing.T) {
			raw, err := json.Marshal([]object{{"name": "demo", "writable": true, "writeRoots": []string{"/srv/demo"}, "writeUnits": []string{}, "writeAllow": []string{tc.row},
				"writeRuns": []object{{"command": tc.row, "effect": 2, "options": tc.opts, "args": tc.args}}}})
			if err != nil {
				t.Fatal(err)
			}
			line, err := checkLine(t, string(raw))
			if err != nil || !strings.Contains(line, "sample "+quote(tc.sample)+" runs without asking") || strings.Contains(line, "no command") || strings.Contains(line, "can't run") {
				t.Fatal(line, err)
			}
		})
	}
}

func TestUnconfirmedSample(t *testing.T) {
	const server = `[{"name":"demo","writable":true,"writeRoots":["/srv/demo"],"writeUnits":[],"writeAllow":["touch"],"writeRuns":[{"command":"touch","effect":2,"options":[],"args":["/srv/other/note"]}]}]`
	line, err := checkLine(t, server)
	if err != nil || !strings.Contains(line, `not confirmed. Sample "touch /srv/other/note": The file cannot be written. Another order or spelling may run without asking.`) || strings.Contains(line, "no command") || strings.Contains(line, "can't run") {
		t.Fatal(line, err)
	}
	line, err = checkLine(t, strings.Replace(server, "/srv/other/note", "/srv/demo/note?", 1))
	if err != nil || !strings.Contains(line, patternNotice) || strings.Contains(line, "no command") || strings.Contains(line, "reads only") {
		t.Fatal(line, err)
	}
}

func TestStartupProbeError(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"demo","writable":true,"writeRoots":["/srv/demo"],"writeUnits":[],"writeAllow":["touch"],
        "writeRuns":[{"command":"touch","effect":2,"options":[],"args":["/srv/demo/note"]}],"uploadPaths":["/srv/demo/note"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	table, err := rules.Load()
	if err != nil {
		t.Fatal(err)
	}
	for op, field := range map[byte]string{v.Decide: "writeRuns[0]", v.Upload: "uploadPaths[0]"} {
		d := core.NewDecider(testEngine(func(_ context.Context, body []byte) ([]byte, error) {
			q, status := v.DecodeRequest4(body)
			if status == v.OK && q.Op == op {
				return nil, core.ErrMissing
			}
			return v.Core4(body), nil
		}))
		f := &fakeTransport{}
		tools, err := Start(reg, f, config.Defaults(), d, table, nil, nil)
		if tools != nil || !errors.Is(err, core.ErrMissing) || !strings.Contains(err.Error(), field) || len(f.calls) > 0 {
			t.Fatal(field, err)
		}
	}
}

func TestWriteAllowPrefixes(t *testing.T) {
	line, err := checkLine(t, `[{"name":"demo","writable":true,"writeUnits":[],"writeRoots":[],"writeAllow":["systemctl restart demo.service","journalctl --vacuum-","ls","systemctl","systemctl restart","journalctl","touch"]}]`)
	if err != nil || strings.Count(line, "problem in writeAllow") != 3 {
		t.Fatal(line, err)
	}
	for _, prefix := range []string{"systemctl restart demo.service", "journalctl --vacuum-", "ls"} {
		if !strings.Contains(line, "no command of the table that writes begins with "+quote(prefix)+". Only the words of the row count, not its arguments.") {
			t.Fatal(line)
		}
	}
}

func TestWritePrefixEffects(t *testing.T) {
	got := writePrefixes(v.Table{Nodes: []v.Node{
		{Path: []string{"demo"}, Kind: v.Group, Effect: v.Reversible},
		{Path: []string{"demo", "start"}},
		{Path: []string{"demo", "stop"}, Effect: v.Forbidden},
		{Path: []string{"show"}, Options: []v.Option{{Name: "-f", Effect: v.Forbidden}}},
		{Path: []string{"save"}, Options: []v.Option{{Name: "-f", Effect: v.Irreversible}}},
	}})
	if len(got) != 3 || !got["demo"] || !got["demo start"] || !got["save"] {
		t.Fatal(got)
	}
}
