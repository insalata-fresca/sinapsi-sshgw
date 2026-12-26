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
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshtest"
	"golang.org/x/crypto/ssh"
)

type approval struct {
	ticket v.Ticket
	used   atomic.Bool
}

func (a *approval) Tickets(_ string, _ v.Request) []v.Ticket {
	ticket := a.ticket
	ticket.Used = a.used.Load()
	return []v.Ticket{ticket}
}
func (a *approval) Use(ticket v.Ticket) error {
	if a.ticket != ticket || !a.used.CompareAndSwap(false, true) {
		return errors.New("unavailable")
	}
	return nil
}

func TestWriteLoopback(t *testing.T) {
	for _, scenario := range []string{"read", "deny", "approval", "mismatch", "unasked", "ticket", "folder", "directory target", "missing", "resolved elsewhere", "two checks"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "folder"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(dir, "folder"), filepath.Join(dir, "alias")); err != nil {
				t.Fatal(err)
			}
			command := "touch " + dir + "/note"
			folder := ""
			checks, runs := 1, 1
			switch scenario {
			case "read":
				folder = dir
				command = "echo 'a b' ; pwd && echo 'c'"
				checks = 0
			case "deny":
				command = "unlisted"
				checks, runs = 0, 0
			case "approval":
				command = "mkdir " + dir + "/new"
				checks, runs = 0, 0
			case "mismatch":
				command = "touch " + dir + "/other"
				checks, runs = 0, 0
			case "ticket":
				command = "touch " + dir + "/once"
			case "folder":
				command = "mkdir -p " + dir + "/folder"
			case "directory target":
				command = "touch " + dir + "/folder"
				runs = 0
			case "missing":
				command = "touch " + dir + "/missing/note"
				runs = 0
			case "resolved elsewhere":
				command = "touch " + dir + "/alias/note"
				runs = 0
			case "two checks":
				command += " " + dir + "/note"
				checks = 2
			}
			var checked, executed atomic.Int32
			var intent atomic.Bool
			a := &approval{}
			entry := sshtest.Loopback(t, registry.ServerEntry{}, 5, nil, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				req := <-reqs
				var msg struct{ Command string }
				if req == nil || req.Type != "exec" || ssh.Unmarshal(req.Payload, &msg) != nil {
					t.Error("expected exec")
					return
				}
				req.Reply(true, nil)
				var status uint32
				if strings.HasPrefix(msg.Command, "set -- ") {
					if intent.Load() {
						t.Error("intent before parent check")
					}
					checked.Add(1)
					// Only the transport's fixed folder probe runs in the test container.
					out, err := exec.Command("sh", "-c", msg.Command).Output()
					if err != nil {
						status = 1
					}
					_, _ = ch.Write(out)
				} else {
					executed.Add(1)
					if msg.Command != v.Run(folder, command) || scenario != "read" && !intent.Load() || scenario == "ticket" && !a.used.Load() {
						t.Error("wrong command or order")
					}
				}
				ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
			})
			grants := []registry.WriteRun{
				{Command: "touch", Effect: 2, Options: []string{}, Args: []string{dir + "/note"}},
				{Command: "touch", Effect: 2, Options: []string{}, Args: []string{dir + "/folder"}},
				{Command: "touch", Effect: 2, Options: []string{}, Args: []string{dir + "/*/note"}},
				{Command: "mkdir", Effect: 1, Options: []string{"-p"}, Args: []string{dir + "/folder"}},
			}
			if scenario == "approval" {
				grants = grants[:3]
			}
			raw, _ := json.Marshal([]object{{"name": "demo", "username": "fixture", "host": entry.Host, "port": entry.Port, "privateKey": entry.PrivateKey, "hostKeyFingerprint": entry.HostKeyFingerprints, "writable": true, "writeAllow": []string{"touch", "mkdir"}, "writeUnits": []string{}, "writeRoots": []string{dir}, "writeRuns": grants}})
			reg, err := testSite(t).ParseJSON(raw)
			if err != nil {
				t.Fatal(err)
			}
			client, err := sshclient.New(config.Defaults())
			if err != nil {
				t.Fatal(err)
			}
			var events []DecisionEvent
			tools, err := testGateway(t, reg, client, config.Defaults(), false, func(e DecisionEvent) { events = append(events, e) })
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "ticket" {
				a.ticket = v.Ticket{Kind: v.CommandTicket, Context: tools.targets["demo"].question(v.Decide, tools.rules.TableID).Context, Text: command, Expires: uint64(time.Now().Unix() + 60)}
				tools.approver = a
			}
			pub := &Publisher{queue: make(chan brokerEvent, 8)}
			tools.SetWritePublisher(pub)
			done := make(chan struct{})
			var records []object
			go func() {
				defer close(done)
				for e := range pub.queue {
					records = append(records, e.envelope("", ""))
					if x, ok := e.(writeIntent); ok {
						intent.Store(true)
						x.ready <- true
					}
				}
			}()
			args := fmt.Sprintf(`{"server":"demo","cmd":%q,"directory":%q}`, command, folder)
			out, bad := callTool(t, tools, "execute-command", args)
			if scenario == "ticket" {
				replay, _ := callTool(t, tools, "execute-command", args)
				if replay["requiresApproval"] != true {
					t.Error("ticket reused", replay)
				}
			}
			close(pub.queue)
			<-done
			if bad || out["ok"] != (runs == 1) || int(checked.Load()) != checks || int(executed.Load()) != runs {
				t.Fatal(out, checked.Load(), executed.Load())
			}
			if scenario == "approval" || scenario == "mismatch" {
				if out["requiresApproval"] != true || !strings.Contains(fmt.Sprint(out), approvalReason) || strings.Contains(fmt.Sprint(out), "runs") || len(records) != 0 || len(events) != 1 || events[0].Verdict != "requiresApproval" {
					t.Fatal(out, records, events)
				}
			}
			if runs == 0 && intent.Load() {
				t.Fatal("intent for refused write")
			}
			if runs == 1 && scenario != "read" {
				if len(records) != 2 || records[0]["phase"] != "intent" || records[1]["phase"] != "completion" {
					t.Fatal(records)
				}
				for _, record := range records {
					if scenario == "ticket" {
						if record["permission"] != "ticket" {
							t.Fatal(record)
						}
					} else {
						got, _ := json.Marshal(record["permission"])
						want, _ := json.Marshal(grants[record["detail"].(byte)])
						if record["code"] != "RUNS_UNASKED" || !bytes.Equal(got, want) {
							t.Fatal(record)
						}
					}
				}
			}
		})
	}
}

