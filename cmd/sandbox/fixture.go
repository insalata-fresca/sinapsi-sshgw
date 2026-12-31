//go:build linux

package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"os/user"
	"strconv"

	"golang.org/x/crypto/ssh"
)

const (
	root        = "/sandbox"
	sshDir      = root + "/ssh"
	gatewayDir  = root + "/gateway"
	approverDir = root + "/approver"
	auditDir    = gatewayDir + "/audit"
	auditFile   = auditDir + "/write-audit.jsonl"
	targetDir   = "/srv/sandbox"
	noteFile    = targetDir + "/note.txt"

	serverName = "sandbox"
	sshAddr    = "127.0.0.1:2222"
	sshUser    = "demo"
)

const sshdConfig = `Port 2222
ListenAddress 127.0.0.1
HostKey /sandbox/ssh/host
AuthorizedKeysFile /sandbox/ssh/authorized_keys
AllowUsers demo
PermitRootLogin no
UsePAM no
PasswordAuthentication no
KbdInteractiveAuthentication no
DisableForwarding yes
Subsystem sftp internal-sftp
LogLevel VERBOSE
`

type account struct{ uid, gid int }

type fixture struct {
	gateway, approver     account
	clientToken, operator string
}

func logFile(name string) string { return root + "/" + name + ".log" }

// prepare generates every credential of the demo. Each service gets only the
// files it needs, in a directory that the other accounts cannot enter.
func prepare() (fixture, error) {
	f := fixture{clientToken: rand.Text(), operator: rand.Text()}
	var demo account
	var err error
	for name, dest := range map[string]*account{"gateway": &f.gateway, "approver": &f.approver, sshUser: &demo} {
		if *dest, err = lookup(name); err != nil {
			return f, err
		}
	}
	for _, dir := range []struct {
		path  string
		mode  os.FileMode
		owner account
	}{
		{root, 0o755, account{}},
		{sshDir, 0o755, account{}},
		{"/run/sshd", 0o755, account{}},
		{gatewayDir, 0o700, f.gateway},
		{auditDir, 0o700, f.gateway},
		{approverDir, 0o700, f.approver},
		{targetDir, 0o755, demo},
	} {
		if err := errors.Join(os.MkdirAll(dir.path, dir.mode), os.Chmod(dir.path, dir.mode),
			os.Chown(dir.path, dir.owner.uid, dir.owner.gid)); err != nil {
			return f, err
		}
	}

	hostKey, hostPublic, err := newKey()
	if err != nil {
		return f, err
	}
	loginKey, loginPublic, err := newKey()
	if err != nil {
		return f, err
	}
	servers, err := json.MarshalIndent([]map[string]any{{
		"name": serverName, "host": "127.0.0.1", "port": 2222, "username": sshUser,
		"privateKey":         gatewayDir + "/id_ed25519",
		"hostKeyFingerprint": ssh.FingerprintSHA256(hostPublic),
		"readFilePolicy":     map[string][]string{"allow": {targetDir + "/**"}, "deny": {}},
		// tee may write below one folder. Without a writeRuns entry each
		// such write needs an approval.
		"writable": true, "writeRoots": []string{targetDir}, "writeUnits": []string{},
		"writeAllow": []string{"tee"}, "writeRuns": []any{},
	}}, "", "  ")
	if err != nil {
		return f, err
	}
	machineToken := rand.Text()
	for _, file := range []struct {
		path  string
		data  []byte
		mode  os.FileMode
		owner account
	}{
		{sshDir + "/host", hostKey, 0o600, account{}},
		{sshDir + "/authorized_keys", ssh.MarshalAuthorizedKey(loginPublic), 0o644, account{}},
		{sshDir + "/sshd_config", []byte(sshdConfig), 0o644, account{}},
		{gatewayDir + "/id_ed25519", loginKey, 0o600, f.gateway},
		{gatewayDir + "/servers.json", servers, 0o600, f.gateway},
		{gatewayDir + "/site.json", []byte(`{"excludedServerNames":[],"excludedAddresses":[],"deniedWords":[]}`), 0o600, f.gateway},
		{gatewayDir + "/client-token", []byte(f.clientToken), 0o600, f.gateway},
		{gatewayDir + "/approver-token", []byte(machineToken), 0o600, f.gateway},
		{approverDir + "/gateway-token", []byte(machineToken), 0o600, f.approver},
		{approverDir + "/operator", []byte(f.operator), 0o600, f.approver},
		{noteFile, nil, 0o644, demo},
	} {
		if err := errors.Join(os.WriteFile(file.path, file.data, file.mode),
			os.Chown(file.path, file.owner.uid, file.owner.gid)); err != nil {
			return f, err
		}
	}
	return f, nil
}

func lookup(name string) (account, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return account{}, err
	}
	uid, uidErr := strconv.Atoi(u.Uid)
	gid, gidErr := strconv.Atoi(u.Gid)
	return account{uid, gid}, errors.Join(uidErr, gidErr)
}

func newKey() ([]byte, ssh.PublicKey, error) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, err
	}
	block, err := ssh.MarshalPrivateKey(private, "sandbox")
	if err != nil {
		return nil, nil, err
	}
	sshPublic, err := ssh.NewPublicKey(public)
	return pem.EncodeToMemory(block), sshPublic, err
}
