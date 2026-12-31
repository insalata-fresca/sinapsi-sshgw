//go:build integration && linux

package sshgw

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"golang.org/x/crypto/ssh"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

// The whole gateway against OpenSSH. Run it with
// internal/sshclient/integration.sh, which builds the server, its accounts and
// two folders that the server and this test share: liveRoot for the files and
// liveLog for what the server saw.
const (
	liveRoot    = "/srv/demo"
	liveLog     = "/log"
	liveOutput  = 4096
	liveRead    = 1024
	liveReadMax = 2048
)

// What reached the server, taken from the server itself: logins from the log of
// sshd and commands from the login shell of the accounts.
type liveArrivals struct {
	logins   int
	commands []liveCommand
}

type liveCommand struct{ user, text string }

func liveSeen(t *testing.T) (a liveArrivals) {
	t.Helper()
	log, err := os.ReadFile(liveLog + "/sshd.log")
	if err != nil {
		t.Fatal(err)
	}
	a.logins = strings.Count(string(log), "Accepted publickey for demo-")
	commands, err := os.ReadFile(liveLog + "/commands")
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(commands)) {
		user, encoded, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		text, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			t.Fatalf("command log: %v", err)
		}
		a.commands = append(a.commands, liveCommand{user, string(text)})
	}
	return a
}

// liveRecord takes the place of the audit stream. When the record of a write
// arrives, it looks at what the server has done so far.
type liveRecord struct {
	fakeEventConnection
	refuse   bool
	onIntent func()
}

func (r *liveRecord) discover(context.Context, string) (string, error) { return "fixture", nil }

func (r *liveRecord) publish(_ context.Context, stream, _ string, payload []byte) (*nats.PubAck, error) {
	var event struct{ Phase string }
	if err := json.Unmarshal(payload, &event); err != nil {
		return nil, err
	}
	if event.Phase == "intent" {
		if r.refuse {
			return nil, errors.New("record refused")
		}
		if r.onIntent != nil {
			r.onIntent()
		}
	}
	return &nats.PubAck{Stream: stream, Sequence: 1}, nil
}

type liveGateway struct {
	tools  *Tools
	upload http.Handler
	record *liveRecord
}

// call runs one tool and returns what arrived at the server because of it.
func (g liveGateway) call(t *testing.T, tool string, args object) (object, bool, liveArrivals) {
	t.Helper()
	data, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	before := liveSeen(t)
	out, failed := callTool(t, g.tools, tool, string(data))
	account, _ := args["connectionName"].(string)
	if account == "" {
		account, _ = args["server"].(string)
	}
	a := liveSince(t, before)
	liveOwn(t, a, account)
	return out, failed, a
}

func liveSince(t *testing.T, before liveArrivals) liveArrivals {
	t.Helper()
	after := liveSeen(t)
	return liveArrivals{after.logins - before.logins, after.commands[len(before.commands):]}
}

// Everything that arrives belongs to the account that was asked for, and is about
// the files of this test, also what the gateway asks by itself. An upload runs one
// fixed script, which gets the name of the file through its input.
func liveOwn(t *testing.T, a liveArrivals, account string) {
	t.Helper()
	for _, c := range a.commands {
		if c.user != account || !strings.Contains(c.text, liveRoot) && !strings.HasPrefix(c.text, "echo ") && !strings.HasPrefix(c.text, "cat ") && !strings.HasPrefix(c.text, "sh -eu -c '\numask 077\n") {
			t.Errorf("unexpected at the server: %q", c)
		}
	}
}

func liveNothing(t *testing.T, a liveArrivals) {
	t.Helper()
	if a.logins != 0 || len(a.commands) != 0 {
		t.Errorf("reached the server: %d logins, commands %q", a.logins, a.commands)
	}
}

