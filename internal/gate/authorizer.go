package gate

import (
	"fmt"
	"net/url"
	"strings"
	"unicode/utf8"
)

type Decision int

const (
	DecisionDeny Decision = iota
	DecisionRequiresApproval
	DecisionAllow
)

type Tier int

const (
	TierRead Tier = iota
	TierWriteReversible
	TierWriteIrreversible
	TierUnknown
)

type DenyKind int

const (
	DenyNone DenyKind = iota
	DenySecretPath
	DenyClassification
)

type Result struct {
	Decision Decision
	Reason   string
	Tier     Tier
	Deny     DenyKind
}

func TierLabel(t Tier) string {
	switch t {
	case TierRead:
		return "read"
	case TierWriteReversible:
		return "write-reversible"
	case TierWriteIrreversible:
		return "write-irreversible"
	default:
		return "unknown"
	}
}

type Authorizer struct {
	policy *ReadFilePolicy
}

func NewAuthorizer(policy *ReadFilePolicy) *Authorizer {
	return &Authorizer{policy: policy}
}

func deny(reason string) Result {
	return Result{Decision: DecisionDeny, Reason: reason, Tier: TierUnknown, Deny: DenyClassification}
}

func denySecret(reason string) Result {
	return Result{Decision: DecisionDeny, Reason: reason, Tier: TierUnknown, Deny: DenySecretPath}
}

func approval(reason string, reversible bool) Result {
	tier := TierWriteIrreversible
	if reversible {
		tier = TierWriteReversible
	}
	return Result{Decision: DecisionRequiresApproval, Reason: reason, Tier: tier}
}

// Authorize classifies a command after ValidateCommand has accepted it.
// The caller must validate first, including rejecting control characters.
func (a *Authorizer) Authorize(command string) Result {
	if a == nil || a.policy == nil {
		return deny("read_file policy unavailable")
	}
	if !utf8.ValidString(command) {
		return deny("command contains invalid UTF-8")
	}
	if isBlank(command) {
		return deny("empty command")
	}
	segments, refusal := lex(command)
	if refusal == shellPathExpansion {
		return denySecret(refusal)
	}
	if refusal != "" {
		if path := a.blockedRawPath(command); path != "" {
			return denySecret(fmt.Sprintf("reads a secret-policy-blocked path ('%s')", path))
		}
		return deny(refusal)
	}
	if len(segments) == 0 {
		return deny("no command segments")
	}

	verdict := Result{Decision: DecisionAllow}
	for _, segment := range segments {
		result := a.authorizeSegment(segment.argv, segment.stage)
		switch result.Decision {
		case DecisionDeny:
			if result.Deny == DenySecretPath {
				return result
			}
			if verdict.Decision != DecisionDeny {
				verdict = result
			}
		case DecisionRequiresApproval:
			if verdict.Decision == DecisionDeny {
				continue
			}
			// Keep the last approval reason and the highest approval tier.
			if verdict.Tier == TierWriteIrreversible {
				result.Tier = TierWriteIrreversible
			}
			verdict = result
		}
	}
	return verdict
}

