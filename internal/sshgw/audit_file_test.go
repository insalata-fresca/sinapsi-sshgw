//go:build unix

package sshgw

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshtest"
)

func TestAuditFileSafety(t *testing.T) {
	dir := t.TempDir()
	private := filepath.Join(dir, "private")
	if err := os.WriteFile(private, nil, 0600); err != nil {
		t.Fatal(err)
	}
	bad := []string{"", "/", "relative", dir, dir + "/../audit", dir + "//audit", dir + "/a\x00b", dir + "/bad\nline", dir + "/bad\u0085", dir + "/missing/log", private + "/log"}
	for _, mode := range []os.FileMode{0644, 0640, 0604, 0400} {
		path := filepath.Join(dir, fmt.Sprintf("mode-%o", mode))
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, mode); err != nil {
			t.Fatal(err)
		}
		bad = append(bad, path)
	}
	if err := os.Symlink(private, dir+"/link"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, dir+"/parent"); err != nil {
		t.Fatal(err)
	}
	if err := unix.Mkfifo(dir+"/fifo", 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir+"/readonly", 0555); err != nil {
		t.Fatal(err)
	}
	bad = append(bad, dir+"/link", dir+"/parent/log", dir+"/fifo", dir+"/readonly/log")
	for _, path := range bad {
		if err := checkAuditFile(path); err == nil || len(path) > 1 && strings.Contains(err.Error(), path) {
			t.Errorf("unsafe path %q: %v", path, err)
		}
		if file, err := openAuditFile(path); err == nil {
			file.Close()
			t.Errorf("opened %q", path)
		}
	}
	if err := os.WriteFile(private, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if file, err := openAuditFile(private); err == nil {
		file.Close()
		t.Fatal("would concatenate records across a torn write")
	}
}

func filePublisher(t *testing.T, path string) *Publisher {
	t.Helper()
	t.Setenv("SSHGW_AUTHZ_NATS_SEED_PATH", "")
	t.Setenv("SSHGW_AUTHZ_NATS_NKEY", "")
	t.Setenv("SSHGW_AUDIT_FILE", path)
	p, err := PublisherFromEnvironment()
	if err != nil || p == nil || p.local == nil {
		t.Fatal("file publisher", err)
	}
	return p
}

func runFilePublisher(t *testing.T, p *Publisher) func() {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); p.Run(context.Background()) }()
	stop := func() {
		p.StopAccepting()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("file worker did not stop")
		}
	}
	t.Cleanup(stop)
	return stop
}

func fileRecords(t *testing.T, path string, count int) []object {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("file mode", info, err)
	}
	b, err := os.ReadFile(path)
	if err != nil || !bytes.HasSuffix(b, []byte("\n")) {
		t.Fatal("missing final newline", err)
	}
	lines := bytes.Split(b[:len(b)-1], []byte("\n"))
	if len(lines) != count {
		t.Fatalf("got %d records, want %d", len(lines), count)
	}
	out := make([]object, count)
	for i, line := range lines {
		if err := json.Unmarshal(line, &out[i]); err != nil || out[i]["data"] != nil || out[i]["id"] == nil {
			t.Fatalf("bad write record %d: %v", i, err)
		}
	}
	return out
}

func TestFileConcurrentRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit")
	const workers = 24
	for round := 0; round < 2; round++ {
		p := filePublisher(t, path)
		stop := runFilePublisher(t, p)
		var wg sync.WaitGroup
		for i := 0; i < workers; i++ {
			id := fmt.Sprintf("%d-%d", round, i)
			wg.Add(1)
			go func() {
				defer wg.Done()
				p.Emit(DecisionEvent{})
				p.enqueue(uploadEvent{success: true})
				e := writeEvent{time.Now(), "demo", object{"id": id, "command": "line\nbreak"}}
				if !p.beginWrite(t.Context(), e) {
					t.Error("intent", id)
					return
				}
				e.data["phase"] = "completion"
				if !p.finishWrite(e, true, "") {
					t.Error("completion", id)
				}
			}()
		}
		wg.Wait()
		stop()
		if p.reserved != 0 || p.local.file != nil {
			t.Fatal("worker did not release its resources")
		}
	}
	seen := make(map[any]string)
	for _, r := range fileRecords(t, path, 4*workers) {
		id := r["id"]
		if r["command"] != "line\nbreak" || !(seen[id] == "" && r["phase"] == "intent" || seen[id] == "intent" && r["phase"] == "completion") {
			t.Fatal(r)
		}
		seen[id] = r["phase"].(string)
	}
	if len(seen) != workers*2 {
		t.Fatal(len(seen))
	}
}

