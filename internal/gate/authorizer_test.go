package gate

import "testing"

type authorizationGroup struct {
	name     string
	want     Decision
	tier     *Tier
	commands []string
}

func TestCommandAuthorizerTests(t *testing.T) {
	groups := []authorizationGroup{
		{"Shared disclosure restrictions", DecisionDeny, nil, []string{
			"git -C /srv/example/widget remote -v",
			"headscale apikeys list",
			"headscale preauthkeys list",
			"uci show network",
			"uci export firewall",
			"wg",
			"wg show",
			"wg show wg0 peers",
			"/etc/init.d/tailscale restart",
			"/etc/init.d/tailscale reload",
			"headscale nodes register --key x",
			"headscale apikeys create",
			"headscale apikeys expire --prefix x",
			"headscale preauthkeys create",
			"wg set wg0 listen-port 51820",
			"podman exec example-coordinator env",
			"env",
		}},
		{"Reads_Allow", DecisionAllow, nil, []string{
			"systemctl status nats-server",
			"systemctl list-units --type=service --state=failed",
			"systemctl --no-pager list-units --all --type=service",
			"journalctl -u example-coordinator --no-pager -n 40",
			"journalctl -u nats-server --since \"2026-06-27 17:00\" --no-pager",
			"podman ps -a --format \"{{.Names}} {{.Status}}\"",
			"podman images --digests",
			"podman inspect systemd-example-app --format '{{.Image}}'",
			"docker ps --format '{{.Names}}'",
			"ps axo pcpu,pmem,comm --sort=-pcpu",
			"ls -la /opt/example-tools/forge-adapter",
			"git rev-parse HEAD",
			"ip route get 192.0.2.1",
			"ss -tlnp",
			"which python3 ffmpeg curl",
			"getent hosts api.anthropic.com",
			"nproc",
			"systemd-cgtop -bn1 --order=tasks",
			"curl -sS -m 6 http://192.0.2.138:8080/healthz",
			"skopeo inspect --raw docker://registry.example/example/gateway:latest",
		}},
		{"NewlyModelledReads_Allow", DecisionAllow, nil, []string{
			"strings /usr/local/bin/agentgateway",
			"xxd /etc/hostname",
			"od -c /etc/hostname",
			"zstdcat /data/gitea/actions_log/x/2389.log.zst",
			"rg -n \"error|warn\" /var/log/app.log",
			"apt-cache policy nginx",
			"ffprobe /data/media/clip.mp4",
			"journalctl -u foo --no-pager | sort | uniq -c",
			"ps aux | sort -rnk3 | head -5",
			"cat /proc/meminfo | cut -d: -f1",
		}},
		{"InterpretersAndWriteFlags_NotAutoAllowed", DecisionRequiresApproval, nil, []string{"sort -o /tmp/out.txt /var/log/app.log"}},
		{"InterpretersAndWriteFlags_NotAutoAllowed", DecisionDeny, nil, []string{"python3 /opt/x/script.py"}},
		{"InterpretersAndWriteFlags_NotAutoAllowed", DecisionDeny, nil, []string{"psql -c \"select 1\""}},
		{"PipedAndPermuted_Reads_Allow", DecisionAllow, nil, []string{
			"top -bn1 | head -25",
			"ps aux --sort=-%cpu | head -15",
			"journalctl -u example-coordinator --no-pager -n 40 | grep -iE \"error|exception\"",
			"systemctl list-unit-files --type=service | grep -E \"mcp\"",
			"journalctl -u foo -n 40 -r --no-pager",
			"journalctl --no-pager -r -n 40 -u foo",
		}},
		{"HeadscaleAndWhitelistCoverageGaps_Allow", DecisionAllow, nil, []string{
			"headscale version",
			"headscale nodes list",
			"headscale routes list",
			"headscale users list",
			"headscale policy get",
			"pwd",
			"uci get 'dhcp.@dnsmasq[0]'",
			"mwan3 status",
			"mwan3 interfaces",
			"mwan3 policies",
			"mwan3 use",
			"mwan3 rules",
			"opkg list-installed",
			"opkg info tailscale",
			"opkg list",
			"opkg whatdepends tailscale",
			"opkg search tailscale",
			"logread",
			"ifstatus wan",
			"/etc/init.d/dnsmasq status",
			"/etc/init.d/firewall status",
			"/etc/init.d/network status",
			"/etc/init.d/tailscale status",
			"pct list",
			"pct config 639",
			"pct status 639",
			"pct listsnapshot 639",
			"qm list",
			"qm config 100",
			"qm status 100",
		}},
		{"HeadscaleAndWhitelistCoverageGaps_RequireApproval", DecisionRequiresApproval, nil, []string{
			"headscale nodes delete 5",
			"headscale nodes expire 5",
			"headscale routes enable 3",
			"headscale routes delete 3",
			"headscale users create bob",
			"headscale users delete bob",
			"headscale policy set",
			"uci set network.example.ipaddr=198.51.100.1",
			"uci add firewall rule",
			"uci delete network.example",
			"uci commit network",
			"opkg install luci",
			"opkg remove luci",
			"/etc/init.d/dnsmasq restart",
			"/etc/init.d/firewall reload",
			"/etc/init.d/network restart",
			"pct exec 639 -- id",
			"pct enter 639",
			"pct destroy 639",
			"qm start 100",
			"qm destroy 100",
		}},
		{"Headscale_BareObjectNoAction_Denies", DecisionDeny, nil, []string{
			"headscale nodes",
		}},
		{"Writes_RequireApproval", DecisionRequiresApproval, nil, []string{
			"systemctl restart nats-server",
			"systemctl start workspace-service.service",
			"podman restart example-coordinator",
			"git commit -m wip",
			"git -C /srv/repo push origin main",
			"ip route add default via 192.0.2.1",
			"rm -f /tmp/x",
			"find /var/log -name '*.log' -delete",
			"curl -X POST http://192.0.2.121:9106/mcp",
			"curl -sO http://example/f",
			"wget --post-data=x http://h/",
			"nft list ruleset",
		}},
		{"SecretPaths_Deny", DecisionDeny, nil, []string{
			"cat /etc/workspace-api/api.env",
			"grep BRAIN_BEARER_TOKEN /etc/workspace-api/api.env",
			"cat /etc/mcp-gateway/virtualization-adapter.json",
			"cat /root/.ssh/id_ed25519",
			"head -5 /etc/example-indexer/config.env",
			"cat /var/lib/x/foo.seed",
			"journalctl -u x | grep -f /etc/agentgateway-watchdog/config.env",
		}},
		{"ShellConstructs_Deny", DecisionDeny, nil, []string{
			"ls; rm -rf /etc",
			"ls && reboot",
			"cat /etc/hostname > /tmp/x",
			"echo $(cat /etc/shadow)",
			"echo `id`",
			"systemctl status foo; systemctl restart foo",
			"cat \"$SECRET\"",
		}},
		{"UnknownVerb_Deny", DecisionDeny, nil, []string{
			"frobnicate --all",
			"xyzzy",
		}},
		{"Pipe_WithMutatingStage_RequiresApproval", DecisionRequiresApproval, nil, []string{
			"journalctl -u foo -n 5 | systemctl restart bar",
		}},
		{"Deny_DominatesApproval_WhenBoth", DecisionDeny, nil, []string{
			"rm -f /tmp/x | cat /root/.ssh/id_ed25519",
		}},
		{"EmptyPipelineStage_Denies", DecisionDeny, nil, []string{
			"ls | | wc -l",
		}},
		{"QuotedPipe_IsNotASeparator", DecisionAllow, nil, []string{
			"grep -E \"error|warn|fatal\" /var/log/app.log",
		}},
		{"SafeStreamRedirections_Allow", DecisionAllow, nil, []string{
			"systemctl is-active foo 2>/dev/null",
			"podman ps 2>/dev/null",
			"journalctl -u foo --no-pager 2>&1",
			"ls -la /opt >/dev/null",
			"journalctl -u foo 2>&1 | grep error",
			"systemctl status foo 2>/dev/null | head -5",
		}},
		{"FileRedirection_Deny", DecisionDeny, nil, []string{
			"cat /etc/hostname > /tmp/x",
			"echo hi >> /etc/motd",
			"ls 2>/tmp/err",
		}},
	}
	checkAuthorizationGroups(t, groups, 149)
}