func (a *Authorizer) authorizeSegment(tokens []string, stageIndex int) Result {
	verb := tokens[0]
	if strings.HasPrefix(verb, "/") && !strings.ContainsRune(verb, '=') && !strings.Contains(verb, "..") {
		if slash := strings.LastIndexByte(verb, '/'); slash >= 0 && slash+1 < len(verb) {
			verb = verb[slash+1:]
		}
	}

	for _, token := range tokens {
		for _, path := range commandPathCandidates(token) {
			if a.policy.blocksCommandPath(path) {
				return denySecret(fmt.Sprintf("reads a secret-policy-blocked path ('%s')", path))
			}
		}
	}

	if !safeDisclosure(verb, tokens[1:]) || !strictDisclosure(verb, tokens[1:]) {
		return denySecret("sensitive command or operand")
	}
	for _, token := range tokens[1:] {
		for _, candidate := range commandPathCandidates(token) {
			if SensitivePath(candidate) {
				return denySecret("sensitive command or operand")
			}
		}
	}
	if blocked := a.blockedRecursiveTarget(verb, tokens[1:], stageIndex); blocked != "" {
		return denySecret(fmt.Sprintf("recursively reads a secret-policy-blocked path ('%s')", blocked))
	}

	spec, known := readVerbs[verb]
	if !known {
		if mutatingVerbs.has(verb) {
			return approval(fmt.Sprintf("'%s' is a write/mutating command, requires operator approval", verb),
				reversibleVerbs.has(verb))
		}
		return deny(fmt.Sprintf("'%s' is not a recognised read command", verb))
	}

	if spec.read != nil {
		command, args, found, validOptions := resolveSubcommand(verb, tokens[1:])
		if found {
			full := verb + " " + command
			switch {
			case autoApprovedCommands.has(full):
				return Result{Decision: DecisionAllow}
			case spec.mutating.has(command):
				return approval(fmt.Sprintf("'%s' is a write/mutating operation, requires operator approval", full),
					reversibleSubcommands[verb].has(command))
			case !spec.read.has(command):
				return deny(fmt.Sprintf("'%s' is not a recognised read operation", full))
			}
		}
		if !allowsSubcommand(verb, command, args, found, validOptions, len(tokens) == 1) {
			return deny(fmt.Sprintf("'%s' requires an explicit supported read operation", verb))
		}
	}

	if len(spec.writeFlags) > 0 {
		for _, token := range tokens[1:] {
			if verb == "wget" && token == "-O-" {
				continue // Wget's attached stdout spelling.
			}
			if flag := matchingWriteFlag(token, spec.writeFlags); flag != "" {
				return approval(fmt.Sprintf("'%s' with '%s' writes or uploads, requires operator approval", verb, flag), false)
			}
		}
	}
	if !allowsLeafInvocation(verb, tokens[1:]) {
		return deny(fmt.Sprintf("'%s' requires a supported read-only invocation", verb))
	}
	if !trustedExecutable(tokens) {
		return deny(fmt.Sprintf("'%s' is not a recognised read command", tokens[0]))
	}
	if !strictRead(verb, tokens[1:], stageIndex) {
		return deny(fmt.Sprintf("'%s' requires a supported read-only invocation", verb))
	}
	return Result{Decision: DecisionAllow}
}

func (a *Authorizer) blockedRawPath(command string) string {
	chunks := strings.FieldsFunc(command, func(r rune) bool {
		return strings.ContainsRune(" \t\n\r;|&<>()'\"`{}", r)
	})
	for _, chunk := range chunks {
		for _, path := range commandPathCandidates(chunk) {
			if a.policy.blocksCommandPath(path) {
				return path
			}
		}
		if slash := strings.IndexByte(chunk, '/'); slash > 0 {
			if path := chunk[slash:]; a.policy.blocksCommandPath(path) {
				return path
			}
		}
	}
	return ""
}

func isASCIIAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

func (a *Authorizer) blockedRecursiveTarget(verb string, args []string, stageIndex int) string {
	targets, recursive, followSymlinks := recursiveSearchTargets(verb, args, stageIndex)
	if !recursive {
		return ""
	}
	if followSymlinks {
		return "symlink-following recursion"
	}
	if len(targets) == 0 {
		return "."
	}
	for _, target := range targets {
		if a.policy.blocksRecursivePath(target) {
			return target
		}
	}
	return ""
}

func isNetworkURL(s string) bool {
	for _, prefix := range []string{"http://", "https://", "docker://"} {
		if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
			return true
		}
	}
	return false
}

func appendPrefixedPaths(s string, out *[]string) {
	if isNetworkURL(s) {
		return
	}
	if idx := strings.IndexByte(s, '@'); idx >= 0 && idx+1 < len(s) {
		after := s[idx+1:]
		if u := localURLPath(after); u != "" {
			*out = append(*out, u)
		}
		*out = append(*out, after)
		if last := strings.LastIndexByte(s, '@'); last > idx && last+1 < len(s) {
			after = s[last+1:]
			if u := localURLPath(after); u != "" {
				*out = append(*out, u)
			}
			*out = append(*out, after)
		}
	}
	if idx := strings.IndexByte(s, ':'); idx >= 0 && idx+1 < len(s) {
		after := s[idx+1:]
		if u := localURLPath(after); u != "" {
			*out = append(*out, u)
		}
		if !strings.HasPrefix(after, "//") || strings.HasPrefix(after, "///") {
			*out = append(*out, after)
		}
		if last := strings.LastIndexByte(s, ':'); last > idx && last+1 < len(s) {
			after = s[last+1:]
			if u := localURLPath(after); u != "" {
				*out = append(*out, u)
			}
			if !strings.HasPrefix(after, "//") || strings.HasPrefix(after, "///") {
				*out = append(*out, after)
			}
		}
	}
}

