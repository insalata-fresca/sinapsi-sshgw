package sshclient

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"io"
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
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func testEd25519Key(t *testing.T) ed25519.PrivateKey {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func testSigner(t *testing.T, key any) ssh.Signer {
	t.Helper()
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func loopbackServer(t *testing.T, handle func(*ssh.ServerConn, ssh.Channel, <-chan *ssh.Request), hostSigners ...ssh.Signer) registry.ServerEntry {
	t.Helper()
	return loopbackServerWithRequests(t, nil, handle, hostSigners...)
}

func loopbackServerWithRequests(t *testing.T, handleGlobal func(*ssh.Request), handle func(*ssh.ServerConn, ssh.Channel, <-chan *ssh.Request), hostSigners ...ssh.Signer) registry.ServerEntry {
	t.Helper()
	keyPath := filepath.Join(t.TempDir(), "client")
	publicKey := writeIdentity(t, keyPath).PublicKey().Marshal()

	if len(hostSigners) == 0 {
		ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		hostSigners = []ssh.Signer{testSigner(t, testEd25519Key(t)), testSigner(t, ecdsaKey)}
	}
	settings := &ssh.ServerConfig{
		PublicKeyCallback: func(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if conn.User() != "fixture" || !bytes.Equal(publicKey, key.Marshal()) {
				return nil, errors.New("unexpected test client identity")
			}
			return nil, nil
		},
	}
	for _, signer := range hostSigners {
		settings.AddHostKey(signer)
	}

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	t.Cleanup(func() {
		_ = listener.Close()
		<-done
	})
	go func() {
		defer close(done)
		raw, err := listener.Accept()
		if err != nil {
			return
		}
		defer raw.Close()
		stop := context.AfterFunc(t.Context(), func() { _ = raw.Close() })
		defer stop()
		_ = raw.SetDeadline(time.Now().Add(5 * time.Second))
		conn, chans, reqs, err := ssh.NewServerConn(raw, settings)
		if err != nil {
			// Rejection tests cancel during the handshake.
			return
		}
		defer conn.Close()
		go func() {
			if handleGlobal == nil {
				ssh.DiscardRequests(reqs)
				return
			}
			for req := range reqs {
				handleGlobal(req)
			}
		}()
		for request := range chans {
			if request.ChannelType() != "session" {
				_ = request.Reject(ssh.UnknownChannelType, "test fixture supports session channels")
				continue
			}
			channel, requests, err := request.Accept()
			if err == nil {
				handle(conn, channel, requests)
				_ = channel.Close()
				// A normal SSH session channel close leaves the connection
				// alive for global requests until the client disconnects.
				_ = conn.Wait()
			}
			return
		}
	}()

	return registry.ServerEntry{
		Name: "fixture", Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port, Username: "fixture",
		PrivateKey: keyPath, HostKeyFingerprints: []string{ssh.FingerprintSHA256(hostSigners[0].PublicKey())},
	}
}

func testClient(t *testing.T, opts config.Options) *Client {
	t.Helper()
	client, err := New(opts)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func takeExec(t *testing.T, requests <-chan *ssh.Request) bool {
	t.Helper()
	for req := range requests {
		if req.Type == "exec" {
			return req.Reply(true, nil) == nil
		}
		t.Errorf("unexpected request %q", req.Type)
		_ = req.Reply(false, nil)
	}
	return false
}

func sendExit(channel ssh.Channel, status uint32) {
	_, _ = channel.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{status}))
}

func sendSignal(channel ssh.Channel, signal string) {
	_, _ = channel.SendRequest("exit-signal", false, ssh.Marshal(struct {
		Signal       string
		CoreDumped   bool
		ErrorMessage string
		Language     string
	}{Signal: signal}))
}

func TestLoopbackHostKeys(t *testing.T) {
	for _, tt := range []struct {
		name    string
		pinMode string
		require bool
		reject  bool
	}{
		{"ed25519_pin_with_ecdsa_also_offered", "correct", true, false},
		{"wrong_pin", "wrong", false, true},
		{"missing_required_pin", "absent", true, true},
		{"missing_optional_pin", "absent", false, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			entry := loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				if takeExec(t, reqs) {
					_, _ = io.WriteString(ch, "plain stdout")
					_, _ = io.WriteString(ch.Stderr(), "plain stderr")
					sendExit(ch, 7)
				}
			})
			presented := entry.HostKeyFingerprints[0]
			entry.Pty = true // The legacy field must not cause a pty-req.
			switch tt.pinMode {
			case "wrong":
				entry.HostKeyFingerprints = []string{hostkey.FingerprintOf([]byte("wrong"))}
			case "absent":
				entry.HostKeyFingerprints = nil
			}
			opts := config.Defaults()
			opts.RequireHostKeyPin = tt.require
			client := testClient(t, opts)
			result, err := client.Execute(t.Context(), entry, "fixture", nil, "")
			if tt.reject {
				var rejected *HostKeyRejectedError
				if !errors.As(err, &rejected) || rejected.PresentedFingerprint != presented {
					t.Fatalf("expected host-key rejection for the Ed25519 key, got %+v, %v", result, err)
				}
				return
			}
			want := ExecResult{ExitCode: 7, Stdout: "plain stdout", Stderr: "plain stderr"}
			if err != nil || result != want {
				t.Fatalf("exec = %+v, %v; want %+v", result, err, want)
			}
		})
	}
}

