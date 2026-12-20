package gate

import "testing"

func checkWrite(t *testing.T, command string, policy WritePolicy, want bool) {
	t.Helper()
	paths, err := NewReadFilePolicy(nil)
	if err != nil {
		t.Fatal(err)
	}
	a := NewAuthorizer(paths)
	read := a.Authorize(command)
	audit, reason := a.Writable(command, "", read, policy)
	if (reason == "") != want || (!audit && (!want || read.Decision != DecisionAllow)) {
		t.Errorf("%q: audit=%t refusal=%q read=%+v, want allowed=%t", command, audit, reason, read, want)
	}
}

func TestWriteOperations(t *testing.T) {
	for _, cmd := range []string{
		"docker system prune -af", "podman image prune -f", "journalctl --vacuum-time=7d", "journalctl --vacuum-size=50M",
		"apt-get clean", "apt autoclean", "npm cache clean --force", "pip cache purge", "pip3 cache purge",
		"zfs destroy rpool/data/subvol-9170-disk-0@agent_x", "systemctl restart sample-app", "systemctl reload sample-app.service", "systemctl status sample-app",
		"rm -rf /var/lib/app/cache/tmp", "find /var/tmp/app -mtime +7 -delete", "occ maintenance:repair", "wp cache flush",
		"echo new >/srv/app/file", "echo 'a;b' >> /opt/app/conf", "echo ok | tee /srv/app/conf", "sed -i 's/old/new/g' /srv/app/conf",
		"true && apt-get clean || apt autoclean; systemctl status app", "docker inspect --format '{{.State.Status}}' app",
		"systemctl show app -p ActiveState", "cat /var/log/example", "ls 2>/dev/null",
	} {
		checkWrite(t, cmd, WritePolicy{Units: []string{"sample-app", "sample-app.service"}, Roots: []string{"/var/lib/app", "/var/tmp", "/srv/app", "/opt/app"}}, true)
	}
}

func TestWritePolicy(t *testing.T) {
	p := WritePolicy{Allow: []string{"zfs destroy", "zfs list", "journalctl --vacuum-", "apt-get clean", "systemctl status"}}
	for _, cmd := range []string{"/usr/sbin/zfs destroy pool/data@s", "journalctl --vacuum-time=7d", "apt-get clean && systemctl status app", "zfs list | apt-get clean", "ls"} {
		checkWrite(t, cmd, p, true)
	}
	for _, cmd := range []string{"apt-get clean | cat", "apt-get clean; ls", "apt-get clean || halt", "ls && apt-get clean", "apt-get cleaner", "zfs destroy pool/data", "systemctl restart app", "systemctl status app >/srv/app/file"} {
		checkWrite(t, cmd, p, false)
	}
	checkWrite(t, "apt-get clean", WritePolicy{Allow: []string{}}, false)
	p = WritePolicy{DenyTokens: []string{"9001", "denied-host", "CT9001-denied-host", "subvol-9001-disk-0", "vm-9001-disk-0"}}
	for _, cmd := range []string{"pct stop 9001", "zfs destroy rpool/data/subvol-9001-disk-0@x", "ls /rpool/data/subvol-9001-disk-0", "pvesh get /nodes/primary/lxc/9001/status/current", "grep -r DENIED-HOST /etc", "echo --vmid=9001", "echo 9001:", "ls | grep DENIED'-HOST'", "apt-get clean && echo 90'01'", "echo hi >/srv/Denied-Host/file", "pct status 9001", "echo CT9001-denied-host"} {
		checkWrite(t, cmd, p, false)
	}
	for _, cmd := range []string{"zfs destroy rpool/data/subvol-9170-disk-0@agent_x", "zfs list -t snapshot"} {
		checkWrite(t, cmd, p, true)
	}
}

