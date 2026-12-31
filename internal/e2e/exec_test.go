//go:build e2e && linux

package e2e

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"golang.org/x/crypto/ssh"
)

const serviceCommand = "systemctl restart fixture.service"
const serviceLog = targetDir + "service"

func testExecReplies(t *testing.T, c gatewayClient, js nats.JetStreamContext) {
	for _, tt := range []struct {
		name, reply, outcome, line string
	}{
		{"22_refusal", "refuse", "not_started", ""},
		{"22_lost_reply", "drop", "unknown_remote_outcome", "drop\n"},
		{"23_signal_only", "signal", "exited", "signal\n"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			peer := startPeer(t, tt.reply)
			before := file(t, serviceLog)
			start := nextAuditSequence(t, js)
			var out execution
			callResult(t, c, "execute-command", object{"server": scripted, "cmdString": serviceCommand}, &out, tt.reply != "refuse")
			must(t, <-peer)
			assertFile(t, serviceLog, before+tt.line)
			auditPair(t, js, start, scripted, tt.outcome)
			if out.OK || out.Outcome != tt.outcome || out.ExitCode != nil || out.AuditUnconfirmed {
				t.Fatalf("unexpected %s result: %+v", tt.reply, out)
			}
			if tt.reply == "signal" {
				end := auditRecord(t, js, start+1)
				if out.ExitSignal != "TERM" || end["exit_signal"] != "TERM" || end["exit_code"] != nil {
					t.Fatalf("signal-only exit: %+v, audit signal=%v code=%v", out, end["exit_signal"], end["exit_code"])
				}
			}
		})
	}
}

// OpenSSH does not let a test choose the exec reply. Accept exactly one
// authenticated fixture session and implement only the fixture service.
func startPeer(t *testing.T, reply string) <-chan error {
	t.Helper()
	host, err := ssh.ParsePrivateKey([]byte(file(t, fixtureDir+"ssh/host")))
	must(t, err)
	client, _, _, _, err := ssh.ParseAuthorizedKey([]byte(file(t, fixtureDir+"ssh/authorized_keys")))
	must(t, err)
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(meta ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
		if meta.User() != "fixture" || !bytes.Equal(key.Marshal(), client.Marshal()) {
			return nil, errors.New("unexpected fixture identity")
		}
		return nil, nil
	}}
	cfg.AddHostKey(host)
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 2223})
	must(t, err)
	t.Cleanup(func() { listener.Close() })
	must(t, listener.SetDeadline(time.Now().Add(10*time.Second)))
	done := make(chan error, 1)
	go func() { done <- serveExec(listener, cfg, reply) }()
	return done
}

func serveExec(listener net.Listener, cfg *ssh.ServerConfig, reply string) error {
	raw, err := listener.Accept()
	if err != nil {
		return err
	}
	defer raw.Close()
	if err := raw.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	conn, channels, global, err := ssh.NewServerConn(raw, cfg)
	if err != nil {
		return err
	}
	defer conn.Close()
	if reply != "after-status" {
		go ssh.DiscardRequests(global)
	}
	next := <-channels
	if next == nil || next.ChannelType() != "session" {
		return errors.New("expected SSH session")
	}
	ch, reqs, err := next.Accept()
	if err != nil {
		return err
	}
	req := <-reqs
	var msg struct{ Command string }
	if req == nil || req.Type != "exec" || !req.WantReply || ssh.Unmarshal(req.Payload, &msg) != nil || msg.Command != serviceCommand {
		return errors.New("expected fixture service exec")
	}
	if reply == "refuse" {
		return req.Reply(false, nil)
	}
	log, err := os.OpenFile(serviceLog, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(log, reply)
	if err = errors.Join(err, log.Close()); err != nil || reply == "drop" {
		return err // the action ran, but the exec acknowledgement never arrives
	}
	if err := req.Reply(true, nil); err != nil {
		return err
	}
	if reply == "after-status" {
		if _, err := ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{37})); err != nil {
			return err
		}
		if err := ch.Close(); err != nil {
			return err
		}
		// The post-exit probe proves that the client consumed the status.
		probe := <-global
		if probe == nil || probe.Type != "keepalive@openssh.com" || !probe.WantReply {
			return errors.New("missing post-exit probe")
		}
		return nil // cut the transport before answering
	}
	_, err = ch.SendRequest("exit-signal", false, ssh.Marshal(struct {
		Signal            string
		CoreDumped        bool
		Message, Language string
	}{Signal: "TERM"}))
	if err != nil {
		return err
	}
	if err := ch.Close(); err != nil {
		return err
	}
	// Remain available for the client's post-exit keepalive.
	_ = conn.Wait()
	return nil
}
