//go:build stage1oracle

// Benchmark adapters for docs/rattle-stage1-spec.md. The build tag keeps them,
// and their temporary replacement of the package rule lists, out of the service.

package gate

import (
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"
)

// Stage1Policy holds the six lists of spec section 5.1.
type Stage1Policy struct {
	Protected, Safe, GlobalDeny, GlobalAllowOverride, Allow, Deny []string
}

// Stage1Class is the segment class byte of spec section 6.3.
type Stage1Class uint8

const (
	Stage1Read Stage1Class = iota
	Stage1Reversible
	Stage1Irreversible
	Stage1Forbidden
	Stage1Unknown
	Stage1Secret
)

// Stage1Verdict is the response of spec section 7.6, in wire values.
type Stage1Verdict struct {
	Decision, Tier, DenyKind, Cause, LexCode uint8
	Decisive                                 uint16
}

var (
	stage1Mu    sync.Mutex
	stage1Cache = map[string]*regexp.Regexp{}
)

func stage1Compile(globs []string) ([]*regexp.Regexp, error) {
	out := make([]*regexp.Regexp, len(globs))
	for i, glob := range globs {
		re, ok := stage1Cache[glob]
		if !ok {
			compiled, err := compileGlobs([]string{glob})
			if err != nil {
				return nil, err
			}
			if len(stage1Cache) >= 4096 {
				clear(stage1Cache)
			}
			re = compiled[0]
			stage1Cache[glob] = re
		}
		out[i] = re
	}
	return out, nil
}

// Stage1Evaluate runs ReadFilePolicy.Evaluate with every rule list injected and
// returns the verdict byte of spec section 7.4.
func Stage1Evaluate(path string, p Stage1Policy) (uint8, string, error) {
	stage1Mu.Lock()
	defer stage1Mu.Unlock()
	var compiled [5][]*regexp.Regexp
	for i, list := range [][]string{p.Protected, p.GlobalDeny, p.GlobalAllowOverride, p.Allow, p.Deny} {
		c, err := stage1Compile(list)
		if err != nil {
			return 0, "", err
		}
		compiled[i] = c
	}
	oldProtected, oldDeny, oldOverride, oldSafe := protectedPaths, globalDeny, globalAllowOverride, safeDevPaths
	defer func() {
		protectedPaths, globalDeny, globalAllowOverride, safeDevPaths = oldProtected, oldDeny, oldOverride, oldSafe
	}()
	protectedPaths, globalDeny, globalAllowOverride, safeDevPaths = compiled[0], compiled[1], compiled[2], set(p.Safe...)

	policy := &ReadFilePolicy{allow: compiled[3], deny: compiled[4]}
	canonical, refusal := policy.Evaluate(path)
	switch refusal {
	case "":
		return 0x00, canonical, nil
	case "remotePath must be an absolute path":
		return 0x01, canonical, nil
	case "remotePath contains invalid UTF-8":
		return 0x02, canonical, nil
	case "remotePath must not contain wildcard characters":
		return 0x03, canonical, nil
	case "remotePath escapes root or contains unresolved '..'":
		return 0x04, canonical, nil
	case "path not in read_file allowlist for this server":
		return 0x06, canonical, nil
	case "path blocked by read_file deny rule":
		return 0x07, canonical, nil
	case "path blocked by read_file secret denylist":
		// One message covers both rules; the protected predicate separates them.
		if isProtectedPath(globKey(canonical)) || isProtectedPath(globKey(path)) {
			return 0x05, canonical, nil
		}
		return 0x08, canonical, nil
	}
	panic("stage1: unmapped refusal: " + refusal)
}

// Stage1Lex runs the read-surface lexer and maps its refusal to the result code
// and detail byte of spec section 6.1.
func Stage1Lex(command string) (code, detail uint8, segments [][]string) {
	segs, refusal := lex(command)
	if refusal == "" {
		for _, s := range segs {
			segments = append(segments, s.argv)
		}
		return 0x00, 0, segments
	}
	switch {
	case refusal == "escaped double quotes are not allowed on a read surface":
		return 0x01, 0, nil
	case strings.HasPrefix(refusal, "command contains a shell expansion ('"):
		return 0x02, refusal[len("command contains a shell expansion ('")], nil
	case strings.HasPrefix(refusal, "command contains a shell control character ('&'), chaining and backgrounding"):
		return 0x03, 0, nil
	case strings.HasPrefix(refusal, "command contains a shell control character (';')"):
		return 0x04, 0, nil
	case refusal == "pipeline has an empty stage (a leading or doubled '|')":
		return 0x05, 0, nil
	case refusal == redirectionRefusal:
		return 0x06, 0, nil
	case refusal == "shell comments ('#') are not allowed on a read surface":
		return 0x07, 0, nil
	case strings.HasPrefix(refusal, "command contains a shell control character ('"):
		rest := refusal[len("command contains a shell control character ('"):]
		switch {
		case strings.HasPrefix(rest, `\n`):
			return 0x08, '\n', nil
		case strings.HasPrefix(rest, `\r`):
			return 0x08, '\r', nil
		}
		return 0x08, rest[0], nil
	case refusal == "command has an unterminated quote":
		return 0x09, 0, nil
	case refusal == "pipeline has an empty final stage (a trailing '|')":
		return 0x0A, 0, nil
	case refusal == shellPathExpansion:
		return 0x0B, 0, nil
	}
	panic("stage1: unmapped lexer refusal: " + refusal)
}

func stage1Deny(kind DenyKind, cause, lexCode uint8, decisive uint16) Stage1Verdict {
	return Stage1Verdict{uint8(DecisionDeny), uint8(TierUnknown), uint8(kind), cause, lexCode, decisive}
}