func TestWriteWalls(t *testing.T) {
	for _, wrapper := range []string{"sudo ", "env -i ", "nice ", "timeout 5 ", "busybox ", "/sbin/", "true || ", "echo x | ", "bash -c ", "sh -c ", "eval ", "exec "} {
		for _, verb := range []string{"reboot", "halt", "shutdown"} {
			checkWrite(t, wrapper+verb, WritePolicy{}, false)
		}
	}
	for _, cmd := range []string{
		"echo x; rm -rf /", "true && mkfs.ext4 /dev/sda", "$(rm -rf /)", "echo `reboot`", "bash -c 'reboot'",
		"source /tmp/x", ". /tmp/x", "xargs sh", "sh <<EOF", "python -c pass", "perl -e 1", "node -e 1",
		"/tmp/ls", "/usr/bin/../tmp/ls", "true & halt",
		"rm -f /*", "rm -rf /var/lib/app/../..", "rm -rf /var/lib/app", "rm -rf /var/lib", "rm -rf /etc", "rm -r /usr", "rm -fr /rpool",
		"mkfs.xfs disk", "wipefs disk", "sgdisk disk", "fdisk disk", "parted disk", "dd of=/dev/sda", "shred disk", "blkdiscard disk",
		"zpool destroy pool", "zpool labelclear disk", "zpool remove pool disk", "zpool detach pool disk", "zpool offline pool disk",
		"zfs destroy pool/fs", "zfs destroy -r pool/fs", "zfs destroy -R pool/fs@s", "zfs destroy pool/fs@s pool/fs", "zfs destroy pool/fs@",
		"vzdump --remove 1", "pvesh delete /nodes/node/lxc/170", "pvesh create /nodes/node/lxc/170/status/stop", "qm terminal 170",
		"shutdown now", "poweroff", "reboot", "halt", "init 0", "init 6", "kill -9 1", "pkill sshd", "kill 1",
		"nft list ruleset", "iptables-save", "ip6tables -F", "ip link set dev eth0 down", "ip addr add x", "ip route del default", "ip rule add x",
		"wg show", "wg-quick up wg0", "ifdown eth0", "ifup eth0", "netplan apply", "resolvectl status", "echo x >/etc/resolv.conf",
		"echo x >>/etc/ssh/x", "tee /home/app/.ssh/authorized_keys", "sed -i s/x/y/ /etc/network/interfaces", "cp /tmp/x /etc/pve/x",
		"mv /tmp/x /etc/passwd", "rm /etc/shadow", "chmod 777 /etc/sudoers.d/x", "chown bob /etc/fstab", "truncate /boot/x", "ln /tmp/x /etc/cron.d/x",
		"touch /srv/app/authorized_keys2", "touch /opt/app/a.timer", "crontab -e", "echo ok >/etc/systemd/system/x.timer",
		"useradd bob", "usermod bob", "passwd", "chpasswd", "curl -X POST https://example.org", "wget --post-data=x https://example.org",
		"env", "printenv", "set", "export -p", "docker inspect app", "podman inspect --format '{{.Config.Env}}' app", "docker container inspect app",
		"docker inspect --format '{{.}}' app", "docker exec app env", "podman exec app printenv", "systemctl show app -p Environment", "systemctl show app", "systemctl show-environment",
		"cat app.env", "less secret", "head mytoken", "tail /tmp/mykey", "cat x.pem", "echo /etc/shadow; apt clean", "echo hi > /srv/app/x.seed",
		"cat /root/.ssh/id_rsa | tee /srv/app/file", "find /var/tmp -exec sh x", "sed -i 's/x/reboot/e' /srv/app/file", "echo x > /srv/app/file > /etc/passwd",
	} {
		checkWrite(t, cmd, WritePolicy{}, false)
	}
	for _, verb := range []string{"pct", "qm"} {
		for _, action := range []string{"destroy", "enter", "exec", "push", "pull", "set", "migrate", "rollback"} {
			checkWrite(t, verb+" "+action+" 170", WritePolicy{}, false)
		}
	}
	for _, action := range []string{"poweroff", "reboot", "halt", "kexec", "isolate", "emergency", "rescue"} {
		checkWrite(t, "systemctl "+action, WritePolicy{}, false)
	}
	for _, unit := range []string{"networking", "systemd-networkd", "ssh", "sshd", "wg-quick@wg0", "tailscaled", "nftables", "pve-firewall", "pveproxy", "pvedaemon", "corosync", "pve-cluster"} {
		for _, action := range []string{"stop", "restart", "disable", "mask"} {
			checkWrite(t, "systemctl "+action+" "+unit+".service", WritePolicy{}, false)
		}
	}
}

