package sshclient

import (
	"bytes"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"golang.org/x/crypto/ssh"
)

func writeIdentity(t *testing.T, path string) ssh.Signer {
	t.Helper()
	key := testEd25519Key(t)
	block, err := ssh.MarshalPrivateKey(key, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	return testSigner(t, key)
}

func userCertificate(key ssh.PublicKey, principal string) *ssh.Certificate {
	now := time.Now()
	return &ssh.Certificate{
		Key: key, CertType: ssh.UserCert, ValidPrincipals: []string{principal},
		ValidAfter: uint64(now.Add(-time.Minute).Unix()), ValidBefore: uint64(now.Add(15 * time.Minute).Unix()),
	}
}

func signCertificate(t *testing.T, cert *ssh.Certificate, ca ssh.Signer) []byte {
	t.Helper()
	if err := cert.SignCert(rand.Reader, ca); err != nil {
		t.Fatal(err)
	}
	return ssh.MarshalAuthorizedKey(cert)
}

func TestInvalidUserCertificates(t *testing.T) {
	dir := t.TempDir()
	entry := registry.ServerEntry{Name: "fixture", Username: "fixture", PrivateKey: filepath.Join(dir, "key")}
	key := writeIdentity(t, entry.PrivateKey).PublicKey()
	ca := testSigner(t, testEd25519Key(t))
	signed := func(change func(*ssh.Certificate)) []byte {
		cert := userCertificate(key, entry.Username)
		if change != nil {
			change(cert)
		}
		return signCertificate(t, cert, ca)
	}
	for _, tc := range []struct {
		name string
		data []byte
		want string
	}{
		{"missing", nil, "cannot read"},
		{"empty", []byte{}, "invalid SSH"},
		{"malformed", []byte("invalid"), "invalid SSH"},
		{"trailing", append(signed(nil), "garbage"...), "invalid SSH"},
		{"leading", append([]byte("bad\n"), signed(nil)...), "invalid SSH"},
		{"multiple", append(signed(nil), signed(nil)...), "invalid SSH"},
		{"raw", ssh.MarshalAuthorizedKey(key), "expected SSH user"},
		{"host", signed(func(c *ssh.Certificate) { c.CertType = ssh.HostCert }), "expected SSH user"},
		{"mismatch", signed(func(c *ssh.Certificate) { c.Key = testSigner(t, testEd25519Key(t)).PublicKey() }), "does not match"},
		{"expired", signed(func(c *ssh.Certificate) { c.ValidBefore = uint64(time.Now().Unix()) }), "expired"},
		{"future", signed(func(c *ssh.Certificate) { c.ValidAfter = uint64(time.Now().Add(time.Minute).Unix()) }), "not yet valid"},
		{"principal", signed(func(c *ssh.Certificate) { c.ValidPrincipals = []string{"Fixture"} }), "principal"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := entry
			target.Certificate = filepath.Join(dir, tc.name)
			if tc.data != nil {
				if err := os.WriteFile(target.Certificate, tc.data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			signer, err := privateKeySigner(target)
			if signer != nil || err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), dir) {
				t.Fatalf("signer %T, error %v, want no signer and %q", signer, err, tc.want)
			}
		})
	}
}

func TestUserCertificateReload(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	host := testSigner(t, testEd25519Key(t))
	ca := testSigner(t, testEd25519Key(t))
	dir := t.TempDir()
	entry := registry.ServerEntry{
		Name: "fixture", Username: "fixture", Host: "127.0.0.1", Port: listener.Addr().(*net.TCPAddr).Port,
		PrivateKey: filepath.Join(dir, "key"), Certificate: filepath.Join(dir, "cert.pub"),
		HostKeyFingerprints: []string{ssh.FingerprintSHA256(host.PublicKey())},
	}
	client := testClient(t, config.Defaults())
	identity := writeIdentity(t, entry.PrivateKey)
	for serial := uint64(1); serial <= 3; serial++ {
		if serial == 3 {
			identity = writeIdentity(t, entry.PrivateKey)
		}
		cert := userCertificate(identity.PublicKey(), entry.Username)
		cert.Serial = serial
		cert.ValidPrincipals = []string{"other", entry.Username}
		if serial == 2 {
			cert.ValidPrincipals = nil
		}
		if err := os.WriteFile(entry.Certificate, signCertificate(t, cert, ca), 0600); err != nil {
			t.Fatal(err)
		}
		server := &ssh.ServerConfig{PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if _, ok := key.(*ssh.Certificate); !ok || !bytes.Equal(key.Marshal(), cert.Marshal()) {
				return nil, errors.New("expected current user certificate")
			}
			return nil, nil
		}}
		server.AddHostKey(host)
		done := make(chan error, 1)
		go func() {
			conn, err := listener.Accept()
			if err == nil {
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				var session *ssh.ServerConn
				session, _, _, err = ssh.NewServerConn(conn, server)
				if err == nil {
					_ = session.Wait()
				}
			}
			done <- err
		}()
		_, err := withSSH(t.Context(), client, entry, 5000, func(*ssh.Client) (bool, error) { return true, nil })
		if err != nil {
			t.Fatal(err)
		}
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}
