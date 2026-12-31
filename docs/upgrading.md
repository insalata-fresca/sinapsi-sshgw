# Upgrading

## Choosing a write audit sink

Existing JetStream installations need no change. Keep both `SSHGW_AUTHZ_NATS_SEED_PATH` and `SSHGW_AUTHZ_NATS_NKEY`. For production or multiple hosts, prefer off-host JetStream with append-only publisher access. Optionally set `SSHGW_AUDIT_SINK=nats` to require both credentials explicitly.

For a single operator on Unix, create a private, writable directory on persistent storage. Replace both scoped NATS settings with `SSHGW_AUDIT_FILE=/var/lib/sshgw/write-audit.jsonl`. The gateway infers file mode, or set `SSHGW_AUDIT_SINK=file` explicitly. Use a clean absolute path without symlinks. An existing file must be regular with mode `0600`. Mixing either credential or an explicit NATS selection with the file stops startup. There is no automatic fallback.

Run `sinapsi-sshgw check` as the gateway account. Expect `audit: file (/var/lib/sshgw/write-audit.jsonl)` or `audit: nats (jetstream)`. The check does not create or change the file. With `audit: none`, writes cannot run. On first use the local sink opens the file for append, syncs its directory and calls `fsync` for each intent, completion and refusal. This gives crash durability and fails closed if intent storage fails. Local administrators can change the log. Decision and upload notifications require NATS. Review any alerts that depend on those events.