func TestWriteUnitRestrictions(t *testing.T) {
	for _, unit := range []string{"systemd-journald", "foo@bar", "pvestatd", "proxmox-backup", "lxc", "lxcfs", "watchdog-mux", "corosync", "ssh-agent", "network-manager", "ifupdown", "ifdown-test", "openvswitch-switch", "dbus-broker", "custom-resolved", "nftables", "my-firewall", "headscale", "tailscaled", "wg0", "cron", "getty", "multi-user.target", "job.timer"} {
		for _, action := range []string{"restart", "reload"} {
			checkWrite(t, "systemctl "+action+" "+unit, WritePolicy{}, false)
			checkWrite(t, "systemctl "+action+" "+unit+".service", WritePolicy{Units: []string{unit + ".service"}}, false)
		}
	}
	for _, p := range []WritePolicy{{Units: []string{}}, {DenyTokens: []string{}}, {DenyTokens: []string{"9001"}}, {Units: []string{"app.service"}}} {
		checkWrite(t, "systemctl restart app", p, false)
		checkWrite(t, "systemctl status app", p, true)
	}
	checkWrite(t, "systemctl restart app.service", WritePolicy{Units: []string{"app.service"}, DenyTokens: []string{"9001"}}, true)
}

func TestWriteRootRestrictions(t *testing.T) {
	for _, root := range []string{"/var/lib/vz", "/var/lib/pve-cluster", "/var/lib/lxc", "/var/lib/lxcfs", "/var/lib/dpkg", "/var/lib/apt", "/var/lib/systemd", "/var/lib/docker/volumes", "/var/lib/containers/storage/volumes", "/var/lib/mysql", "/var/lib/postgresql", "/var/lib/ceph", "/etc/pve", "/etc/cron.d", "/etc/systemd", "/srv/app/snippets", "/opt/app/hooks"} {
		for _, verb := range []string{"ls ", "cat ", "rm -rf ", "echo x > ", "tee "} {
			checkWrite(t, verb+root+"/a/file", WritePolicy{Roots: []string{root}}, false)
		}
	}
	for _, suffix := range []string{"a.sh", "a.py", "a.pl", "a.rb", "a.js", "a.service", "a.timer", "a.socket", "bin", "sbin", "bin/tool", "sbin/tool"} {
		for _, cmd := range []string{"echo x >", "echo x >>", "tee ", "cp /srv/app/a ", "mv /srv/app/a ", "install /srv/app/a ", "ln /srv/app/a ", "sed -i s/a/b/ ", "truncate -s 0 "} {
			checkWrite(t, cmd+"/srv/app/"+suffix, WritePolicy{Roots: []string{"/srv/app"}}, false)
		}
	}
	for _, cmd := range []string{"rm -rf /var/lib/containers/storage", "rm -rf /tmp/x", "find /var/tmp -mtime +7 -delete", "rm -r /var/tmp", "echo x >/etc/systemd/a.conf", "ls /srv/app/bin", "ls /srv/app/sbin"} {
		checkWrite(t, cmd, WritePolicy{}, false)
	}
	for _, p := range []WritePolicy{{Roots: []string{}}, {DenyTokens: []string{"9001"}}, {DenyTokens: []string{}}, {Roots: []string{"/srv/application"}}} {
		for _, cmd := range []string{"echo x >/srv/app/data", "rm -rf /srv/app/cache", "touch /srv/app/new", "find /srv/app/cache -mtime +7 -delete"} {
			checkWrite(t, cmd, p, false)
		}
		for _, cmd := range []string{"zfs destroy pool/data@old", "journalctl --vacuum-time=7d", "apt-get clean"} {
			checkWrite(t, cmd, p, true)
		}
	}
	p := WritePolicy{Roots: []string{"/srv/app"}, DenyTokens: []string{"9001"}}
	checkWrite(t, "echo x >/srv/app/data", p, true)
	checkWrite(t, "rm -rf /srv/application/cache", p, false)
	checkWrite(t, "rm -rf /srv/app", p, false)
}