func TestLoopbackCommandOutputCap(t *testing.T) {
	const capBytes = 4096
	for _, stream := range []string{"stdout", "stderr"} {
		for _, size := range []int{capBytes - 1, capBytes, 64 << 20} {
			t.Run(stream+"/"+strconv.Itoa(size), func(t *testing.T) {
				written := make(chan int, 1)
				entry := loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
					total := 0
					defer func() { written <- total }()
					if !takeExec(t, reqs) {
						return
					}
					var writer io.Writer = ch
					if stream == "stderr" {
						writer = ch.Stderr()
					}
					chunk := bytes.Repeat([]byte{'x'}, 1024)
					for total < size {
						n, err := writer.Write(chunk[:min(len(chunk), size-total)])
						total += n
						if err != nil {
							return
						}
					}
					sendExit(ch, 0)
				})
				opts := config.Defaults()
				opts.CommandMaxOutputBytes = capBytes
				client := testClient(t, opts)
				result, err := client.Execute(t.Context(), entry, "fixture", nil, "")
				want := ExecResult{}
				captured := strings.Repeat("x", min(capBytes, size))
				truncated := size > capBytes
				if stream == "stdout" {
					want.Stdout = captured
				} else {
					want.Stderr = captured
				}
				var wantErr error
				if truncated {
					want.ExitCode = -1
					want.StdoutTruncated, want.StderrTruncated = true, true
					wantErr = ErrOutputLimitExceeded
				}
				if !errors.Is(err, wantErr) || result != want {
					t.Fatalf("exec output lengths = (%d, %d), truncated = (%v, %v), exit = %d, error = %v",
						len(result.Stdout), len(result.Stderr), result.StdoutTruncated, result.StderrTruncated, result.ExitCode, err)
				}
				if total := <-written; truncated && total >= size {
					t.Fatalf("producer completed all %d bytes after exceeding cap", total)
				}
			})
		}
	}
}

func TestLoopbackInterruptedCommand(t *testing.T) {
	for _, name := range []string{"timeout", "canceled", "disconnect"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			entry := loopbackServer(t, func(conn *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				if !takeExec(t, reqs) {
					return
				}
				switch name {
				case "disconnect":
					_, _ = io.WriteString(ch, "partial")
					_ = conn.Close()
				case "canceled":
					cancel()
				}
				ssh.DiscardRequests(reqs)
			})
			client := testClient(t, config.Defaults())
			timeout := 300
			result, err := client.Execute(ctx, entry, "fixture", &timeout, "")
			if result != (ExecResult{}) {
				t.Fatalf("failed exec returned partial result %+v", result)
			}
			switch name {
			case "timeout":
				if !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("expected command deadline, got %v", err)
				}
			case "canceled":
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("expected cancellation, got %v", err)
				}
			case "disconnect":
				var missing *ssh.ExitMissingError
				if !errors.As(err, &missing) {
					t.Fatalf("expected missing exit status error, got %v", err)
				}
			}
		})
	}
}

