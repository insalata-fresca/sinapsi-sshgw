# Gateway rules

`rules.json` is embedded at build time. Its SHA-256 covers the exact file bytes,
including whitespace. Format `sshgw`, version `1`, requires every section named
in `schema.go`. Unknown fields, duplicate keys or names, missing sections and
empty lists fail validation.

A name is a string or an object with `name`, optional `source` and optional
`origin` set to `example`. A verb has kind `leaf` with optional `writeFlags`,
or `subcommands` with `read` and optional `mutating`. A verb, option table row,
grammar or refusal may also carry `source`. Short option strings list individual
letters. Long option lists use the same spelling as adjacent rows.

To add a protected path, append a row such as
`{"name":"/srv/example/private/**","source":"example policy"}` to
`protectedPaths`. Path globs support `*`, `**` and `?`. Name fragments and
endings are literal. The engine implements matching boundaries, command syntax,
tool-specific interpretation and precedence. No rule supplies a Go regular
expression.

Each row of `protectedPaths`, `globalDeny` and `globalAllowOverride` takes one
of the 256 slots that built-in and server lists share. A new row lowers
[the limit for server lists](../docs/upgrading.md#to-v031) by one. It also needs
a refused file and an ordinary neighbour in
`internal/gate/stored_credentials_test.go`.

Run `go run ./cmd/rules-check rules/rules.json` and `go test ./...` before
rebuilding. Check the digest with `sinapsi-sshgw version` and `/healthz`.

Names and map keys cannot have outer whitespace. Full option spellings start
with a dash. Grammar tables, engine options, ffprobe and tailscale store bare
names or letters because their parsers remove the dashes. A read verb cannot
also be a mutating verb. Write roots begin and end with a slash. Order matters
in `writeRoots`. The first matching prefix decides the depth check.

Some names remain in tool-specific checks under `internal/gate`. In `write.go`,
`protectedTree`, `executableTarget` and `appFile` handle system directories
(including /etc, /etc/pve, cron, systemd, polkit and sudoers), scripts, compose
files and container storage. In `disclosure.go`, `sensitiveOperand` handles
.env names, k3s.yaml, /proc command lines and environments, .git/config and
.git-credentials. In `sanitize.go`, `assignmentKey` also recognises sensitive
assignments in output. These checks depend on position, syntax or context.
