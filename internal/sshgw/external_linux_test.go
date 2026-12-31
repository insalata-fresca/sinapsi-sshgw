package sshgw

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshtest"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

// Compile the helper separately so race-instrumented gateway tests do not
// impose the race runtime's exit delay on a child with an empty environment.
var buildFixture = sync.OnceValues(func() ([]byte, error) {
	dir, err := os.MkdirTemp("", "decision-test")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "fixture")
	cmd := exec.Command("go", "build", "-o", path, "./testdata/core")
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("build helper: %w: %s", err, out)
	}
	return os.ReadFile(path)
})

// noHurry is a core timeout for tests that expect an answer or another failure.
// A busy machine must not turn that into a timeout.
const noHurry = 30000

func configure(t *testing.T, mode string, compare bool, ms int) string {
	t.Helper()
	image, err := buildFixture()
	if err != nil {
		t.Fatal(err)
	}
	program := append(image[:len(image):len(image)], fmt.Sprintf("%-32s", mode)...)
	path := filepath.Join(t.TempDir(), "fixture")
	if err := os.WriteFile(path, program, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSHGW_CORE", "external")
	t.Setenv("SSHGW_CORE_PATH", path)
	t.Setenv("SSHGW_CORE_SHA256", fmt.Sprintf("%x", sha256.Sum256(program)))
	if compare {
		t.Setenv("SSHGW_CORE", "compare")
	}
	t.Setenv("SSHGW_CORE_TIMEOUT_MS", strconv.Itoa(ms))
	return path
}

func fixtureDecider(t *testing.T, mode string, compare bool, ms int) *core.Decider {
	t.Helper()
	configure(t, mode, compare, ms)
	d, err := core.FromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func TestCoreStartup(t *testing.T) {
	for _, compare := range []bool{false, true} {
		for _, mode := range []string{"missing-op", "hello-late", "no-hello", "protocol", "rules", "empty", "unknown", "repeat", "bad-label", "hello-extra", "checksum", "missing"} {
			t.Run(fmt.Sprintf("%s/%t", mode, compare), func(t *testing.T) {
				path := configure(t, mode, compare, 250)
				key := "SSHGW_CORE_PATH"
				if mode == "checksum" {
					key = "SSHGW_CORE_SHA256"
					t.Setenv(key, strings.Repeat("0", 64))
				}
				if mode == "missing" {
					t.Setenv(key, path+".absent")
				}
				d, err := core.FromEnvironment()
				if d != nil {
					d.Close()
				}
				if err == nil || !strings.Contains(err.Error(), key) || strings.Contains(err.Error(), path) {
					t.Fatal("startup error", err)
				}
			})
		}
	}

}

// Only the loopback fixture can accept these calls. A read uses one exec
// session for resolution and another session for SFTP.
func loopbackTools(t *testing.T, d *core.Decider) (*Tools, *atomic.Int64, string) {
	t.Helper()
	calls := new(atomic.Int64)
	file := filepath.Join(t.TempDir(), "report")
	if err := os.WriteFile(file, []byte("fixture-data"), 0600); err != nil {
		t.Fatal(err)
	}
	entry := sshtest.Loopback(t, registry.ServerEntry{}, 3, nil, func(_ *ssh.ServerConn, ch ssh.Channel, requests <-chan *ssh.Request) {
		calls.Add(1)
		for req := range requests {
			if req.Type == "exec" {
				req.Reply(true, nil)
				var msg struct{ Command string }
				if ssh.Unmarshal(req.Payload, &msg) != nil {
					t.Error("exec payload")
					return
				}
				if strings.HasPrefix(msg.Command, "readlink ") {
					io.WriteString(ch, file+"\n")
				}
				if msg.Command == "ls" {
					io.WriteString(ch, "fixture-list")
				}
				ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
				return
			}
			if req.Type == "subsystem" {
				req.Reply(true, nil)
				srv, err := sftp.NewServer(ch, sftp.ReadOnly())
				if err != nil {
					t.Error(err)
					return
				}
				defer srv.Close()
				if err := srv.Serve(); err != nil && !errors.Is(err, io.EOF) {
					t.Error(err)
				}
				return
			}
			req.Reply(false, nil)
		}
	})
	data, _ := json.Marshal([]object{{"name": "default", "username": "fixture", "host": entry.Host, "port": entry.Port, "privateKey": entry.PrivateKey, "hostKeyFingerprint": entry.HostKeyFingerprints[0]}})
	reg, err := testSite(t).ParseJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	opts := config.Defaults()
	opts.RequireHostKeyPin = true
	client, err := sshclient.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	tools, err := NewToolsWithDecider(reg, client, opts, false, nil, d)
	if err != nil {
		t.Fatal(err)
	}
	return tools, calls, fmt.Sprintf(`{"connectionName":"default","remotePath":%q}`, file)
}

func healthSnapshot(t *testing.T, tools *Tools, status int) core.Health {
	t.Helper()
	w := httptest.NewRecorder()
	Handler(tools).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	var body struct {
		Cores    map[string]string
		External core.Health
	}
	if w.Code != status || json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.Cores) != 5 || !strings.Contains(body.Cores["decide"], "external:fixture") {
		t.Fatal(w.Code, w.Body.String())
	}
	if body.External.Compare != strings.HasPrefix(body.Cores["decide"], "go+") {
		t.Fatal(body)
	}
	return body.External
}

func TestCoreThroughSSH(t *testing.T) {
	for _, mode := range []string{"all"} {
		for _, compare := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", mode, compare), func(t *testing.T) {
				d := fixtureDecider(t, mode, compare, noHurry)
				tools, calls, args := loopbackTools(t, d)
				if h := healthSnapshot(t, tools, 200); h.Compare != compare {
					t.Fatal(h)
				}
				if tools.CoreNames()["decide"] == "go" {
					t.Fatal(tools.CoreNames())
				}
				if err := os.WriteFile(os.Getenv("SSHGW_CORE_PATH"), []byte("changed"), 0700); err != nil {
					t.Fatal(err)
				}
				if out, bad := callTool(t, tools, "execute-command", listArgs); bad || out["stdout"] != "fixture-list" {
					t.Fatal(out)
				}
				if out, bad := callTool(t, tools, "read_file", args); bad || out["content"] != "fixture-data" {
					t.Fatal(out)
				}
				h := healthSnapshot(t, tools, 200)
				var want uint64
				if compare {
					want = 3
					if mode == "all" {
						want = 5
					}
				}
				if h.Agreements != want || h.Disagreements != 0 || len(h.Failures) != 0 || calls.Load() != 3 {
					t.Fatal(h, calls.Load())
				}
				d.Close()
				if h := healthSnapshot(t, tools, 503); h.Running || h.State != "closed" || len(h.Failures) != 0 {
					t.Fatal(h)
				}
			})
		}
	}
}