type faultFile struct {
	*os.File
	writes, syncs       int
	failWrite, failSync int
	onFirstSync         func()
}

func (f *faultFile) Write(line []byte) (int, error) {
	f.writes++
	if f.writes == f.failWrite {
		return 0, unix.ENOSPC
	}
	return f.File.Write(line)
}

func (f *faultFile) Sync() error {
	f.syncs++
	if f.syncs == 1 && f.onFirstSync != nil {
		f.onFirstSync()
	}
	if f.syncs == f.failSync {
		return unix.EIO
	}
	return f.File.Sync()
}

func injectFileFault(t *testing.T, p *Publisher, write, sync int) *faultFile {
	t.Helper()
	file, err := openAuditFile(p.local.path)
	if err != nil {
		t.Fatal(err)
	}
	f := &faultFile{File: file, failWrite: write, failSync: sync}
	p.local.file = f
	return f
}

func TestFileWriteLoopback(t *testing.T) {
	for _, tc := range []struct {
		name        string
		write, sync int
	}{
		{"stored", 0, 0}, {"open", 0, 0}, {"intent write", 1, 0}, {"intent sync", 0, 1}, {"completion write", 2, 0}, {"completion sync", 0, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			defer log.SetOutput(log.Writer())
			log.SetOutput(&logs)
			var connections *atomic.Int32
			f := newOrderFixture(t, 0, false, func(e *registry.ServerEntry) { connections = countConnections(t, e) })
			// Exercise the real SSH parent lookup as well as dispatch.
			f.tools.ssh = f.tools.ssh.(orderTransport).Client
			f.serve = func(_ *ssh.ServerConn, ch ssh.Channel, req *ssh.Request) {
				var msg struct{ Command string }
				if err := ssh.Unmarshal(req.Payload, &msg); err != nil {
					t.Error(err)
					return
				}
				_ = req.Reply(true, nil)
				if strings.Contains(msg.Command, "realpath") {
					_, _ = ch.Write([]byte("/srv/demo\n"))
				} else if msg.Command != orderCommand {
					t.Error("unexpected command", msg.Command)
				}
				exitStatus(ch, 0)
			}
			path := filepath.Join(t.TempDir(), "audit")
			p := filePublisher(t, path)
			if tc.name == "open" {
				if err := os.Symlink(path+".absent", path); err != nil {
					t.Fatal(err)
				}
			} else if tc.write+tc.sync != 0 {
				injectFileFault(t, p, tc.write, tc.sync)
			}
			f.tools.SetWritePublisher(p)
			stop := runFilePublisher(t, p)
			out, err := f.run(t.Context())
			stop()
			if err != nil {
				t.Fatal(err)
			}
			if tc.name == "open" || tc.write == 1 || tc.sync == 1 {
				r, ok := out.(toolFailure)
				if !ok || r.Error != "write audit unavailable" || r.Outcome != outcomeNotStarted || r.ApprovalState != approvalUnspent || connections.Load() != 0 || f.used.Load() {
					t.Fatal(out, connections.Load(), f.used.Load())
				}
				return
			}
			unconfirmed := tc.write == 2 || tc.sync == 2
			r, ok := out.(execOutput)
			if !ok || !r.OK || r.CompletionAuditUnconfirmed != unconfirmed || !f.used.Load() || connections.Load() != 2 || strings.Contains(logs.String(), "WRITE_AUDIT_BACKFILL_REQUIRED") != unconfirmed {
				t.Fatal(out, logs.String())
			}
			if !unconfirmed {
				pair := fileRecords(t, path, 2)
				if pair[0]["phase"] != "intent" || pair[1]["phase"] != "completion" || pair[0]["id"] != pair[1]["id"] || pair[0]["command"] != orderCommand || pair[1]["outcome"] != outcomeExited {
					t.Fatal(pair)
				}
			}
		})
	}
}

