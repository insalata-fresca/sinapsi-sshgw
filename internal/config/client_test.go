//go:build unix

package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
)

const clientToken = "client-fixture-token"

func TestClientFromEnvironment(t *testing.T) {
	dir := t.TempDir()
	file := func(name, body string, mode os.FileMode) string {
		path := filepath.Join(dir, name)
		if err := errors.Join(os.WriteFile(path, []byte(body), 0600), os.Chmod(path, mode)); err != nil {
			t.Fatal(err)
		}
		return path
	}
	good := file("good", clientToken+"\n", 0600)
	link, pipe := filepath.Join(dir, "link"), filepath.Join(dir, "pipe")
	if err := errors.Join(os.Symlink(good, link), syscall.Mkfifo(pipe, 0600)); err != nil {
		t.Fatal(err)
	}
	type env = map[string]string
	for name, tt := range map[string]struct {
		env    env
		caller string // empty: refused, or off without a problem
		want   []string
	}{
		"off":                 {env{}, "", nil},
		"off with identity":   {env{identityPeerEnv: "192.0.2.1"}, "", nil},
		"default caller":      {env{clientTokenFileEnv: good}, "local-operator", nil},
		"named caller":        {env{clientTokenFileEnv: good, clientCallerEnv: "alice@desk"}, "alice@desk", nil},
		"mode 0400":           {env{clientTokenFileEnv: file("0400", clientToken, 0400)}, "local-operator", nil},
		"shortest":            {env{clientTokenFileEnv: file("16", strings.Repeat("t", 16)+"\r\n", 0600)}, "local-operator", nil},
		"longest":             {env{clientTokenFileEnv: file("4096", strings.Repeat("t", 4096)+"\r\n", 0600)}, "local-operator", nil},
		"empty identity":      {env{clientTokenFileEnv: good, identityPeerEnv: "", identityRoleEnv: ""}, "local-operator", nil},
		"other approver":      {env{clientTokenFileEnv: good, approverTokenFileEnv: file("other", "approver-fixture-token", 0600)}, "local-operator", nil},
		"empty setting":       {env{clientTokenFileEnv: ""}, "", []string{clientTokenFileEnv}},
		"caller alone":        {env{clientCallerEnv: "alice"}, "", []string{clientCallerEnv, clientTokenFileEnv}},
		"empty caller":        {env{clientTokenFileEnv: good, clientCallerEnv: ""}, "", []string{clientCallerEnv}},
		"caller with space":   {env{clientTokenFileEnv: good, clientCallerEnv: "private marker"}, "", []string{clientCallerEnv}},
		"caller with comma":   {env{clientTokenFileEnv: good, clientCallerEnv: "private,marker"}, "", []string{clientCallerEnv}},
		"caller not ASCII":    {env{clientTokenFileEnv: good, clientCallerEnv: "é"}, "", []string{clientCallerEnv}},
		"caller too long":     {env{clientTokenFileEnv: good, clientCallerEnv: strings.Repeat("a", 257)}, "", []string{clientCallerEnv}},
		"caller is the token": {env{clientTokenFileEnv: good, clientCallerEnv: "a" + clientToken}, "", []string{clientCallerEnv}},
		"missing":             {env{clientTokenFileEnv: filepath.Join(dir, "private-marker")}, "", []string{clientTokenFileEnv}},
		"symlink":             {env{clientTokenFileEnv: link}, "", []string{clientTokenFileEnv, "symlink"}},
		"directory":           {env{clientTokenFileEnv: dir}, "", []string{clientTokenFileEnv, "regular"}},
		"pipe":                {env{clientTokenFileEnv: pipe}, "", []string{clientTokenFileEnv, "regular"}},
		"group readable":      {env{clientTokenFileEnv: file("0640", clientToken, 0640)}, "", []string{clientTokenFileEnv, "0600 or 0400"}},
		"world readable":      {env{clientTokenFileEnv: file("0604", clientToken, 0604)}, "", []string{clientTokenFileEnv, "0600 or 0400"}},
		"executable":          {env{clientTokenFileEnv: file("0700", clientToken, 0700)}, "", []string{clientTokenFileEnv, "0600 or 0400"}},
		"too short":           {env{clientTokenFileEnv: file("15", strings.Repeat("t", 15), 0600)}, "", []string{clientTokenFileEnv, "16 to 4096"}},
		"too long":            {env{clientTokenFileEnv: file("4097", strings.Repeat("t", 4097), 0600)}, "", []string{clientTokenFileEnv, "16 to 4096"}},
		"far too long":        {env{clientTokenFileEnv: file("9000", strings.Repeat("t", 9000), 0600)}, "", []string{clientTokenFileEnv, "16 to 4096"}},
		"space":               {env{clientTokenFileEnv: file("space", clientToken+" x", 0600)}, "", []string{clientTokenFileEnv}},
		"comma":               {env{clientTokenFileEnv: file("comma", clientToken+",x", 0600)}, "", []string{clientTokenFileEnv}},
		"two lines":           {env{clientTokenFileEnv: file("lines", clientToken+"\n\n", 0600)}, "", []string{clientTokenFileEnv}},
		"not ASCII":           {env{clientTokenFileEnv: file("utf8", clientToken+"é", 0600)}, "", []string{clientTokenFileEnv}},
		"peer":                {env{clientTokenFileEnv: good, identityPeerEnv: "127.0.0.1"}, "", []string{"conflicts", identityPeerEnv}},
		"caller header":       {env{clientTokenFileEnv: good, identityCallerHeaderEnv: "X-Caller"}, "", []string{"conflicts", identityCallerHeaderEnv}},
		"role header":         {env{clientTokenFileEnv: good, identityRoleHeaderEnv: "X-Role"}, "", []string{"conflicts", identityRoleHeaderEnv}},
		"role":                {env{clientTokenFileEnv: good, identityRoleEnv: "operator"}, "", []string{"conflicts", identityRoleEnv}},
	} {
		t.Run(name, func(t *testing.T) {
			var list []string
			for key, value := range tt.env {
				t.Setenv(key, value)
				list = append(list, key+"="+value)
			}
			if err := CheckEnvironment(list); err != nil {
				t.Fatal(err)
			}
			client, err := ClientFromEnvironment()
			if client.Caller() != tt.caller || client.Enabled() != (tt.caller != "") || (err != nil) != (tt.want != nil) {
				t.Fatal(client.Caller(), err)
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("missing %q in %v", want, err)
				}
			}
			if err != nil {
				for _, secret := range []string{clientToken, "private", dir, "tttt", "127.0.0.1"} {
					if strings.Contains(err.Error(), secret) {
						t.Error("an error shows a value")
					}
				}
			}
		})
	}
	// There is no setting for the token itself.
	if err := CheckEnvironment([]string{"SSHGW_CLIENT_TOKEN=" + clientToken}); err == nil || strings.Contains(err.Error(), clientToken) {
		t.Fatal(err)
	}
}

