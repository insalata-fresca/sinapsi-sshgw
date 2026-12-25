package gate

import (
	"errors"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

type PolicyConfig struct {
	Allow []string `json:"allow"`
	Deny  []string `json:"deny"`
}

type ReadFilePolicy struct {
	allow, deny []*regexp.Regexp
}

var globalDenyList = rules.Names(rules.Default.GlobalDeny)
var globalDeny = defaultGlobs(globalDenyList...)

var globalAllowOverrideList = rules.Names(rules.Default.GlobalAllowOverride)
var globalAllowOverride = defaultGlobs(globalAllowOverrideList...)

// Packages covered by the file and uci rules.
var credentialPackages = names(policy.CredentialPackages)

// credentialPackagePaths builds the patterns for these packages.
func credentialPackagePaths() []*regexp.Regexp {
	names := slices.Sorted(maps.Keys(credentialPackages))
	for i, name := range names {
		names[i] = regexp.QuoteMeta(name)
	}
	packages := strings.Join(names, "|")
	generated := packages + "|" + literals(policy.GeneratedPackages)
	return []*regexp.Regexp{
		regexp.MustCompile(`^(.*/)?(etc/config|\.uci|var/state)/(` + packages + `)[^/]*\n?\z`),
		regexp.MustCompile(`^(.*/)?(var|tmp)/etc/(` + generated + `)([^a-z].*)?\n?\z`),
		regexp.MustCompile(`^(.*/)?(run|var|tmp)/(` + generated + `)([^a-z].*)?\.conf[^/]*\n?\z`),
	}
}

// Server allowlists cannot override these credential paths.
var protectedPathsList = rules.Names(rules.Default.ProtectedPaths)
var packagePaths = credentialPackagePaths()
var protectedPaths = append(packagePaths, defaultGlobs(protectedPathsList...)...)

// Narrow virtual-stream devices exempted from /dev/** protection.
var safeDevPathsList = rules.Names(rules.Default.SafeDevPaths)
var safeDevPaths = set(safeDevPathsList...)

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
	canonical, v := p.evaluate(remotePath, protectedPaths, safeDevPaths, globalDeny, globalAllowOverride)
	return canonical, PathReasons[v]
}

func Canonical(remotePath string) (string, protocol.PathVerdict) {
	if !strings.HasPrefix(remotePath, "/") {
		return "", protocol.PathRelative
	}
	if !utf8.ValidString(remotePath) {
		return "", protocol.PathInvalidUTF8
	}
	if strings.ContainsAny(remotePath, "*?[]") {
		return "", protocol.PathWildcard
	}
	var stack []string
	for _, segment := range strings.Split(remotePath, "/") {
		switch segment {
		case "", ".":
		case "..":
			if len(stack) == 0 {
				return "", protocol.PathEscapesRoot
			}
			stack = stack[:len(stack)-1]
		default:
			stack = append(stack, segment)
		}
	}
	path := "/" + strings.Join(stack, "/")
	return path, protocol.PathAllow
}

func (p *ReadFilePolicy) evaluate(remotePath string, protected []*regexp.Regexp, safe stringSet, denied, overrides []*regexp.Regexp) (string, protocol.PathVerdict) {
	path, reason := Canonical(remotePath)
	if reason != protocol.PathAllow {
		return "", reason
	}
	isProtectedPath := func(k string) bool { return !safe.has(k) && matchesAny(protected, k) }
	key := globKey(path)
	if isProtectedPath(key) || (remotePath != path && isProtectedPath(globKey(remotePath))) {
		return path, protocol.PathProtected
	}
	if len(p.allow) > 0 {
		switch {
		case !matchesAny(p.allow, key):
			return path, protocol.PathNotAllowlisted
		case matchesAny(p.deny, key):
			return path, protocol.PathDenyRule
		default:
			return path, protocol.PathAllow
		}
	}
	if (matchesAny(denied, key) || matchesAny(p.deny, key)) && !matchesAny(overrides, key) {
		return path, protocol.PathDenylist
	}
	return path, protocol.PathAllow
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

// Wire questions repeat the same globs. Bound retained compiled expressions.
var globCache = struct {
	sync.Mutex
	entries map[string]*regexp.Regexp
}{entries: make(map[string]*regexp.Regexp)}

func compileGlobs(globs []string) ([]*regexp.Regexp, error) {
	if len(globs) == 0 {
		return nil, nil
	}
	globCache.Lock()
	defer globCache.Unlock()
	compiled := make([]*regexp.Regexp, 0, len(globs))
	for _, glob := range globs {
		if re := globCache.entries[glob]; re != nil {
			compiled = append(compiled, re)
			continue
		}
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
		if len(globCache.entries) >= 4096 {
			clear(globCache.entries)
		}
		globCache.entries[glob] = re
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

func Lists(cfg PolicyConfig) protocol.Lists {
	return protocol.Lists{Protected: protectedPathsList, Safe: safeDevPathsList, GlobalDeny: globalDenyList, GlobalAllowOverride: globalAllowOverrideList, Allow: cfg.Allow, Deny: cfg.Deny}
}

func Names(path string, words []string) byte {
	var mask byte
	if SensitivePath(path) {
		mask |= protocol.NameCredential
	}
	if matchesAny(packagePaths, globKey(path)) {
		mask |= protocol.NamePackageFile
	}
	if RecordStore(path) {
		mask |= protocol.NameRecordStore
	}
	if (WritePolicy{SiteDeniedWords: words}).Blocks(path) {
		mask |= protocol.NameDeniedWord
	}
	return mask
}
