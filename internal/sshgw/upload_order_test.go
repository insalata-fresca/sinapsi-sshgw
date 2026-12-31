package sshgw

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshtest"
)

// countConnections forwards to the server and counts who connects. Without a
// connection no byte has left the gateway.
func countConnections(t *testing.T, entry *registry.ServerEntry) *atomic.Int32 {
	t.Helper()
	target := net.JoinHostPort(entry.Host, strconv.Itoa(entry.Port))
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	var count atomic.Int32
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			count.Add(1)
			server, err := net.Dial("tcp4", target)
			if err != nil {
				_ = client.Close()
				continue
			}
			go func() { _, _ = io.Copy(server, client); _ = server.Close() }()
			go func() { _, _ = io.Copy(client, server); _ = client.Close() }()
		}
	}()
	entry.Port = listener.Addr().(*net.TCPAddr).Port
	return &count
}

// runScript is the server: it runs the real upload script and then ends with
// the given status.
func runScript(after func(*ssh.ServerConn, ssh.Channel, bool)) func(*ssh.ServerConn, ssh.Channel, *ssh.Request) {
	return func(conn *ssh.ServerConn, ch ssh.Channel, req *ssh.Request) {
		var msg struct{ Command string }
		_ = ssh.Unmarshal(req.Payload, &msg)
		_ = req.Reply(true, nil)
		cmd := exec.Command("sh", "-c", msg.Command)
		cmd.Stdin, cmd.Stdout = ch, ch
		after(conn, ch, cmd.Run() == nil)
	}
}

func exitStatus(ch ssh.Channel, status uint32) {
	_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
}

