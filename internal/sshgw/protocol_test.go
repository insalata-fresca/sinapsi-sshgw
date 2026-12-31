package sshgw

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshtest"
	"golang.org/x/crypto/ssh"
)

func TestWriteLoopback(t *testing.T) {
	sshtest.NeedTarget(t, true)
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
			a := newContractApprover()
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
					if msg.Command != v.Run(folder, command) || scenario != "read" && !intent.Load() || scenario == "ticket" && a.used.Load() != 1 {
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
				if err := tools.EnableApprovals(a, testIdentity); err != nil {
					t.Fatal(err)
				}
			}
			pub := &Publisher{queue: make(chan brokerEvent, 8)}
			tools.SetWritePublisher(pub)
			done := make(chan struct{})
			var records []object
			go func() {
				defer close(done)
				for e := range pub.queue {
					records = append(records, e.envelope("", ""))
					switch x := e.(type) {
					case writeIntent:
						intent.Store(true)
						x.ready <- true
					case writeCompletion:
						x.ready <- true
					}
				}
			}()
			args := fmt.Sprintf(`{"server":"demo","cmd":%q,"directory":%q}`, command, folder)
			var out object
			var bad bool
			if scenario == "ticket" {
				named := approvedArgs(approve(t, tools, a, testCaller, "demo", command), 0, command)
				named["server"] = "demo"
				out = callApproved(t, tools, named)
				if replay := callApproved(t, tools, named); replay["code"] != "step_used" {
					t.Error("approval reused", replay)
				}
			} else {
				out, bad = callTool(t, tools, "execute-command", args)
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
		q, status := v.DecodeRequest4(b)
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
		return v.Core4(b), nil
	}))
	out, _ := callTool(t, tools, "read_file", `{"connectionName":"fixture","remotePath":"/srv/demo/report"}`)
	if out["ok"] != true || files.Load() != 2 {
		t.Fatal(out)
	}
	if code := put(h, issue(t, tools, nil), "/upload", sample); code != 403 || uploads.Load() != 2 || len(f.calls) != 2 {
		t.Fatal(code, uploads.Load(), f.calls)
	}
}

// uploadApprover counts how often it is asked for anything.
type uploadApprover struct{ asked atomic.Int32 }

func (a *uploadApprover) Open(context.Context, approver.Proposal) (approver.Opened, error) {
	a.asked.Add(1)
	return approver.Opened{}, nil
}

func (a *uploadApprover) Lookup(context.Context, string, int, string) (approver.Grant, error) {
	a.asked.Add(1)
	return approver.Grant{}, nil
}

func (a *uploadApprover) Use(context.Context, approver.Grant, string) (approver.Receipt, error) {
	a.asked.Add(1)
	return approver.Receipt{}, nil
}

func (a *uploadApprover) Finish(context.Context, approver.Receipt, approver.Outcome) error {
	a.asked.Add(1)
	return nil
}

// The core answers APPROVAL for a path that uploadPaths does not list. The
// gateway refuses it and asks no approver: the list is the ceiling.
func TestUnlistedUploadNeverOpensApproval(t *testing.T) {
	const unlisted = "/tmp/note.txt"
	for _, stage := range []string{"request", "redemption"} {
		for _, approved := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/approver %v", stage, approved), func(t *testing.T) {
				tools, h, f := uploadFixture(t, nil)
				var events []DecisionEvent
				tools.emit = func(e DecisionEvent) { events = append(events, e) }
				s := tools.targets["fixture"]
				token := ""
				if stage == "redemption" {
					// Listed when the transfer ticket is issued, not any more when it is used.
					s.server.Uploads = []string{unlisted}
					tools.targets["fixture"] = s
					token = issue(t, tools, object{"remotePath": unlisted})
					s.server.Uploads = []string{"/tmp/other"}
					tools.targets["fixture"] = s
				}
				q := s.question(v.Upload, tools.rules.TableID)
				q.Path, q.Content = unlisted, fmt.Sprintf("%d:%x", len(sample), sha256.Sum256([]byte(sample)))
				if r, err := tools.decider.Ask(t.Context(), q); err != nil || r.Decision != v.Approval {
					t.Fatal("the core does not ask for this path", r, err)
				}
				a := &uploadApprover{}
				if approved {
					tools.approver = a
				}
				if stage == "request" {
					out, _ := callTool(t, tools, "upload", uploadArgs(object{"remotePath": unlisted}))
					if out["ok"] != false || out["ticket"] != nil || out["requiresApproval"] != nil || !strings.Contains(fmt.Sprint(out["error"]), uploadReason) {
						t.Error(out)
					}
				} else if code, out := putJSON(t, h, token, sample); code != 403 || out["outcome"] != outcomeNotStarted || !strings.Contains(fmt.Sprint(out["error"]), uploadReason) {
					t.Error(code, out)
				}
				if len(events) != 1 || events[0].Verdict != "deny" || a.asked.Load() != 0 || len(f.calls) != 0 || len(auditOf(tools).seen()) != 0 {
					t.Error(events, a.asked.Load(), f.calls)
				}
			})
		}
	}
}

func TestUploadRequiresCheckedServer(t *testing.T) {
	tools, _, f := uploadFixture(t, nil)
	a := &uploadApprover{}
	tools.approver = a
	out, _ := callTool(t, tools, "upload", uploadArgs(object{"server": "default"}))
	if out["ticket"] != nil || a.asked.Load() != 0 || len(f.calls) > 0 {
		t.Fatal(out)
	}
	s := tools.targets["fixture"]
	s.entry.UploadEventTarget = ""
	tools.targets["fixture"] = s
	if _, err := tools.EnableUploads(tools.uploads.opts, tools.uploads.publisher); err == nil || !strings.Contains(err.Error(), "uploadEventTarget") {
		t.Fatal(err)
	}
}
