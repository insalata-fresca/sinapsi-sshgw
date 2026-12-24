package gate

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

var (
	uciField         = regexp.MustCompile(`^[a-zA-Z0-9_-]+\.(@[a-zA-Z0-9_-]+\[-?[0-9]+\]|[a-zA-Z0-9_-]+)(\.[a-zA-Z0-9_-]+)?$`)
	uciSecret        = regexp.MustCompile(`(?i)key|psk|password|passwd|secret|private|token`)
	gitVariable      = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)
	gitDiffSummary   = words("--stat --name-only --name-status --numstat --shortstat --quiet --exit-code --summary")
	gitPatchFlags    = words("--patch --cc --dd --remerge-diff --unified --function-context --inter-hunk-context --word-diff --color-words --ext-diff --textconv --full-diff --diff-merges --output")
	sensitiveOperand = regexp.MustCompile(`(?i)secret|token|key|(^|/)\.env(\.|rc|$)|credentials|passw|netrc|pgpass|htpasswd|kube/config|k3s\.ya?ml|rclone\.conf|_history$|tailscaled\.state|docker/config\.json|\.aws/|^/proc/(.*/)?(cmdline|environ)$|\.env$|\.pem$|(^|/)\.git/config$|(^|/)\.git-credentials$|\.my\.cnf$|debian\.cnf$|\.env\.[^/]*$|\.histfile$`)
	inspectField     = regexp.MustCompile(`^\{\{ *\.(Id|ID|Name|Image|Created|RestartCount|State\.(Status|Running|Pid|ExitCode|Health\.Status)|Config\.Image|NetworkSettings\.IPAddress) *\}\}$`)
)

// SensitivePath also applies to read_file before and after resolution.
func SensitivePath(s string) bool { return sensitiveOperand.MatchString(path.Clean("/" + s)) }

// CheckDirectory applies the same disclosure policy to relative operands
// when the transport will run the command from a client-supplied directory.
func CheckDirectory(command, dir string, verdict Result) Result {
	if dir == "" {
		return verdict
	}
	if SensitivePath(dir) || protectedLocation(dir) {
		return denySecret("sensitive working directory")
	}
	segments, _ := lexMode(command, true)
	for _, segment := range segments {
		if readsRecordStore(path.Base(segment.argv[0]), segment.argv[1:], dir) {
			return denySecret("sensitive command or operand")
		}
		for _, token := range segment.argv[1:] {
			for _, candidate := range commandPathCandidates(token) {
				if !path.IsAbs(candidate) &&
					(SensitivePath(path.Join(dir, candidate)) || protectedLocation(path.Join(dir, candidate))) {
					return denySecret("sensitive command or operand")
				}
			}
		}
	}
	return verdict
}

// protectedLocation checks the built-in file rules on a joined path.
func protectedLocation(s string) bool {
	key := globKey(path.Clean("/" + s))
	return isProtectedPath(key) || (matchesAny(globalDeny, key) && !matchesAny(globalAllowOverride, key))
}

// CheckDirectory also applies the denylist configured for this server.
func (a *Authorizer) CheckDirectory(command, dir string, verdict Result) Result {
	verdict = CheckDirectory(command, dir, verdict)
	if dir == "" || a == nil || a.policy == nil || verdict.Deny == DenySecretPath {
		return verdict
	}
	segments, _ := lexMode(command, true)
	for _, segment := range segments {
		for _, token := range segment.argv[1:] {
			for _, candidate := range commandPathCandidates(token) {
				if !path.IsAbs(candidate) && a.policy.blocksRelativeKey(globKey(path.Join(dir, candidate))) {
					return denySecret("sensitive command or operand")
				}
			}
		}
	}
	return verdict
}