func TestReasons(t *testing.T) {
	for i := range 256 {
		if v.CodeName(byte(i)) != "" && reasons[i] == "" {
			t.Fatal(i)
		}
	}
}

func TestApprovalDiagnostics(t *testing.T) {
	f := &fakeTransport{}
	tools := writeTools(t, f, nil)
	var buf bytes.Buffer
	old := log.Writer()
	log.SetOutput(&buf)
	defer log.SetOutput(old)
	for _, tc := range []struct{ cmd, want string }{
		{"mkdir /srv/app/files/demo", "no such entry"},
		{"tee -a /srv/app/files/demo", "index=0 condition=3"},
		{"touch /srv/app/files/sub/demo", "index=1 condition=4"},
		{"unlisted", "core refusal"},
		{"apt-get clean", "gateway refusal"},
	} {
		buf.Reset()
		callTool(t, tools, "execute-command", `{"cmd":`+quote(tc.cmd)+`}`)
		if !strings.Contains(buf.String(), tc.want) || strings.Contains(buf.String(), "/demo") {
			t.Errorf("%s: %s", tc.want, buf.String())
		}
	}
}

func TestFileAndUploadRecheck(t *testing.T) {
	tools, h, f := uploadFixture(t, nil)
	var uploads, files atomic.Int32
	tools.decider = core.NewDecider(testEngine(func(_ context.Context, b []byte) ([]byte, error) {
		q, status := v.DecodeRequest(b)
		if status != v.OK {
			return nil, io.ErrUnexpectedEOF
		}
		switch q.Op {
		case v.File:
			files.Add(1)
		case v.Upload:
			if q.Content == "" || q.Context == "" {
				return nil, io.ErrUnexpectedEOF
			}
			if uploads.Add(1) == 2 {
				return nil, io.ErrUnexpectedEOF
			}
		}
		return v.Core(b), nil
	}))
	out, _ := callTool(t, tools, "read_file", `{"connectionName":"fixture","remotePath":"/srv/demo/report"}`)
	if out["ok"] != true || files.Load() != 2 {
		t.Fatal(out)
	}
	if code := put(h, issue(t, tools, nil), "/upload", sample); code != 403 || uploads.Load() != 2 || len(f.calls) != 2 {
		t.Fatal(code, uploads.Load(), f.calls)
	}
}

func TestUploadApprovalConsumedOnce(t *testing.T) {
	tools, h, f := uploadFixture(t, nil)
	s := tools.targets["fixture"]
	const target = "/tmp/note.txt"
	q := s.question(v.Upload, tools.rules.TableID)
	a := &approval{ticket: v.Ticket{
		Kind: v.UploadTicket, Context: q.Context, Text: target,
		Directory: fmt.Sprintf("%d:%x", len(sample), sha256.Sum256([]byte(sample))),
		Expires:   uint64(time.Now().Add(time.Minute).Unix()),
	}}
	tools.approver = a
	first := issue(t, tools, object{"remotePath": target})
	second := issue(t, tools, object{"remotePath": target})
	if a.used.Load() {
		t.Fatal("an approval is consumed at redemption")
	}
	if code := put(h, first, "/upload", sample); code != 200 || !a.used.Load() {
		t.Fatal(code)
	}
	audit := (<-tools.uploads.publisher.queue).(uploadEvent)
	if !audit.success || audit.details["permission"] != "ticket" {
		t.Fatal(audit)
	}
	if code := put(h, second, "/upload", sample); code != 403 || len(f.calls) != 1 {
		t.Fatal(code, f.calls)
	}
}

func TestUploadRequiresCheckedServer(t *testing.T) {
	tools, _, f := uploadFixture(t, nil)
	q := tools.targets["default"].question(v.Upload, tools.rules.TableID)
	a := &approval{ticket: v.Ticket{Kind: v.UploadTicket, Context: q.Context, Text: dest,
		Directory: fmt.Sprintf("%d:%x", len(sample), sha256.Sum256([]byte(sample))),
		Expires:   uint64(time.Now().Add(time.Minute).Unix())}}
	tools.approver = a
	out, _ := callTool(t, tools, "upload", uploadArgs(object{"server": "default"}))
	if out["ticket"] != nil || a.used.Load() || len(f.calls) > 0 {
		t.Fatal(out)
	}
	s := tools.targets["fixture"]
	s.entry.UploadEventTarget = ""
	tools.targets["fixture"] = s
	if _, err := tools.EnableUploads(tools.uploads.opts, tools.uploads.publisher); err == nil || !strings.Contains(err.Error(), "uploadEventTarget") {
		t.Fatal(err)
	}
}