func TestUploadOrderAndOutcome(t *testing.T) {
	sshtest.NeedTarget(t, true)
	honest := runScript(func(_ *ssh.ServerConn, ch ssh.Channel, ok bool) {
		if ok {
			exitStatus(ch, 0)
		} else {
			exitStatus(ch, 1)
		}
	})
	lateFailure := runScript(func(_ *ssh.ServerConn, ch ssh.Channel, _ bool) { exitStatus(ch, 1) })
	hangUp := runScript(func(conn *ssh.ServerConn, _ ssh.Channel, _ bool) { _ = conn.Close() })
	refuse := func(_ *ssh.ServerConn, _ ssh.Channel, req *ssh.Request) { _ = req.Reply(false, nil) }
	for _, tt := range []struct {
		name, announced, sent string
		serve                 func(*ssh.ServerConn, ssh.Channel, *ssh.Request)
		noAck, noCompletion   bool
		status                int
		outcome               string
		arrives               bool // the file is in place afterwards
	}{
		{name: "stored", announced: sample, sent: sample, serve: honest, status: 200, outcome: outcomeCommitted, arrives: true},
		{name: "stored empty", serve: honest, status: 200, outcome: outcomeCommitted, arrives: true},
		{name: "broker down", announced: sample, sent: sample, serve: honest, noAck: true, status: 503, outcome: outcomeNotStarted},
		{name: "broker down empty", serve: honest, noAck: true, status: 503, outcome: outcomeNotStarted},
		{name: "completion lost", announced: sample, sent: sample, serve: honest, noCompletion: true, status: 200, outcome: outcomeCommitted, arrives: true},
		{name: "exec refused", announced: sample, sent: sample, serve: refuse, status: 502, outcome: outcomeNotStarted},
		{name: "wrong content", announced: sample, sent: strings.Repeat("x", len(sample)), serve: honest, status: 400, outcome: outcomeNotCommitted},
		// The file arrived and the transfer looks failed. Nobody may read that as "not written".
		{name: "late failure", announced: sample, sent: sample, serve: lateFailure, status: 502, outcome: outcomeUnknown, arrives: true},
		{name: "late failure empty", serve: lateFailure, status: 502, outcome: outcomeUnknown, arrives: true},
		{name: "connection lost", announced: sample, sent: sample, serve: hangUp, status: 502, outcome: outcomeUnknown, arrives: true},
		{name: "connection lost empty", serve: hangUp, noCompletion: true, status: 502, outcome: outcomeUnknown, arrives: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			file := filepath.Join(t.TempDir(), "note")
			entry := sshtest.Loopback(t, registry.ServerEntry{}, 1, nil, func(conn *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				if req := <-reqs; req != nil {
					tt.serve(conn, ch, req)
				}
			})
			connections := countConnections(t, &entry)
			reg, err := testSite(t).ParseJSON(fmt.Appendf(nil, `[{"name":"fixture","username":"fixture","host":%q,"port":%d,"privateKey":%q,"hostKeyFingerprint":[%q],"writeRoots":[%q],"uploadPaths":[%q],"uploadEventTarget":"999"}]`,
				entry.Host, entry.Port, entry.PrivateKey, entry.HostKeyFingerprints[0], filepath.Dir(file), file))
			if err != nil {
				t.Fatal(err)
			}
			client, err := sshclient.New(config.Defaults())
			if err != nil {
				t.Fatal(err)
			}
			tools, err := testGateway(t, reg, client, config.Defaults(), false, nil)
			if err != nil {
				t.Fatal(err)
			}
			h, err := tools.EnableUploads(config.UploadOptions{Limit: 1 << 20, TTL: 60, Peer: netip.MustParseAddr("192.0.2.1")}, &Publisher{queue: make(chan brokerEvent, 1)})
			if err != nil {
				t.Fatal(err)
			}
			audit := &uploadAudit{}
			audit.noAck.Store(tt.noAck)
			audit.noCompletion.Store(tt.noCompletion)
			audit.onIntent = func() {
				// Give a connection that did not wait time to show.
				time.Sleep(100 * time.Millisecond)
				if n := connections.Load(); n != 0 {
					t.Errorf("%d connections before the intent was stored", n)
				}
			}
			serveUploads(t, tools, audit)

			digest := fmt.Sprintf("%x", sha256.Sum256([]byte(tt.announced)))
			token := issue(t, tools, object{"remotePath": file, "size": len(tt.announced), "sha256": digest})
			code, out := putJSON(t, h, token, tt.sent)
			if code != tt.status || out["outcome"] != tt.outcome || out["ok"] != (code == http.StatusOK) || (out["error"] == nil) != (code == http.StatusOK) {
				t.Errorf("%d %v", code, out)
			}
			if unconfirmed := out["completion_audit_unconfirmed"] == true; unconfirmed != tt.noCompletion {
				t.Error(out)
			}
			if got, err := os.ReadFile(file); (err == nil) != tt.arrives || string(got) != map[bool]string{true: tt.announced}[tt.arrives] {
				t.Errorf("file %q, %v", got, err)
			}
			wantConnections := int32(1)
			if tt.noAck {
				wantConnections = 0
			}
			if n := connections.Load(); n != wantConnections {
				t.Errorf("%d connections", n)
			}
			if e := <-audit.configured; e.success != (code == http.StatusOK) || e.id != out["id"] || e.details["outcome"] != tt.outcome {
				t.Errorf("%+v", e)
			}
			records := audit.seen()
			if len(records) != 2 {
				t.Fatal(records)
			}
			intent, end := records[0], records[1]
			if intent["phase"] != "intent" || intent["outcome"] != nil || intent["id"] != out["id"] || intent["path"] != file || intent["size"] != len(tt.announced) || intent["sha256"] != digest || intent["target"] != "fixture" {
				t.Error(intent)
			}
			if end["id"] != out["id"] || end["outcome"] != tt.outcome || (end["phase"] == "completion") == tt.noAck || (end["reason"] == nil) != (code == http.StatusOK) {
				t.Error(end)
			}
		})
	}
}

// The subject of the write audit carries the server name.
func TestUploadNeedsAuditName(t *testing.T) {
	reg, err := testSite(t).ParseJSON([]byte(`[{"name":"demo.one","uploadEventTarget":"demo","uploadPaths":["/srv/demo/note"],"writeRoots":["/srv/demo"],"hostKeyFingerprint":"` + strings.Repeat("a", 64) + `"}]`))
	if err != nil {
		t.Fatal(err)
	}
	tools, err := testGateway(t, reg, &fakeTransport{}, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tools.EnableUploads(config.UploadOptions{Limit: 1, TTL: 60, Peer: netip.MustParseAddr("192.0.2.1")}, &Publisher{}); err == nil || !strings.Contains(err.Error(), "subject token") {
		t.Fatal(err)
	}
}