// Stage1Precheck covers steps 1 to 4 of spec section 6.4 up to the output caps.
// done is false when aggregation over segments still has to run.
func Stage1Precheck(command string, rawSecretHit bool) (v Stage1Verdict, segments [][]string, done bool) {
	const none = 0xFFFF
	if !utf8.ValidString(command) {
		return stage1Deny(DenyClassification, 1, 0, none), nil, true
	}
	if isBlank(command) {
		return stage1Deny(DenyClassification, 2, 0, none), nil, true
	}
	code, _, segments := Stage1Lex(command)
	switch {
	case code == 0x0B || (code != 0 && rawSecretHit):
		return stage1Deny(DenySecretPath, 3, code, none), nil, true
	case code != 0:
		return stage1Deny(DenyClassification, 3, code, none), nil, true
	case len(segments) == 0:
		return stage1Deny(DenyClassification, 4, 0, none), nil, true
	}
	return Stage1Verdict{}, segments, false
}

// Stage1Aggregate is the loop of Authorizer.Authorize with the classifier
// replaced by the supplied classes. Authorize cannot take classes without a
// production change, so TestStage1AggregateMatchesAuthorize pins the two.
func Stage1Aggregate(classes []Stage1Class) Stage1Verdict {
	verdict := Result{Decision: DecisionAllow}
	decisive := uint16(0xFFFF)
	for i, class := range classes {
		var result Result
		switch class {
		case Stage1Read:
			result = Result{Decision: DecisionAllow}
		case Stage1Reversible:
			result = approval("", true)
		case Stage1Irreversible:
			result = approval("", false)
		case Stage1Secret:
			result = denySecret("")
		default:
			result = deny("")
		}
		switch result.Decision {
		case DecisionDeny:
			if result.Deny == DenySecretPath {
				return stage1Deny(DenySecretPath, 0, 0, uint16(i))
			}
			if verdict.Decision != DecisionDeny {
				verdict, decisive = result, uint16(i)
			}
		case DecisionRequiresApproval:
			if verdict.Decision == DecisionDeny {
				continue
			}
			if verdict.Tier == TierWriteIrreversible {
				result.Tier = TierWriteIrreversible
			}
			verdict, decisive = result, uint16(i)
		}
	}
	return Stage1Verdict{uint8(verdict.Decision), uint8(verdict.Tier), uint8(verdict.Deny), 0, 0, decisive}
}

// Stage1Classify derives, with the real classifier and default rule lists, the
// rawSecretHit flag and segment classes that Authorize would use for command.
func Stage1Classify(cfg *PolicyConfig, command string) (rawSecretHit bool, classes []Stage1Class, err error) {
	policy, err := NewReadFilePolicy(cfg)
	if err != nil {
		return false, nil, err
	}
	stage1Mu.Lock()
	defer stage1Mu.Unlock()
	a := NewAuthorizer(policy)
	rawSecretHit = a.blockedRawPath(command) != ""
	segments, refusal := lex(command)
	if refusal != "" {
		return rawSecretHit, nil, nil
	}
	for _, s := range segments {
		r := a.authorizeSegment(s.argv, s.stage)
		class := Stage1Forbidden
		switch {
		case r.Decision == DecisionAllow:
			class = Stage1Read
		case r.Decision == DecisionRequiresApproval && r.Tier == TierWriteReversible:
			class = Stage1Reversible
		case r.Decision == DecisionRequiresApproval:
			class = Stage1Irreversible
		case r.Deny == DenySecretPath:
			class = Stage1Secret
		}
		classes = append(classes, class)
	}
	return rawSecretHit, classes, nil
}

// Stage1DefaultPolicy returns the built-in rule lists as source strings, so the
// historical corpus can be replayed over the wire. Tests pin them to the
// compiled package values.
func Stage1DefaultPolicy() Stage1Policy {
	return Stage1Policy{
		Protected: []string{
			"**/id_*", "**/.ssh", "**/.ssh/**",
			"**/mcp-gateway", "**/mcp-gateway/**",
			"/etc/shadow*", "/etc/gshadow*", "/etc/master.passwd*",
			"/etc/security/opasswd*", "/etc/samba/smbpasswd*",
			"/etc/wireguard", "/etc/wireguard/**",
			"/etc/pve/priv", "/etc/pve/priv/**",
			"/etc/ssl/private", "/etc/ssl/private/**",
			"**/ssh_host_key*", "**/ssh_host_*_key*",
			"**/dropbear_*_host_key*",
			"/dev", "/dev/**",
			"/proc/kcore", "/proc/kmem",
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
		},
		Safe: []string{"/dev/null", "/dev/zero", "/dev/stdin", "/dev/stdout", "/dev/stderr"},
		GlobalDeny: []string{
			"**/config.env", "**/*.env",
			"**/nats-client/**", "**/*.seed", "**/*.nk", "**/*.creds",
			"**/*.key", "**/*.pem", "**/*.pfx", "**/*.p12",
			"**/id_*", "**/.ssh/**", "/root/.ssh/**",
			"**/*.sqlite", "**/*.sqlite3", "**/*.db",
			"**/secrets/**", "**/vaultwarden/**", "**/bitwarden/**", "**/infisical/**",
			"**/*.jwk", "**/*.jwks", "**/jwt/**",
			"**/mcp-gateway/**", "**/*.cred", "**/agent-keys/**", "**/agents/**",
		},
		GlobalAllowOverride: []string{"**/nginx/**/*.conf"},
	}
}