func TestReversibilityTierTests(t *testing.T) {
	groups := []authorizationGroup{
		{"Shared disclosure restrictions", DecisionDeny, nil, []string{
			"wg set wg0 listen-port 51820",
			"headscale nodes register --key x",
			"env",
			"podman exec c env",
			"wg set wg0 listen-port 51820",
		}},
		{"Writes_StillRequireApproval_RegardlessOfTier", DecisionRequiresApproval, nil, []string{
			"systemctl restart nats-server",
			"systemctl start workspace-service.service",
			"podman restart example-coordinator",
			"mkdir /opt/newdir",
			"touch /var/run/flag",
			"ip route add default via 192.0.2.1",
			"uci set network.example.ipaddr=198.51.100.1",
			"git add -A",
			"zfs snapshot rpool/data@now",
			"pct start 639",
			"/etc/init.d/dnsmasq restart",
			"rm -f /tmp/x",
			"find /var/log -name '*.log' -delete",
			"systemctl stop nats-server",
			"systemctl disable nats-server",
			"podman rm example-coordinator",
			"pct destroy 639",
			"git -C /srv/repo push origin main",
			"curl -X POST http://192.0.2.121:9106/mcp",
			"uci delete network.example",
			"reboot",
			"apt install nginx",
		}},
		{"Reads_StillAllow", DecisionAllow, nil, []string{
			"systemctl status nats-server",
			"journalctl -u foo --no-pager | sort | uniq -c",
			"ls -la /opt/example-tools",
			"pct list",
		}},
		{"Denied_StillDeny", DecisionDeny, nil, []string{
			"cat /root/.ssh/id_ed25519",
			"ls; rm -rf /etc",
			"frobnicate --all",
		}},
		{"ReversibleWrites_AreTaggedReversible", DecisionRequiresApproval, tierPointer(TierWriteReversible), []string{
			"systemctl start foo",
			"systemctl restart foo",
			"systemctl reload foo",
			"systemctl enable foo",
			"systemctl unmask foo",
			"podman start c",
			"podman restart c",
			"podman create --name c img",
			"podman pull img",
			"docker start c",
			"mkdir /opt/x",
			"touch /tmp/x",
			"ip route add default via 192.0.2.1",
			"ip addr add 198.51.100.5/24 dev eth0",
			"uci set network.example.ipaddr=198.51.100.1",
			"uci commit network",
			"uci revert network",
			"git add -A",
			"git fetch origin",
			"git clone https://h/r",
			"git stash",
			"git commit -m wip",
			"zfs create rpool/data/x",
			"zfs snapshot rpool/data@s",
			"zpool scrub rpool",
			"pct start 639",
			"pct snapshot 639 pre",
			"qm start 100",
			"tailscale up",
			"/etc/init.d/firewall restart",
			"headscale users create bob",
			"headscale routes enable 3",
		}},
		{"IrreversibleWrites_AreTaggedIrreversible", DecisionRequiresApproval, tierPointer(TierWriteIrreversible), []string{
			"rm -rf /tmp/x",
			"mv /a /b",
			"cp /a /b",
			"dd if=/dev/zero of=/tmp/disk.img",
			"mkfs /tmp/disk.img",
			"reboot",
			"apt install nginx",
			"pip install requests",
			"useradd bob",
			"nft list ruleset",
			"iptables -F",
			"sed -i s/a/b/ /etc/hosts",
			"systemctl stop foo",
			"systemctl disable foo",
			"systemctl mask foo",
			"systemctl kill foo",
			"podman rm c",
			"podman push img",
			"podman prune",
			"docker rmi img",
			"ip route del default",
			"ip link set eth0 down",
			"uci delete network.example",
			"git push origin main",
			"git clean -fd",
			"git reset --hard HEAD~1",
			"zfs destroy rpool/data@s",
			"zfs rollback rpool/data@s",
			"zpool destroy rpool",
			"pct destroy 639",
			"pct exec 639 -- id",
			"pct enter 639",
			"qm destroy 100",
			"opkg install luci",
			"tailscale down",
			"tailscale logout",
			"headscale nodes delete 5",
			"headscale routes disable 3",
			"headscale policy set",
			"skopeo copy a b",
			"nats pub subj hi",
			"ipmitool power off",
			"find /var/log -name '*.log' -delete",
			"find /var/log -name '*.log' -fprint /tmp/list",
			"curl -X POST http://h/",
			"curl -d x http://h/",
			"curl -T file http://h/",
			"curl -o /tmp/f http://h/",
			"wget --post-data=x http://h/",
			"sort -o /tmp/out.txt /var/log/app.log",
		}},
		{"Reads_AreTaggedRead", DecisionAllow, tierPointer(TierRead), []string{
			"systemctl status nats-server",
			"ls -la /opt",
			"journalctl -u foo --no-pager | grep err",
			"podman ps -a",
			"git branch --show-current",
			"pct config 639",
		}},
		{"Denies_AreTaggedUnknown", DecisionDeny, tierPointer(TierUnknown), []string{
			"cat /root/.ssh/id_ed25519",
			"ls; rm -rf /etc",
			"frobnicate --all",
			"",
		}},
		{"Pipe_WithIrreversibleStage_IsIrreversible", DecisionRequiresApproval, tierPointer(TierWriteIrreversible), []string{
			"systemctl restart foo | rm -f /tmp/x",
		}},
	}
	checkAuthorizationGroups(t, groups, 127)
}

