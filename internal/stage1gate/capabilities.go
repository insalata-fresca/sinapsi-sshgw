//go:build stage1oracle

// Frozen at 5e1c782 for the Stage 1 benchmark.
package gate

import "strings"

type stringSet map[string]struct{}

func set(values ...string) stringSet {
	result := make(stringSet, len(values))
	for _, value := range values {
		result[value] = struct{}{}
	}
	return result
}

func (s stringSet) has(value string) bool {
	_, ok := s[value]
	return ok
}

type verbSpec struct {
	read, mutating, writeFlags stringSet
}

func leaf(writeFlags ...string) verbSpec {
	return verbSpec{writeFlags: set(writeFlags...)}
}

func sub(read, mutating stringSet) verbSpec {
	return verbSpec{read: read, mutating: mutating}
}

// These output flags can overwrite local files. Refuse them even in shadow.
var curlFileFlags = words("--stderr --ssl-sessions --etag-save --hsts --alt-svc --libcurl --trace --trace-ascii --dump-header -D --cookie-jar -c")

// Based on CommandCapabilities at the legacy fixture, with Go hardening.
// Only explicitly reversible writes receive the reversible tier.
var reversibleVerbs = set("mkdir", "touch")

// Operator-designated init-script recovery commands retain their auto-approval.
var autoApprovedCommands = set("tailscale restart", "tailscale reload")

var mutatingVerbs = set(
	"rm", "mv", "cp", "chmod", "chown", "chgrp", "mkdir", "rmdir", "ln", "touch", "tee", "dd",
	"truncate", "install", "mkfs", "mount", "umount", "swapon", "swapoff", "kill", "pkill",
	"killall", "reboot", "shutdown", "halt", "poweroff", "apt", "apt-get", "dpkg", "yum", "dnf",
	"pip", "pip3", "npm", "pnpm", "yarn", "useradd", "usermod", "userdel", "groupadd", "passwd",
	"chpasswd", "iptables", "ip6tables", "nft", "ufw", "sysctl", "modprobe", "insmod", "rmmod",
	"crontab", "at", "sed", "patch", "env", "printenv", "export", "set",
)

var reversibleSubcommands = map[string]stringSet{
	"systemctl": set(
		"start", "restart", "reload", "try-restart", "reload-or-restart", "daemon-reload",
		"reset-failed", "enable", "unmask",
	),
	"ip":  set("add", "append", "up"),
	"uci": set("set", "add", "add_list", "commit", "revert"),
	"podman": set(
		"start", "restart", "unpause", "create", "pull", "tag", "load", "import", "play", "init",
		"wait", "attach", "generate",
	),
	"docker":    set("start", "restart", "unpause", "create", "pull", "tag", "load", "import"),
	"git":       set("add", "fetch", "clone", "init", "stash", "commit"),
	"zfs":       set("create", "snapshot", "clone"),
	"zpool":     set("create", "add", "attach", "scrub", "clear"),
	"pvesm":     set("add"),
	"pct":       set("start", "resume", "suspend", "create", "clone", "snapshot", "mount", "unmount", "unlock", "fstrim"),
	"qm":        set("start", "resume", "suspend", "create", "clone", "snapshot", "unlock"),
	"tailscale": set("up", "login", "serve", "funnel", "restart", "reload"),
	"dnsmasq":   set("restart", "reload"),
	"firewall":  set("restart", "reload"),
	"network":   set("restart", "reload"),
	"headscale": set(
		"nodes register", "nodes rename", "nodes tag", "routes enable",
		"users create", "users rename", "apikeys create", "preauthkeys create",
	),
}