// run expects one login and exactly the judged text in the shell of the account.
func (g liveGateway) run(t *testing.T, shell, command, directory string, extra object) (object, bool) {
	t.Helper()
	args := object{"connectionName": "demo-" + shell, "cmdString": command}
	if directory != "" {
		args["directory"] = directory
	}
	for k, val := range extra {
		args[k] = val
	}
	out, failed, a := g.call(t, "execute-command", args)
	want := liveCommand{"demo-" + shell, v.Run(directory, command)}
	if a.logins != 1 || len(a.commands) != 1 || a.commands[0] != want {
		t.Errorf("%q: %d logins, commands %q, result %v", command, a.logins, a.commands, out)
	}
	return out, failed
}

func liveFile(t *testing.T, name, content string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(name, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(name, mode); err != nil {
		t.Fatal(err)
	}
}

func liveContent(t *testing.T, name, want string) {
	t.Helper()
	got, err := os.ReadFile(name)
	if err != nil || string(got) != want {
		t.Errorf("%s = %q, %v; want %q", name, got, err, want)
	}
}

func liveAbsent(t *testing.T, name string) {
	t.Helper()
	if _, err := os.Lstat(name); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("%s exists or cannot be checked: %v", name, err)
	}
}

var liveBig = strings.Repeat("0123456789abcde\n", 1024)