func TestBrokenCoreTools(t *testing.T) {
	for _, mode := range []string{"silent", "closed", "zero", "oversize", "short", "truncated", "extra", "extra-frame", "bad-status", "status-body", "status", "malformed", "other-table", "other-question", "stderr", "dirty-exit", "hang-exit"} {
		for _, compare := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", mode, compare), func(t *testing.T) {
				ms := noHurry
				if mode == "silent" || mode == "hang-exit" {
					ms = 2000 // the timeout is the result, but the start has to fit too
				}
				d := fixtureDecider(t, mode, compare, ms)
				tools, calls, args := loopbackTools(t, d)
				for _, tool := range []string{"execute-command", "read_file"} {
					input := listArgs
					if tool == "read_file" {
						input = args
					}
					out, bad := callTool(t, tools, tool, input)
					if bad || out["ok"] != false || out["error"] == nil || calls.Load() != 0 {
						t.Fatal(out, calls.Load())
					}
					want := core.ErrRefused.Error()
					switch mode {
					case "silent", "hang-exit":
						want = core.ErrTimeout.Error()
					case "closed":
						want = core.ErrMissing.Error()
					case "status":
						want = "decision core: LIMIT_EXCEEDED"
						if compare {
							want = core.ErrDisagree.Error()
						}
					}
					if out["error"] != want {
						t.Fatalf("%s: %v, want %q", tool, out, want)
					}
					if !waitCore(d, "ready") {
						t.Fatal(d.Health())
					}
				}
			})
		}
	}
}
func askFile(ctx context.Context, d *core.Decider, file string) (v.Response, error) {
	return d.Ask(ctx, v.Request{Op: v.File, Path: file})
}

