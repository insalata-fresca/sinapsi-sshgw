package sshgw

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/nats-io/nkeys"
)

// Use the published blocks directly so a change to an example gets checked.
func checkUpgradeExamples(t *testing.T, run func(string, bool, []string, ...string), site, settings string) {
	data, err := os.ReadFile("../../docs/upgrading.md")
	if err != nil {
		t.Fatal(err)
	}
	guide, _, _ := strings.Cut(string(data), "## To v0.3.1")
	var servers []string
	var env string
	for i, block := range strings.Split(guide, "```") {
		if i%2 == 0 {
			continue
		}
		kind, body, _ := strings.Cut(block, "\n")
		switch kind {
		case "json":
			servers = append(servers, strings.TrimSpace(body))
		case "text":
			env = strings.TrimSpace(body)
		default:
			t.Fatalf("unchecked example %q", kind)
		}
	}
	if len(servers) != 5 || env == "" {
		t.Fatal("expected five JSON blocks and upload settings")
	}
	for i, paths := range [][]string{
		// Every place that v0.3.1 refused on a server that writes.
		{"/etc/cron.d", "/etc/cron.daily", "/etc/pve", "/etc/systemd", "/var/lib/apt", "/var/lib/ceph", "/var/lib/cloud", "/var/lib/containers/storage/volumes",
			"/var/lib/docker/containers", "/var/lib/docker/volumes", "/var/lib/dpkg", "/var/lib/extrausers", "/var/lib/headscale", "/var/lib/iptables", "/var/lib/kubelet",
			"/var/lib/libvirt", "/var/lib/lxc", "/var/lib/lxcfs", "/var/lib/mysql", "/var/lib/netbird", "/var/lib/polkit-1", "/var/lib/postgresql", "/var/lib/pve-manager",
			"/var/lib/rancher", "/var/lib/systemd", "/var/lib/tailscale", "/var/lib/ufw", "/var/lib/vz", "/var/lib/zerotier-one",
			"/srv/demo/hooks", "/srv/demo/snippets", "/srv/demo/bin", "/srv/demo/sbin"},
		{"/srv/demo/status.db", "/srv/demo/status.sqlite", "/srv/demo/state", "/srv/other"},
	} {
		raw := `[{"name":"default","writeDenyTokens":[],` + strings.TrimPrefix(servers[i], "{") + "]"
		reg, err := testSite(t).ParseJSON([]byte(raw))
		if err != nil {
			t.Fatal(err)
		}
		f := &fakeTransport{}
		tools, err := testGateway(t, reg, f, config.Defaults(), false, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			for _, suffix := range []string{"", "/note"} {
				// What is in bin and sbin could be read with v0.3.1 too.
				if suffix != "" && (i == 1 && strings.Contains(path, "status.") || strings.HasSuffix(path, "bin")) {
					continue
				}
				cmd := "cat " + path + suffix
				out, _ := callTool(t, tools, "execute-command", `{"cmd":`+quote(cmd)+`}`)
				if out["ok"] != false || len(f.calls) > 0 {
					t.Fatal(cmd, out)
				}
			}
		}
		out, _ := callTool(t, tools, "execute-command", `{"cmd":"cat /srv/demo/note"}`)
		if out["ok"] != true || len(f.calls) != 1 {
			t.Fatal(out)
		}
	}
	run(servers[2], true, nil, "no command can write without a ticket")
	run(servers[3], true, nil, `sample "touch /srv/demo/status" runs without asking`)

	key, err := nkeys.CreateUser()
	if err != nil {
		t.Fatal(err)
	}
	defer key.Wipe()
	seed, err := key.Seed()
	if err != nil {
		t.Fatal(err)
	}
	defer clear(seed)
	path := filepath.Join(t.TempDir(), "fixture.seed")
	if err := os.WriteFile(path, seed, 0600); err != nil {
		t.Fatal(err)
	}
	public, err := key.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	env = strings.NewReplacer("./site.json.example", site, "./servers.json", settings, "/etc/sshgw/keys/publisher.seed", path, "PUBLIC_USER_KEY", public).Replace(env)
	run(servers[4], true, strings.Split(env, "\n"), "audit: nats (jetstream)", `uploadPaths[0] "/srv/demo/note": runs without asking`)
	if line, err := checkLine(t, servers[4]); err != nil || strings.Contains(line, "no host key pin") || !strings.Contains(line, "runs without asking") {
		t.Fatal(line, err)
	}
}