// The files are root's. Folders that an account writes in are open to all, also
// the folder that no write may reach, so that a missing refusal would show.
func livePrepare(t *testing.T, shells []string) {
	t.Helper()
	entries, err := os.ReadDir(liveRoot)
	if err != nil || len(entries) != 0 {
		t.Fatalf("%s must be the empty folder that integration.sh shares: %v", liveRoot, err)
	}
	for _, dir := range []struct {
		name string
		mode os.FileMode
	}{
		{"it's here", 0o755}, {"secrets", 0o755}, {"files", 0o777}, {"files/up", 0o777},
		{"files/folder", 0o755}, {"elsewhere", 0o777},
	} {
		name := path.Join(liveRoot, dir.name)
		if err := os.Mkdir(name, dir.mode); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(name, dir.mode); err != nil {
			t.Fatal(err)
		}
	}
	for name, content := range map[string]string{
		"a.txt": "alpha\n", "b.txt": "bravo\n", "list.txt": "alpha\nbeta\ngamma\n",
		"it's here/note.txt": "quoted\n", "secrets/plain.txt": "invented\n",
		"big.txt": liveBig, "a\nb.txt": "line break\n",
	} {
		liveFile(t, path.Join(liveRoot, name), content, 0o644)
	}
	liveFile(t, liveRoot+"/files/keep.txt", "keep\n", 0o666)
	liveFile(t, liveRoot+"/elsewhere/kept.txt", "kept\n", 0o666)
	for link, target := range map[string]string{
		"innocent": "secrets/plain.txt", "files/away": "elsewhere",
		"files/link.txt": "elsewhere/kept.txt", "files/linkdir": "elsewhere",
	} {
		if err := os.Symlink(path.Join(liveRoot, target), path.Join(liveRoot, link)); err != nil {
			t.Fatal(err)
		}
	}
	// A pipe that nobody writes to: reading it waits without end.
	for _, shell := range shells {
		name := liveRoot + "/wait-" + shell
		if err := syscall.Mkfifo(name, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(name, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func liveStart(t *testing.T, shells []string, host string, port int) (liveGateway, *core.Decider) {
	t.Helper()
	public, err := os.ReadFile("/fixture/host.pub")
	if err != nil {
		t.Fatal(err)
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey(public)
	if err != nil {
		t.Fatal(err)
	}
	var servers []object
	for _, shell := range shells {
		entry := object{"name": "demo-" + shell, "host": host, "port": port, "username": "demo-" + shell,
			"privateKey": "/fixture/client", "hostKeyFingerprint": ssh.FingerprintSHA256(key)}
		// Writes and uploads use one account.
		if shell == "ash" {
			var runs []object
			for _, run := range []struct {
				command string
				effect  int
			}{{"tee", 2}, {"touch", 2}, {"mkdir", 1}} {
				runs = append(runs, object{"command": run.command, "effect": run.effect, "options": []string{}, "args": []string{liveRoot + "/files/**"}})
			}
			entry["writable"] = true
			entry["writeUnits"] = []string{}
			entry["writeRoots"] = []string{liveRoot + "/files"}
			entry["writeAllow"] = []string{"tee", "touch", "mkdir"}
			entry["writeRuns"] = runs
			entry["uploadPaths"] = []string{liveRoot + "/files/up/*", liveRoot + "/files/linkdir/*"}
			entry["uploadEventTarget"] = "demo"
		}
		servers = append(servers, entry)
	}
	data, err := json.Marshal(servers)
	if err != nil {
		t.Fatal(err)
	}
	reg, err := testSite(t).ParseJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	opts := config.Defaults()
	opts.RequireHostKeyPin = true
	opts.CommandMaxOutputBytes = liveOutput
	opts.ReadFileDefaultMaxBytes = liveRead
	opts.ReadFileHardMaxBytes = liveReadMax
	client, err := sshclient.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	// The same selection of the core as in the serving process.
	decider, err := core.FromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(decider.Close)
	tools, err := NewToolsWithDecider(reg, client, opts, false, nil, decider)
	if err != nil {
		t.Fatal(err)
	}
	publisher := &Publisher{queue: make(chan brokerEvent, 256)}
	record := &liveRecord{}
	tools.SetWritePublisher(publisher)
	upload, err := tools.EnableUploads(config.UploadOptions{Limit: 1 << 20, TTL: 60, Peer: netip.MustParseAddr("192.0.2.1")}, publisher)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		publisher.run(context.Background(), func(context.Context) (eventConnection, error) { return record, nil })
	}()
	t.Cleanup(func() { publisher.StopAccepting(); <-done })
	return liveGateway{tools, upload, record}, decider
}

func (g liveGateway) reads(t *testing.T, shell string) {
	for _, tt := range []struct {
		name, command, directory, stdout, stderr string
		exit                                     int
	}{
		{name: "plain", command: "cat /srv/demo/a.txt", stdout: "alpha\n"},
		{name: "pipe", command: "cat /srv/demo/list.txt | grep beta", stdout: "beta\n"},
		{name: "two_parts_semicolon", command: "cat /srv/demo/a.txt; cat /srv/demo/b.txt", stdout: "alpha\nbravo\n"},
		{name: "two_parts_and", command: "cat /srv/demo/a.txt && cat /srv/demo/b.txt", stdout: "alpha\nbravo\n"},
		{name: "and_after_failure", command: "cat /srv/demo/missing && cat /srv/demo/b.txt", stderr: "No such file", exit: 1},
		{name: "folder", command: "cat a.txt; cat b.txt", directory: liveRoot, stdout: "alpha\nbravo\n"},
		// The core refuses such a name as the working folder. As a quoted
		// argument it is an ordinary path.
		{name: "quote_and_space", command: `cat "/srv/demo/it's here/note.txt"`, stdout: "quoted\n"},
		{name: "both_streams", command: "cat /srv/demo/a.txt /srv/demo/missing", stdout: "alpha\n", stderr: "No such file", exit: 1},
		{name: "exit_one", command: "grep zulu /srv/demo/list.txt", exit: 1},
		{name: "exit_two", command: "grep zulu /srv/demo/missing", stderr: "No such file", exit: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, failed := g.run(t, shell, tt.command, tt.directory, nil)
			stderr, _ := out["stderr"].(string)
			if failed || out["ok"] != (tt.exit == 0) || out["exitCode"] != float64(tt.exit) || out["stdout"] != tt.stdout ||
				!strings.Contains(stderr, tt.stderr) || tt.stderr == "" && stderr != "" {
				t.Errorf("result %v", out)
			}
		})
	}
	t.Run("folder_does_not_exist", func(t *testing.T) {
		out, _ := g.run(t, shell, "cat /srv/demo/a.txt; cat /srv/demo/b.txt", liveRoot+"/none", nil)
		if out["ok"] != false || out["exitCode"] == float64(0) || out["stdout"] != "" {
			t.Errorf("a part ran without its folder: %v", out)
		}
	})
	t.Run("time_limit", func(t *testing.T) {
		pipe := liveRoot + "/wait-" + shell
		start := time.Now()
		out, failed := g.run(t, shell, "cat "+pipe, "", object{"timeout": 1000})
		elapsed := time.Since(start)
		if !failed || out["error"] != "An error occurred invoking 'execute-command'." || elapsed < 900*time.Millisecond || elapsed > 10*time.Second {
			t.Errorf("after %s: %v", elapsed, out)
		}
		// Opening for writing works only while somebody still reads. The answer
		// goes to the log of the test. Closing the pipe then ends the command.
		writer, err := os.OpenFile(pipe, os.O_WRONLY|syscall.O_NONBLOCK, 0)
		if err == nil {
			_ = writer.Close()
		} else if !errors.Is(err, syscall.ENXIO) {
			t.Fatal(err)
		}
		t.Logf("command still running on the server after the time limit: %t", err == nil)
	})
	t.Run("output_limit", func(t *testing.T) {
		out, failed := g.run(t, shell, "cat /srv/demo/big.txt", "", nil)
		stdout, _ := out["stdout"].(string)
		if !failed || out["error"] != "command output limit exceeded; output is incomplete" || out["stdout_truncated"] != true ||
			len(stdout) > liveOutput || !strings.HasPrefix(liveBig, stdout) {
			t.Errorf("result %v with %d bytes", out["error"], len(stdout))
		}
	})
}

func (g liveGateway) refusals(t *testing.T) {
	for _, tt := range []struct{ name, command, directory, want string }{
		{name: "unknown_command", command: "frobnicate /srv/demo/a.txt"},
		{name: "protected_file", command: "cat /srv/demo/secrets/plain.txt"},
		{name: "protected_second_part", command: "cat /srv/demo/a.txt && cat /srv/demo/secrets/plain.txt"},
		{name: "redirection", command: "cat /srv/demo/a.txt > /srv/demo/files/copy.txt"},
		{name: "or", command: "cat /srv/demo/a.txt || cat /srv/demo/b.txt"},
		{name: "substitution", command: "cat $(pwd)/a.txt"},
		{name: "quoted_folder", command: "cat note.txt", directory: liveRoot + "/it's here", want: "The working folder is invalid."},
		{name: "write_not_listed", command: "cat /srv/demo/a.txt; rm -f /srv/demo/files/keep.txt"},
		{name: "write_outside", command: "touch /srv/demo/a.txt"},
		{name: "two_writes", command: "touch /srv/demo/files/one; touch /srv/demo/files/two"},
		{name: "entry_does_not_fit", command: "echo changed | tee -a /srv/demo/files/keep.txt", want: approvalReason},
	} {
		t.Run(tt.name, func(t *testing.T) {
			args := object{"connectionName": "demo-ash", "cmdString": tt.command}
			if tt.directory != "" {
				args["directory"] = tt.directory
			}
			out, _, a := g.call(t, "execute-command", args)
			message, _ := out["error"].(string)
			if out["ok"] != false || message == "" || !strings.Contains(message, tt.want) {
				t.Errorf("result %v", out)
			}
			liveNothing(t, a)
		})
	}
	liveContent(t, liveRoot+"/a.txt", "alpha\n")
	liveContent(t, liveRoot+"/files/keep.txt", "keep\n")
	for _, name := range []string{"files/copy.txt", "files/one", "files/two"} {
		liveAbsent(t, path.Join(liveRoot, name))
	}
}

func (g liveGateway) writes(t *testing.T) {
	// ran says whether the command itself reached the shell. The checks of the
	// folder above the target reach it in any case.
	ran := func(a liveArrivals, command string) bool {
		return slices.ContainsFunc(a.commands, func(c liveCommand) bool { return c.text == command })
	}
	for _, tt := range []struct{ name, command, target, stdout string }{
		{"new_file", "echo hello | tee /srv/demo/files/new.txt", liveRoot + "/files/new.txt", "hello\n"},
		{"mkdir", "mkdir /srv/demo/files/made", liveRoot + "/files/made", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			recorded := false
			before := liveSeen(t)
			g.record.onIntent = func() {
				recorded = true
				liveAbsent(t, tt.target)
				if ran(liveSince(t, before), tt.command) {
					t.Error("the command ran before its record")
				}
			}
			out, failed, a := g.call(t, "execute-command", object{"connectionName": "demo-ash", "cmdString": tt.command})
			if failed || out["ok"] != true || out["stdout"] != tt.stdout {
				t.Errorf("result %v", out)
			}
			if !recorded || a.logins != 2 || len(a.commands) != 2 || a.commands[1].text != tt.command {
				t.Errorf("recorded=%t, %d logins, commands %q", recorded, a.logins, a.commands)
			}
			info, err := os.Stat(tt.target)
			if err != nil || info.IsDir() != (tt.name == "mkdir") {
				t.Errorf("target: %v", err)
			}
		})
	}
	liveContent(t, liveRoot+"/files/new.txt", "hello\n")

	for _, tt := range []struct {
		name, command, want string
		refuseRecord        bool
	}{
		{name: "folder_above_missing", command: "touch /srv/demo/files/none/x", want: "parent verification failed"},
		{name: "folder_above_is_link", command: "touch /srv/demo/files/away/x", want: "The write parent is refused."},
		{name: "target_is_folder", command: "touch /srv/demo/files/folder", want: "parent verification failed"},
		{name: "target_is_link", command: "echo changed | tee /srv/demo/files/link.txt", want: "parent verification failed"},
		{name: "no_record", command: "touch /srv/demo/files/unrecorded", want: "write audit unavailable", refuseRecord: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g.record.onIntent, g.record.refuse = nil, tt.refuseRecord
			defer func() { g.record.refuse = false }()
			out, _, a := g.call(t, "execute-command", object{"connectionName": "demo-ash", "cmdString": tt.command})
			message, _ := out["error"].(string)
			if out["ok"] != false || !strings.Contains(message, tt.want) {
				t.Errorf("result %v", out)
			}
			if a.logins != 1 || len(a.commands) != 1 || ran(a, tt.command) {
				t.Errorf("expected the check alone: %d logins, commands %q", a.logins, a.commands)
			}
		})
	}
	liveContent(t, liveRoot+"/elsewhere/kept.txt", "kept\n")
	for _, name := range []string{"files/none", "elsewhere/x", "files/unrecorded"} {
		liveAbsent(t, path.Join(liveRoot, name))
	}
	// A write with a missing folder runs "cd" first and then nothing.
	t.Run("folder_does_not_exist", func(t *testing.T) {
		g.record.onIntent = nil
		command, directory := "touch /srv/demo/files/ghost", liveRoot+"/none"
		out, _, a := g.call(t, "execute-command", object{"connectionName": "demo-ash", "cmdString": command, "directory": directory})
		if out["ok"] != false || out["exitCode"] == nil || out["exitCode"] == float64(0) || !ran(a, v.Run(directory, command)) {
			t.Errorf("result %v, commands %q", out, a.commands)
		}
		liveAbsent(t, liveRoot+"/files/ghost")
	})
}

func (g liveGateway) readFiles(t *testing.T, shell string) {
	name := "demo-" + shell
	read := func(t *testing.T, file string, extra object) (object, liveArrivals) {
		t.Helper()
		args := object{"connectionName": name, "remotePath": file}
		for k, val := range extra {
			args[k] = val
		}
		out, _, a := g.call(t, "read_file", args)
		return out, a
	}
	for _, tt := range []struct {
		name, file, content string
		max, size           int
	}{
		{name: "plain", file: liveRoot + "/a.txt", content: "alpha\n", size: 6},
		{name: "above_default", file: liveRoot + "/big.txt", content: liveBig[:liveRead], size: len(liveBig)},
		{name: "above_hard_limit", file: liveRoot + "/big.txt", content: liveBig[:liveReadMax], max: 100000, size: len(liveBig)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var extra object
			if tt.max != 0 {
				extra = object{"max_bytes": tt.max}
			}
			out, a := read(t, tt.file, extra)
			if out["ok"] != true || out["content"] != tt.content || out["size"] != float64(tt.size) ||
				out["truncated"] != (tt.size > len(tt.content)) || out["sha256"] != fmt.Sprintf("%x", sha256.Sum256([]byte(tt.content))) {
				t.Errorf("result %v", out)
			}
			// One login resolves the path in the shell, one reads over SFTP.
			if a.logins != 2 || len(a.commands) != 1 {
				t.Errorf("%d logins, commands %q", a.logins, a.commands)
			}
		})
	}
	for _, tt := range []struct {
		name, file, want string
		logins           int
	}{
		{name: "link_to_protected", file: liveRoot + "/innocent", want: "symlink target blocked: ", logins: 1},
		{name: "folder", file: liveRoot + "/files", want: "path is a directory: ", logins: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, a := read(t, tt.file, nil)
			message, _ := out["error"].(string)
			if out["ok"] != false || !strings.HasPrefix(message, tt.want) || out["content"] != nil {
				t.Errorf("result %v", out)
			}
			if a.logins != tt.logins || len(a.commands) != 1 {
				t.Errorf("%d logins, commands %q", a.logins, a.commands)
			}
		})
	}
	t.Run("missing", func(t *testing.T) {
		out, a := read(t, liveRoot+"/missing", nil)
		message, _ := out["error"].(string)
		// Which of the two answers comes depends on the readlink of the server.
		if out["ok"] != false || !strings.HasPrefix(message, "file not found: ") && message != "The server could not resolve the file." || a.logins == 0 {
			t.Errorf("result %v, %d logins", out, a.logins)
		}
		t.Log(message)
	})
	t.Run("line_break", func(t *testing.T) {
		out, a := read(t, liveRoot+"/a\nb.txt", nil)
		if out["ok"] == true || out["content"] != nil {
			t.Errorf("result %v", out)
		}
		liveNothing(t, a)
	})
}