func TestCoreConcurrent(t *testing.T) {
	d := fixtureDecider(t, "normal", true, 5000)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			file := fmt.Sprintf("/srv/report-%d", i)
			a, err := askFile(t.Context(), d, file)
			if err != nil || a.Canonical != file {
				t.Errorf("wrong reply %d", i)
			}
		}()
	}
	close(start)
	wg.Wait()
	if h := d.Health(); h.Agreements != 200 || len(h.Failures) != 0 {
		t.Fatal(h)
	}
}

func waitCore(d *core.Decider, state string) bool {
	deadline := time.Now().Add(noHurry * time.Millisecond)
	for time.Now().Before(deadline) {
		if d.Health().State == state {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

func TestCoreCancel(t *testing.T) {
	d := fixtureDecider(t, "cancel", false, noHurry)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := askFile(ctx, d, "/first"); done <- err }()
	if !waitCore(d, "busy") {
		t.Fatal(d.Health())
	}
	// The first session is still waiting. A second one must finish
	// independently, without waiting for the cancellation.
	if a, err := askFile(t.Context(), d, "/second"); a.Canonical != "/second" || err != nil {
		t.Fatal(a)
	}
	cancel()
	if <-done == nil {
		t.Fatal(d.Health())
	}
	if h := d.Health(); h.Restarts != 0 || h.Failures["file.cancelled"] != 1 {
		t.Fatal(h)
	}
}

func TestCoreBlockedInput(t *testing.T) {
	d := fixtureDecider(t, "no-read", false, 2000)
	q := v.Policy{}
	for range 800 {
		q.Allow = append(q.Allow, strings.Repeat("x", 245))
	}
	start := time.Now()
	if _, err := d.Ask(t.Context(), v.Request{Op: v.Upload, Path: "/srv/report", Policy: q}); err == nil || time.Since(start) > 10*time.Second || d.Health().Failures["upload.timeout"] != 1 {
		t.Fatal(d.Health())
	}
}

func TestCoreIdleExit(t *testing.T) {
	d := fixtureDecider(t, "idle-exit", false, noHurry)
	// Every new core leaves again, so a slow test can see more than one round.
	if !waitCore(d, "backoff") || d.Health().Failures["hello.idle_exit"] < 1 || !waitCore(d, "ready") || d.Health().Restarts < 1 {
		t.Fatal(d.Health())
	}
}

func TestCoreCloseDuringCall(t *testing.T) {
	d := fixtureDecider(t, "silent", false, noHurry)
	done := make(chan error, 1)
	go func() { _, err := askFile(t.Context(), d, "/demo"); done <- err }()
	if !waitCore(d, "busy") {
		t.Fatal(d.Health())
	}
	start := time.Now()
	d.Close()
	if a := <-done; a == nil || time.Since(start) > 10*time.Second {
		t.Fatal(a)
	}
}

func resources(t *testing.T) (files, children int) {
	t.Helper()
	entries, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Fatal(err)
	}
	tasks, err := filepath.Glob("/proc/self/task/*/children")
	if err != nil || len(tasks) == 0 {
		t.Fatal("no task counts")
	}
	for _, name := range tasks {
		data, err := os.ReadFile(name)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		children += len(bytes.Fields(data))
	}
	return len(entries), children
}

// Independent supervisors keep the real recovery delay and rate limit.
func TestCoreRecoveryResources(t *testing.T) {
	if testing.Short() {
		t.Skip("500 recovery cycles")
	}
	old := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(old)
	configure(t, "zero", false, 3000)
	before, kids := resources(t)
	var wg sync.WaitGroup
	var recovered atomic.Int64
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 50 {
				d, err := core.FromEnvironment()
				if err != nil {
					t.Error(err)
					return
				}
				_, err = askFile(t.Context(), d, "/report")
				if err == nil || !waitCore(d, "ready") || d.Health().Restarts != 1 || d.Health().Failures["file.length"] != 1 {
					t.Error("recovery failed", d.Health())
					d.Close()
					return
				}
				d.Close()
				recovered.Add(1)
			}
		}()
	}
	wg.Wait()
	after, left := resources(t)
	t.Logf("recoveries %d, files %d -> %d, child processes %d -> %d", recovered.Load(), before, after, kids, left)
	if recovered.Load() != 500 || after != before || left != kids {
		t.Fatal("recovery resource mismatch")
	}
}