Give the service or container a stop timeout of at least 25 seconds, for example `--stop-timeout 25` or `TimeoutStopSec=25`. HTTP shutdown can take 10 seconds and the file worker another 12. After a crash or forced stop the file can end with a torn record. Then `check` and startup report `SSHGW_AUDIT_FILE: incomplete last record`. Follow the [recovery steps](reference.md#recover-a-torn-audit-file).

To switch back, stop the gateway, preserve the JSONL history, unset both new settings and restore the previous NATS configuration. Run `check` and verify the [audit stream and permissions](reference.md#audited-writes) before resuming writes.

## Authenticating one local client

`SSHGW_CLIENT_TOKEN_FILE` is optional and existing installations need no change. `init` now creates the token and this setting in every new profile. Older profiles stay as they are. It replaces the reverse proxy for one MCP client on the same host. Unset all four `SSHGW_IDENTITY_*` settings, change the listener to `127.0.0.1` or `::1` and give the client the bearer token. The container image listens on all addresses by default, so set `LISTEN_ADDR` there as well. See [client authentication](reference.md#authenticate-a-local-client). To go back, unset `SSHGW_CLIENT_TOKEN_FILE` and `SSHGW_CLIENT_CALLER`, restore the identity settings and restart. After any restart, open approvals have to be proposed again.

## From v0.4.0 to v0.6.0

There is no public v0.5.0. The settings of v0.4.0 stay valid with the built-in Go core, with one exception for upload servers below. Approvals, the local audit file and the client token are new and stay off until you set them. Some behavior changes. Check these points and run `sinapsi-sshgw check` with the new program before you switch.

- **Two commands are stricter.** `logread` and `wp cache flush` now count as commands that send data. They are refused after a pipe, for example in `uname -s | logread`, and `logread` cannot stand before a write in the same request. `logread | grep x` still works. Compare your own commands with the [policy diff](diff.md).
- **Upload servers need a plain name.** With the upload listener enabled, a server with `uploadPaths` must have a name of 1 to 128 letters, digits, dashes or underscores. A name such as `demo.example` then stops the start. Servers with command writes had this limit before.
- **Uploads need the write audit.** An upload now starts only after its intent is stored, as command writes already did. If you use uploads without command writes, [choose an audit sink](#choosing-a-write-audit-sink) first. If you keep JetStream, check the [stream and its permissions](reference.md#audited-writes).
- **Answers to writes can take longer.** The gateway waits up to 12 seconds for the completion record. Set client and proxy timeouts accordingly.
- **Results of writes and uploads say more.** An answer can carry `completion_audit_unconfirmed` or the outcome `unknown_remote_outcome`. In both cases read the state of the server before you repeat anything. Programs that read these answers need the [current result fields](reference.md#results-of-writes-and-uploads).
- **Questions to the core take more space.** This also holds for the built-in core. The limit of 262144 bytes for the table and for each question stays, so `check` matters for large custom rules.

### External and compare mode

The gateway requires [protocol 4](../spec/core-v4.md) for both `external` and `compare`. Set `SSHGW_CORE_PATH` and `SSHGW_CORE_SHA256` together for a verified protocol 4 program. The built-in Go core needs no new settings. Run `sinapsi-sshgw check` with the proposed rules and settings.

### Disks and going back

Leave `disks` absent or empty to keep disk access disabled. Each entry must be an exact whole-disk alias under `/dev/disk/by-id/`. The offline check validates the list. Only a live [disk check](../spec/sgdisk-output.md) can verify its target and partition table. Changing the list changes the server revision.

To roll back, restore the previous gateway, matching core and checksum, rule files and server settings together. Check any attempted partition change independently. Rolling back the gateway does not undo a disk write.

## From v0.3.1 to v0.4.0

Save the old binary, core, rules and settings together. Run the new `sinapsi-sshgw check` with the proposed settings before switching. This starts the core offline. Check the files, their SHA-256 values, the combined `tableId` and each server line. Fix errors and repeat until exit 0. The rules are not complete. [What was tested](reference.md#limits-and-tests) with a real SSH server is small.

- Replace `SSHGW_AUTHZ_MODE=shadow` with `SSHGW_AUTHZ_MODE=enforce`. Shadow ran refused commands. The setting may also be empty or missing, and case and surrounding spaces don't matter. Any other value stops the start now. Use `check` before a change and `SSHGW_CORE=compare` to try a new core. Differences refuse the request.
- Remove `SSHGW_CORE_COMPARE`, even when false. For old external mode with comparison on or unset, set `SSHGW_CORE=compare`. For false, set `SSHGW_CORE=external`. This trusts that program alone. An exam cannot find every mistake.
- Both modes need a new protocol 3 executable that answers `hello` and all five operations after it. Update `SSHGW_CORE_PATH` (absolute) and `SSHGW_CORE_SHA256`. For the default `SSHGW_CORE=go`, unset both. `SSHGW_CORE_TIMEOUT_MS` now defaults to 10000 and accepts 100 to 60000.
- Replace custom JSON rules with [table files](../rules/README.md). Leave `SSHGW_RULES` unset for the embedded set or supply the whole set in order, separated by colons. Check policy sizes again. The whole table and each question must fit in 262144 bytes.
- Check spelling and case. Unknown `SSHGW_*` names and unknown or repeated keys in the server list, `readFilePolicy`, `writeRuns` and the site file stop startup and `check`. In Kubernetes, a Service called `sshgw` puts names like `SSHGW_SERVICE_HOST` into the pods beside it: give it another name or set `enableServiceLinks: false`. A server line with `no host key pin` means the gateway has no fingerprint to verify. Legacy server keys `pty` and `whitelist` are accepted but have no effect.
- The archive holds `rules/00-policy.txt`, `rules/10-text.txt`, `rules/20-system.txt` and `rules/30-services.txt`, in that order. Verify them with `sha256sum -c SHA256SUMS` from the extracted folder. Editing these copies affects the gateway only if `SSHGW_RULES` names them.

### Review read access before switching

**On servers with `writable` or `writeDenyTokens`, more files can be read here than with v0.3.1.** v0.3.1 refused these there, and now they can be read unless another rule blocks them:

- System settings under `/etc/cron*`, `/etc/pve` and `/etc/systemd`
- State under `/var/lib` of packages (`apt`, `dpkg`), containers and machines (`containers/storage/volumes`, `docker/containers`, `docker/volumes`, `kubelet`, `libvirt`, `lxc`, `lxcfs`, `pve*`, `rancher`, `vz`), databases and storage (`ceph`, `mysql`, `postgresql`), networks and the firewall (`headscale`, `iptables`, `netbird`, `tailscale`, `ufw`, `zerotier-one`) and the system (`cloud`, `extrausers`, `polkit-1`, `systemd`)
- Everything in folders called `hooks` or `snippets`
- The folders `bin` and `sbin` themselves. What is in them could be read before

Site `deniedWords` and server `writeDenyTokens` apply together. This field closes all of these places again, as v0.3.1 did. Merge it with any existing refusals, or keep only the lines that you need.

```json
{"readFilePolicy":{"deny":[
  "/etc/cron*","/etc/cron*/**","/etc/pve","/etc/pve/**","/etc/systemd","/etc/systemd/**","/var/lib/apt",
  "/var/lib/apt/**","/var/lib/ceph","/var/lib/ceph/**","/var/lib/cloud","/var/lib/cloud/**",
  "/var/lib/containers/storage/volumes","/var/lib/containers/storage/volumes/**","/var/lib/docker/containers",
  "/var/lib/docker/containers/**","/var/lib/docker/volumes","/var/lib/docker/volumes/**","/var/lib/dpkg",
  "/var/lib/dpkg/**","/var/lib/extrausers","/var/lib/extrausers/**","/var/lib/headscale","/var/lib/headscale/**",
  "/var/lib/iptables","/var/lib/iptables/**","/var/lib/kubelet","/var/lib/kubelet/**","/var/lib/libvirt",
  "/var/lib/libvirt/**","/var/lib/lxc","/var/lib/lxc/**","/var/lib/lxcfs","/var/lib/lxcfs/**","/var/lib/mysql",
  "/var/lib/mysql/**","/var/lib/netbird","/var/lib/netbird/**","/var/lib/polkit-1","/var/lib/polkit-1/**",
  "/var/lib/postgresql","/var/lib/postgresql/**","/var/lib/pve*","/var/lib/pve*/**","/var/lib/rancher",
  "/var/lib/rancher/**","/var/lib/systemd","/var/lib/systemd/**","/var/lib/tailscale","/var/lib/tailscale/**",
  "/var/lib/ufw","/var/lib/ufw/**","/var/lib/vz","/var/lib/vz/**","/var/lib/zerotier-one","/var/lib/zerotier-one/**",
  "**/hooks","**/hooks/**","**/snippets","**/snippets/**","**/bin","**/sbin"
]}}
```

A broad `readFilePolicy.allow` can open files refused by default, including databases. Protected files stay blocked. Narrow the allowlist or add explicit refusals. For example, this permits the demo folder while excluding its database files and state folder.

```json
{"readFilePolicy":{"allow":["/srv/demo/**"],"deny":["/srv/demo/**.db","/srv/demo/**.sqlite","/srv/demo/state","/srv/demo/state/**"]}}
```

Many former read commands are no longer accepted. Split long commands into separate requests. The whole command can have **16 stages and 256 words**, down from 64 and 512. Check tools and options against the matching table file.

| Task | Supported example |
|---|---|
| Extract printable text with `strings`, which now takes standard input only | `cat /srv/demo/sample \| strings -a` |
| Inspect bytes with `od`, now limited to one file and `-x`, `-a` or `-b` | `od -x /srv/demo/sample` |
| Show bytes alongside text | `hexdump -C /srv/demo/sample` |
| Replace `ps aux` or `ps -ef` with a list of selected fields | `ps -e -o pid,user,comm` or `ps -eo pid,user,pcpu,rss,comm` |
| `pgrep` needs a name | `pgrep demo` or `pgrep -x demo` for an exact match |
| `last` with options such as `last -n 5` | Plain `last` still works where installed |
| `hostnamectl` needs a subcommand | `hostnamectl status` |
| `w` | No full replacement. Use `who` for logged-in users |
| `tail -f`, `journalctl -f`, `docker logs -f` | No live follow. Use `tail -n 20 /srv/demo/sample`, `journalctl -n 20` or `docker logs --tail 20 demo` for a snapshot |
| `grep -r`, `find` or `ls -R` on `/var/log` itself | Name the folder below it, `grep -r demo /var/log/nginx`. A walk through all of `/var/log` would also pass the protected folders in it |
| `systemctl status` without a unit | `systemctl status demo` or `systemctl list-units --failed` |
| `top -bn1`, `docker stats --no-stream`, `lsof` to list open files | No replacement in the shipped table |

### Review writes and uploads

On a writable server, omitting `writeAllow` used to permit all built-in writes. Now it permits none. List command names or prefixes such as `systemctl restart`. An entry with an argument such as `systemctl restart demo.service` cannot match. Put the unit in `writeUnits` and the value in `writeRuns[].args`. For journal cleanup use `journalctl` in `writeAllow` and the full option name in `writeRuns[].options`. An option prefix like `--vacuum-` cannot match.

**An existing file with the execute bit set can now be written** if an entry covers it and the other checks pass. Keep executable files outside granted paths. Start each `uploadPaths` entry with a folder in `writeRoots` and a slash. Configure a host pin and `uploadEventTarget` before enabling uploads.

Startup and `check` ask the selected core about up to six samples per literal command entry and each literal upload path. “Runs without asking” describes the core decision for that sample. “Not confirmed” means a different order or spelling may still run without asking. Review these lines even on exit 0. The check cannot verify remote folders, the listener or broker delivery. Patterns with `*` or `?` are marked unchecked.

### Example server before

```json
[{
  "name": "demo", "host": "192.0.2.10", "port": 22, "username": "demo",
  "privateKey": "/etc/sshgw/keys/demo",
  "hostKeyFingerprint": "0000000000000000000000000000000000000000000000000000000000000000",
  "writable": true, "writeRoots": ["/srv/demo"], "writeUnits": [],
  "writeAllow": ["touch"]
}]
```

### Example server after

```json
[{
  "name": "demo", "host": "192.0.2.10", "port": 22, "username": "demo",
  "privateKey": "/etc/sshgw/keys/demo",
  "hostKeyFingerprint": "0000000000000000000000000000000000000000000000000000000000000000",
  "writable": true, "writeRoots": ["/srv/demo"], "writeUnits": [],
  "writeAllow": ["touch"],
  "writeRuns": [
    {"command": "touch", "effect": 2, "options": [], "args": ["/srv/demo/status"]}
  ]
}]
```

Replace the sample pin with the verified host fingerprint. `writeAllow` lists command prefixes separated into words at spaces. With `writable` false no prefix is enabled. An allowed write needs approval unless it matches a complete `writeRuns` entry. The last argument pattern repeats for additional arguments. The public gateway cannot grant approvals. Without matching entries no command can write. Keep the [acknowledged audit publisher](reference.md#audited-writes) in place.

### Example upload configuration

Uploads need `writeRoots` even with `writable` false. A path previously accepted, for example under `/etc` or for a script, is now refused. The check can exit 0 in that case. Uploads cannot be approved.

Save this list as `servers.json`. Replace the host, account, key path and sample pin with verified values. The example allows one destination.

```json
[{
  "name": "demo", "host": "192.0.2.10", "port": 22, "username": "demo",
  "privateKey": "/etc/sshgw/keys/demo",
  "hostKeyFingerprint": "0000000000000000000000000000000000000000000000000000000000000000",
  "writable": false, "writeRoots": ["/srv/demo"],
  "uploadEventTarget": "demo", "uploadPaths": ["/srv/demo/note"]
}]
```

Set these environment variables for a local policy peer. Use the [site file](../site.json.example) with your own exclusions and a [publisher](reference.md#audited-writes) with a matching seed file and public user key. Replace `PUBLIC_USER_KEY` with that public key. Keep the seed outside the environment.

```text
SSHGW_SITE_FILE=./site.json.example
SSHGW_CONFIG_FILE=./servers.json
SSHGW_REQUIRE_HOST_KEY_PIN=true
NATS_URL=nats://127.0.0.1:4222
SSHGW_AUTHZ_NATS_SEED_PATH=/etc/sshgw/keys/publisher.seed
SSHGW_AUTHZ_NATS_NKEY=PUBLIC_USER_KEY
SSHGW_UPLOAD_ADDR=127.0.0.1:9205
SSHGW_UPLOAD_PEP_IP=127.0.0.1
SSHGW_UPLOAD_MAX_BYTES=4194304
SSHGW_UPLOAD_TTL_SECONDS=60
```

Run `sinapsi-sshgw check`. Look for the upload path and its decision. Protect the listener. Outside literal loopback, set `SSHGW_UPLOAD_TLS_CERT` and `SSHGW_UPLOAD_TLS_KEY` to the server certificate and key files. Set `SSHGW_UPLOAD_CLIENT_CA` to require client certificates. For optional OpenCloud downloads set `SSHGW_OPENCLOUD_HOST` and, for a private CA, `SSHGW_OPENCLOUD_CA`. Unset `SSHGW_UPLOAD_ADDR` to disable uploads.

### Check alerts and rollback

Only disagreements use `question=core-comparison`. Refused reads and some refused writes now appear only in decision events. Check that alerts also watch those events. Examples include a word refused by the server (`SERVER_WORD`), a protected path (`NET_REFUSED`) and an unlisted unit (`BAD_ARGUMENT`). Check alert rules for `class`, `code`, `detail`, `stage`, `word`, `core` and `tableId`. The rules digest now identifies the complete table. Write records include the permission used. To roll back, stop the gateway and restore the saved binary, core, rules and settings together.

## To v0.3.1

A second set of files that can hold a credential is protected. They are refused for reads, writes and uploads, also with an explicit allowlist. The rules shipped with that release list them under `protectedPaths` and `credentialPackages`. No command needs another option and there is no new setting.

**Check first:** `readFilePolicy.allow` and `readFilePolicy.deny` can hold 55 globs combined for each server, down from 107. Built-in rules use 201 of 256 slots. A server with more stops startup with a message that names 55 globs. Then check the size of each glob (at most 256 bytes) and remove duplicates within each list. Combine `deny` globs only if the whole folder should be denied. Keep `allow` entries as narrow as before.

These kinds of files can't be read any more:

- Data files of PostgreSQL and MySQL below `/var/lib`, the binary logs in `/var/log/mysql`, and `.rdb` and `.aof` files. The PostgreSQL logs and the MySQL error log stay readable.
- Copies of a database with the endings `.bak`, `.backup`, `.old` or `.gz`, for example `app.db.bak`, `app.sqlite.old` or `app.sqlite3.gz`, also when the name goes on after `.bak` or `.old`. Some copies with other endings can still be read.
- State files of crun, runc and containerd that hold the environment of a container.
- Every `auth.json`, and the login files `oauth_creds.json`, `.claude.json`, `.mylogin.cnf` and `.runner`, with everything in `.acme.sh`.
- Settings of web applications: every `config.php` in a folder called `config`, and `app.ini`.
- Terraform state (`.tfstate`), and copies of `.env` whose name continues with `~` or a dash.
- Files that are a key or a store of keys: `.kdbx`, `.ovpn`, `.p8`, `.p12`, `.pfx`, `.jks` and `.age`.
- The settings of virtual machines in Proxmox VE, for example `/etc/pve/qemu-server/100.conf`.
- The database of the Proxmox VE cluster with its backups, snippets of Proxmox VE, YAML files in any folder called `snippets`, and every `.json` file directly in `/etc/proxmox-backup`.
- Settings of more services: FRR, FreeRADIUS, Zabbix, Telegraf, Semaphore, Pi-hole, AdGuard Home and Alertmanager. Also the relays in `/etc/nullmailer/remotes`, `/etc/nslcd.conf`, the ksmbd passwords and the SQLite database of Headscale.
- What a running system writes below `/run`: NetworkManager connections, `.netdev` files, units in `systemd/transient` and the combined settings of cloud-init.
- The kernel command line in `/etc/kernel/cmdline` and in the entries of the boot loader.
- The OpenWrt packages `ngrokc`, `ocserv`, `mjpg-streamer` and `xray`. `uci show` and `uci get` of the whole package or of a whole section are refused, both still work for one ordinary option.

What to expect:

- The rule looks at the name, not at the content. Ordinary files are refused too, for example `example.age`, `/etc/zabbix/notes.txt`, `example.auth.json.txt` or `example.db.old-notes.txt`.
- Listing such a file by its name is refused too. A folder inside a protected folder can't be listed. `/var/log/mysql` and `/var/log/installer` can't be listed or be the working directory, but `cat /var/log/mysql/error.log` still works.
- The same names are protected below any other folder, for example in the root of a container.
- `rules_sha256` changes in events, in `/healthz` and in the start line.

To go back, start the old program with your old settings.

## To v0.3.0

More files that can hold a credential are protected. They are refused for reads, writes and uploads, also with an explicit allowlist. The rules shipped with that release list them under `protectedPaths` and `credentialPackages`. No command needs another option.

These kinds of files can't be read any more:

- Login and settings files of command line tools, for example `.npmrc`, `.curlrc`, `.wgetrc`, `.pypirc` and `gh/hosts.yml`, and the histories `.viminfo` and `.lesshst`.
- Settings of web applications, for example `wp-config.php`, the `config.php` of Nextcloud and `acme.json`.
- State files of container engines that hold the environment of a container, and registry logins.
- Files beside a database whose name continues with a dash, for example `app.db-wal`.
- Backups, disks and swap files of whole machines, for example `vzdump-*.tar.zst`. The backup logs stay readable.
- Settings of network and system services that can hold a login or key: OpenVPN, swanctl, keepalived, Mosquitto, Redis, Grafana, SSSD, SNMP, Netplan, NetworkManager connections, `.netdev` files, ddclient, iSCSI, NUT, ssmtp, msmtp and cloudflared logins, wireless keys in `.psk` files, and `.ini` files directly in `/etc/letsencrypt`. Also the private data of Samba in `/var/lib/samba/private` and `/var/lib/extrausers/shadow`.
- Some settings of Proxmox VE and Proxmox Backup Server, `/etc/apt/auth.conf` with the folder `auth.conf.d`, `/etc/subscription` and `/etc/environment`.
- What shows the kernel command line: `grub.cfg`, `/proc/bootconfig` and `bootargs` of the device tree. Also `trace_pipe_raw`, because a read takes the data away.
- Data and logs of the first installation, for example `/var/log/installer`, `/var/log/cloud-init-output.log` and the debconf databases.
- The OpenWrt packages `msmtp`, `tailscale` and `adguardhome`. `uci` treats them like the other packages in `credentialPackages`: `uci show` and `uci get` of the whole package or of a whole section are refused, both still work for one ordinary option.

What to expect:

- The rule looks at the name, not at the content, and some rules cover a whole folder. Ordinary files are refused too, for example `example.db-notes.txt`, `example.psk.txt`, `/etc/redis/notes.txt` or `/tmp/backup-meetings.gz`.
- Listing such a file by its name is refused too, for example `ls -l /etc/redis/redis.conf`. `ls /etc/redis` still works. Folders inside a protected folder can't be listed.
- The same names are protected below any other folder, for example in the root of a container.
- `readFilePolicy.allow` and `readFilePolicy.deny` can hold 107 globs combined, down from 180 ([55 from v0.3.1](#to-v031)). Built-in rules use 149 of 256 slots. If startup stops with a message that names 107 globs, check the size of each glob (at most 256 bytes) and remove duplicates within each list. Combine `deny` globs only if the whole folder should be denied. Keep `allow` entries as narrow as before.

Events and write audits hide more of a command that can hold a credential. This leaves the answer to the caller, the fields of the event and the digests of a command as they were. The new file rules change `rules_sha256` in events, in `/healthz` and in the start line. Alert rules that match the text of `command`, `verb` or `reason` may need a change. See [what events show](reference.md#limits-and-tests).

To go back, start the old program with your old settings.

## To v0.2.0

Nothing to do if you run v0.1.0 and don't choose a core: the Go answers, the health response and the log lines stay the same.

- The new settings are `SSHGW_CORE`, `SSHGW_CORE_PATH`, `SSHGW_CORE_SHA256`, `SSHGW_CORE_TIMEOUT_MS` and `SSHGW_CORE_COMPARE`. An unknown setting starting with `SSHGW_CORE` stops startup and names the setting.
- External cores are compared with Go by default. A wrong core can allow too much and the exam cannot find every mistake. Only `SSHGW_CORE_COMPARE=false` turns comparison off. Either explicit value requires `SSHGW_CORE=external`.
- Only an external core adds `external` to `GET /healthz` and `external=…` to the `listening on` line. The health object contains `name`, `version`, `compare`, `running`, `state`, `restarts`, `agreements`, `disagreements`, `busy` and `failures`. The `cores` map identifies the core or pair for each operation.
- `SSHGW_CORE_TIMEOUT_MS` limits each question (default 1000, range 10 to 5000). If the external core sends a malformed reply or misses its own deadline, the gateway refuses new questions for its operations and returns 503 from `/healthz` until recovery. `failures` also counts non-OK replies other than `LIMIT_EXCEEDED`, disagreements and caller cancellations after a question starts. A caller cancellation while waiting for a slot does not count. On their own, a valid non-OK reply, a disagreement between well-formed replies or a caller cancellation refuses only that question and does not trigger backoff. The gateway attempts at most five restarts per minute with growing pauses.
- `busy` counts only questions refused with `decision core busy` after waiting 10 seconds for a free slot. Caller cancellations and earlier deadlines do not count.
- With comparison off, startup logs `decision core <name> decides alone for <operations>` and health reports `compare: false`.
- External failures add `decision core op=… kind=…` log lines. On disagreement the log and event include `question_sha256`.
- To go back to Go alone, unset all five settings and restart. To go back to v0.1.0, start the old program with your old settings. It ignores the settings that start with `SSHGW_CORE` and always uses Go.

## To v0.1.0

Nothing to do if you run `13cd5ad5`, your requests and policies fit the limits below, and your monitoring accepts new fields and extra audit records.

### Before replacing the binary

- Save the current binary or image, settings and alert rules for rollback.
- Keep the executable name `sinapsi-sshgw`. Runtime settings and defaults are unchanged, including `SSHGW_CONFIG_FILE`, `SSHGW_SITE_FILE` and host key pinning.
- On Linux x86-64, follow the [download and startup checks](https://github.com/insalata-fresca/sinapsi-sshgw/blob/v0.1.0/README.md#try-v010-on-linux-x86-64) for the pre-release. Verify the archive checksum and the extracted `SHA256SUMS`.
- Run `./sinapsi-sshgw version` to check the version, `commit=` and `rules_sha256=`.
- If you parse usage errors, expect `usage: sinapsi-sshgw [healthcheck|version]`.
- For container builds, set `VERSION` and `COMMIT` to override the build defaults `dev` and `unknown`.
- To change [the rules](../rules/README.md), rebuild the binary. Editing the extracted `rules.json` has no effect.

### Commands and file reads

- Shorten commands above 64 stages or 512 words in total. Even in `SSHGW_AUTHZ_MODE=shadow`, the gateway refuses them with `command exceeds a limit (64 stages, 512 words)`.
- Keep each `read_file` path within 4,096 bytes. Check for `path exceeds a limit (4096 bytes)`.
- Check the resolved path against the same limit when the error starts with `symlink target blocked: `.
- Treat `decision core refused` as a refusal. Check the gateway before retrying a failed core request.

### Server policies

- If startup stops with `policy for server`, check the named server's lists.
- Keep `readFilePolicy.allow` and `readFilePolicy.deny` within 180 globs combined ([107 in v0.3.0](#to-v030), [55 from v0.3.1](#to-v031)), each at most 256 bytes. Built-in rules use 76 of 256 slots.
- If an entire folder should be denied, merge individual deny globs under it into `/folder/**`.
- Limit `writeAllow`, `writeUnits`, `writeRoots`, `writeDenyTokens` and site `deniedWords` to 1,024 entries per list and 4,096 bytes per entry.
- Count `deniedWords` and `writeDenyTokens` together too. Their combined maximum is 1,024 entries.
- Leave space for the command and directory. All lists share the 262,144-byte write request, so a policy that passes startup may still exceed the limit with a large command.

### Health and logs

- Accept `cores` and `rules_sha256` alongside `status` and `registry_loaded` on a successful `GET /healthz`.
- Allow the suffix `rules_sha256=… cores=map[…]` on the `listening on` log line.
- Check that `cores` reports `go` for `paths`, `words`, `verdict`, `commands`, `writes`, `names`, `uploads` and `parents`.

### Decisions and write audits

- Read the rules digest from `data.rules_sha256` in command decision events.
- Read top-level `rules_sha256` in write audit events and their JSON lines on stdout.
- Handle command limits and core failures as `deny` decisions with `tier=unknown`, `enforced=true` and a `reason` when publishing is enabled.
- Count one refusal when a writable server or a server with `writeDenyTokens` sends both a decision event and a write audit event for a limit or failed core.
- Collect stdout even without a broker. Each write audit produces a JSON line and, without a broker, a `WRITE_AUDIT_BACKFILL_REQUIRED` log entry.
- Keep counting ordinary denials and approval requests on token-only servers as single decisions. A refusal by the token filter itself remains a write audit.
- Keep secrets out of commands. Decision events now hide recognized credentials, including a password inside a URL, in `data.command`, `data.verb` and `data.reason`. Earlier versions hid less. A secret without a recognized sign can still appear. See [what events show](reference.md#limits-and-tests).

### Large core messages

Check the protocol limits shipped with that release if a large request fails. The gateway still applies its input checks first.

- Keep each message body within 65,536 bytes for `paths`, `words` and `verdict`, or 262,144 bytes for other operations.
- Limit each command, stage word and returned write path to 24,576 bytes.
- Return at most 512 paths in a `writes` reply.
- For `commands` through `parents`, limit each request's `directory`, `path`, `file` and `parent` to 12,288 bytes.
- Keep each `rawPath`, `directoryReason`, `reason` and `refusal` within 65,535 bytes.

### Rollback

- Stop the new process and restore the saved binary or image, settings and alert rules.
- Restart with the original listener settings and run `sinapsi-sshgw healthcheck`. Check for exit code 0.
