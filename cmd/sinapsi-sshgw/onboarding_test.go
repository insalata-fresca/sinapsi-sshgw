//go:build unix

package main

import (
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshtest"
	"golang.org/x/crypto/ssh"
)

func TestOnboardingCLI(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "sinapsi-sshgw")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, output)
	}

	run := func(t *testing.T, dir string, env []string, input string, success bool, want string, args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), bin, args...)
		cmd.Dir, cmd.Env, cmd.Stdin = dir, env, strings.NewReader(input)
		output, err := cmd.CombinedOutput()
		if strings.Contains(string(output), "PRIVATE KEY") || strings.Contains(string(output), "private-marker") {
			t.Fatalf("%s exposed sensitive text", args[0])
		}
		if (err == nil) != success || !strings.Contains(string(output), want) {
			t.Fatalf("%s: exit %v, expected success=%t and %q: %s", args[0], err, success, want, output)
		}
	}
	read := func(t *testing.T, file string) string {
		t.Helper()
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	write := func(t *testing.T, file, body string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	entry := sshtest.Loopback(t, registry.ServerEntry{}, 3, func(*ssh.Request) {
		t.Error("unexpected global request")
	}, func(*ssh.ServerConn, ssh.Channel, <-chan *ssh.Request) {
		t.Error("doctor opened a session channel")
	})
	pin := entry.HostKeyFingerprints[0]
	port := strconv.Itoa(entry.Port)
	before := read(t, entry.PrivateKey)
	input := []string{"demo", entry.Host, port, "fixture", entry.PrivateKey, pin, "/srv/demo/report.txt"}
	args := []string{"init", "--alias", input[0], "--host", input[1], "--port", port, "--user", input[3],
		"--key", entry.PrivateKey, "--fingerprint", pin, "--read-path", input[6]}
	dirty := []string{"SSHGW_CORE=external", "SSHGW_RULES=missing", "SSHGW_UPLOAD_ADDR=:9090", "LISTEN_ADDR=:1234"}
	run(t, root, dirty, "", true, "http://127.0.0.1:9204/mcp", args...)
	dir := filepath.Join(root, "sshgw")
	for _, file := range []string{"", "site.json", "servers.json", "config.env", "client-token"} {
		info, err := os.Stat(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		want := os.FileMode(0600)
		if file == "" {
			want = 0700
		}
		if info.Mode().Perm() != want {
			t.Fatalf("%s: permissions %v", file, info.Mode())
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 4 || read(t, entry.PrivateKey) != before {
		t.Fatal("unexpected profile contents or changed key")
	}
	// A profile in a checkout must stay out of image builds and commits.
	for _, ignore := range []string{".dockerignore", ".gitignore"} {
		lines := strings.Split(read(t, filepath.Join("..", "..", ignore)), "\n")
		for _, file := range files {
			if !slices.Contains(lines, "**/"+file.Name()) {
				t.Errorf("%s does not cover %s", ignore, file.Name())
			}
		}
	}
	servers := filepath.Join(dir, "servers.json")
	site := filepath.Join(dir, "site.json")
	reg, err := registry.LoadOffline(servers, site)
	if err != nil {
		t.Fatal(err)
	}
	e, ok := reg.Get("demo")
	if !ok || e.Host != entry.Host || e.Port != entry.Port || e.Username != "fixture" || e.PrivateKey != entry.PrivateKey ||
		e.Writable || !e.HasWritePolicy() || len(e.UploadPaths) != 0 || !slices.Equal(e.HostKeyFingerprints, []string{pin}) ||
		e.ReadFilePolicy == nil || !slices.Equal(e.ReadFilePolicy.Allow, []string{input[6]}) {
		t.Fatal("incorrect read-only profile")
	}
	env := strings.Split(strings.TrimSpace(read(t, filepath.Join(dir, "config.env"))), "\n")
	for _, setting := range []string{"SSHGW_CORE=go", "SSHGW_REQUIRE_HOST_KEY_PIN=true", "SSHGW_UPLOAD_ADDR=", "SSHGW_APPROVER=none", "LISTEN_ADDR=127.0.0.1:9204", "SSHGW_CLIENT_TOKEN_FILE=./client-token"} {
		if !slices.Contains(env, setting) {
			t.Fatalf("missing %s", setting)
		}
	}
	run(t, dir, env, "", true, "reads only", "check")
	run(t, dir, env, "", true, "client: bearer token", "check")
	token := read(t, filepath.Join(dir, "client-token"))
	if len(strings.TrimSpace(token)) != 64 {
		t.Fatal("the client token does not hold 256 bits")
	}
	run(t, root, dirty, "", false, "already exists", args...)
	if read(t, filepath.Join(dir, "client-token")) != token || read(t, filepath.Join(dir, "config.env")) != profileEnv {
		t.Fatal("a repeated init changed the existing profile")
	}
	if err := os.Remove(filepath.Join(dir, "client-token")); err != nil {
		t.Fatal(err)
	}
	run(t, dir, env, "", false, "SSHGW_CLIENT_TOKEN_FILE", "check")
	write(t, filepath.Join(dir, "client-token"), token)
	run(t, dir, env, "", true, "offline checks passed", "doctor")
	run(t, root, dirty, strings.Join(input, "\n")+"\n", true, "doctor --ssh demo", "init", "--dir", "prompted")
	if read(t, filepath.Join(root, "prompted", "client-token")) == token {
		t.Fatal("two profiles share a client token")
	}
	original := read(t, servers)
	if read(t, filepath.Join(root, "prompted", "servers.json")) != original {
		t.Fatal("prompt and flag profiles differ")
	}

	t.Run("conflicts", func(t *testing.T) {
		empty := filepath.Join(root, "empty")
		if err := os.Mkdir(empty, 0700); err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(root, "existing"), "unchanged")
		if err := os.Symlink("empty", filepath.Join(root, "link")); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"sshgw", "empty", "existing", "link"} {
			run(t, root, dirty, "", false, "already exists", append(args, "--dir", name)...)
		}
		target, err := os.Readlink(filepath.Join(root, "link"))
		children, listErr := os.ReadDir(empty)
		if err != nil || target != "empty" || listErr != nil || len(children) != 0 || read(t, servers) != original ||
			read(t, filepath.Join(root, "existing")) != "unchanged" {
			t.Error("destination was replaced")
		}
	})

	t.Run("invalid input", func(t *testing.T) {
		parent := t.TempDir()
		run(t, parent, dirty, "", false, "invalid arguments", "init", "--unknown", "private-marker")
		run(t, parent, dirty, "demo\n", false, "incomplete", "init")
		run(t, parent, dirty, "", false, "--fingerprint", append(slices.Clone(args[:11]), args[13:]...)...)
		run(t, parent, dirty, "", false, "allowed by the embedded policy", append(slices.Clone(args[:len(args)-1]), "/srv/demo/secret.txt")...)
		for flag, bad := range map[string]string{"--alias": "", "--port": "65536", "--host": "host:22",
			"--read-path": "/srv/**", "--key": "missing", "--fingerprint": "private-marker"} {
			invalid := slices.Clone(args)
			invalid[slices.Index(args, flag)+1] = bad
			run(t, parent, dirty, "", false, "init:", invalid...)
		}
		for _, flags := range [][]string{{"--bad"}, {"--ssh"}, {"--ssh", ""}, {"demo"}, {"--ssh", "demo", "extra"}} {
			run(t, dir, env, "", false, "usage", append([]string{"doctor"}, flags...)...)
		}
		run(t, dir, env, "", false, "unknown SSH alias", "doctor", "--ssh", "other")
		run(t, dir, append(env, "SSHGW_UNKNOWN=private-marker"), "", false, "unknown setting", "doctor")
		names, err := os.ReadDir(parent)
		if err != nil || len(names) != 0 {
			t.Error("failed init left a profile or staging directory")
		}
	})

	t.Run("offline and local diagnostics", func(t *testing.T) {
		ln, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		defer ln.Close()
		defer write(t, servers, original)
		local := strings.Replace(original, `"port": `+port, `"port": `+strconv.Itoa(ln.Addr().(*net.TCPAddr).Port), 1)
		write(t, servers, local)
		run(t, dir, env, "", true, "offline checks passed", "doctor")
		write(t, servers, strings.Replace(local, pin, "", 1))
		run(t, dir, append(env, "SSHGW_REQUIRE_HOST_KEY_PIN=false"), "", false, "fingerprint missing", "doctor", "--ssh", "demo")
		write(t, servers, strings.Replace(local, entry.PrivateKey, "missing", 1))
		run(t, dir, env, "", false, "private key missing", "doctor", "--ssh", "demo")
		write(t, servers, local)
		if err := os.Chmod(entry.PrivateKey, 0644); err != nil {
			t.Fatal(err)
		}
		run(t, dir, env, "", false, "private key permissions", "doctor", "--ssh", "demo")
		if err := os.Chmod(entry.PrivateKey, 0600); err != nil {
			t.Fatal(err)
		}
		if err := ln.SetDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
			t.Fatal(err)
		}
		if conn, err := ln.Accept(); !errors.Is(err, os.ErrDeadlineExceeded) {
			if conn != nil {
				conn.Close()
			}
			t.Fatal("unexpected connection before explicit probe")
		}
		ln.Close()
		run(t, dir, env, "", false, "network", "doctor", "--ssh", "demo")
	})

	write(t, servers, strings.Replace(original, pin, strings.Repeat("0", 64), 1))
	run(t, dir, env, "", false, "fingerprint mismatch", "doctor", "--ssh", "demo")
	write(t, servers, strings.Replace(original, `"username": "fixture"`, `"username": "other"`, 1))
	run(t, dir, env, "", false, "credentials rejected", "doctor", "--ssh", "demo")
	write(t, servers, original)
	run(t, dir, env, "", true, "authenticated, no command sent", "doctor", "--ssh", "demo")
}
