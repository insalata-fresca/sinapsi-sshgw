package gate

import (
	"path"
	"slices"
	"strings"
	"testing"
)

// Each refused file stands next to an ordinary neighbour that stays readable.
var storedCredentialFiles = []struct{ refused, allowed string }{
	{"/srv/app/app.db-wal", "/srv/app/app.db.txt"},
	{"/srv/app/app.sqlite-journal", "/srv/app/app.sqlite.txt"},
	{"/srv/app/app.sqlite3-wal", "/srv/app/sqlite3.txt"},
	{"/var/lib/docker/containers/0a/config.v2.json", "/var/lib/docker/containers/0a/hostname"},
	{"/var/lib/docker/0.0/containers/0a/config.v2.json.bak", "/var/lib/docker/engine-id"},
	{"/var/lib/containers/storage/db.sql", "/var/lib/containers/storage/storage.lock"},
	{"/home/x/.local/share/containers/storage/overlay-containers/0a/userdata/config.json", "/etc/containers/storage.conf"},
	{"/run/containers/0/auth.json", "/etc/containers/registries.conf"},
	{"/root/.config/containers/auth.json", "/root/.config/containers/containers.conf"},
	{"/root/.config/nats/context/x.json", "/root/.config/nats/context.txt"},
	{"/root/.config/gh/hosts.yml", "/root/.config/gh/hosts.txt"},
	{"/root/.composer/auth.json", "/root/.composer/config.json"},
	{"/root/.npmrc", "/root/npmrc.txt"},
	{"/root/.curlrc", "/root/curlrc.txt"},
	{"/root/.wgetrc", "/etc/wgetrc"},
	{"/root/.pypirc", "/etc/pip.conf"},
	{"/root/.s3cfg", "/root/s3.txt"},
	{"/etc/msmtprc", "/etc/mailname"},
	{"/root/.cloudflared/cert.txt", "/root/cloudflared.txt"},
	{"/etc/cloudflared/x.json", "/etc/cloudflared/config.yml"},
	{"/opt/traefik/acme.json", "/opt/traefik/acme.txt"},
	{"/var/lib/iwd/home.psk", "/etc/iwd/main.conf"},
	{"/var/www/html/wp-config.php~", "/var/www/html/wp-load.php"},
	{"/var/www/nextcloud/config/config.php", "/var/www/nextcloud/version.php"},
	{"/root/.viminfo", "/root/.vimrc"},
	{"/root/.lesshst", "/root/less.txt"},
	{"/var/lib/vz/dump/vzdump-lxc-1-orchid.tar.zst", "/var/lib/vz/dump/vzdump-lxc-1-orchid.log"},
	{"/var/lib/vz/dump/vzdump-openvz-1-orchid.tgz", "/var/lib/vz/dump/vzdump-lxc-1-orchid.txt"},
	{"/var/lib/vz/dump/vzdump-qemu-1-orchid.vma.zst", "/var/lib/vz/dump/vzdump-qemu-1-orchid.log"},
	{"/var/lib/vz/images/1/vm-1-disk-0.qcow2", "/var/lib/vz/template/iso/x.iso"},
	{"/tmp/backup-x-2026-01-01.tar.gz", "/tmp/backup.txt"},
	{"/sysupgrade.tgz", "/etc/sysupgrade.conf"},
	{"/swapfile", "/proc/swaps"},
	{"/swap.img", "/etc/fstab"},
	{"/etc/pve/domains.cfg", "/etc/pve/datacenter.cfg"},
	{"/etc/pve/sdn/ipams.cfg", "/etc/pve/sdn/zones.cfg"},
	{"/etc/pve/sdn/dns.cfg", "/etc/pve/sdn/vnets.cfg"},
	{"/etc/proxmox-backup/shadow.json", "/etc/proxmox-backup/datastore.cfg"},
	{"/etc/proxmox-backup/remote.cfg", "/etc/proxmox-backup/sync.cfg"},
	{"/etc/proxmox-backup/notifications-priv.cfg", "/etc/proxmox-backup/notifications.cfg"},
	{"/etc/apt/auth.conf", "/etc/apt/apt.conf"},
	{"/etc/apt/auth.conf.d/x.conf", "/etc/apt/sources.list"},
	{"/etc/subscription", "/etc/os-release"},
	{"/var/lib/cloud/instance/user-data.txt", "/var/lib/cloud/data/status.json"},
	{"/var/lib/cloud/seed/nocloud/user-data", "/etc/cloud/cloud.cfg"},
	{"/run/cloud-init/instance-data-sensitive.json", "/run/cloud-init/status.json"},
	{"/var/log/cloud-init-output.log", "/var/log/cloud-init.log"},
	{"/var/log/installer/syslog", "/var/log/syslog"},
	{"/var/cache/debconf/config.dat-old", "/var/cache/debconf/templates.dat"},
	{"/var/cache/debconf/passwords.dat", "/etc/debconf.conf"},
	{"/etc/NetworkManager/system-connections/x.nmconnection", "/etc/NetworkManager/NetworkManager.conf"},
	{"/etc/systemd/network/x.netdev", "/etc/systemd/network/x.network"},
	{"/etc/netplan/50-x.yaml", "/etc/hosts"},
	{"/etc/swanctl/swanctl.conf", "/etc/strongswan.conf"},
	{"/etc/openvpn/server.conf", "/etc/openvpn.txt"},
	{"/etc/keepalived/keepalived.conf", "/etc/sysctl.conf"},
	{"/etc/snmp/snmpd.conf", "/etc/snmp/snmp.conf"},
	{"/var/lib/snmp/snmpd.conf", "/var/lib/snmp.txt"},
	{"/etc/ddclient.conf", "/etc/resolv.conf"},
	{"/etc/iscsi/iscsid.conf", "/etc/iscsi/iscsi.conf"},
	{"/etc/nut/upsd.users", "/etc/nut/upsd.conf"},
	{"/etc/nut/upsmon.conf", "/etc/nut/nut.conf"},
	{"/etc/ssmtp/ssmtp.conf", "/etc/aliases"},
	{"/etc/redis/redis.conf", "/etc/logrotate.d/redis-server"},
	{"/etc/grafana/grafana.ini", "/etc/grafana/ldap.txt"},
	{"/etc/mosquitto/mosquitto.conf", "/etc/logrotate.d/mosquitto"},
	{"/etc/sssd/sssd.conf", "/etc/nsswitch.conf"},
	{"/etc/letsencrypt/dns.ini", "/etc/letsencrypt/renewal/x.conf"},
	{"/var/lib/samba/private/x.tdb", "/var/lib/samba/x.tdb"},
	{"/var/lib/extrausers/shadow", "/var/lib/extrausers/group"},
	{"/etc/environment", "/etc/profile"},
	{"/etc/config/msmtp", "/etc/config/system"},
	{"/etc/config/tailscale", "/etc/config/firewall"},
	{"/etc/config/adguardhome-opkg", "/etc/config/dhcp"},
	{"/proc/bootconfig", "/proc/version"},
	{"/sys/firmware/devicetree/base/chosen/bootargs", "/sys/firmware/devicetree/base/model"},
	{"/boot/grub/grub.cfg", "/etc/default/grub"},
	{"/sys/kernel/tracing/per_cpu/cpu0/trace_pipe_raw", "/sys/kernel/tracing/per_cpu/cpu0/stats"},
	{"/srv/app/app.db.bak", "/srv/app/db.bak.txt"},
	{"/srv/app/app.db.backup-1", "/srv/app/app.db.example"},
	{"/srv/app/app.db.old", "/srv/app/db.old.txt"},
	{"/srv/app/app.db.gz", "/srv/app/db.gz.txt"},
	{"/srv/app/app.sqlite.bak", "/srv/app/sqlite.bak.txt"},
	{"/srv/app/app.sqlite3.backup", "/srv/app/app.sqlite3.txt"},
	{"/srv/app/app.sqlite.old", "/srv/app/sqlite.old.txt"},
	{"/srv/app/app.sqlite3.gz", "/srv/app/sqlite3.gz.txt"},
	{"/var/lib/postgresql/17/main/base/1/1259", "/var/lib/postgresql/17/main/PG_VERSION"},
	{"/var/lib/postgresql/17/main/global/1260", "/var/lib/postgresql/17/main/postmaster.opts"},
	{"/var/lib/postgresql/17/main/pg_wal/000000010000000000000001", "/var/lib/postgresql/17/main/postmaster.pid"},
	{"/var/lib/mysql/app/users.ibd", "/etc/logrotate.d/mysql-server"},
	{"/var/log/mysql", "/var/log/apt"},
	{"/var/log/mysql/mysql-bin.000001", "/var/log/mysql.log"},
	{"/var/lib/redis/dump.rdb", "/var/log/redis/redis-server.log"},
	{"/var/lib/redis/appendonly.aof", "/srv/app/aof.txt"},
	{"/run/crun/0a/config.json", "/run/crun/0a/status"},
	{"/run/runc/0a/state.json", "/run/runc.txt"},
	{"/run/docker/runtime-runc/moby/0a/state.json", "/run/docker/runtime-runc/moby/0a.txt"},
	{"/run/containerd/io.containerd.runtime.v2.task/moby/0a/config.json", "/run/containerd/containerd.pid"},
	{"/srv/tool/auth.json", "/srv/tool/auth.txt"},
	{"/srv/tool/oauth_creds.json", "/srv/tool/settings.json"},
	{"/root/.claude.json", "/root/.claude/CLAUDE.md"},
	{"/root/.mylogin.cnf", "/root/mylogin.txt"},
	{"/root/.acme.sh/account.conf", "/root/acme.txt"},
	{"/srv/cloud/config/config.php", "/srv/cloud/config/config.txt"},
	{"/srv/app/app.ini", "/srv/app/app.txt"},
	{"/opt/runner/.runner", "/opt/runner/README.md"},
	{"/srv/infra/terraform.tfstate.backup", "/srv/infra/README.md"},
	{"/srv/app/.env~", "/srv/app/env.txt"},
	{"/srv/app/.env-prod", "/srv/app/env-prod.txt"},
	{"/srv/x.kdbx", "/srv/kdbx.txt"},
	{"/srv/x.ovpn", "/srv/ovpn.txt"},
	{"/srv/x.p8", "/srv/p8.txt"},
	{"/srv/x.p12", "/srv/p12.txt"},
	{"/srv/x.pfx", "/srv/pfx.txt"},
	{"/srv/x.jks", "/srv/jks.txt"},
	{"/srv/x.age", "/srv/x.agenda"},
	{"/etc/pve/qemu-server/1.conf", "/etc/pve/vzdump.cron"},
	{"/etc/pve/nodes/orchid/qemu-server/1.conf", "/etc/pve/nodes/orchid/lrm_status"},
	{"/var/lib/pve-cluster/config.db", "/etc/pve/corosync.conf"},
	{"/var/lib/pve-cluster/backup/config-1.sql.gz", "/var/lib/pve-cluster/notes.txt"},
	{"/var/lib/vz/snippets/hook.txt", "/var/lib/vz/template/cache/x.txt"},
	{"/mnt/pve/orchid/snippets/hook.txt", "/mnt/pve/orchid/notes.txt"},
	{"/srv/snippets/user.yaml", "/srv/snippets/server.txt"},
	{"/etc/proxmox-backup/tfa.json", "/etc/proxmox-backup/user.cfg"},
	{"/run/cloud-init/combined-cloud-config.json", "/run/cloud-init/result.json"},
	{"/var/log/installer", "/var/log/dpkg.log"},
	{"/run/NetworkManager/system-connections/x.nmconnection", "/run/NetworkManager/resolv.conf"},
	{"/run/systemd/transient/x.service", "/run/systemd/resolve/resolv.conf"},
	{"/run/systemd/network/x.netdev", "/run/systemd/network/x.network"},
	{"/etc/systemd/network/x.netdev.d/a.conf", "/etc/systemd/network/x.network.d/a.conf"},
	{"/etc/frr/frr.conf", "/etc/logrotate.d/frr"},
	{"/etc/freeradius/3.0/clients.conf", "/etc/logrotate.d/freeradius"},
	{"/etc/nullmailer/remotes", "/etc/nullmailer/me"},
	{"/etc/nslcd.conf", "/etc/ldap/ldap.conf"},
	{"/etc/ksmbd/ksmbdpwd.db", "/etc/ksmbd/ksmbd.conf"},
	{"/etc/zabbix/zabbix_agentd.conf", "/etc/logrotate.d/zabbix-agent"},
	{"/etc/telegraf/telegraf.conf", "/etc/logrotate.d/telegraf"},
	{"/etc/semaphore/config.json", "/etc/logrotate.d/semaphore"},
	{"/etc/pihole/pihole.toml", "/etc/logrotate.d/pihole"},
	{"/opt/AdGuardHome/AdGuardHome.yaml", "/opt/AdGuardHome/README.md"},
	{"/etc/alertmanager/alertmanager.yml", "/etc/logrotate.d/alertmanager"},
	{"/var/lib/headscale/db.sqlite", "/var/lib/headscale/notes.txt"},
	{"/etc/kernel/cmdline", "/etc/kernel/postinst.d/x"},
	{"/boot/loader/entries/x.conf", "/boot/loader/loader.conf"},
	{"/etc/config/ngrokc", "/etc/config/fstab"},
	{"/etc/config/ocserv", "/etc/config/luci"},
	{"/etc/config/mjpg-streamer", "/etc/config/ucitrack"},
	{"/etc/config/xray", "/etc/config/attendedsysupgrade"},
}