func TestConcurrentCoreTools(t *testing.T) {
	old := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(old)
	d := fixtureDecider(t, "different", true, 5000)
	tools, calls, _ := loopbackTools(t, d)
	handler := Handler(tools)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tool, args := "execute-command", fmt.Sprintf(`{"cmdString":"ls /srv/report-%d"}`, i)
			if i%2 == 1 {
				tool, args = "read_file", fmt.Sprintf(`{"connectionName":"default","remotePath":"/srv/report-%d"}`, i)
			}
			body := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, i, tool, args)
			req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			w := httptest.NewRecorder()
			<-start
			handler.ServeHTTP(w, req)
			if w.Code != 200 || !strings.Contains(w.Body.String(), core.ErrDisagree.Error()) {
				t.Errorf("unexpected response for call %d", i)
			}
		}()
	}
	close(start)
	wg.Wait()
	h := healthSnapshot(t, tools, 200)
	if calls.Load() != 0 || h.Disagreements != 200 || h.Failures["decide.disagreement"] != 100 || h.Failures["file.disagreement"] != 100 {
		t.Fatal(h, calls.Load())
	}
}

func TestCoreLateThenRecovery(t *testing.T) {
	d := fixtureDecider(t, "cancel", false, 2000)
	tools, calls, args := loopbackTools(t, d)
	if err := os.WriteFile(os.Getenv("SSHGW_CORE_PATH"), []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	out, bad := callTool(t, tools, "read_file", `{"connectionName":"default","remotePath":"/first"}`)
	if bad || out["error"] != core.ErrTimeout.Error() || calls.Load() != 0 {
		t.Fatal(out)
	}
	if !waitCore(d, "ready") || d.Health().Restarts != 1 || d.Health().Failures["file.timeout"] != 1 {
		t.Fatal(d.Health())
	}
	out, bad = callTool(t, tools, "read_file", args)
	if bad || out["content"] != "fixture-data" || calls.Load() != 2 {
		t.Fatal(out, calls.Load())
	}
}

func TestCoreFailureJournal(t *testing.T) {
	var logs bytes.Buffer
	old := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(old)

	d := fixtureDecider(t, "different", true, noHurry)
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default","writable":true,"writeUnits":[],"writeDenyTokens":[],"writeRoots":["/srv/app/files"]}]`))
	if err != nil {
		t.Fatal(err)
	}
	transport := &fakeTransport{}
	var events []DecisionEvent
	tools, err := NewToolsWithDecider(reg, transport, config.Defaults(), false, func(e DecisionEvent) {
		events = append(events, e)
	}, d)
	if err != nil {
		t.Fatal(err)
	}
	p := &Publisher{queue: make(chan brokerEvent, 1)}
	tools.SetWritePublisher(p)
	out, bad := callTool(t, tools, "execute-command", `{"cmdString":"ls /srv/report"}`)
	if bad || out["error"] != core.ErrDisagree.Error() || len(transport.calls) != 0 {
		t.Fatal(out)
	}
	if len(events) != 1 || events[0].Verdict != "deny" || events[0].Reason != core.ErrDisagree.Error() || strings.Contains(events[0].Command, "report") {
		t.Fatal("unexpected decision event")
	}
	digest := events[0].QuestionSHA256
	if len(digest) != 64 || events[0].data()["question_sha256"] != digest || !strings.Contains(logs.String(), "question_sha256="+digest) || strings.Contains(logs.String(), "report") {
		t.Fatal("disagreement digest missing or private input logged")
	}
	if len(p.queue) != 0 || events[0].data()["question"] != "core-comparison" {
		t.Fatal("read disagreement labeled as a write or missing comparison")
	}
}

func TestDefaultBurst(t *testing.T) {
	for _, n := range []int{200, 1000} {
		t.Run(strconv.Itoa(n), func(t *testing.T) {
			configure(t, "all", false, 1000)
			if err := os.Unsetenv("SSHGW_CORE_TIMEOUT_MS"); err != nil {
				t.Fatal(err)
			}
			d, err := core.FromEnvironment()
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			var refused atomic.Int64
			var wg sync.WaitGroup
			start := make(chan struct{})
			for range n {
				wg.Add(1)
				go func() {
					defer wg.Done()
					<-start
					a, err := askFile(t.Context(), d, "/srv")
					if err != nil || a.Decision != v.Allow {
						refused.Add(1)
					}
				}()
			}
			close(start)
			wg.Wait()
			h := d.Health()
			t.Logf("%d calls, %d refused, %d restarts", n, refused.Load(), h.Restarts)
			if refused.Load() != 0 || h.Restarts != 0 || len(h.Failures) != 0 {
				t.Fatal(h)
			}
		})
	}
}

func TestCoreGroupExit(t *testing.T) {
	for _, mode := range []string{"leave-start", "leave-idle", "leave-question", "leave-answer"} {
		t.Run(mode, func(t *testing.T) {
			configure(t, mode, false, 250)
			start := time.Now()
			d, err := core.FromEnvironment()
			if mode == "leave-start" {
				if err == nil {
					d.Close()
					t.Fatal("accepted a late hello")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				if mode != "leave-idle" {
					_, err := askFile(t.Context(), d, "/srv")
					if err == nil {
						d.Close()
						t.Fatal("accepted a late reply")
					}
				}
				d.Close()
				if d.Health().Running {
					t.Fatal("child still running")
				}
			}
			if time.Since(start) > 2*time.Second {
				t.Fatal("waited for child to exit on its own")
			}
		})
	}
}

func TestHungCoreBurst(t *testing.T) {
	d := fixtureDecider(t, "silent", false, 2000)
	start := time.Now()
	var wg sync.WaitGroup
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := askFile(t.Context(), d, "/srv"); err == nil {
				t.Error("missing refusal")
			}
		}()
	}
	wg.Wait()
	if time.Since(start) > 20*time.Second {
		t.Fatal("exceeded queue and service budgets")
	}
}