var readVerbs = map[string]verbSpec{
	// Filesystem and text diagnostics.
	"cat":        leaf(),
	"head":       leaf(),
	"tail":       leaf(),
	"wc":         leaf(),
	"nl":         leaf(),
	"sha256sum":  leaf(),
	"md5sum":     leaf(),
	"file":       leaf(),
	"stat":       leaf(),
	"readlink":   leaf(),
	"realpath":   leaf(),
	"basename":   leaf(),
	"dirname":    leaf(),
	"ls":         leaf(),
	"du":         leaf(),
	"df":         leaf(),
	"tree":       leaf("-o"),
	"pwd":        leaf(),
	"grep":       leaf(),
	"egrep":      leaf(),
	"fgrep":      leaf(),
	"zgrep":      leaf(),
	"zcat":       leaf(),
	"find":       leaf("-delete", "-exec", "-execdir", "-ok", "-okdir", "-fprint", "-fprint0", "-fprintf", "-fls"),
	"locate":     leaf(),
	"strings":    leaf(),
	"xxd":        leaf(),
	"od":         leaf(),
	"hexdump":    leaf(),
	"zstdcat":    leaf(),
	"zstdgrep":   leaf(),
	"bzcat":      leaf(),
	"xzcat":      leaf(),
	"rg":         leaf(),
	"sort":       leaf("-o", "--output", "--compress-program"),
	"uniq":       leaf(),
	"tr":         leaf(),
	"cut":        leaf(),
	"fold":       leaf(),
	"column":     leaf(),
	"rev":        leaf(),
	"comm":       leaf(),
	"paste":      leaf(),
	"apt-cache":  leaf(),
	"dpkg-query": leaf(),
	"ffprobe":    leaf(),

	// Service and process diagnostics.
	"systemctl": sub(
		words("status is-active is-enabled is-failed is-system-running show cat list-units "+
			"list-unit-files list-timers list-jobs list-sockets list-dependencies get-default show-environment"),
		words("start stop restart reload try-restart reload-or-restart enable disable mask unmask "+
			"daemon-reload reset-failed kill set-property edit isolate set-default poweroff reboot halt "+
			"suspend hibernate"),
	),
	"systemd-cgtop":   leaf(),
	"systemd-analyze": leaf(),
	"journalctl": leaf("--vacuum-size", "--vacuum-time", "--vacuum-files", "--rotate", "--flush",
		"--sync", "--relinquish-var", "--smart-relinquish-var", "--relinquish-var-log", "--setup-keys", "--update-catalog"),
	"ps":       leaf(),
	"top":      leaf(),
	"htop":     leaf(),
	"pidof":    leaf(),
	"pgrep":    leaf(),
	"free":     leaf(),
	"uptime":   leaf(),
	"vmstat":   leaf(),
	"iostat":   leaf(),
	"mpstat":   leaf(),
	"lsblk":    leaf(),
	"lscpu":    leaf(),
	"lsof":     leaf(),
	"sensors":  leaf(),
	"nproc":    leaf(),
	"uname":    leaf(),
	"hostname": leaf(),
	"hostnamectl": sub(
		words("status hostname"),
		words("set-hostname set-icon-name set-chassis set-deployment set-location"),
	),
	"whoami":  leaf(),
	"id":      leaf(),
	"who":     leaf(),
	"w":       leaf(),
	"last":    leaf(),
	"date":    leaf("-s", "--set"),
	"dmesg":   leaf("-C", "-c", "-D", "-E", "-n", "--clear", "--read-clear", "--console-off", "--console-on", "--console-level"),
	"getent":  leaf(),
	"which":   leaf(),
	"type":    leaf(),
	"command": leaf(),
	"echo":    leaf(),
	"true":    leaf(),
	"help":    leaf(),

	// Network diagnostics.
	"ip": sub(
		words("route addr address link neigh neighbour rule maddr tunnel netns"),
		words("add del delete set change replace append flush up down"),
	),
	"ss":      leaf("-K", "--kill", "-D", "--diag"),
	"netstat": leaf(),
	"arp":     leaf("-d", "--delete", "-s", "--set", "-f", "--file"),
	"uci":     sub(words("show get"), words("add set delete commit revert add_list del_list")),
	// Keep wg set approval-gated and wg showconf unmodelled.
	"wg": sub(words("show"), words("set")),
	// The mwan3 model lists only read subcommands.
	"mwan3": sub(words("status interfaces policies use rules"), words("")),
	"opkg": sub(
		words("list list-installed info whatdepends search"),
		words("install remove update upgrade flag"),
	),
	"logread":    leaf(),
	"ifstatus":   leaf(),
	"dnsmasq":    sub(words("status"), words("restart reload")),
	"firewall":   sub(words("status"), words("restart reload")),
	"network":    sub(words("status"), words("restart reload")),
	"ping":       leaf(),
	"ping6":      leaf(),
	"traceroute": leaf(),
	"mtr":        leaf(),
	"dig":        leaf(),
	"host":       leaf(),
	"nslookup":   leaf(),
	"nc":         leaf(),
	"ncat":       leaf(),
	"curl": leaf(
		"-X", "--request", "-d", "--data", "--data-ascii", "--data-raw", "--data-binary", "--data-urlencode",
		"--json", "--expand-data", "--expand-data-raw", "--expand-data-binary", "--expand-data-urlencode",
		"--expand-json", "-T", "--upload-file", "-F", "--form", "--form-string", "-o", "--output", "-O",
		"--remote-name", "--remote-name-all", "-J", "--remote-header-name", "--output-dir",
		"-K", "--config",
	),
	"wget": leaf("--post-data", "--post-file", "--method", "-O", "--output-document"),

	// Container runtimes.
	"podman": sub(
		words("ps images image inspect logs version info port top stats search history diff exists "+
			"system pod volume network manifest container"),
		words("run rm rmi exec stop start restart kill pull push build tag create commit cp load save "+
			"import export prune rename pause unpause wait init attach generate play login logout"),
	),
	"docker": sub(
		words("ps images image inspect logs version info port top stats search history diff system volume "+
			"network container compose"),
		words("run rm rmi exec stop start restart kill pull push build tag create commit cp load save "+
			"import export prune rename pause unpause login logout"),
	),
	"skopeo": sub(words("inspect list-tags list-repositories"), words("copy delete sync login logout")),

	// Repository diagnostics.
	"git": sub(
		words("log status show diff rev-parse remote branch describe ls-files ls-tree cat-file rev-list "+
			"shortlog blame reflog for-each-ref symbolic-ref name-rev merge-base show-ref count-objects "+
			"var help version tag config"),
		words("commit push pull fetch checkout switch reset clean rebase merge cherry-pick revert add mv "+
			"stash init clone apply am gc prune worktree restore update-ref update-index write-tree "+
			"commit-tree sparse-checkout"),
	),

	// Storage and virtualization.
	"zfs": sub(
		words("list get version"),
		words("create destroy set snapshot rollback clone rename send receive"),
	),
	"zpool": sub(
		words("list status get history iostat"),
		words("create destroy add remove set scrub clear attach detach"),
	),
	"pveversion": leaf(),
	"pvesm":      sub(words("status list"), words("add remove set")),
	"pct": sub(
		words("list config status listsnapshot"),
		words("start stop shutdown reboot suspend resume destroy create clone migrate set resize restore "+
			"snapshot rollback delsnapshot exec enter push pull unlock fstrim mount unmount"),
	),
	"qm": sub(
		words("list config status"),
		words("start stop shutdown reset suspend resume destroy create clone migrate set resize monitor "+
			"terminal agent unlock importdisk move-disk snapshot rollback delsnapshot"),
	),

	// Overlay networking and service probes.
	"pg_isready":    leaf(),
	"pg_lsclusters": leaf(),
	"tailscale": sub(
		words("status ip netcheck ping whois version dns lock licenses metrics nc"),
		words("up down set logout login configure switch cert file funnel serve restart reload"),
	),
	"headscale": sub(
		set(
			"version", "nodes list", "routes list", "users list", "apikeys list", "preauthkeys list",
			"policy get",
		),
		set(
			"nodes delete", "nodes expire", "nodes register", "nodes rename", "nodes move",
			"nodes approve-routes", "nodes tag", "routes enable", "routes disable", "routes delete",
			"users create", "users rename", "users delete", "apikeys create", "apikeys expire",
			"apikeys delete", "preauthkeys create", "preauthkeys expire", "policy set",
		),
	),
	"nats": sub(
		words("stream consumer server account kv object sub context schema"),
		words("pub publish request reply bench"),
	),
	"dotnet":   leaf(),
	"ipmitool": sub(words("sel sensor sdr fru mc chassis lan user"), words("power raw")),
}

func words(values string) stringSet {
	return set(strings.Fields(values)...)
}