func TestLoopbackReadCap(t *testing.T) {
	const payload = "0123456789"
	for _, tt := range []struct {
		name     string
		path     string
		override int
		want     string
		truncate bool
	}{
		{"default", "large", 0, "0123", true},
		{"clamped", "large", 100, "01234567", true},
		{"exact", "exact", 100, "01234567", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, tt.path)
			wantSize := len(payload)
			if tt.path == "exact" {
				wantSize = len(tt.want)
			}
			if err := os.WriteFile(path, []byte(payload[:wantSize]), 0600); err != nil {
				t.Fatal(err)
			}
			entry := loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				for req := range reqs {
					var payload struct{ Name string }
					if req.Type != "subsystem" || ssh.Unmarshal(req.Payload, &payload) != nil || payload.Name != "sftp" {
						t.Errorf("unexpected request %q", req.Type)
						_ = req.Reply(false, nil)
						continue
					}
					if err := req.Reply(true, nil); err != nil {
						return
					}
					server, err := sftp.NewServer(ch, sftp.ReadOnly())
					if err != nil {
						t.Error(err)
						return
					}
					defer server.Close()
					if err := server.Serve(); err != nil && !errors.Is(err, io.EOF) {
						t.Error(err)
					}
					return
				}
			})
			opts := config.Defaults()
			opts.ReadFileDefaultMaxBytes = 4
			opts.ReadFileHardMaxBytes = 8
			client := testClient(t, opts)
			var maxBytes *int
			if tt.override != 0 {
				maxBytes = &tt.override
			}
			result, err := client.ReadFile(t.Context(), entry, path, maxBytes)
			if err != nil || string(result.Bytes) != tt.want || result.TotalSize != int64(wantSize) || result.Truncated != tt.truncate {
				t.Fatalf("read = %+v, %v", result, err)
			}
		})
	}
}

func TestLoopbackConnectDeadline(t *testing.T) {
	stalled, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer stalled.Close()

	short := config.Defaults()
	short.ConnectTimeoutMs = 250
	shortClient, err := New(short)
	if err != nil {
		t.Fatal(err)
	}
	target := loopbackServer(t, func(*ssh.ServerConn, ssh.Channel, <-chan *ssh.Request) {})
	target.Host = "127.0.0.1"
	target.Port = stalled.Addr().(*net.TCPAddr).Port
	start := time.Now()
	// The listener never accepts or sends a banner, so TCP succeeds and
	// the SSH handshake must time out on the same connect budget.
	_, err = shortClient.Execute(t.Context(), target, "printf unexpected", nil, "")
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) || elapsed > 2*time.Second {
		t.Fatalf("elapsed=%s; expected a handshake timeout, got %v", elapsed, err)
	}
	t.Logf("stalled handshake timed out after %s", elapsed.Round(time.Millisecond))
}