func TestFileDisagreementEvents(t *testing.T) {
	for _, tool := range []string{"read_file", "upload"} {
		t.Run(tool, func(t *testing.T) {
			var logs bytes.Buffer
			old := log.Writer()
			log.SetOutput(&logs)
			defer log.SetOutput(old)
			tools, _, _ := uploadFixture(t, nil)
			mode, args := "different", `{"connectionName":"fixture","remotePath":"/tmp/example"}`
			if tool == "upload" {
				mode, args = "different-upload", uploadArgs(nil)
			}
			tools.decider = fixtureDecider(t, mode, true, noHurry)
			var events []DecisionEvent
			tools.emit = func(e DecisionEvent) { events = append(events, e) }
			out, bad := callTool(t, tools, tool, args)
			if bad || out["ok"] != false || len(events) != 1 {
				t.Fatal("expected one disagreement event", len(events))
			}
			data := events[0].data()
			digest, _ := data["question_sha256"].(string)
			if data["question"] != "core-comparison" || data["tool"] != "sshgw."+tool || data["verdict"] != "deny" || len(digest) != 64 || !strings.Contains(logs.String(), "question_sha256="+digest) || strings.Contains(logs.String()+fmt.Sprint(data), dest) {
				t.Fatal("disagreement not safely identified")
			}
		})
	}
}