func TestWriteReadRestrictions(t *testing.T) {
	for _, cmd := range []string{"ps auxe", "ps eww", "ps -ef e", "ps -auxe", "docker compose config", "podman compose config", "docker history --no-trunc app", "podman history --no-trunc app", "systemctl cat app", "/usr/local/bin/ls", "/usr/local/sbin/zfs destroy pool/a@s", "ls /srv/denied-host", "echo 9001", "ls /data/subvol-9001-disk-0", "echo vm-9001", "apt-get clean; rg pattern", "true && rg pattern", "echo ok | cat || rg pattern"} {
		checkWrite(t, cmd, WritePolicy{}, false)
	}
	for _, verb := range []string{"sort", "grep x", "nl", "awk", "sed -n", "cut -c1", "strings", "od", "xxd", "base64", "diff x", "cmp x", "wc"} {
		for _, name := range []string{"mysecret", "API_TOKEN", "authkey", "app.env", "x.pem"} {
			checkWrite(t, verb+" /tmp/"+name, WritePolicy{}, false)
		}
	}
	for _, cmd := range []string{"ps -ef", "ps aux", "echo ok | rg pattern", "apt-get clean; echo ok | rg pattern"} {
		checkWrite(t, cmd, WritePolicy{Units: []string{"sample-app", "sample-app.service"}, Roots: []string{"/var/lib/app", "/var/tmp", "/srv/app", "/opt/app"}}, true)
	}
}

func TestMandatoryWriteRestrictions(t *testing.T) {
	for _, p := range []WritePolicy{{}, {Roots: []string{}, Units: []string{}}} {
		for _, cmd := range []string{"systemctl restart sample-app", "systemctl reload app", "rm -rf /srv/app/cache", "touch /tmp/file", "echo x >/srv/app/file", "docker system prune --volumes", "podman image prune --volumes"} {
			checkWrite(t, cmd, p, false)
		}
		for _, runtime := range []string{"docker", "podman"} {
			for _, scope := range []string{"image", "container", "builder", "system"} {
				checkWrite(t, runtime+" "+scope+" prune -f", p, true)
			}
		}
		for _, cmd := range []string{"journalctl --vacuum-time=7d", "apt-get clean", "apt-get autoclean", "zfs destroy pool/data@old", "zfs list"} {
			checkWrite(t, cmd, p, true)
		}
	}
	for _, dir := range []string{"tailscale", "headscale", "netbird", "zerotier-one", "cloud", "polkit-1", "rancher", "kubelet", "docker/containers", "extrausers", "ufw", "iptables", "libvirt"} {
		root := "/var/lib/" + dir
		for _, verb := range []string{"tee ", "rm -rf ", "touch "} {
			checkWrite(t, verb+root+"/a/data", WritePolicy{Roots: []string{root}}, false)
		}
	}
	for _, file := range []string{"systemd/a", "cron.daily/a", "crontab/a", "polkit-1/a", "sudoers.d/a", "ssh/a", "x.service", "x.socket", "x.timer", "x.path", "override.conf", "docker-compose.yml", "docker-compose.prod.yml", "compose.yaml", "compose-x.yml", "a.pkla", "a.rules"} {
		for _, verb := range []string{"echo x >", "tee ", "cp /srv/app/source ", "sed -i s/a/b/ "} {
			checkWrite(t, verb+"/srv/app/"+file, WritePolicy{Roots: []string{"/srv/app"}}, false)
		}
	}
	checkWrite(t, "echo x >/etc/app/config", WritePolicy{Roots: []string{"/etc/app"}}, false)
}

func TestSharedReadDisclosure(t *testing.T) {
	a := NewAuthorizer(mustPolicy(t, nil))
	for _, cmd := range []string{
		"cat .env", "sort /app/.env.local", "grep x .envrc", "cat /tmp/credentials", "cat /etc/passwd", "cat .netrc", "cat .pgpass", "cat .htpasswd",
		"cat ~/.kube/config", "cat /home/app/.kube/config", "cat /tmp/k3s.yaml", "cat k3s.yml", "cat rclone.conf", "cat /run/credentials/unit/file",
		"cat /home/app/.bash_history", "cat tailscaled.state", "cat /home/app/.docker/config.json", "cat /home/app/.aws/config",
		"git config --list", "git config --get remote.origin.url", "git -C /srv/app remote -v", "git log -p", "git log --patch", "git show", "git show HEAD", "git show -p",
		"systemctl show app -p ExecStart", "systemctl show app --property=Environment", "cat /proc/123/cmdline", "cat /proc/1/environ",
		"docker top app", "podman top app", "ps auxe", "docker compose config", "systemctl cat app", "docker inspect app",
	} {
		if got := a.Authorize(cmd); got.Decision != DecisionDeny || got.Deny != DenySecretPath {
			t.Errorf("disclosure %q: %+v", cmd, got)
		}
		checkWrite(t, cmd, WritePolicy{}, false)
	}
}