func TestStoredCredentialFiles(t *testing.T) {
	policies := map[string]*ReadFilePolicy{"default": mustPolicy(t, nil), "allow all": mustPolicy(t, &PolicyConfig{Allow: []string{"/**"}})}
	for name, policy := range policies {
		auth := NewAuthorizer(policy)
		for _, c := range storedCredentialFiles {
			// Also below the root of a container or in a mounted dataset.
			for _, root := range []string{"", "/srv/orchid/root"} {
				refused, allowed := root+c.refused, root+c.allowed
				for _, file := range []string{refused, strings.ToUpper(refused)} {
					if _, refusal := policy.Evaluate(file); refusal == "" {
						t.Errorf("%s: read_file %q is allowed", name, file)
					}
				}
				if _, refusal := policy.Evaluate(allowed); refusal != "" {
					t.Errorf("%s: read_file %q: %s", name, allowed, refusal)
				}
				for _, verb := range []string{"cat ", "grep x ", "ls -l "} {
					if got := auth.Authorize(verb + refused); got.Decision != DecisionDeny || got.Deny != DenySecretPath {
						t.Errorf("%s: %q: %+v", name, verb+refused, got)
					}
					if got := auth.Authorize(verb + allowed); got.Decision != DecisionAllow {
						t.Errorf("%s: %q: %+v", name, verb+allowed, got)
					}
				}
				for file, want := range map[string]Decision{refused: DecisionDeny, allowed: DecisionAllow} {
					command := "cat " + path.Base(file)
					if got := auth.CheckDirectory(command, path.Dir(file), auth.Authorize(command)); got.Decision != want {
						t.Errorf("%s: %q in %q: %+v", name, command, path.Dir(file), got)
					}
				}
			}
		}
	}
	// Every row from here to the end of the list is needed by one of the files above.
	first := slices.Index(protectedPathsList, "**.db-*")
	if first < 0 {
		t.Fatal("missing rows")
	}
	// The compiled list ends with the rows of the list of names, in the same order.
	offset := len(protectedPaths) - len(protectedPathsList)
	for i := first; i < len(protectedPathsList); i++ {
		row := protectedPaths[offset+i]
		others := slices.Delete(slices.Clone(protectedPaths), offset+i, offset+i+1)
		needed := slices.ContainsFunc(storedCredentialFiles, func(c struct{ refused, allowed string }) bool {
			key := globKey(c.refused)
			return row.MatchString(key) && !matchesAny(others, key)
		})
		if !needed {
			t.Errorf("row %q has no file of its own in the test", protectedPathsList[i])
		}
	}
}

// A folder can be listed, and only the files named in the list are refused.
func TestFoldersAndLogsStayReadable(t *testing.T) {
	auth := NewAuthorizer(mustPolicy(t, nil))
	for _, command := range []string{
		"ls -la /var/lib/vz/dump", "ls /var/lib/docker/containers", "ls /etc/redis", "grep -r x /var/log/nginx", "cat /dev/null",
		"ls -la /etc/pve/qemu-server", "qm config 1", "ls /var/lib/postgresql/17/main", "cat /var/log/mysql/error.log",
	} {
		if got := auth.Authorize(command); got.Decision != DecisionAllow {
			t.Errorf("%q: %+v", command, got)
		}
	}
}
