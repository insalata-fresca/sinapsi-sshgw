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
	"github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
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
	t.Setenv("SSHGW_CORE_COMPARE", strconv.FormatBool(compare))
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
	for _, mode := range []string{"echo-rules", "hello-late", "no-hello", "protocol", "rules", "empty", "unknown", "repeat", "bad-label", "hello-extra", "checksum", "missing"} {
		t.Run(mode, func(t *testing.T) {
			path := configure(t, mode, false, 250)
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
	if w.Code != status || json.Unmarshal(w.Body.Bytes(), &body) != nil || len(body.Cores) != 8 || !strings.Contains(body.Cores["words"], "external:fixture") {
		t.Fatal(w.Code, w.Body.String())
	}
	if body.External.Compare != strings.HasPrefix(body.Cores["words"], "go+") {
		t.Fatal(body)
	}
	return body.External
}

const listArgs = `{"cmdString":"ls"}`

func TestCoreThroughSSH(t *testing.T) {
	for _, mode := range []string{"no-rules", "all"} {
		for _, compare := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/%t", mode, compare), func(t *testing.T) {
				d := fixtureDecider(t, mode, compare, 1000)
				tools, calls, args := loopbackTools(t, d)
				if h := healthSnapshot(t, tools, 200); !h.Running || h.Compare != compare {
					t.Fatal(h)
				}
				if (tools.CoreNames()["commands"] == "go") != (mode == "no-rules") {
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
	for _, mode := range []string{"silent", "late", "closed", "zero", "oversize", "short", "truncated", "extra", "extra-frame", "bad-status", "status-body", "status", "malformed", "contradiction", "stderr", "dirty-exit", "hang-exit", "different", "lex-detail", "verdict", "bad-commands", "bad-names"} {
		for _, tool := range []string{"execute-command", "read_file"} {
			if (mode == "lex-detail" || mode == "verdict" || mode == "bad-commands") && tool == "read_file" || mode == "bad-names" && tool == "execute-command" {
				continue
			}
			t.Run(mode+"/"+tool, func(t *testing.T) {
				var logs bytes.Buffer
				old := log.Writer()
				log.SetOutput(&logs)
				defer log.SetOutput(old)
				// A spurious limit still disagrees with Go on these short inputs.
				compare := mode == "different" || mode == "status"
				d := fixtureDecider(t, mode, compare, 250)
				defer d.Close()
				tools, calls, args := loopbackTools(t, d)
				op := "paths"
				if tool == "execute-command" {
					args = listArgs
					op = "words"
				}
				switch mode {
				case "verdict":
					op = "verdict"
				case "bad-commands":
					op = "commands"
				case "bad-names":
					op = "names"
				}
				start := time.Now()
				out, bad := callTool(t, tools, tool, args)
				if bad || out["ok"] != false || calls.Load() != 0 || time.Since(start) > 750*time.Millisecond {
					t.Fatal(out, calls.Load())
				}
				want := core.ErrRefused.Error()
				if compare {
					want = core.ErrDisagree.Error()
				}
				if out["error"] != want {
					t.Fatal(out)
				}
				status := 503
				if compare {
					status = 200
				}
				h := healthSnapshot(t, tools, status)
				if len(h.Failures) != 1 || !strings.Contains(logs.String(), "op="+op+" kind=") || strings.Contains(logs.String(), "fixture-private") || strings.Contains(logs.String(), "/report") || strings.Contains(logs.String(), "cmdString") || strings.Contains(logs.String(), "ls") {
					t.Fatal(h, logs.String())
				}
				if compare && (h.Disagreements != 1 || h.Failures[op+".disagreement"] != 1) {
					t.Fatal(h)
				}
				if status == 503 {
					if h.Running || h.State != "backoff" {
						t.Fatal(h)
					}
					out, _ = callTool(t, tools, tool, args)
					if out["ok"] != false || calls.Load() != 0 || d.Health().Failures[firstOp(tool, mode)+".unavailable"] != 1 {
						t.Fatal(d.Health())
					}
				}
			})
		}
	}
}

func firstOp(tool, mode string) string {
	if mode == "bad-names" {
		return "names"
	}
	if tool == "read_file" {
		return "paths"
	}
	return "words"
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
			a := d.Path(t.Context(), file, core.Policy{}, nil)
			if a.Refusal != "" || a.Canonical != file {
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
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if d.Health().State == state {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

func TestCoreCancel(t *testing.T) {
	d := fixtureDecider(t, "cancel", false, 2000)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan core.PathAnswer, 1)
	go func() { done <- d.Path(ctx, "/first", core.Policy{}, nil) }()
	if !waitCore(d, "busy") {
		t.Fatal(d.Health())
	}
	// The first session is still waiting. A second one must finish
	// independently, without waiting for the cancellation.
	if a := d.Path(t.Context(), "/second", core.Policy{}, nil); a.Canonical != "/second" || a.Refusal != "" {
		t.Fatal(a)
	}
	cancel()
	if (<-done).Refusal == "" {
		t.Fatal(d.Health())
	}
	if h := d.Health(); h.Restarts != 0 || h.Failures["paths.cancelled"] != 1 {
		t.Fatal(h)
	}
}

func TestCoreOtherOperations(t *testing.T) {
	for _, op := range []string{"writes", "uploads", "parents"} {
		t.Run(op, func(t *testing.T) {
			d := fixtureDecider(t, "bad-"+op, false, 1000)
			ctx := t.Context()
			w := core.WritePolicy{Roots: []string{"/srv/demo"}}
			const file = "/srv/demo/report"
			switch op {
			case "writes":
				a := d.Command(ctx, "ls", "", core.Policy{})
				if a.Err != nil || d.Writes(ctx, "ls", "", a, core.Policy{}, w).Refusal == "" {
					t.Fatal("write")
				}
			case "uploads":
				if d.Upload(ctx, file, core.Policy{}, w).Allowed {
					t.Fatal("upload")
				}
			case "parents":
				if d.Parent(ctx, file, "/srv/demo", w).Allowed {
					t.Fatal("parent")
				}
			}
			if d.Health().Failures[op+".malformed"] != 1 {
				t.Fatal(d.Health())
			}
		})
	}
}

func TestCoreBlockedInput(t *testing.T) {
	d := fixtureDecider(t, "no-read", false, 200)
	q := core.Policy{}
	for range 50 {
		q.Allow = append(q.Allow, strings.Repeat("x", 4000))
	}
	start := time.Now()
	if d.Upload(t.Context(), "/srv/report", q, core.WritePolicy{}).Allowed || time.Since(start) > time.Second || d.Health().Failures["uploads.timeout"] != 1 {
		t.Fatal(d.Health())
	}
}

func TestCoreIdleExit(t *testing.T) {
	d := fixtureDecider(t, "idle-exit", false, 1000)
	if !waitCore(d, "backoff") || d.Health().Failures["hello.idle_exit"] != 1 || !waitCore(d, "ready") || d.Health().Restarts != 1 {
		t.Fatal(d.Health())
	}
}

func TestCoreCloseDuringCall(t *testing.T) {
	d := fixtureDecider(t, "silent", false, 5000)
	done := make(chan core.CommandAnswer, 1)
	go func() { done <- d.Command(t.Context(), "ls", "", core.Policy{}) }()
	if !waitCore(d, "busy") {
		t.Fatal(d.Health())
	}
	start := time.Now()
	d.Close()
	if a := <-done; a.Err != core.ErrRefused || time.Since(start) > time.Second {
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
				a := d.Path(t.Context(), "/report", core.Policy{}, nil)
				if a.Refusal == "" || !waitCore(d, "ready") || d.Health().Restarts != 1 || d.Health().Failures["paths.length"] != 1 {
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

func TestChosenCoreThroughTool(t *testing.T) {
	for _, mode := range []string{"unset", "true", "false"} {
		t.Run(mode, func(t *testing.T) {
			compare := mode != "false"
			configure(t, "different", compare, 1000)
			if mode == "unset" {
				if err := os.Unsetenv("SSHGW_CORE_COMPARE"); err != nil {
					t.Fatal(err)
				}
			}
			d, err := core.FromEnvironment()
			if err != nil {
				t.Fatal(err)
			}
			defer d.Close()
			tools, calls, args := loopbackTools(t, d)
			out, bad := callTool(t, tools, "read_file", args)
			want, mismatches := "remotePath must not contain wildcard characters", uint64(0)
			if compare {
				want, mismatches = core.ErrDisagree.Error(), 1
			}
			if bad || out["error"] != want || calls.Load() != 0 {
				t.Fatal(out)
			}
			if h := d.Health(); h.Compare != compare || h.Disagreements != mismatches || h.Failures["paths.disagreement"] != mismatches || len(h.Failures) != int(mismatches) {
				t.Fatal(h)
			}
		})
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
	if calls.Load() != 0 || h.Disagreements != 200 || h.Failures["words.disagreement"] != 100 || h.Failures["paths.disagreement"] != 100 {
		t.Fatal(h, calls.Load())
	}
}

func TestCoreLateThenRecovery(t *testing.T) {
	d := fixtureDecider(t, "cancel", false, 200)
	tools, calls, args := loopbackTools(t, d)
	if err := os.WriteFile(os.Getenv("SSHGW_CORE_PATH"), []byte("changed"), 0700); err != nil {
		t.Fatal(err)
	}
	out, bad := callTool(t, tools, "read_file", `{"connectionName":"default","remotePath":"/first"}`)
	if bad || out["error"] != core.ErrRefused.Error() || calls.Load() != 0 {
		t.Fatal(out)
	}
	if !waitCore(d, "ready") || d.Health().Restarts != 1 || d.Health().Failures["paths.timeout"] != 1 {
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
	question, _ := protocol.WordsRequest("ls /srv/report")
	digest := fmt.Sprintf("%x", sha256.Sum256(question))
	d := fixtureDecider(t, "different", true, 1000)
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
	if events[0].data()["question_sha256"] != digest || !strings.Contains(logs.String(), "question_sha256="+digest) || strings.Contains(logs.String(), "report") {
		t.Fatal("disagreement digest missing or private input logged")
	}
	select {
	case b := <-p.queue:
		event := b.(writeEvent)
		if event.data["question_sha256"] != digest || event.data["command"] != "[decision unavailable]" || event.data["cmd_sha256"] == nil || event.data["decision"] != "deny" {
			t.Fatal("unexpected audit")
		}
	default:
		t.Fatal("missing audit")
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
					a := d.Command(t.Context(), "ls /srv", "", core.Policy{})
					if a.Err != nil || a.Decision != core.Allow {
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
					a := d.Command(t.Context(), "ls /srv", "", core.Policy{})
					if !errors.Is(a.Err, core.ErrRefused) {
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
	d := fixtureDecider(t, "silent", false, 500)
	start := time.Now()
	var wg sync.WaitGroup
	for range 200 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if a := d.Command(t.Context(), "ls /srv", "", core.Policy{}); a.Err == nil {
				t.Error("missing refusal")
			}
		}()
	}
	wg.Wait()
	if time.Since(start) > 11*time.Second {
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
			tools.decider = fixtureDecider(t, mode, true, 1000)
			var events []DecisionEvent
			tools.emit = func(e DecisionEvent) { events = append(events, e) }
			out, bad := callTool(t, tools, tool, args)
			if bad || out["ok"] != false || len(events) != 1 {
				t.Fatal("expected one disagreement event", len(events))
			}
			data := events[0].data()
			digest, _ := data["question_sha256"].(string)
			if data["tool"] != "sshgw."+tool || data["verdict"] != "deny" || len(digest) != 64 || !strings.Contains(logs.String(), "question_sha256="+digest) || strings.Contains(logs.String()+fmt.Sprint(data), dest) {
				t.Fatal("disagreement not safely identified")
			}
		})
	}
}

func TestParentDisagreementAudit(t *testing.T) {
	p := &Publisher{queue: make(chan brokerEvent, 16)}
	f := &fakeTransport{}
	tools := writeTools(t, f, p)
	tools.decider = fixtureDecider(t, "different-parent", true, 1000)
	tools.authorize = tools.decider.Command
	var events []DecisionEvent
	tools.emit = func(e DecisionEvent) { events = append(events, e) }
	c := &auditConnection{}
	done := make(chan struct{})
	go func() { defer close(done); p.run(t.Context(), func() (eventConnection, error) { return c, nil }) }()
	out, bad := callTool(t, tools, "execute-command", `{"cmdString":"echo x >/srv/app/files/report"}`)
	p.StopAccepting()
	<-done
	if bad || out["error"] != core.ErrDisagree.Error() || len(f.calls) != 0 || len(events) != 1 || len(c.payloads) != 2 {
		t.Fatal("expected one denial after write intent", len(f.calls), len(events), len(c.payloads))
	}
	digest, _ := events[0].data()["question_sha256"].(string)
	if len(digest) != 64 || !strings.Contains(c.payloads[1], digest) || strings.Contains(strings.Join(c.payloads, "")+events[0].Command, "report") {
		t.Fatal("parent disagreement missing digest or exposing command")
	}
}

// Exercise the same decision, broker and journal paths as TestRefusalRecords.
func TestExternalRefusalRecords(t *testing.T) {
	const filter = `,"writeDenyTokens":["demo"]`
	const write = `,"writable":true,"writeUnits":[],"writeRoots":[]`
	for _, server := range []struct{ name, fields string }{
		{"read", ""}, {"shadow", ""}, {"filtered", filter}, {"empty", `,"writeDenyTokens":[]`},
		{"writable", write}, {"both", write + filter},
	} {
		reg, err := testSite(t).ParseJSON([]byte(`[{"name":"default"` + server.fields + `}]`))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			mode   string
			reason error
		}{
			{"busy", core.ErrBusy}, {"closed", core.ErrRefused}, {"different", core.ErrDisagree}, {"bad-writes", core.ErrRefused},
		} {
			if tc.mode == "bad-writes" && server.fields == "" {
				continue
			}
			t.Run(server.name+"/"+tc.mode, func(t *testing.T) {
				d := fixtureDecider(t, tc.mode, tc.mode == "different", 1000)
				p := &Publisher{queue: make(chan brokerEvent, 8)}
				f := &fakeTransport{}
				tools, err := NewToolsWithDecider(reg, f, config.Defaults(), server.name == "shadow", p.Emit, d)
				if err != nil {
					t.Fatal(err)
				}
				tools.SetWritePublisher(p)
				if tc.mode == "busy" {
					// TestQueueDeadline checks queue expiry independently of admission.
					tools.authorize = func(context.Context, string, string, core.Policy) core.CommandAnswer {
						return core.CommandAnswer{Err: core.ErrBusy}
					}
				}
				line := captureJournal(t, func() {
					out, bad := callTool(t, tools, "execute-command", `{"cmdString":"ls /srv/report"}`)
					if bad || out["error"] != tc.reason.Error() || len(f.calls) != 0 {
						t.Fatal("unexpected command outcome", out)
					}
				})
				p.StopAccepting()
				var records string
				for record := range p.queue {
					switch e := record.(type) {
					case DecisionEvent:
						records += "D"
						if e.Enforced == nil || !*e.Enforced || e.Verdict != "deny" || e.Reason != tc.reason.Error() || e.Command != "[decision unavailable]" {
							t.Fatal("wrong denial")
						}
					case writeEvent:
						records += "W"
						if e.data["decision"] != "deny" || e.data["reason"] != tc.reason.Error() || e.data["command"] != "[decision unavailable]" {
							t.Fatal("wrong write audit")
						}
					default:
						t.Fatal("unexpected event")
					}
				}
				want, journals := "D", 0
				if server.fields != "" {
					want, journals = "DW", 1
				}
				if records != want || strings.Count(line, "\n") != journals || strings.Contains(line, "report") {
					t.Fatalf("records %q, want %q and %d journal lines", records, want, journals)
				}
			})
		}
	}
}

func TestCoreLimitAccounting(t *testing.T) {
	for _, compare := range []bool{false, true} {
		t.Run(strconv.FormatBool(compare), func(t *testing.T) {
			d := fixtureDecider(t, "normal", compare, 1000)
			cmd := "ls" + strings.Repeat(" | cat", 70)
			a := d.Command(t.Context(), cmd, "", core.Policy{})
			if a.Err == nil || a.Reason != "command exceeds a limit (64 stages, 512 words)" {
				t.Fatal("missing limit refusal", a.Reason)
			}
			var want uint64
			if compare {
				want = 1
			}
			h := d.Health()
			if h.Agreements != want || h.Disagreements != 0 || len(h.Failures) != 0 || h.Restarts != 0 {
				t.Fatal("valid limit reply", h)
			}
		})
	}
}