func TestFileUploadLoopback(t *testing.T) {
	sshtest.NeedTarget(t, true)
	for _, failSync := range []int{0, 1, 2} {
		t.Run(fmt.Sprintf("fail-sync-%d", failSync), func(t *testing.T) {
			var logs bytes.Buffer
			defer log.SetOutput(log.Writer())
			log.SetOutput(&logs)
			file := filepath.Join(t.TempDir(), "note")
			path := filepath.Join(t.TempDir(), "audit")
			p := filePublisher(t, path)
			if failSync != 0 {
				injectFileFault(t, p, 0, failSync)
			}
			serve := runScript(func(_ *ssh.ServerConn, ch ssh.Channel, ok bool) {
				if ok {
					exitStatus(ch, 0)
				} else {
					exitStatus(ch, 1)
				}
			})
			entry := sshtest.Loopback(t, registry.ServerEntry{}, 1, nil, func(conn *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				if req := <-reqs; req != nil {
					serve(conn, ch, req)
				}
			})
			connections := countConnections(t, &entry)
			raw, err := json.Marshal([]object{{"name": "fixture", "username": "fixture", "host": entry.Host, "port": entry.Port, "privateKey": entry.PrivateKey, "hostKeyFingerprint": entry.HostKeyFingerprints, "writeRoots": []string{filepath.Dir(file)}, "uploadPaths": []string{file}, "uploadEventTarget": "demo"}})
			if err != nil {
				t.Fatal(err)
			}
			reg, err := testSite(t).ParseJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			client, err := sshclient.New(config.Defaults())
			if err != nil {
				t.Fatal(err)
			}
			tools, err := testGateway(t, reg, client, config.Defaults(), false, p.Emit)
			if err != nil {
				t.Fatal(err)
			}
			tools.SetWritePublisher(p)
			h, err := tools.EnableUploads(config.UploadOptions{Limit: 1 << 20, TTL: 60, Peer: netip.MustParseAddr("192.0.2.1")}, p)
			if err != nil {
				t.Fatal(err)
			}
			stop := runFilePublisher(t, p)
			token := issue(t, tools, object{"remotePath": file})
			code, out := putJSON(t, h, token, sample)
			stop()
			p.enqueue(uploadEvent{success: true})
			if strings.Contains(logs.String(), "NOT_EMITTED_BACKFILL_REQUIRED") {
				t.Fatal(logs.String())
			}
			got, err := os.ReadFile(file)
			if failSync == 1 {
				if code != 503 || out["outcome"] != outcomeNotStarted || connections.Load() != 0 || !os.IsNotExist(err) {
					t.Fatal(code, out, connections.Load(), err)
				}
				return
			}
			if code != 200 || out["outcome"] != outcomeCommitted || connections.Load() != 1 || err != nil || string(got) != sample ||
				(out["completion_audit_unconfirmed"] == true) != (failSync == 2) || strings.Contains(logs.String(), "WRITE_AUDIT_BACKFILL_REQUIRED") != (failSync == 2) {
				t.Fatal(code, out, logs.String())
			}
			pair := fileRecords(t, path, 2)
			if pair[0]["phase"] != "intent" || pair[1]["phase"] != "completion" || pair[0]["id"] != out["id"] || pair[1]["id"] != out["id"] || pair[0]["path"] != file || pair[1]["outcome"] != outcomeCommitted || pair[0]["tool"] != "sshgw.upload" {
				t.Fatal(pair)
			}
		})
	}
}

func TestFileParentRefusal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit")
	p := filePublisher(t, path)
	injectFileFault(t, p, 0, 2)
	f := &fakeTransport{realPath: "/etc"}
	tools := writeTools(t, f, p)
	stop := runFilePublisher(t, p)
	out, _ := callTool(t, tools, "execute-command", `{"cmd":"touch /srv/app/files/note"}`)
	stop()
	if len(f.calls) > 0 || out["completion_audit_unconfirmed"] != true || !strings.Contains(fmt.Sprint(out["error"]), "parent") {
		t.Fatal(out)
	}
	end := fileRecords(t, path, 2)[1]
	if end["phase"] != "completion" || end["outcome"] != outcomeNotStarted || end["decision"] != "deny" {
		t.Fatal(end)
	}
}