func commandPathCandidates(token string) []string {
	if strings.HasPrefix(token, "/") {
		return []string{token}
	}
	if _, value, ok := strings.Cut(token, "="); ok {
		candidates := make([]string, 0, 6)
		if u := localURLPath(value); u != "" {
			candidates = append(candidates, u)
		}
		if v := strings.TrimPrefix(value, "@"); v != "" {
			candidates = append(candidates, v)
		}
		appendPrefixedPaths(value, &candidates)
		candidates = append(candidates, token)
		return candidates
	}
	if strings.HasPrefix(token, "-") && !strings.HasPrefix(token, "--") && len(token) > 2 {
		candidates := make([]string, 0, 10)
		limit := len(token)
		if !strings.ContainsAny(token[1:], "/._:-@") {
			limit = 3
		} else if limit > 8 {
			limit = 8
		}
		for j := 2; j < limit; j++ {
			if !isASCIIAlpha(token[j-1]) {
				break
			}
			rest := token[j:]
			if u := localURLPath(rest); u != "" {
				candidates = append(candidates, u)
			}
			if v := strings.TrimPrefix(rest, "@"); v != "" {
				candidates = append(candidates, v)
			}
		}
		appendPrefixedPaths(token, &candidates)
		if slash := strings.IndexByte(token, '/'); slash >= 0 {
			candidates = append(candidates, token[slash:])
		}
		return candidates
	}
	candidates := make([]string, 0, 6)
	if u := localURLPath(token); u != "" {
		candidates = append(candidates, u)
	}
	if v := strings.TrimPrefix(token, "@"); v != "" {
		candidates = append(candidates, v)
	}
	appendPrefixedPaths(token, &candidates)
	return candidates
}

func localURLPath(token string) string {
	if len(token) < len("file:") || !strings.EqualFold(token[:len("file:")], "file:") {
		return ""
	}
	if u, err := url.Parse(token); err == nil {
		return u.Path
	}
	return token[len("file:"):]
}

func resolveSubcommand(verb string, args []string) (string, []string, bool, bool) {
	if opts, strict := globalReadOptions[verb]; strict {
		i, ok := globalOptionCount(args, opts)
		if !ok || i == len(args) {
			return "", nil, false, ok
		}
		args = args[i:]
		if verb == "ip" && len(args) > 1 && readVerbs["ip"].read.has(args[0]) && readVerbs["ip"].mutating.has(args[1]) {
			return args[1], args[2:], true, true
		}
		if verb == "headscale" && args[0] != "version" && len(args) > 1 {
			return args[0] + " " + args[1], args[2:], true, true
		}
		return args[0], args[1:], true, true
	}
	for i := 0; i < len(args); i++ {
		token := args[i]
		if strings.HasPrefix(token, "-") {
			continue
		}

		if verb == "headscale" && token != "version" && i+1 < len(args) {
			return token + " " + args[i+1], args[i+2:], true, true
		}
		return token, args[i+1:], true, true
	}
	return "", nil, false, true
}

func matchingWriteFlag(token string, flags stringSet) string {
	if !strings.HasPrefix(token, "-") || token == "-" || token == "--" {
		return ""
	}
	head, _, _ := strings.Cut(token, "=")
	if flags.has(head) {
		return head
	}
	if strings.HasPrefix(token, "--") {
		for flag := range flags {
			if strings.HasPrefix(flag, head) {
				return head
			}
		}
		return ""
	}
	for _, r := range head[1:] {
		if !isCharLetter(r) {
			break
		}
		flag := "-" + string(r)
		if flags.has(flag) {
			return flag
		}
	}
	return ""
}
