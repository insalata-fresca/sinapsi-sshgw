package sshclient

import (
	"encoding/json"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"golang.org/x/crypto/ssh"
)

func fixtureEntry(t *testing.T, addresses []string) registry.ServerEntry {
	t.Helper()
	raw, err := json.Marshal(append([]string{}, addresses...))
	if err != nil {
		t.Fatal(err)
	}
	site, err := registry.ParseSite([]byte(`{"excludedServerNames":[],"excludedAddresses":` + string(raw) + `,"deniedWords":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	reg, err := site.ParseJSON([]byte(`[{"name":"fixture","username":"fixture"}]`))
	if err != nil {
		t.Fatal(err)
	}
	return reg.All()[0]
}

func TestDialExclusions(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	keyPath := filepath.Join(t.TempDir(), "fixture")
	writeIdentity(t, keyPath)
	c := testClient(t, config.Defaults())
	for _, entry := range []registry.ServerEntry{
		fixtureEntry(t, []string{"127.0.0.1", "::1"}),
		{Name: "fixture", Username: "fixture"},
	} {
		entry.Host = "127.0.0.1"
		entry.Port = listener.Addr().(*net.TCPAddr).Port
		entry.PrivateKey = keyPath
		_, err := withSSH(t.Context(), c, entry, 500, func(*ssh.Client) (bool, error) { return true, nil })
		if err == nil || !strings.Contains(err.Error(), "blocked SSH address") {
			t.Errorf("unexpected dial result: %v", err)
		}
	}
	if err := listener.SetDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	conn, err := listener.Accept()
	if err == nil {
		conn.Close()
		t.Fatal("accepted excluded connection")
	}
	if e, ok := err.(net.Error); !ok || !e.Timeout() {
		t.Fatal(err)
	}
}
