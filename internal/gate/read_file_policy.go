package gate

import (
	"errors"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type PolicyConfig struct {
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
}

type ReadFilePolicy struct {
	allow, deny []*regexp.Regexp
}

var globalDeny = defaultGlobs(
	"**/config.env", "**/*.env",
	"**/nats-client/**", "**/*.seed", "**/*.nk", "**/*.creds",
	"**/*.key", "**/*.pem", "**/*.pfx", "**/*.p12",
	"**/id_*", "**/.ssh/**", "/root/.ssh/**",
	"**/*.sqlite", "**/*.sqlite3", "**/*.db",
	"**/secrets/**", "**/vaultwarden/**", "**/bitwarden/**", "**/infisical/**",
	"**/*.jwk", "**/*.jwks", "**/jwt/**",
	"**/mcp-gateway/**", "**/*.cred", "**/agent-keys/**", "**/agents/**",
)

var globalAllowOverride = defaultGlobs("**/nginx/**/*.conf")

// Packages covered by the file and uci rules.
var credentialPackages = words("network wireless rpcd uhttpd ddns openvpn ipsec swanctl travelmate acme snmpd " +
	"mosquitto xl2tpd pptpd nut_monitor nut_server samba4 keepalived transmission aria2 frpc frps cloudflared " +
	"etherwake dawn zerotier shadowsocks-libev chilli opennds")

// credentialPackagePaths builds the patterns for these packages.
func credentialPackagePaths() []*regexp.Regexp {
	names := slices.Sorted(maps.Keys(credentialPackages))
	for i, name := range names {
		names[i] = regexp.QuoteMeta(name)
	}
	packages := strings.Join(names, "|")
	generated := packages + "|httpd|nut"
	return []*regexp.Regexp{
		regexp.MustCompile(`^(.*/)?(etc/config|\.uci|var/state)/(` + packages + `)[^/]*\n?\z`),
		regexp.MustCompile(`^(.*/)?(var|tmp)/etc/(` + generated + `)([^a-z].*)?\n?\z`),
		regexp.MustCompile(`^(.*/)?(run|var|tmp)/(` + generated + `)([^a-z].*)?\.conf[^/]*\n?\z`),
	}
}

// Server allowlists cannot override these credential paths.
var protectedPaths = append(credentialPackagePaths(), defaultGlobs(
	"**/id_*", "**/.ssh", "**/.ssh/**",
	"**/mcp-gateway", "**/mcp-gateway/**",
	"**/etc/shadow*", "**/etc/gshadow*", "**/etc/master.passwd*",
	"**/etc/security/opasswd*", "**/etc/samba/smbpasswd*",
	"/var/backups/shadow*", "/var/backups/gshadow*",
	"**/etc/wireguard", "**/etc/wireguard/**",
	"**/etc/pve/priv", "**/etc/pve/priv/**",
	"**/etc/ssl/private", "**/etc/ssl/private/**",
	"**/hostapd*.conf", "**/wpa_supplicant*.conf", "**/tmp/wireguard", "**/tmp/wireguard/**",
	"**/ssh_host_key*", "**/ssh_host_*_key*",
	"**/dropbear_*_host_key*",
	"/dev", "/dev/**",
	"/proc/kcore", "/proc/kmem",
	"/proc/kmsg", "**/trace_pipe",
	"/proc/**/pagemap",
	"/proc/**/root", "/proc/**/root/**",
	"/proc/**/cwd", "/proc/**/cwd/**",
	"/proc/**/fd", "/proc/**/fd/**",
	"/proc/**/fdinfo", "/proc/**/fdinfo/**",
	"/proc/**/environ",
	"/proc/**/mem",
	"/proc/**/map_files", "/proc/**/map_files/**",
	"/proc/self", "/proc/self/**",
	"/proc/thread-self", "/proc/thread-self/**",
)...)

// Narrow virtual-stream devices exempted from /dev/** protection.
var safeDevPaths = set("/dev/null", "/dev/zero", "/dev/stdin", "/dev/stdout", "/dev/stderr")

func isProtectedPath(key string) bool {
	if safeDevPaths.has(key) {
		return false
	}
	return matchesAny(protectedPaths, key)
}

func NewReadFilePolicy(cfg *PolicyConfig) (*ReadFilePolicy, error) {
	p := &ReadFilePolicy{}
	if cfg == nil {
		return p, nil
	}
	var err error
	p.allow, err = compileGlobs(cfg.Allow)
	if err != nil {
		return nil, err
	}
	p.deny, err = compileGlobs(cfg.Deny)
	if err != nil {
		return nil, err
	}
	return p, nil
}

// Evaluate applies the configured globs to the lexical absolute path.
// An uninitialized policy refuses the path. A nonempty allowlist uses
// only its explicit allows and denies, as in the C# policy.
func (p *ReadFilePolicy) Evaluate(remotePath string) (canonicalPath string, refusal string) {
	if p == nil {
		return "", "read_file policy unavailable"
	}
	if !strings.HasPrefix(remotePath, "/") {
		return "", "remotePath must be an absolute path"
	}
	if !utf8.ValidString(remotePath) {
		return "", "remotePath contains invalid UTF-8"
	}
	if strings.ContainsAny(remotePath, "*?[]") {
		return "", "remotePath must not contain wildcard characters"
	}
	var stack []string
	for _, segment := range strings.Split(remotePath, "/") {
		switch segment {
		case "", ".":
		case "..":
			if len(stack) == 0 {
				return "", "remotePath escapes root or contains unresolved '..'"
			}
			stack = stack[:len(stack)-1]
		default:
			stack = append(stack, segment)
		}
	}
	path := "/" + strings.Join(stack, "/")
	key := globKey(path)
	if isProtectedPath(key) || (remotePath != path && isProtectedPath(globKey(remotePath))) {
		return path, "path blocked by read_file secret denylist"
	}
	if len(p.allow) > 0 {
		switch {
		case !matchesAny(p.allow, key):
			return path, "path not in read_file allowlist for this server"
		case matchesAny(p.deny, key):
			return path, "path blocked by read_file deny rule"
		default:
			return path, ""
		}
	}
	if (matchesAny(globalDeny, key) || matchesAny(p.deny, key)) && !matchesAny(globalAllowOverride, key) {
		return path, "path blocked by read_file secret denylist"
	}
	return path, ""
}

// Relative command arguments have no known remote working directory here.
// Check credential names and components independently of that directory.
func (p *ReadFilePolicy) blocksCommandPath(candidate string) bool {
	if p == nil {
		return true
	}
	if candidate == "" {
		return false
	}
	if strings.HasPrefix(candidate, "/") {
		_, refusal := p.Evaluate(candidate)
		return refusal != ""
	}
	if len(p.deny) == 0 && !strings.ContainsAny(candidate, "/._-") {
		return false
	}
	for strings.HasPrefix(candidate, "./") || strings.HasPrefix(candidate, "../") {
		_, candidate, _ = strings.Cut(candidate, "/")
	}
	raw := "/" + candidate
	if p.blocksRelativeKey(globKey(raw)) {
		return true
	}
	if clean := path.Clean(raw); clean != raw {
		return p.blocksRelativeKey(globKey(clean))
	}
	return false
}

func (p *ReadFilePolicy) blocksRelativeKey(key string) bool {
	return isProtectedPath(key) ||
		(matchesAny(globalDeny, key) || matchesAny(p.deny, key)) && !matchesAny(globalAllowOverride, key)
}

// blocksRecursivePath allows recursive search/read targets only when they
// are clean canonical absolute paths strictly under /var/log (no '..', no
// wildcards, and permitted by Evaluate).
func (p *ReadFilePolicy) blocksRecursivePath(target string) bool {
	if p == nil || target == "" || !strings.HasPrefix(target, "/") {
		return true
	}
	for _, segment := range strings.Split(target, "/") {
		if segment == ".." {
			return true
		}
	}
	canonical, refusal := p.Evaluate(target)
	if refusal != "" {
		return true
	}
	return canonical != "/var/log" && !strings.HasPrefix(canonical, "/var/log/")
}

func matchesAny(globs []*regexp.Regexp, key string) bool {
	for _, glob := range globs {
		if glob.MatchString(key) {
			return true
		}
	}
	return false
}

func defaultGlobs(globs ...string) []*regexp.Regexp {
	compiled, err := compileGlobs(globs)
	if err != nil {
		panic(err)
	}
	return compiled
}

func compileGlobs(globs []string) ([]*regexp.Regexp, error) {
	compiled := make([]*regexp.Regexp, 0, len(globs))
	for _, glob := range globs {
		if !utf8.ValidString(glob) {
			return nil, errors.New("read_file glob contains invalid UTF-8")
		}
		var pattern strings.Builder
		pattern.WriteString("^")
		key := globKey(glob)
		for i := 0; i < len(key); {
			r, width := utf8.DecodeRuneInString(key[i:])
			i += width
			switch r {
			case '*':
				if i < len(key) && key[i] == '*' {
					pattern.WriteString(".*")
					i++
				} else {
					pattern.WriteString("[^/]*")
				}
			case '?':
				pattern.WriteString("[^/]")
			default:
				pattern.WriteString(regexp.QuoteMeta(string(r)))
			}
		}
		// .NET '$' also matches immediately before one final LF.
		pattern.WriteString("(?:\\n)?\\z")
		re, err := regexp.Compile(pattern.String())
		if err != nil {
			return nil, err
		}
		compiled = append(compiled, re)
	}
	return compiled, nil
}

// Encode each UTF-16 code unit as one regex character. Go regex cannot match
// raw surrogates, so reserve a supplementary range for their code units.
// All original supplementary runes are encoded this way, avoiding collisions.
func globKey(s string) string {
	var key strings.Builder
	for _, r := range s {
		if r <= '\uFFFF' {
			key.WriteRune(invariantLower(r))
		} else {
			hi, lo := utf16.EncodeRune(r)
			key.WriteRune(0x10000 + hi - 0xD800)
			key.WriteRune(0x10000 + lo - 0xD800)
		}
	}
	return key.String()
}