func checkAuthorizationGroups(t *testing.T, groups []authorizationGroup, wantCount int) {
	t.Helper()
	policy, err := NewReadFilePolicy(nil)
	if err != nil {
		t.Fatal(err)
	}
	auth := NewAuthorizer(policy)
	var count int
	for _, group := range groups {
		for _, command := range group.commands {
			count++
			got := auth.Authorize(command)
			if got.Decision != group.want {
				t.Errorf("%s: %q decision = %v, want %v", group.name, command, got.Decision, group.want)
			}
			if group.tier != nil && got.Tier != *group.tier {
				t.Errorf("%s: %q tier = %v, want %v", group.name, command, got.Tier, *group.tier)
			}
		}
	}
	if count != wantCount {
		t.Errorf("ran %d ported cases, want %d", count, wantCount)
	}
	t.Logf("%d ported command cases", count)
}

func tierPointer(t Tier) *Tier { return &t }

func TestReversibilityTierLabels(t *testing.T) {
	for _, tc := range []struct {
		tier  Tier
		label string
	}{
		{TierRead, "read"},
		{TierWriteReversible, "write-reversible"},
		{TierWriteIrreversible, "write-irreversible"},
		{TierUnknown, "unknown"},
	} {
		if got := TierLabel(tc.tier); got != tc.label {
			t.Errorf("TierLabel(%v) = %q, want %q", tc.tier, got, tc.label)
		}
	}
}

func TestUninitializedAuthorizationRefuses(t *testing.T) {
	if (Result{}).Decision != DecisionDeny {
		t.Fatal("zero result permits execution")
	}
	if result := NewAuthorizer(nil).Authorize("ls"); result.Decision != DecisionDeny {
		t.Fatalf("nil policy allowed a command: %+v", result)
	}
	if _, refusal := (*ReadFilePolicy)(nil).Evaluate("/tmp/log"); refusal == "" {
		t.Fatal("nil policy allowed a read")
	}
}
