package sshclient

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshtest"
	"golang.org/x/crypto/ssh"
)

// Run the actual fixed command behind an SSH exec-only fixture. Reject
// subsystem and PTY requests even if the server registry prefers a PTY.
func TestLoopbackUpload(t *testing.T) {
	sshtest.NeedTarget(t, false)
	payload := bytes.Repeat([]byte("line\n\x00\xff"), 12000)
	digest := fmt.Sprintf("%x", sha256.Sum256(payload))
	for _, tc := range []struct {
		name  string
		src   io.Reader
		phase UploadPhase
	}{
		{"create", bytes.NewReader(payload), UploadCommitted},
		{"overwrite", bytes.NewReader(payload), UploadCommitted},
		{"empty", strings.NewReader(""), UploadCommitted},
		{"short", bytes.NewReader(payload[:len(payload)-1]), UploadNotCommitted},
		{"long", io.MultiReader(bytes.NewReader(payload), strings.NewReader("x")), UploadNotCommitted},
		{"wrongDigest", bytes.NewReader(make([]byte, len(payload))), UploadNotCommitted},
		{"interrupted", io.MultiReader(bytes.NewReader(payload), iotest.ErrReader(io.ErrUnexpectedEOF)), UploadNotCommitted},
		{"remoteCorruption", bytes.NewReader(payload), UploadUnknown},
		{"symlink", bytes.NewReader(payload), UploadUnknown},
		// The script refuses at once, maybe before the last byte is attempted.
		{"linkedParent", bytes.NewReader(payload), UploadUnknown},
	} {
		ok := tc.phase == UploadCommitted
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			dest := filepath.Join(dir, "dest")
			file := Upload{dest, len(payload), digest}
			want := payload
			if tc.name == "empty" {
				file.Size = 0
				file.SHA256 = fmt.Sprintf("%x", sha256.Sum256(nil))
				want = nil
			}
			prior := []byte("prior file")
			if tc.name != "create" {
				if err := os.WriteFile(dest, prior, 0600); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "symlink" {
				file.Path = dir + "/link"
				if err := os.Symlink(dest, file.Path); err != nil {
					t.Fatal(err)
				}
			}
			if tc.name == "linkedParent" {
				file.Path = dir + "/link/dest"
				if err := os.Symlink(dir, dir+"/link"); err != nil {
					t.Fatal(err)
				}
			}
			entry := loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, requests <-chan *ssh.Request) {
				req := <-requests
				var msg struct{ Command string }
				if req == nil || req.Type != "exec" || ssh.Unmarshal(req.Payload, &msg) != nil || msg.Command != uploadCommand || strings.Contains(msg.Command, dir) {
					t.Error("expected fixed non-PTY exec")
					return
				}
				if err := req.Reply(true, nil); err != nil {
					return
				}
				cmd := exec.Command("sh", "-c", msg.Command)
				cmd.Stdin = ch
				cmd.Stdout = ch
				if tc.name == "remoteCorruption" {
					data, err := io.ReadAll(ch)
					if err != nil || len(data) < len(payload) {
						t.Error("missing stream")
						return
					}
					data[len(data)-1] ^= 1
					cmd.Stdin = bytes.NewReader(data)
				}
				if err := cmd.Run(); err != nil {
					sendExit(ch, 1)
					return
				}
				sendExit(ch, 0)
			})
			entry.Pty = true
			result, err := testClient(t, config.Defaults()).Upload(t.Context(), entry, file, tc.src)
			backup := result.Backup
			early := tc.name == "linkedParent" && result.Phase == UploadNotCommitted
			if (err == nil) != ok || result.BackupUnknown || result.Phase != tc.phase && !early {
				t.Fatalf("upload %+v err=%v", result, err)
			}
			if !ok {
				want = prior
			}
			got, err := os.ReadFile(dest)
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("unexpected destination %d bytes, err=%v", len(got), err)
			}
			files, err := filepath.Glob(dir + "/.sshgw-*")
			if err != nil {
				t.Fatal(err)
			}
			if ok && tc.name != "create" {
				old, err := os.ReadFile(backup)
				if len(files) != 1 || files[0] != backup || !strings.HasSuffix(backup, ".bak") || err != nil || !bytes.Equal(old, prior) {
					t.Fatalf("backup %q files=%v err=%v", backup, files, err)
				}
			} else if len(files) != 0 || backup != "" {
				t.Fatalf("unexpected staging files %v", files)
			}
		})
	}
}

// Restrict the PATH-resolved mv to the argument form supported by OpenWrt.
// Verify the old inode has been backed up before injecting a rename failure.
func TestUploadBusyBoxPromotion(t *testing.T) {
	sshtest.NeedTarget(t, false)
	const wrapper = `#!/bin/sh
set -eu
[ "$#" = 4 ] && [ "$1" = -f ] && [ "$2" = -- ] || exit 30
[ "$3" = ./.sshgw-test.tmp ] && [ "$4" = ./dest ] || exit 31
[ "$4" -ef ./.sshgw-test.bak ] || exit 32
if [ "$FAIL_MOVE" = yes ]; then exit 33; fi
exec /bin/mv "$@"
`
	for _, tc := range []struct{ name, fail string }{
		{"portableFlags", "no"}, {"failedPromotion", "yes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "mv"), []byte(wrapper), 0700); err != nil {
				t.Fatal(err)
			}
			dest := filepath.Join(dir, "dest")
			if err := os.WriteFile(dest, []byte("prior"), 0600); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(dest)
			if err != nil {
				t.Fatal(err)
			}
			const payload = "updated"
			cmd := exec.Command("sh", "-c", uploadCommand)
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "FAIL_MOVE="+tc.fail)
			cmd.Stdin = strings.NewReader(fmt.Sprintf("%s\ndest\ntest\n%d\n%x\n%s", dir, len(payload), sha256.Sum256([]byte(payload)), payload))
			out, err := cmd.Output()
			if tc.fail == "yes" {
				if err == nil || cmd.ProcessState.ExitCode() != 33 || len(out) != 0 {
					t.Fatalf("wanted injected mv failure without backup marker, got %q, %v", out, err)
				}
			} else if err != nil || string(out) != "backup\n" {
				t.Fatalf("portable promotion returned %q, %v", out, err)
			}
			files, err := filepath.Glob(filepath.Join(dir, ".sshgw-*"))
			if err != nil {
				t.Fatal(err)
			}
			oldPath := dest
			if tc.fail == "yes" {
				if len(files) != 0 {
					t.Fatalf("orphaned files: %v", files)
				}
			} else {
				oldPath = filepath.Join(dir, ".sshgw-test.bak")
				if len(files) != 1 || files[0] != oldPath {
					t.Fatalf("expected one backup, got %v", files)
				}
				if data, err := os.ReadFile(dest); err != nil || string(data) != payload {
					t.Fatalf("wrong replacement: %q, %v", data, err)
				}
			}
			after, err := os.Stat(oldPath)
			if err != nil || !os.SameFile(before, after) {
				t.Fatalf("original inode lost: %v", err)
			}
			if data, err := os.ReadFile(oldPath); err != nil || string(data) != "prior" {
				t.Fatalf("original data changed: %q, %v", data, err)
			}
		})
	}
}
