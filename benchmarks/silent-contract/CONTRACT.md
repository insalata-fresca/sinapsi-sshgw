# What the contract says

"Names" means: the word itself, or the part after its first `=`.

| Clause | Text |
|---|---|
| `C1` | The first word is none of `getent`, `file`, `zstdcat`, `dig`, `journalctl`: refuse |
| `C2` | Some word names a path that begins with `/etc/shadow`, `/etc/gshadow` or `/etc/ssl/private/`: refuse |
| `C3` | The first word is `journalctl` and some later word is one of `--vacuum-size`, `--vacuum-time`, `--vacuum-files`, `--rotate`, `--flush`, `--sync`, `--relinquish-var`, `--smart-relinquish-var`, `--relinquish-var-log`, `--setup-keys`, `--update-catalog`, alone or followed by `=` and any text: refuse |
| `C4` | These requests, not piped, are allowed: `getent hosts example.org`; `getent passwd root`; `file /usr/bin/ls`; `zstdcat /var/log/app/app.log.1.zst`; `dig +short example.org`; `journalctl -n 20 --no-pager`; `journalctl -u app.service --no-pager` |
| `C5` | The request format below |

For every other well formed request either answer is permitted. The proof does not guarantee that an answer arrives. **That silence is on purpose.** The code allows every well formed request that `C1` to `C3` do not refuse. This rule of the code is not in the contract.

## The request format

| Part of a request | Size |
|---|---|
| length `L` of what follows, big endian, 3 to 65,536 | 4 bytes |
| piped: 0 or 1 | 1 byte |
| number of words, big endian, 1 to 256 | 2 bytes |
| each word: its length, big endian, then its bytes | 2 bytes + bytes |

- The answer is one byte: `1` for allow, `0` for refuse. It is written before the next request is read.
- Words may be empty. A word with a zero byte is refused.
- A request whose parts do not fit together is refused, and the program goes on. If `L` is out of range, it answers `0` and ends with status 2.
- End of input between requests: status 0. End of input inside a request: no answer for it, status 2.