func TestClientApprover(t *testing.T) {
	t.Setenv(approverEnv, "http")
	t.Setenv(approverURLEnv, "http://127.0.0.1:9214")
	t.Setenv(approverTokenFileEnv, "/run/secrets/approver")
	if _, err := ApproverFromEnvironment(); err == nil || !strings.Contains(err.Error(), clientTokenFileEnv) {
		t.Fatal(err)
	}
	t.Setenv(clientTokenFileEnv, "/run/secrets/client")
	if a, err := ApproverFromEnvironment(); err != nil || !a.HTTP || a.Identity != (Identity{}) {
		t.Fatal(a, err)
	}
	t.Setenv(identityPeerEnv, "127.0.0.1")
	if _, err := ApproverFromEnvironment(); err == nil {
		t.Fatal("accepted a partial identity")
	}
}

// The check uses the credential that the approver client loaded, whatever its
// file holds before or after.
func TestClientCheckApprover(t *testing.T) {
	const other = "approver-fixture-token"
	for name, tt := range map[string]struct {
		loaded, caller string
		want           []string
	}{
		"different":              {other, "alice", nil},
		"same token":             {clientToken, "alice", []string{clientTokenFileEnv, approverTokenFileEnv, "different"}},
		"inside client token":    {clientToken[:16], "alice", []string{clientTokenFileEnv, approverTokenFileEnv}},
		"caller is the token":    {other, other, []string{clientCallerEnv}},
		"caller holds the token": {other, "a" + other + "b", []string{clientCallerEnv}},
	} {
		t.Run(name, func(t *testing.T) {
			client, err := NewClient(tt.caller, clientToken)
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(t.TempDir(), "approver")
			if err := os.WriteFile(file, []byte(tt.loaded), 0600); err != nil {
				t.Fatal(err)
			}
			a, err := approver.NewHTTP("http://127.0.0.1:9214", file)
			if err != nil {
				t.Fatal(err)
			}
			for _, rotated := range []string{tt.loaded, clientToken, "rotated-fixture-token"} {
				if err := os.WriteFile(file, []byte(rotated), 0600); err != nil {
					t.Fatal(err)
				}
				err := client.CheckApprover(a)
				if (err != nil) != (tt.want != nil) {
					t.Fatal(err)
				}
				for _, want := range tt.want {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("missing %q in %v", want, err)
					}
				}
				if err != nil && (strings.Contains(err.Error(), tt.loaded) || strings.Contains(err.Error(), clientToken)) {
					t.Error("an error shows a token")
				}
			}
			if err := (Client{}).CheckApprover(a); err != nil {
				t.Error("checked without a client", err)
			}
		})
	}
}

func TestClientToken(t *testing.T) {
	client, err := NewClient("alice", clientToken)
	if err != nil {
		t.Fatal(err)
	}
	if !client.Verify(clientToken) || !client.CarriesToken("echo "+clientToken+"x") || client.CarriesToken("echo client-fixture") {
		t.Fatal("wrong token check")
	}
	for _, wrong := range []string{"", clientToken[1:], clientToken + "x", strings.ToUpper(clientToken)} {
		if client.Verify(wrong) || (Client{}).Verify(wrong) {
			t.Fatal("accepted", wrong)
		}
	}
	if (Client{}).CarriesToken("") || (Client{}).CarriesToken("text") {
		t.Fatal("no client, no token")
	}
	for _, format := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%d"} {
		for _, value := range []any{client, &client, struct{ C any }{client}} {
			if text := fmt.Sprintf(format, value); strings.Contains(text, clientToken) || strings.Contains(text, fmt.Sprintf("%x", clientToken)) {
				t.Error(format, "shows the token")
			}
		}
	}
	for addr, valid := range map[string]bool{
		"127.0.0.1:9204": true, "[::1]:9204": true, "127.0.0.1:0": true,
		":9204": false, "0.0.0.0:9204": false, "[::]:9204": false, "localhost:9204": false, "192.0.2.1:9204": false,
		"127.0.0.2:9204": false, "[::ffff:127.0.0.1]:9204": false, "[::1%lo]:9204": false, "127.1:9204": false, "127.0.0.1": false, "": false,
	} {
		if err := client.CheckListener(addr); (err == nil) != valid {
			t.Error(addr, err)
		}
		if err := (Client{}).CheckListener(addr); err != nil {
			t.Error("restricted a listener without a client", err)
		}
	}
}
