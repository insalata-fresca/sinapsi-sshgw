//go:build integration

package sshclient

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/hostkey"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"golang.org/x/crypto/ssh"
)

// Run with integration.sh, which generates disposable keys and isolates sshd on loopback.
func TestOpenSSH(t *testing.T) {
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
	pub, err := os.ReadFile("/fixture/host.pub")
	if err != nil {
		t.Fatal(err)
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	pin := ssh.FingerprintSHA256(key)
	entry := fixtureEntry(t, nil)
	entry.Host, entry.Port, entry.Username = host, port, "sshfixture"
	entry.PrivateKey = "/fixture/client"
	entry.HostKeyFingerprints = []string{pin}
	opts := config.Defaults()
	opts.RequireHostKeyPin = true
	opts.ReadFileDefaultMaxBytes = 4
	opts.ReadFileHardMaxBytes = 8
	client, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("exec", func(t *testing.T) {
		result, err := client.Execute(t.Context(), entry,
			"test ! -t 0 && test ! -t 1 && printf plain; printf err >&2; exit 7", nil, "")
		want := ExecResult{Phase: Exited, ExitCode: 7, Stdout: "plain", Stderr: "err"}
		if err != nil || result != want {
			t.Fatalf("exec = %+v, %v; want %+v", result, err, want)
		}
		t.Logf("exit=%d stdout=%q stderr=%q", result.ExitCode, result.Stdout, result.Stderr)
	})
	t.Run("command_timeout", func(t *testing.T) {
		ms := 400
		start := time.Now()
		_, err := client.Execute(t.Context(), entry, "sleep 4", &ms, "")
		elapsed := time.Since(start)
		if !errors.Is(err, context.DeadlineExceeded) || elapsed > 3*time.Second {
			t.Fatalf("elapsed=%s; expected a command timeout, got %v", elapsed, err)
		}
		t.Logf("command timed out after %s", elapsed.Round(time.Millisecond))
	})

	t.Run("request_cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		timer := time.AfterFunc(400*time.Millisecond, cancel)
		defer timer.Stop()
		defer cancel()
		if _, err := client.Execute(ctx, entry, "sleep 4", nil, ""); !errors.Is(err, context.Canceled) {
			t.Fatalf("expected request cancellation, got %v", err)
		}
		t.Log("request cancellation returned context.Canceled")
	})
	for _, tt := range []struct {
		name string
		pins []string
	}{
		{"wrong_pin_refused", []string{hostkey.FingerprintOf([]byte("different key"))}},
		{"unpinned_refused", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			target := entry
			target.HostKeyFingerprints = tt.pins
			_, err := client.Execute(t.Context(), target, "printf unexpected", nil, "")
			var rejection *HostKeyRejectedError
			if !errors.As(err, &rejection) || rejection.PresentedFingerprint != pin {
				t.Fatalf("expected a host-key rejection with the presented fingerprint, got %v", err)
			}
			t.Log("host key rejected before exec")
		})
	}
	t.Run("stream_upload_and_bounded_sftp_read", func(t *testing.T) {
		payload := []byte("0123456789\x00\xff")
		// Re-upload over a longer destination to exercise truncation on overwrite.
		const remote = "/tmp/sshgw-integration.bin"
		seed, err := client.Execute(t.Context(), entry, "head -c 128 /dev/zero > "+shellSingleQuote(remote), nil, "")
		if err != nil || seed.ExitCode != 0 {
			t.Fatalf("seed remote file: %+v, %v", seed, err)
		}
		wantHash := fmt.Sprintf("%x", sha256.Sum256(payload))
		if _, err := client.Upload(t.Context(), entry, Upload{remote, len(payload), wantHash}, bytes.NewReader(payload)); err != nil {
			t.Fatal(err)
		}
		hash, err := client.Execute(t.Context(), entry, "sha256sum -- "+shellSingleQuote(remote), nil, "")
		if err != nil || hash.ExitCode != 0 || !strings.HasPrefix(hash.Stdout, wantHash+" ") {
			t.Fatalf("remote hash = %+v, %v; want %s", hash, err, wantHash)
		}
		t.Logf("uploaded %d bytes, remote SHA-256 matched %s", len(payload), wantHash)
		large := 200
		for _, tt := range []struct {
			name string
			max  *int
			want int
		}{
			{"default", nil, 4},
			{"hard_cap", &large, 8},
		} {
			result, err := client.ReadFile(t.Context(), entry, remote, tt.max)
			if err != nil || !bytes.Equal(result.Bytes, payload[:tt.want]) || result.TotalSize != int64(len(payload)) || !result.Truncated {
				t.Fatalf("%s read = %+v, %v", tt.name, result, err)
			}
			t.Logf("%s read returned %d of %d bytes with truncated=%v", tt.name, len(result.Bytes), result.TotalSize, result.Truncated)
		}
		seed, err = client.Execute(t.Context(), entry, "printf 01234567 > "+shellSingleQuote(remote), nil, "")
		if err != nil || seed.ExitCode != 0 {
			t.Fatalf("seed exact-cap file: %+v, %v", seed, err)
		}
		exact, err := client.ReadFile(t.Context(), entry, remote, &large)
		if err != nil || exact.Truncated || !bytes.Equal(exact.Bytes, []byte("01234567")) {
			t.Fatalf("exact cap read = %+v, %v", exact, err)
		}
		t.Logf("exact hard-cap read returned %d bytes with truncated=%v", len(exact.Bytes), exact.Truncated)

		// Shell metacharacters and spaces remain literal in the realpath probe and cd.
		result, err := client.Execute(t.Context(), entry, "pwd", nil, "/tmp")
		if err != nil || result.ExitCode != 0 || strings.TrimSpace(result.Stdout) != "/tmp" {
			t.Fatalf("working directory = %+v, %v", result, err)
		}
		alias := "/tmp/sshgw integration.bin"
		link, err := client.Execute(t.Context(), entry, "ln -s "+shellSingleQuote(remote)+" "+shellSingleQuote(alias), nil, "")
		if err != nil || link.ExitCode != 0 {
			t.Fatalf("seed alias: %+v, %v", link, err)
		}
		path, err := client.ResolveRealPath(t.Context(), entry, "/tmp/.."+alias)
		if err != nil || path != remote {
			t.Fatalf("realpath = %q, %v", path, err)
		}
		t.Log("working directory and realpath with a space matched")
	})

	// Run authentication denials last. OpenSSH can temporarily penalize
	// subsequent connections from the same loopback address.
	t.Run("user_certificate", func(t *testing.T) {
		// This identity is deliberately absent from authorized_keys.
		target := entry
		dir := t.TempDir()
		target.PrivateKey = filepath.Join(dir, "identity")
		identity := writeIdentity(t, target.PrivateKey)
		ca, err := privateKeySigner(registry.ServerEntry{PrivateKey: "/fixture/ca"})
		if err != nil {
			t.Fatal(err)
		}
		checkDenied := func(t *testing.T, c *Client) {
			t.Helper()
			_, err := c.Execute(t.Context(), target, "true", nil, "")
			if err == nil || !strings.Contains(err.Error(), "unable to authenticate") {
				t.Fatalf("expected OpenSSH authentication denial, got %v", err)
			}
		}
		t.Run("raw_key_denied", func(t *testing.T) { checkDenied(t, client) })
		target.Certificate = filepath.Join(dir, "identity-cert.pub")
		for _, name := range []string{"valid", "wrong_principal", "expired"} {
			t.Run(name, func(t *testing.T) {
				cert := userCertificate(identity.PublicKey(), target.Username)
				cert.CriticalOptions = map[string]string{"source-address": "127.0.0.1/32"}
				switch name {
				case "wrong_principal":
					cert.ValidPrincipals = []string{"other"}
				case "expired":
					cert.ValidBefore = uint64(time.Now().Add(-time.Second).Unix())
				}
				if err := os.WriteFile(target.Certificate, signCertificate(t, cert, ca), 0600); err != nil {
					t.Fatal(err)
				}
				if name == "valid" {
					result, err := client.Execute(t.Context(), target, "id -un", nil, "")
					if err != nil || result.ExitCode != 0 || strings.TrimSpace(result.Stdout) != target.Username {
						t.Fatalf("certificate login = %+v, %v", result, err)
					}
					return
				}
				if signer, err := privateKeySigner(target); err == nil || signer != nil {
					t.Fatal("invalid certificate passed local validation")
				}
				// Present the invalid certificate directly to also test sshd's checks.
				probe := *client
				probe.loadSigner = func(registry.ServerEntry) (ssh.Signer, error) {
					return ssh.NewCertSigner(cert, identity)
				}
				checkDenied(t, &probe)
			})
		}
	})
}
