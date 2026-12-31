// Package sshtest supplies the loopback server for transport and gateway tests.
package sshtest

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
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

// Loopback accepts at most connections sequential SSH sessions.
func Loopback(t *testing.T, entry registry.ServerEntry, connections int, handleGlobal func(*ssh.Request), handle func(*ssh.ServerConn, ssh.Channel, <-chan *ssh.Request), hostSigners ...ssh.Signer) registry.ServerEntry {
	t.Helper()
	keyPath := filepath.Join(t.TempDir(), "client")
	key := testEd25519Key(t)
	block, err := ssh.MarshalPrivateKey(key, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyPath, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	publicKey := testSigner(t, key).PublicKey().Marshal()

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
	serveOne := func() {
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
		// A guarded write holds its channel open while the fixed reads
		// use other channels on this connection.
		var sessions sync.WaitGroup
		defer sessions.Wait()
		for request := range chans {
			if request.ChannelType() != "session" {
				_ = request.Reject(ssh.UnknownChannelType, "test fixture supports session channels")
				continue
			}
			channel, requests, err := request.Accept()
			if err == nil {
				sessions.Add(1)
				go func() {
					defer sessions.Done()
					defer channel.Close()
					handle(conn, channel, requests)
				}()
			}
		}
	}
	go func() {
		defer close(done)
		for range connections {
			serveOne()
		}
	}()

	entry.Host = "127.0.0.1"
	entry.Port = listener.Addr().(*net.TCPAddr).Port
	entry.PrivateKey = keyPath
	entry.HostKeyFingerprints = []string{ssh.FingerprintSHA256(hostSigners[0].PublicKey())}
	return entry
}