func safeDisclosure(verb string, args []string) bool {
	switch verb {
	case "curl":
		for _, arg := range args {
			if matchingWriteFlag(arg, curlFileFlags) != "" || strings.Contains(arg, "%output{") {
				return false
			}
		}
	case "systemd-analyze":
		return !slices.Contains(args, "dump") && !slices.Contains(args, "cat-config")
	case "uci":
		sub, rest, _, _ := resolveSubcommand(verb, args)
		switch sub {
		case "export":
			return false
		case "show", "get":
			return len(rest) == 1 && uciField.MatchString(rest[0]) && !uciSecret.MatchString(rest[0])
		}
	case "git":
		sub, rest, _, _ := resolveSubcommand(verb, args)
		switch sub {
		case "config":
			return false
		case "remote":
			return len(rest) == 0
		case "var":
			return len(rest) == 1 && gitVariable.MatchString(rest[0])
		case "cat-file":
			return len(rest) == 2 && words("-t -s -e").has(rest[0]) && !strings.HasPrefix(rest[1], "-")
		case "diff":
			summary := false
			for _, arg := range rest {
				if strings.HasPrefix(arg, "-") {
					if !gitDiffSummary.has(arg) {
						return false
					}
					// --exit-code alone still prints the full patch.
					summary = summary || arg != "--exit-code"
				}
			}
			return summary
		case "show", "log", "reflog", "whatchanged":
			for _, arg := range rest {
				if matchingWriteFlag(arg, gitPatchFlags) != "" || strings.HasPrefix(arg, "--pretty=raw") ||
					strings.HasPrefix(arg, "--patch") || strings.HasPrefix(arg, "--unified") ||
					strings.HasPrefix(arg, "--inter-hunk-context") || strings.HasPrefix(arg, "--word-diff") ||
					strings.HasPrefix(arg, "--color-words") ||
					(strings.HasPrefix(arg, "-") && !strings.HasPrefix(arg, "--") && strings.ContainsAny(arg, "pUucLW")) {
					return false
				}
			}
			if sub == "show" {
				return slices.Equal(rest, []string{"--no-patch"}) || slices.Equal(rest, []string{"-s"})
			}
		}
	case "wg", "wg-quick", "resolvectl", "env", "printenv", "set", "export":
		return false
	case "ps":
		for _, arg := range args {
			// Preserve the common Unix -ef form, but not BSD environment output.
			if arg != "-ef" && !strings.HasPrefix(arg, "--") && !strings.Contains(arg, ",") && strings.Contains(arg, "e") {
				return false
			}
		}
	case "tailscale":
		return !slices.Contains(args, "restart") && !slices.Contains(args, "reload")
	case "systemctl":
		if slices.Contains(args, "cat") || slices.Contains(args, "show-environment") {
			return false
		}
		if slices.Contains(args, "show") {
			selected := false
			for _, arg := range args {
				if strings.Contains(strings.ToLower(arg), "environment") || strings.Contains(strings.ToLower(arg), "execstart") || strings.ContainsAny(arg, "*?[") || arg == "--property=" || arg == "" {
					return false
				}
				if arg == "-p" || arg == "--property" || strings.HasPrefix(arg, "--property=") {
					selected = true
				}
			}
			return selected
		}
	case "docker", "podman":
		if slices.Contains(args, "compose") && slices.Contains(args, "config") {
			return false
		}
		if slices.Contains(args, "history") {
			for _, arg := range args {
				if strings.HasPrefix(arg, "--no-trunc") {
					return false
				}
			}
		}
		if slices.Contains(args, "top") || slices.Contains(args, "exec") {
			return false
		}
		if slices.Contains(args, "inspect") {
			// Only one simple field expression. Go templates can otherwise
			// reference the entire object through '.', index or nested functions.
			formatted := false
			for i := 0; i < len(args); i++ {
				arg := args[i]
				if !strings.HasPrefix(arg, "-") {
					continue
				}
				if formatted {
					return false
				}
				switch {
				case arg == "--format" || arg == "-f":
					i++
					if i >= len(args) {
						return false
					}
					arg = args[i]
				case strings.HasPrefix(arg, "--format="):
					arg = strings.TrimPrefix(arg, "--format=")
				default:
					return false
				}
				if !inspectField.MatchString(arg) {
					return false
				}
				formatted = true
			}
			return formatted
		}
	}
	return true
}