func TestParentDisagreementAudit(t *testing.T) {
	p := &Publisher{queue: make(chan brokerEvent, 16)}
	f := &fakeTransport{}
	tools := writeTools(t, f, p)
	tools.decider = fixtureDecider(t, "different-parent", true, noHurry)

	var events []DecisionEvent
	tools.emit = func(e DecisionEvent) { events = append(events, e) }
	c := &auditConnection{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.run(t.Context(), func(context.Context) (eventConnection, error) { return c, nil })
	}()
	out, bad := callTool(t, tools, "execute-command", `{"cmdString":"echo x | tee /srv/app/files/report"}`)
	p.StopAccepting()
	<-done
	if bad || out["error"] != core.ErrDisagree.Error() || len(f.calls) != 0 || len(events) != 1 || len(c.payloads) != 1 {
		t.Fatal("expected one denial before write intent", len(f.calls), len(events), len(c.payloads))
	}
	digest, _ := events[0].data()["question_sha256"].(string)
	if len(digest) != 64 || !strings.Contains(c.payloads[0], digest) || strings.Contains(strings.Join(c.payloads, "")+events[0].Command, "report") {
		t.Fatal("parent disagreement missing digest or exposing command")
	}
}

func TestCoreOtherOperations(t *testing.T) {
	for _, compare := range []bool{false, true} {
		d := fixtureDecider(t, "bad-table", compare, noHurry)
		reg, err := testSite(t).ParseJSON([]byte(`[{"name":"demo"}]`))
		if err != nil {
			t.Fatal(err)
		}
		tools, err := NewToolsWithDecider(reg, &fakeTransport{}, config.Defaults(), false, nil, d)
		if tools != nil || err == nil || !strings.Contains(err.Error(), "table") {
			t.Fatal(err)
		}
	}
}

func TestChosenCoreThroughTool(t *testing.T) {
	for _, compare := range []bool{false, true} {
		d := fixtureDecider(t, "different", compare, noHurry)
		tools, calls, _ := loopbackTools(t, d)
		out, bad := callTool(t, tools, "execute-command", listArgs)
		want := "The server refuses this text. (stage 0, word 0)"
		if compare {
			want = core.ErrDisagree.Error()
		}
		if bad || out["error"] != want || calls.Load() != 0 {
			t.Fatal(compare, out)
		}
	}
}

func TestCoreLimitAccounting(t *testing.T) {
	for _, compare := range []bool{false, true} {
		d := fixtureDecider(t, "normal", compare, noHurry)
		tools, calls, _ := loopbackTools(t, d)
		before := d.Health().Agreements
		cmd := "ls" + strings.Repeat(" | cat", 70)
		out, bad := callTool(t, tools, "execute-command", `{"cmd":`+quote(cmd)+`}`)
		if bad || out["error"] != "The command has too many words or stages. (stage 65535, word 65535)" || calls.Load() != 0 {
			t.Fatal(out)
		}
		h := d.Health()
		if compare {
			before++
		}
		if h.Agreements != before || h.Disagreements != 0 || len(h.Failures) != 0 || h.Restarts != 0 {
			t.Fatal(h)
		}
	}
}

func TestExternalRefusalRecords(t *testing.T) {
	for _, compare := range []bool{false, true} {
		d := fixtureDecider(t, "other-table", compare, noHurry)
		pub := &Publisher{queue: make(chan brokerEvent, 4)}
		f := &fakeTransport{}
		tools := writeTools(t, f, pub)
		tools.decider = d
		tools.emit = pub.Emit
		journal := captureJournal(t, func() { callTool(t, tools, "execute-command", listArgs) })
		if len(pub.queue) != 1 || len(f.calls) != 0 || journal != "" {
			t.Fatal("missing external refusal records")
		}
		event := (<-pub.queue).(DecisionEvent)
		if event.Core != d.Name() || event.data()["code"] != "GATEWAY_REFUSED" || event.data()["question"] == "core-comparison" {
			t.Fatal(event)
		}
	}
}
