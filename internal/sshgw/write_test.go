package sshgw

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nats-io/nats.go"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

type auditConnection struct {
	fakeEventConnection
	subjects    []string
	payloads    []string
	mode        string
	acked       *atomic.Bool
	jetSubjects []string
}

func (c *auditConnection) discover(context.Context, string) (string, error) {
	if c.mode == "missing" {
		return "", errors.New("stream absent")
	}
	return "fixture", nil
}
func (c *auditConnection) publish(_ context.Context, stream, subject string, payload []byte) (*nats.PubAck, error) {
	c.jetSubjects = append(c.jetSubjects, subject)
	c.Publish(subject, payload)
	switch c.mode {
	case "publish":
		return nil, errors.New("failed")
	case "timeout":
		return nil, context.DeadlineExceeded
	case "unacked":
		return nil, nil
	case "wrong":
		return &nats.PubAck{Stream: "other", Sequence: 1}, nil
	}
	if c.acked != nil && strings.Contains(string(payload), `"phase":"intent"`) {
		c.acked.Store(true)
	}
	return &nats.PubAck{Stream: stream, Sequence: uint64(len(c.jetSubjects))}, nil
}

func (c *auditConnection) Publish(subject string, payload []byte) error {
	c.subjects = append(c.subjects, subject)
	c.payloads = append(c.payloads, string(payload))
	return nil
}