func TestLoopbackHostCertificates(t *testing.T) {
	for _, name := range []string{"plain_key_also_offered", "certificate_only", "wrong_plain_pin"} {
		t.Run(name, func(t *testing.T) {
			host := testSigner(t, testEd25519Key(t))
			cert := &ssh.Certificate{
				Key: host.PublicKey(), CertType: ssh.HostCert,
				ValidPrincipals: []string{"127.0.0.1"},
				ValidBefore:     ssh.CertTimeInfinity,
			}
			if err := cert.SignCert(rand.Reader, testSigner(t, testEd25519Key(t))); err != nil {
				t.Fatal(err)
			}
			certSigner, err := ssh.NewCertSigner(cert, host)
			if err != nil {
				t.Fatal(err)
			}
			signers := []ssh.Signer{certSigner}
			if name != "certificate_only" {
				signers = append(signers, host)
			}
			entry := loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				if takeExec(t, reqs) {
					sendExit(ch, 0)
				}
			}, signers...)
			plainPin := ssh.FingerprintSHA256(host.PublicKey())
			opts := config.Defaults()
			switch name {
			case "plain_key_also_offered":
				entry.HostKeyFingerprints = []string{plainPin}
				opts.RequireHostKeyPin = true
			case "wrong_plain_pin":
				entry.HostKeyFingerprints = []string{ssh.FingerprintSHA256(cert)}
			case "certificate_only":
				entry.HostKeyFingerprints = nil
			}
			result, err := testClient(t, opts).Execute(t.Context(), entry, "fixture", nil, "")
			switch name {
			case "plain_key_also_offered":
				if err != nil || result.ExitCode != 0 {
					t.Fatalf("plain-key pin should succeed: %+v, %v", result, err)
				}
			case "wrong_plain_pin":
				var rejected *HostKeyRejectedError
				if !errors.As(err, &rejected) || rejected.PresentedFingerprint != plainPin {
					t.Fatalf("wrong pin should reject the negotiated plain key: %v", err)
				}
			case "certificate_only":
				var negotiation *ssh.AlgorithmNegotiationError
				if !errors.As(err, &negotiation) || negotiation.What != "host key" {
					t.Fatalf("certificate-only server should fail host key negotiation: %v", err)
				}
			}
		})
	}
}

func TestLoopbackOutputLimitInterruptsBothStreams(t *testing.T) {
	const limit = 4096
	entry := loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
		if !takeExec(t, reqs) {
			return
		}
		// Both streams are active and have pending output. Send enough to
		// cross only stdout's cap, then leave the channel open until the client
		// aborts. Stderr has no chance to cross its own cap or reach EOF.
		for range 4 {
			if _, err := io.WriteString(ch, strings.Repeat("x", 1024)); err != nil {
				return
			}
			if _, err := io.WriteString(ch.Stderr(), strings.Repeat("y", 512)); err != nil {
				return
			}
		}
		_, _ = io.WriteString(ch, "x")
		ssh.DiscardRequests(reqs)
	})
	opts := config.Defaults()
	opts.CommandMaxOutputBytes = limit
	result, err := testClient(t, opts).Execute(t.Context(), entry, "fixture", nil, "")
	if !errors.Is(err, ErrOutputLimitExceeded) || result.ExitCode != -1 ||
		!result.StdoutTruncated || !result.StderrTruncated ||
		result.Stdout != strings.Repeat("x", limit) || len(result.Stderr) > 2048 {
		t.Fatalf("exec = stdout len %d, stderr len %d, truncated (%v, %v), exit %d, err %v",
			len(result.Stdout), len(result.Stderr), result.StdoutTruncated, result.StderrTruncated, result.ExitCode, err)
	}
}

func TestLoopbackSignalExit(t *testing.T) {
	for _, tt := range []struct {
		name     string
		status   int
		wantCode int
	}{
		{"signal_only", -1, -1},
		{"signal_and_explicit_status", 143, 143},
	} {
		t.Run(tt.name, func(t *testing.T) {
			entry := loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				if !takeExec(t, reqs) {
					return
				}
				_, _ = io.WriteString(ch, "before signal")
				sendSignal(ch, "TERM")
				if tt.status >= 0 {
					sendExit(ch, uint32(tt.status))
				}
			})
			result, err := testClient(t, config.Defaults()).Execute(t.Context(), entry, "fixture", nil, "")
			want := ExecResult{ExitCode: tt.wantCode, ExitSignal: "TERM", Stdout: "before signal"}
			if err != nil || result != want {
				t.Fatalf("exec = %+v, %v; want %+v", result, err, want)
			}
		})
	}
}