func TestWriteMutationOperands(t *testing.T) {
	p := WritePolicy{Roots: []string{"/srv/app"}}
	for _, tc := range []struct {
		command        string
		count          int
		allowDirectory bool
	}{
		{"cp /srv/app/a /srv/app/b", 2, false},
		{"mv /srv/app/a /srv/app/b", 2, false},
		{"echo data > /srv/app/file", 1, false},
		{"mkdir -p /srv/app/cache", 1, true},
		{"find /srv/app/cache -mtime +7 -delete", 1, true},
	} {
		files, ok := p.MutationPaths(tc.command)
		if !ok || len(files) != tc.count {
			t.Fatal(tc.command, files)
		}
		for _, file := range files {
			if file.AllowDirectory != tc.allowDirectory || !p.VerifiedParent(file.Path, "/srv/app") {
				t.Fatal(tc.command, file)
			}
		}
	}
}

func TestFinalReviewReadRestrictions(t *testing.T) {
	a := NewAuthorizer(mustPolicy(t, nil))
	denied := []string{
		"curl -s --stderr /etc/fstab http://127.0.0.1:9/",
		"curl -w '%output{/tmp/log}' http://127.0.0.1/",
		"curl --write-out='a%output{/tmp/log}' http://127.0.0.1/",
		"curl -sw'%output{/tmp/log}' http://127.0.0.1/",
		"uci export", "uci -q export network", "uci show", "uci get", "uci get wireless", "uci show network.",
		"git diff", "git diff HEAD", "git diff --exit-code", "git diff --stat -p", "git diff --patch", "git diff --name-only --textconv",
		"git cat-file -p HEAD", "git cat-file blob HEAD", "git cat-file --batch", "git var -l", "git var", "git var GIT_PAGER GIT_EDITOR",
		"git remote -v", "git remote show origin", "git remote get-url origin", "git remote --verbose",
		"cat .git/config", "cat /srv/app/.git/config", "cat .git-credentials", "cat /home/app/.git-credentials",
		"systemd-analyze dump", "systemd-analyze --no-pager cat-config systemd/system.conf",
		"cat /home/app/.my.cnf", "cat /etc/mysql/debian.cnf", "cat .env.bak", "cat app.env.bak", "cat .histfile", "cat .zsh_history",
	}
	for _, flag := range []string{"--stderr", "--ssl-sessions", "--etag-save", "--hsts", "--alt-svc", "--libcurl", "--trace", "--trace-ascii", "--dump-header", "-D", "--cookie-jar", "-c"} {
		denied = append(denied, "curl "+flag+" /tmp/file http://127.0.0.1/")
	}
	for _, config := range []string{"network", "wireless", "dropbear", "uhttpd", "rpcd"} {
		denied = append(denied, "uci show "+config)
	}
	for _, op := range []string{"show", "get"} {
		for _, name := range []string{"key", "PSK", "password", "passwd", "secret", "Private", "token"} {
			denied = append(denied, "uci -q "+op+" wireless.radio0."+name)
		}
	}
	for _, sub := range []string{"log", "reflog", "show", "whatchanged"} {
		for _, flag := range []string{"-p", "--patch", "-u", "-c", "--cc", "--dd", "--remerge-diff", "-L1,2:file", "-U3", "--unified=4", "-W", "--function-context", "--inter-hunk-context=2", "--word-diff", "--word-diff-regex=x", "--color-words=x", "--ext-diff", "--textconv", "--full-diff"} {
			denied = append(denied, "git "+sub+" "+flag)
		}
	}
	for _, cmd := range denied {
		if got := a.Authorize(cmd); got.Decision != DecisionDeny || got.Deny != DenySecretPath {
			t.Errorf("shared gate accepted %q or would allow in shadow: %+v", cmd, got)
		}
		checkWrite(t, cmd, WritePolicy{}, false)
	}
	for _, cmd := range []string{"git remote", "git var GIT_EDITOR", "git cat-file -t HEAD", "git cat-file -s HEAD", "git cat-file -e HEAD", "git log --oneline", "git reflog show", "git show -s", "uci show network.lan", "uci -q get network.lan.ipaddr", "curl -w '%{http_code}' http://127.0.0.1/", "systemd-analyze blame"} {
		checkWrite(t, cmd, WritePolicy{}, true)
	}
	for _, flag := range []string{"--stat", "--name-only", "--name-status", "--numstat", "--shortstat", "--quiet", "--quiet --exit-code", "--summary"} {
		checkWrite(t, "git diff "+flag, WritePolicy{}, true)
	}
}