// send asks for a ticket and uses it. The content that is sent can differ from
// the content that was announced.
func (g liveGateway) send(t *testing.T, file, announced, sent string) (int, object, liveArrivals) {
	t.Helper()
	out, failed, a := g.call(t, "upload", object{"server": "demo-ash", "remotePath": file, "size": len(announced),
		"sha256": fmt.Sprintf("%x", sha256.Sum256([]byte(announced)))})
	ticket, _ := out["ticket"].(string)
	if failed || out["ok"] != true || ticket == "" {
		t.Fatalf("no ticket: %v", out)
	}
	liveNothing(t, a)
	before := liveSeen(t)
	r := httptest.NewRequest(http.MethodPut, "/upload", io.NopCloser(strings.NewReader(sent)))
	r.Header.Set("Authorization", "Bearer "+ticket)
	w := httptest.NewRecorder()
	g.upload.ServeHTTP(w, r)
	var body object
	if w.Body.Len() != 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
	}
	a = liveSince(t, before)
	liveOwn(t, a, "demo-ash")
	return w.Code, body, a
}

func liveNames(t *testing.T, dir, pattern string) []string {
	t.Helper()
	names, err := filepath.Glob(dir + "/" + pattern)
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func (g liveGateway) uploads(t *testing.T) {
	dir, dest := liveRoot+"/files/up", liveRoot+"/files/up/file.txt"
	arrived := func(t *testing.T, a liveArrivals) {
		t.Helper()
		if a.logins != 1 || len(a.commands) != 1 {
			t.Errorf("%d logins, commands %q", a.logins, a.commands)
		}
	}
	t.Run("intent_not_stored", func(t *testing.T) {
		g.record.refuse = true
		defer func() { g.record.refuse = false }()
		code, body, a := g.send(t, dest, "first\n", "first\n")
		if code != http.StatusServiceUnavailable || body["outcome"] != outcomeNotStarted {
			t.Error(code, body)
		}
		liveNothing(t, a)
		liveAbsent(t, dest)
	})
	t.Run("empty_file", func(t *testing.T) {
		code, body, a := g.send(t, dir+"/empty.txt", "", "")
		if code != http.StatusOK || body["outcome"] != outcomeCommitted {
			t.Error(code, body)
		}
		arrived(t, a)
		liveContent(t, dir+"/empty.txt", "")
	})
	t.Run("new_file", func(t *testing.T) {
		code, body, a := g.send(t, dest, "first\n", "first\n")
		if code != http.StatusOK || body["backup"] != "" || body["outcome"] != outcomeCommitted {
			t.Fatal(code, body)
		}
		arrived(t, a)
		liveContent(t, dest, "first\n")
	})
	t.Run("over_an_existing_file", func(t *testing.T) {
		code, body, a := g.send(t, dest, "second\n", "second\n")
		backup, _ := body["backup"].(string)
		if code != http.StatusOK || !strings.HasPrefix(backup, dir+"/.sshgw-") {
			t.Fatal(code, body)
		}
		arrived(t, a)
		liveContent(t, dest, "second\n")
		liveContent(t, backup, "first\n")
	})
	t.Run("wrong_checksum", func(t *testing.T) {
		backups := liveNames(t, dir, ".sshgw-*.bak")
		code, body, a := g.send(t, dest, "third\n", "THIRD\n")
		if code != http.StatusBadRequest || body["outcome"] != outcomeNotCommitted {
			t.Error(code, body)
		}
		arrived(t, a)
		liveContent(t, dest, "second\n")
		if left := liveNames(t, dir, ".sshgw-*.tmp"); len(left) != 0 || len(liveNames(t, dir, ".sshgw-*.bak")) != len(backups) {
			t.Errorf("left behind: %q", liveNames(t, dir, ".sshgw-*"))
		}
	})
	t.Run("folder_is_a_link", func(t *testing.T) {
		code, _, a := g.send(t, liveRoot+"/files/linkdir/file.txt", "fourth\n", "fourth\n")
		if code != http.StatusBadGateway {
			t.Error(code)
		}
		arrived(t, a)
		liveAbsent(t, liveRoot+"/elsewhere/file.txt")
		if left := liveNames(t, liveRoot+"/elsewhere", ".sshgw-*"); len(left) != 0 {
			t.Errorf("left behind: %q", left)
		}
	})
}

// Run with integration.sh, once with the Go core and once in compare mode.
func TestOpenSSHGateway(t *testing.T) {
	addr := os.Getenv("SSHGW_TEST_ADDR")
	if addr == "" {
		t.Skip("requires the disposable OpenSSH fixture")
	}
	host, portString, err := net.SplitHostPort(addr)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		t.Fatal("integration endpoint must use a literal loopback address")
	}
	port, err := strconv.Atoi(portString)
	if err != nil {
		t.Fatal(err)
	}
	list, err := os.ReadFile(liveLog + "/shells")
	if err != nil {
		t.Fatal(err)
	}
	// The names of the shells for which the server has an account.
	shells := strings.Fields(string(list))
	if !slices.Contains(shells, "ash") {
		t.Fatalf("shells %q: ash is required", shells)
	}
	livePrepare(t, shells)
	g, decider := liveStart(t, shells, host, port)
	compare := os.Getenv("SSHGW_TEST_MODE") == "compare"
	if mode := os.Getenv("SSHGW_TEST_MODE"); !compare && mode != "go" {
		t.Fatalf("SSHGW_TEST_MODE %q: expected go or compare", mode)
	}
	if health := decider.Health(); (health != nil && health.Compare) != compare || !compare && health != nil {
		t.Fatalf("the selected core does not match the mode: %+v", health)
	}

	for _, shell := range shells {
		t.Run(shell, func(t *testing.T) {
			t.Run("execute", func(t *testing.T) { g.reads(t, shell) })
			t.Run("read_file", func(t *testing.T) { g.readFiles(t, shell) })
		})
	}
	t.Run("refused", g.refusals)
	t.Run("write", g.writes)
	t.Run("upload", g.uploads)

	// A difference between the cores ends in a refusal, which a test that
	// expects a refusal would not notice.
	if compare {
		if h := decider.Health(); h.Disagreements != 0 || h.Agreements == 0 {
			t.Fatalf("comparison: %+v", h)
		}
	}
}