func TestFileReplacement(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit")
	p := filePublisher(t, path)
	stop := runFilePublisher(t, p)
	e := writeEvent{time.Now(), "demo", object{"id": "example"}}
	if !p.beginWrite(t.Context(), e) {
		t.Fatal("intent")
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	e.data["phase"] = "completion"
	if p.finishWrite(e, true, "") || p.beginWrite(t.Context(), e) {
		t.Fatal("acknowledged a replaced audit file")
	}
	stop()
	fileRecords(t, path+".old", 1)
}

// Hold the intent in Sync until the canceled upload has queued its refusal.
// The intent may still reach disk, but it must never be left unexplained.
func TestFileCanceledIntent(t *testing.T) {
	for _, failSync := range []int{0, 1} {
		t.Run(fmt.Sprintf("fail-sync-%d", failSync), func(t *testing.T) {
			var logs bytes.Buffer
			defer log.SetOutput(log.Writer())
			log.SetOutput(&logs)
			path := filepath.Join(t.TempDir(), "audit")
			p := filePublisher(t, path)
			file := injectFileFault(t, p, 0, failSync)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			returned := make(chan struct{})
			file.onFirstSync = func() {
				cancel()
				select {
				case <-returned:
				case <-time.After(5 * time.Second):
					t.Error("cancellation did not release the upload")
				}
			}
			stop := runFilePublisher(t, p)
			transport := &fakeTransport{}
			tools := &Tools{uploads: &uploads{publisher: p}, ssh: transport}
			event := writeEvent{time.Now(), "demo", object{"id": "canceled"}}
			result, _, err := tools.storeAndUpload(ctx, target{}, sshclient.Upload{}, nil, event)
			close(returned)
			stop()
			if err != errUploadAudit || result.Phase != sshclient.UploadNotStarted || len(transport.calls) != 0 {
				t.Fatalf("upload started after cancellation: %+v, %v", result, err)
			}
			backfill := strings.Contains(logs.String(), "WRITE_AUDIT_BACKFILL_REQUIRED target=demo")
			if backfill != (failSync == 1) {
				t.Fatal("unexpected backfill status", logs.String())
			}
			if failSync == 0 {
				records := fileRecords(t, path, 2)
				intent, end := records[0], records[1]
				if intent["phase"] != "intent" || intent["decision"] != "allow" || end["id"] != intent["id"] ||
					end["decision"] != "deny" || end["outcome"] != outcomeNotStarted || end["reason"] != errUploadAudit.Error() {
					t.Fatal(records)
				}
			}
		})
	}
}

func TestFileAdmissionRefusal(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit")
	p := filePublisher(t, path)
	transport := &fakeTransport{}
	tools := writeTools(t, transport, p)
	stop := runFilePublisher(t, p)
	command := "touch /srv/app/files/note"
	args := arguments{text: map[string]*string{"cmd": &command}}
	_, err := tools.execute(t.Context(), args, "", "192.0.2.1", func() error { return context.Canceled })
	stop()
	if err != context.Canceled || len(transport.calls) != 0 {
		t.Fatal("unexpected dispatch", err, transport.calls)
	}
	refusal := fileRecords(t, path, 1)[0]
	if refusal["decision"] != "deny" || refusal["reason"] != "command admission failed" || refusal["phase"] != nil || refusal["command"] != command {
		t.Fatal(refusal)
	}
}

func TestFileRefusalAfterFailure(t *testing.T) {
	var logs bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logs)
	path := filepath.Join(t.TempDir(), "audit")
	p := filePublisher(t, path)
	// Simulate a torn record appearing between validation and first open.
	if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	stop := runFilePublisher(t, p)
	event := writeEvent{time.Now(), "demo", object{"id": "refused"}}
	if p.beginWrite(t.Context(), event) {
		t.Fatal("accepted an incomplete log")
	}
	stop()
	p.finishWrite(event, false, "write audit unavailable")
	if !strings.Contains(logs.String(), "SSHGW_AUDIT_FILE: incomplete last record") || strings.Contains(logs.String(), path) ||
		!strings.Contains(logs.String(), "WRITE_AUDIT_BACKFILL_REQUIRED target=demo") {
		t.Fatal("expected a redacted open error and a refusal backfill marker", logs.String())
	}
}