func writeTools(t *testing.T, f Transport, p *Publisher) *Tools {
	t.Helper()
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default","writable":true,"writeUnits":[],"writeDenyTokens":["9001","denied-host"],"writeRoots":["/srv/app/files"],"writeAllow":["tee","touch","mkdir","cp","apt-get clean"],"writeRuns":[{"command":"tee","effect":2,"options":[],"args":["/srv/app/files/*"]},{"command":"touch","effect":2,"options":[],"args":["/srv/app/files/*"]},{"command":"cp","effect":2,"options":[],"args":["/srv/app/files/*"]},{"command":"apt-get clean","effect":2,"options":[],"args":[]}]},{"name":"other"}]`))
	if err != nil {
		t.Fatal(err)
	}
	tools, err := testGateway(t, reg, f, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools.SetWritePublisher(p)
	return tools
}

type orderedTransport struct {
	*fakeTransport
	intentAcked atomic.Bool
	early       bool
}

func (f *orderedTransport) ExecuteDispatch(ctx context.Context, e registry.ServerEntry, command string, timeout *int, directory string, d sshclient.Dispatch) (sshclient.ExecResult, error) {
	f.early = !f.intentAcked.Load()
	return f.fakeTransport.ExecuteDispatch(ctx, e, command, timeout, directory, d)
}

func TestWriteAudit(t *testing.T) {
	p := &Publisher{queue: make(chan brokerEvent, 16)}
	f := &orderedTransport{fakeTransport: &fakeTransport{exec: sshclient.ExecResult{ExitCode: 5, Stdout: "private", Stderr: "text"}}}
	c := &auditConnection{acked: &f.intentAcked}
	tools := writeTools(t, f, p)
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.run(t.Context(), func(context.Context) (eventConnection, error) { return c, nil })
	}()

	if tools.servers[0].Readonly || !tools.servers[1].Readonly {
		t.Fatal("wrong mixed posture")
	}
	for _, args := range []string{
		`{"cmdString":"echo hidden | tee /srv/app/files/file"}`,
		`{"cmdString":"sudo --password hidden"}`,
		`{"cmdString":"touch /srv/other/note"}`,
		`{"cmdString":"ls /rpool/subvol-9001-disk-0"}`,
		`{"cmdString":"ls","directory":"/srv/Denied-Host"}`,
		`{"cmdString":"apt clean\nls"}`,
		`{"cmdString":"apt clean","server":"other"}`,
	} {
		callTool(t, tools, "execute-command", args)
	}
	p.StopAccepting()
	<-done
	if f.early || len(f.calls) != 1 || f.command != "echo hidden | tee /srv/app/files/file" || len(c.payloads) != 3 || len(c.jetSubjects) != 2 {
		t.Fatalf("calls=%v events=%v", f.calls, c.payloads)
	}
	var id string
	for i, line := range c.payloads {
		var e object
		if json.Unmarshal([]byte(line), &e) != nil || c.subjects[i] != "sinapsi.audit.sshgw.write.default" || e["caller"] != "192.0.2.1" || e["target"] != "default" || e["peer"] != "192.0.2.1" || e["id"] == nil || e["cmd_sha256"] == nil || strings.Contains(line, "hidden") || strings.Contains(line, "private") {
			t.Fatalf("invalid audit %s", line)
		}
		if _, err := time.Parse(time.RFC3339Nano, e["ts"].(string)); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			id = e["id"].(string)
			if e["phase"] != "intent" || e["decision"] != "allow" || e["exit_code"] != nil || e["cmd_sha256"] != fmt.Sprintf("%x", sha256.Sum256([]byte(f.command))) {
				t.Fatal(line)
			}
			continue
		}
		if e["duration_ms"] == nil || e["bytes_out"] == nil {
			t.Fatal(line)
		}
		if i == 1 {
			if e["id"] != id || e["phase"] != "completion" {
				t.Fatal(line)
			}
			if e["decision"] != "allow" || e["exit_code"] != float64(5) || e["reason"] != nil || e["bytes_out"] != float64(11) {
				t.Fatal(line)
			}
		} else if e["decision"] != "deny" || e["exit_code"] != nil || e["reason"] == nil {
			t.Fatal(line)
		}
	}
}

func TestWriteFailsClosed(t *testing.T) {
	for _, mode := range []string{"absent", "closed", "full", "connect", "publish", "missing", "timeout", "wrong", "unacked"} {
		t.Run(mode, func(t *testing.T) {
			p := &Publisher{queue: make(chan brokerEvent, 1)}
			if mode == "absent" {
				p = nil
			}
			f := &fakeTransport{}
			tools := writeTools(t, f, p)
			switch mode {
			case "absent":
			case "closed":
				p.StopAccepting()
			case "full":
				p.Emit(DecisionEvent{})
			default:
				done := make(chan struct{})
				go func() {
					defer close(done)
					p.run(t.Context(), func(context.Context) (eventConnection, error) {
						if mode == "connect" {
							return nil, errors.New("offline")
						}
						return &auditConnection{mode: mode}, nil
					})
				}()
				defer func() { p.StopAccepting(); <-done }()
			}
			out, _ := callTool(t, tools, "execute-command", `{"cmdString":"apt-get clean"}`)
			if out["error"] != "write audit unavailable" || len(f.calls) != 0 {
				t.Fatal(out, f.calls)
			}
			callTool(t, tools, "execute-command", `{"cmdString":"zfs list -t snapshot"}`)
			if len(f.calls) != 1 {
				t.Fatal("read blocked")
			}
		})
	}
}

func TestWriteRedaction(t *testing.T) {
	for _, flag := range []string{"NAME=", "\"", "'", "--password ", "-p ", "-p", "token=", "PASSWORD=", "Authorization: Bearer ", "--api-key=", "--token=", "https://user:"} {
		if got := auditCommand("tool " + flag + "hidden@example.org"); strings.Contains(got, "hidden") || !strings.Contains(got, "[redacted]") {
			t.Errorf("%q leaked", flag)
		}
	}
}

func TestWriteReadFileDenyTokens(t *testing.T) {
	f := &fakeTransport{realPath: "/srv/denied-host/x"}
	tools := writeTools(t, f, nil)
	for _, path := range []string{"/srv/9001/x", "/srv/link"} {
		out, _ := callTool(t, tools, "read_file", `{"connectionName":"default","remotePath":"`+path+`"}`)
		if out["ok"] != false {
			t.Fatal(out)
		}
	}
	if len(f.calls) != 1 || f.calls[0] != "resolve" {
		t.Fatal(f.calls)
	}
}

func TestWriteRollbackKeepsEnforcement(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default","writable":false}]`))
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeTransport{}
	tools, err := testGateway(t, reg, f, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	callTool(t, tools, "execute-command", `{"cmdString":"apt-get clean"}`)
	if len(f.calls) != 0 || !tools.servers[0].Readonly {
		t.Fatal("rollback re-enabled shadow writes")
	}
}

func TestWriteCallerHint(t *testing.T) {
	p := &Publisher{queue: make(chan brokerEvent, 2)}
	tools := writeTools(t, &fakeTransport{}, p)
	for _, key := range []string{"caller", "thread_id", "threadId"} {
		r := httptest.NewRequest("POST", "/mcp", strings.NewReader(`{"jsonrpc":"2.0","method":"tools/call","id":1,"params":{"name":"execute-command","arguments":{"cmdString":"touch /srv/other/note"},"_meta":{"`+key+`":"thread-a"}}}`))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		Handler(tools).ServeHTTP(httptest.NewRecorder(), r)
		select {
		case record := <-p.queue:
			data := record.(writeEvent).data
			if data["caller_hint"] != "thread-a" || data["caller_hint_trust"] != "unverified" || data["decision"] != "deny" || data["peer"] != "192.0.2.1" {
				t.Fatal(data)
			}
		default:
			t.Fatal("missing denial")
		}
	}
}

func TestWriteAuditContent(t *testing.T) {
	for _, cmd := range []string{"echo abc >/srv/app/files/file", "printf abc >> /srv/app/files/file", "echo abc | tee -a /srv/app/files/file", "sed -i s/a/abc/ /srv/app/files/file", "cat abc >/srv/app/files/file", "echo 'abc' | tee /srv/app/files/file"} {
		got := auditCommand(cmd)
		if strings.Contains(got, "abc") || got != hiddenText && !strings.Contains(got, "/srv/app/files/file") {
			t.Errorf("unsafe audit %q", got)
		}
	}
}

func TestWriteParentVerification(t *testing.T) {
	for _, parent := range []string{"/etc", "/srv/app/files/other", "/var/lib/tailscale", "error"} {
		f := &fakeTransport{realPath: parent}
		if parent == "error" {
			f.realPathErr = errors.New("unresolved")
		}
		p := &Publisher{queue: make(chan brokerEvent, 16)}
		tools := writeTools(t, f, p)
		c := &auditConnection{}
		done := make(chan struct{})
		go func() {
			defer close(done)
			p.run(t.Context(), func(context.Context) (eventConnection, error) { return c, nil })
		}()
		for _, cmd := range []string{"echo x | tee /srv/app/files/data", "touch /srv/app/files/file", "tee /srv/app/files/file", "cp /srv/app/files/a /srv/app/files/b"} {
			out, _ := callTool(t, tools, "execute-command", `{"cmdString":"`+cmd+`"}`)
			if !strings.Contains(fmt.Sprint(out["error"]), "parent") || len(f.calls) != 0 {
				t.Errorf("unsafe mutation %q: %v", cmd, out)
			}
		}
		p.StopAccepting()
		<-done
	}
}

func TestWriteProtectedListing(t *testing.T) {
	for _, cmd := range []string{"pct list", "zfs list", "ls /rpool/data", "ls"} {
		f := &fakeTransport{exec: sshclient.ExecResult{Stdout: "a\n9001 guest\nb\nDeNied-Host data\n", Stderr: "err\nVM-9001-disk-0"}}
		tools := writeTools(t, f, nil)
		out, _ := callTool(t, tools, "execute-command", `{"cmdString":"`+cmd+`"}`)
		if out["stdout"] != "a\nb\n[filtered: 2 lines matching protected tokens]" || out["stderr"] != "err\n[filtered: 1 lines matching protected tokens]" {
			t.Errorf("%s: %v", cmd, out)
		}
	}
}

func TestWriteStreamCoverage(t *testing.T) {
	const writeSubject = "sinapsi.audit.sshgw.write."
	for _, pattern := range []string{"sinapsi.>", "sinapsi.audit.>", writeSubject + ">", "sinapsi.*.sshgw.write.>"} {
		if !coversWrites(pattern, writeSubject) {
			t.Errorf("missing %s", pattern)
		}
	}
	for _, pattern := range []string{"other.>", writeSubject + "app", writeSubject + "app.>", writeSubject + "*", "sinapsi.audit.sshgw.read.>"} {
		if coversWrites(pattern, writeSubject) {
			t.Errorf("accepted %s", pattern)
		}
	}
}

func TestReadOnlySensitiveDirectory(t *testing.T) {
	f := &fakeTransport{}
	tools := writeTools(t, f, nil)
	for _, args := range []string{
		`{"server":"other","directory":"/proc/1","cmdString":"cat cmdline"}`,
		`{"server":"other","directory":"/home/app/.docker","cmdString":"cat config.json"}`,
	} {
		out, _ := callTool(t, tools, "execute-command", args)
		if out["ok"] != false || len(f.calls) != 0 {
			t.Fatal(out)
		}
	}
}

func TestWriteListingNumericBoundaries(t *testing.T) {
	for _, stream := range []string{"stdout", "stderr"} {
		data := "guest 9001 active\nsubvol-9001\n09001\r\nkeep_09001\nkeep_169001\n90010\n"
		f := &fakeTransport{}
		if stream == "stdout" {
			f.exec.Stdout = data
		} else {
			f.exec.Stderr = data
		}
		out, _ := callTool(t, writeTools(t, f, nil), "execute-command", `{"cmdString":"zfs list"}`)
		if out[stream] != "keep_09001\nkeep_169001\n90010\n[filtered: 3 lines matching protected tokens]" {
			t.Errorf("%s: %v", stream, out)
		}
	}
}