func TestLoopbackDropAfterExitMessage(t *testing.T) {
	for _, message := range []string{"exit_status", "exit_signal"} {
		t.Run(message, func(t *testing.T) {
			entry := loopbackServer(t, func(conn *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				if !takeExec(t, reqs) {
					return
				}
				_, _ = io.WriteString(ch, "first half")
				if message == "exit_status" {
					sendExit(ch, 0)
				} else {
					sendSignal(ch, "TERM")
				}
				// Drop TCP without sending SSH channel close.
				_ = conn.Close()
			})
			result, err := testClient(t, config.Defaults()).Execute(t.Context(), entry, "fixture", nil, "")
			if err == nil || !strings.Contains(err.Error(), "SSH connection lost after command exit") || result != (ExecResult{}) {
				t.Fatalf("exec = %+v, %v; want zero result and connection-lost error", result, err)
			}
		})
	}
}

func TestLoopbackCommandCompletionKeepalive(t *testing.T) {
	for _, tt := range []struct {
		name  string
		reply bool
		stall bool
	}{
		{"failure_reply", false, false},
		{"success_reply", true, false},
		{"unanswered_request_hits_operation_deadline", false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			seen := make(chan string, 1)
			entry := loopbackServerWithRequests(t, func(request *ssh.Request) {
				seen <- request.Type
				if !tt.stall {
					_ = request.Reply(tt.reply, nil)
				}
			}, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				if takeExec(t, reqs) {
					_, _ = io.WriteString(ch, "complete")
					sendExit(ch, 0)
				}
			})
			timeout := 600
			result, err := testClient(t, config.Defaults()).Execute(t.Context(), entry, "fixture", &timeout, "")
			if tt.stall {
				if !errors.Is(err, context.DeadlineExceeded) || result != (ExecResult{}) {
					t.Fatalf("exec = %+v, %v; want zero result and operation deadline", result, err)
				}
			} else if err != nil || result != (ExecResult{Stdout: "complete"}) {
				t.Fatalf("exec = %+v, %v; want completed command", result, err)
			}
			select {
			case name := <-seen:
				if name != "keepalive@openssh.com" {
					t.Fatalf("unexpected global request %q", name)
				}
			default:
				t.Fatal("server did not see a liveness request")
			}
		})
	}
}

func TestLoopbackSignedExitStatus(t *testing.T) {
	for _, tt := range []struct {
		wire uint32
		want int
	}{
		{1<<31 - 1, 1<<31 - 1},
		{1 << 31, -1 << 31},
		{1<<32 - 1, -1},
	} {
		t.Run(strconv.FormatUint(uint64(tt.wire), 10), func(t *testing.T) {
			entry := loopbackServer(t, func(_ *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
				if takeExec(t, reqs) {
					sendExit(ch, tt.wire)
				}
			})
			result, err := testClient(t, config.Defaults()).Execute(t.Context(), entry, "fixture", nil, "")
			if err != nil || result != (ExecResult{ExitCode: tt.want}) {
				t.Fatalf("exec = %+v, %v; want signed exit code %d", result, err, tt.want)
			}
		})
	}
}

func TestWithSSHResultOnError(t *testing.T) {
	for _, operationErr := range []error{errors.New("operation failed"), ErrOutputLimitExceeded} {
		t.Run(operationErr.Error(), func(t *testing.T) {
			entry := loopbackServer(t, func(_ *ssh.ServerConn, _ ssh.Channel, _ <-chan *ssh.Request) {})
			client := testClient(t, config.Defaults())
			result, err := withSSH(t.Context(), client, entry, 1_000, func(_ *ssh.Client) (string, error) {
				return "partial output", operationErr
			})
			want := ""
			if errors.Is(operationErr, ErrOutputLimitExceeded) {
				want = "partial output"
			}
			if !errors.Is(err, operationErr) || result != want {
				t.Fatalf("withSSH = %q, %v; want %q and %v", result, err, want, operationErr)
			}
		})
	}
}