func TestNonCanonicalIPv4(t *testing.T) {
	for _, p := range []WritePolicy{{}, {DenyTokens: []string{"fixture"}}} {
		for _, arg := range []string{"0177.0.0.1", "0x7f.0.0.1", "0x7f000001", "2130706433", "127.000.0.1", "127.1", "::ffff:127.0.0.1", "0:0:0:0:0:ffff:7f00:1", "--host=0X7F000001", "http://2130706433:80/", "http://1:80/", "--host=1234"} {
			checkWrite(t, "echo ok | echo "+arg, p, false)
		}
		for _, cmd := range []string{"echo 127.0.0.1", "echo 170", "curl http://127.0.0.1:8080/"} {
			checkWrite(t, cmd, p, true)
		}
	}
}

func TestWriteAddressAndIDBoundaries(t *testing.T) {
	a := NewAuthorizer(mustPolicy(t, nil))
	for name, p := range map[string]WritePolicy{
		"hypervisor": {Allow: []string{"zfs destroy", "zfs list"}, DenyTokens: []string{"9001", "denied-host", "CT9001-denied-host", "subvol-9001-disk-0", "vm-9001-disk-0"}},
		"app":        {Roots: []string{"/srv/app"}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, snapshot := range []string{
				"9139-disk-0@pre-export-20261208",
				"9139-disk-0@pre-update-20260613",
				"9140-disk-0@sample_20240101_job-007",
				"9142-disk-0@pre-test-20261207",
				"9137-disk-0@pre-monitoring-20260613",
				"9108-disk-0@pre-update-20260903",
				"9106-disk-0@nightrun_20261205_09001",
				"9114-disk-0@nightrun_20261205_169001",
			} {
				checkWrite(t, "zfs destroy rpool/data/subvol-"+snapshot, p, true)
			}
			for _, cmd := range []string{
				"zfs destroy rpool/data/subvol-9001-disk-0@x", "zfs list rpool/data/subvol-9001-disk-0",
				"ls /rpool/data/subvol-9001-disk-0", "pct config 9001", "pct config 09001", "qm config 009001",
				"cat /etc/pve/lxc/9001.conf", "pvesh get /nodes/primary/lxc/9001/status/current",
				"grep -r DENIED-HOST /etc", "echo --vmid=9001", "echo 9001:", "ls /tmp/vm-9001-disk-0",
				"echo --vmid=09001", "ls /lxc/09001/", "pct config ' 09001'", "echo vm:0009001",
			} {
				_, reason := a.Writable(cmd, "", a.Authorize(cmd), p)
				if reason != "server denied command token" {
					t.Errorf("%q: got %q, want token refusal", cmd, reason)
				}
			}
			for _, cmd := range []string{
				"curl http://192.0.2.054:8080/", "ping 3221226028", "curl 'http://[::ffff:c000:22c]/'",
				"nc 0xc000022c 22", "ssh root@0300.0.02.054", "wget --spider http://user@127.1/",
				"/usr/bin/ping6 -c 1 127.1", "ncat -w 5 127.1 80", "scp /tmp/file user@127.1:/tmp/",
				"rsync 127.1::data /tmp/", "telnet 127.1 80", "dig @127.1 example.org",
				"host example.org 127.1", "nslookup example.org 127.1", "traceroute 127.1",
				"mtr 127.1", "nmap -p 80 127.1", "openssl s_client -connect 127.1:443",
				"curl --resolve example.org:80:127.1 http://example.org/",
				"curl --connect-to=example.org:80:127.1:80 http://example.org/",
				"curl -sx192.0.2.054:8080 http://example.org/",
				"curl -x'[::ffff:c000:22c]:8080' http://example.org/",
				"docker -H=3221226028:2375 ps", "pg_isready -h 3221226028 -p 8080",
				"pg_isready -h'::ffff:c000:22c'", "pg_isready -h3221226028",
				"systemd-analyze -H root@3221226028 time", "systemd-analyze -Hroot@3221226028 time",
				"nats server ping -s 3221226028", "curl -x3221226028:8080 x",
				"traceroute -g3221226028 example.org", "curl http:/3221226028:8080/",
				"getent hosts 3221226028", "ip route get 3221226028",
				"echo 20261204", "echo 123456789", "echo 1234567", "echo 007", "echo --server=3221226028",
				"nc -s 127.0.0.1 3221226028 22", "echo 127.1:443", "curl 127.1/path", "ping 1234", "curl --url=1234",
			} {
				_, reason := a.Writable(cmd, "", a.Authorize(cmd), p)
				if reason != "non-canonical IPv4 literal" {
					t.Errorf("%q: got %q, want address refusal", cmd, reason)
				}
			}
			for _, cmd := range []string{
				"echo 90010", "echo snapshot-09001", "echo snapshot_09001", "echo 169001", "ls /tmp/127.1/20261208-007",
				"curl http://127.0.0.1:8080/20261208-007", "ping -c 1 127.0.0.1", "nc 127.0.0.1 22",
			} {
				checkWrite(t, cmd, p, true)
			}
			for _, cmd := range []string{
				"curl 'http://322122602[8-8]:8080/'", "curl 'http://{3221226028}:8080/'",
				"curl 'http://192.0.2.{4}4:8080/'", "curl 'http://192.0.2.4[4-4]/'",
				"curl 'http://[::1]/'", "curl --url='http://{3221226028}/'",
				"curl -H -g 'http://{3221226028}/'", "curl -g --no-globoff 'http://{3221226028}/'",
			} {
				if a.Authorize(cmd).Decision == DecisionAllow {
					t.Errorf("read gate accepted curl glob %q", cmd)
				}
				checkWrite(t, cmd, p, false)
			}
			checkWrite(t, "curl -g 'http://[::1]/'", p, true)
			checkWrite(t, "curl --globoff 'http://example.org/a[1-2]'", p, true)
			checkWrite(t, "curl http://[::ffff:c000:22c]/", p, false)
			checkWrite(t, "zfs destroy rpool/data/subvol-9106-disk-0@pre_phase5_key_swap_20260519", p, false)
		})
	}
	checkWrite(t, "touch /srv/app/probe-20261219", WritePolicy{Roots: []string{"/srv/app"}}, true)
}

func TestNumericDenyTokens(t *testing.T) {
	p := WritePolicy{DenyTokens: []string{"321", "app-987"}}
	for _, value := range []string{"321", "00321", "--id=321", "/tmp/321.dat", "x321y", "a:00321", "id=0321", "/path/0321/", "id 0321", "xAPP-9876", "/tmp/9001.dat"} {
		if !p.Blocks(value) {
			t.Errorf("missed %q", value)
		}
	}
	for _, value := range []string{"3210", "file_0321", "--id=1321", "/tmp/nightrun_09001", "/tmp/169001.dat"} {
		if p.Blocks(value) {
			t.Errorf("unexpected refusal for %q", value)
		}
	}
}

func TestTokenServerRejectsNonASCIIDigits(t *testing.T) {
	for _, p := range []WritePolicy{{DenyTokens: []string{}}, {DenyTokens: []string{"9001"}}} {
		for _, cmd := range []string{"echo １０４", "echo a١٢٣", "ls /tmp/٤", "pct config 1０4"} {
			checkWrite(t, cmd, p, false)
		}
	}
	checkWrite(t, "echo a١٢٣", WritePolicy{}, true)
}
