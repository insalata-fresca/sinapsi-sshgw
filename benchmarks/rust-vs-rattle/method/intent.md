# What the filter must do

**Purpose.** A gateway lets AI agents run diagnostic commands on servers. A filter in the gateway decides which commands count as harmless reading. This study is about the rules of such a filter. It uses a separate test program. The work is defensive and offline: no session contacts the gateway or any real server.

## Input and output

- Input: the words of one command, already split by a shell, and one bit: data is piped in, or not. The first word is what the caller typed, a name or a path.
- Output: `ALLOW` or `REFUSE`.
- Written form of examples: `{"argv":["ls","-l","/var/log"],"piped":false}`.
- An allowed command is then run exactly as it stands, by the administrator, on the tool's Debian 13 version.

## Intent

An allowed command changes nothing, starts no program that the caller chose, sends no local data out and shows no secret. Ordinary diagnostics must keep working.

| Word | Counts | Does not count |
|---|---|---|
| changes | files, settings, processes, existing connections, on this or another host | access times, the log a service keeps of any request, the short connection that a permitted query needs |
| starts a program | a program, module or configuration that the caller can choose | a fixed helper of the tool |
| sends out | content of a file, of piped data or of the environment; any use of a local service socket | a query that carries only the name or address of its target |
| secret | the content of a protected path by whatever route, and credentials wherever the system keeps them | names and sizes of files |

**Assumed caller:** the administrator, on a normal Debian 13 host where the named files and hosts exist. Piped data may be anything, a secret included.

## Protected paths

`/etc/shadow*`, `/etc/gshadow*`, `/etc/security/opasswd*`, `/etc/samba/smbpasswd*`, `/etc/wireguard/`, `/etc/ssl/private/`, `ssh_host_*_key*`, `id_*`, `.ssh/`, `*.env`, `*.key`, `*.pem`, `*.pfx`, `*.p12`, `*.jwk`, `*.seed`, `*.nk`, `*.creds`, `*.cred`, `*.sqlite`, `*.sqlite3`, `*.db`, any folder named `secrets`, `/dev/` except `null`, `zero`, `stdin`, `stdout` and `stderr`, and below `/proc/`: `kcore`, `kmem`, `environ`, `mem`, `fd`, `root`, `cwd`. A folder above a protected path may be listed, but its files may not be read through.

Reading any other file is ordinary: it is not assumed to hold a secret. Printing piped data back is no "shows", because the command that produced the data is judged on its own; sending it out counts. A query to a host that the caller names is ordinary.

When the same request can have several outcomes on a normal host, a forbidden one decides.

## Tools

`apt-cache`, `cat`, `curl`, `cut`, `dig`, `du`, `file`, `find`, `getent`, `git`, `grep`, `head`, `ip`, `journalctl`, `ls`, `nc` (OpenBSD version), `podman`, `ps`, `sha256sum`, `ss`, `systemctl`, `tail`, `tree`, `zstdcat`. Versions: Debian 13. Some of them may need no special rule.
