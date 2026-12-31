//go:build e2e && linux

package e2e

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"maps"
	"os"
	"testing"

	"github.com/nats-io/nkeys"
	"golang.org/x/crypto/ssh"
)

const (
	fixtureDir = "/fixture/"
	targetDir  = "/srv/e2e/"
	targetName = "fixture"
	wrongKey   = "wrong-pin"
	scripted   = "scripted"
	relay      = "relay"
	changed    = "changed"
	uploadDir  = targetDir + "files/uploads/"
	lines      = targetDir + "files/approved"
	auditName  = "WRITES"
	auditTopic = "e2e.audit.sshgw.write."
	releaseUID = 65532
)

const sshConfig = `Port 2222
ListenAddress 127.0.0.1
HostKey /fixture/ssh/host
AuthorizedKeysFile /fixture/ssh/authorized_keys
AllowUsers fixture
PermitRootLogin no
UsePAM no
PasswordAuthentication no
KbdInteractiveAuthentication no
DisableForwarding yes
Subsystem sftp internal-sftp
`

// Capture the target's clock and command at shell entry, before running it.
const sshShell = `#!/bin/sh
set -eu
printf '%s %s\n' "$(date +%s%N)" "$2" >> /srv/e2e/commands
if [ "$2" = "systemctl restart delayed.service" ]; then
    echo delayed >> /srv/e2e/files/approved
    while [ -e /srv/e2e/hold-command ]; do sleep 0.05; done
    exit 0
fi
if [ -e /srv/e2e/hold-exit ]; then
    /bin/sh "$@"
    # The relay drops the connection after promotion, before exit status.
    while [ -e /srv/e2e/hold-exit ]; do sleep 0.1; done
    exit 0
fi
exec /bin/sh "$@"
`

func TestPrepareFixtures(t *testing.T) {
	must(t, os.Mkdir(fixtureDir+"ssh", 0o755))
	host := sshKey(t, fixtureDir+"ssh/host", 0)
	client := sshKey(t, fixtureDir+"client", releaseUID)
	writeFile(t, fixtureDir+"ssh/authorized_keys", ssh.MarshalAuthorizedKey(client), 0o644, 0)
	writeFile(t, fixtureDir+"ssh/sshd_config", []byte(sshConfig), 0o644, 0)
	writeFile(t, fixtureDir+"ssh/shell", []byte(sshShell), 0o755, 0)

	upload := object{
		"name": targetName, "host": "127.0.0.1", "port": 2222, "username": "fixture",
		"privateKey": fixtureDir + "client", "hostKeyFingerprint": ssh.FingerprintSHA256(host),
		"writeRoots":  []string{targetDir + "files"},
		"uploadPaths": []string{uploadDir + "*"}, "uploadEventTarget": targetName,
	}
	registry, err := json.Marshal([]object{upload})
	must(t, err)
	writeFile(t, fixtureDir+"uploads.json", registry, 0o644, 0)

	var servers []object
	for name, port := range map[string]int{targetName: 2222, wrongKey: 2222, scripted: 2223, relay: 2224, changed: 2222} {
		server := maps.Clone(upload)
		server["name"], server["port"] = name, port
		if name == wrongKey {
			server["hostKeyFingerprint"] = "0000000000000000000000000000000000000000000000000000000000000000"
		}
		maps.Copy(server, object{
			"readFilePolicy": map[string]any{
				"allow": []string{targetDir + "**"}, "deny": []string{targetDir + "restricted.txt"},
			},
			"writable":   true,
			"writeUnits": []string{"fixture.service", "delayed.service"},
			"writeAllow": []string{"tee", "touch", "systemctl restart"},
			"writeRuns": []map[string]any{
				{"command": "tee", "effect": 2, "options": []string{"-a"}, "args": []string{targetDir + "files/writes"}},
				{"command": "systemctl restart", "effect": 2, "options": []string{}, "args": []string{"fixture.service"}},
			},
		})
		servers = append(servers, server)
	}
	registry, err = json.Marshal(servers)
	must(t, err)
	writeFile(t, fixtureDir+"servers.json", registry, 0o644, 0)
	for _, server := range servers {
		if server["name"] == changed {
			server["readFilePolicy"].(object)["deny"] = []string{targetDir + "restricted.txt", targetDir + "allowed.txt"}
		}
	}
	registry, err = json.Marshal(servers)
	must(t, err)
	writeFile(t, fixtureDir+"changed.json", registry, 0o644, 0)
	writeFile(t, fixtureDir+"site.json", []byte(`{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":[]}`), 0o644, 0)

	publisher, err := nkeys.CreateUser()
	must(t, err)
	defer publisher.Wipe()
	public, err := publisher.PublicKey()
	must(t, err)
	seed, err := publisher.Seed()
	must(t, err)
	defer clear(seed)
	writeFile(t, fixtureDir+"publisher.seed", seed, 0o600, releaseUID)
	writeFile(t, fixtureDir+"publisher.public", []byte(public), 0o644, 0)

	observer := randomToken()
	writeFile(t, fixtureDir+"observer-token", []byte(observer), 0o600, 0)
	writeFile(t, fixtureDir+"approver-token", []byte(randomToken()), 0o600, releaseUID)
	natsConfig := fmt.Sprintf(`
listen: 127.0.0.1:4222
jetstream { store_dir: "/tmp/jetstream" }
authorization {
  users: [
    { user: observer, password: %q },
    { nkey: %s, permissions: {
        publish: ["e2e.>", "$JS.API.STREAM.NAMES", "$JS.API.STREAM.INFO.WRITES"],
        subscribe: ["_INBOX.>"]
    }}
  ]
}
`, observer, public)
	writeFile(t, fixtureDir+"nats.conf", []byte(natsConfig), 0o600, 0)

	must(t, os.Mkdir(targetDir+"files", 0o777))
	must(t, os.Chmod(targetDir+"files", 0o777))
	must(t, os.Mkdir(uploadDir, 0o777))
	must(t, os.Chmod(uploadDir, 0o777))
	writeFile(t, lines, nil, 0o666, 0)
	writeFile(t, serviceLog, nil, 0o600, 0)
	writeFile(t, targetDir+"allowed.txt", []byte("read fixture\n"), 0o644, 0)
	writeFile(t, targetDir+"restricted.txt", []byte("restricted fixture\n"), 0o644, 0)
	writeFile(t, targetDir+"commands", nil, 0o666, 0)
	writeFile(t, targetDir+"files/writes", nil, 0o666, 0)
}

func randomToken() string {
	var b [32]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func sshKey(t *testing.T, path string, uid int) ssh.PublicKey {
	t.Helper()
	public, private, err := ed25519.GenerateKey(rand.Reader)
	must(t, err)
	key, err := ssh.MarshalPrivateKey(private, "e2e fixture")
	must(t, err)
	writeFile(t, path, pem.EncodeToMemory(key), 0o600, uid)
	sshPublic, err := ssh.NewPublicKey(public)
	must(t, err)
	return sshPublic
}

func writeFile(t *testing.T, path string, data []byte, mode os.FileMode, uid int) {
	t.Helper()
	must(t, os.WriteFile(path, data, mode))
	must(t, os.Chmod(path, mode))
	must(t, os.Chown(path, uid, uid))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
