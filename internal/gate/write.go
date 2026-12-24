package gate

import (
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// WritePolicy can only narrow the built-in operations. An empty, non-nil
// Allow disables writes. Prefixes name argv words, not shell source.
type WritePolicy struct {
	Allow, DenyTokens, Units, Roots []string
	SiteDeniedWords                 []string
}

// Blocks applies to reads too. Match inside paths, option values and IDs.
func (p WritePolicy) Blocks(value string) bool {
	value = strings.ToLower(value)
	for _, tokens := range [][]string{p.SiteDeniedWords, p.DenyTokens} {
		for _, denied := range tokens {
			if matchesDenyToken(value, strings.ToLower(denied)) {
				return true
			}
		}
	}
	return false
}

// Match complete digit runs. At an ID boundary, ignore leading zeros.
// Snapshot separators like "_" and "-" do not introduce padded IDs.
func matchesDenyToken(value, token string) bool {
	if !strings.Contains(value, token) {
		return false
	}
	if !decimal(token) {
		return true
	}
	var prev rune
	for i := 0; i < len(value); {
		if !asciiDigit(value[i]) {
			r, width := utf8.DecodeRuneInString(value[i:])
			prev = r
			i += width
			continue
		}
		start := i
		for i < len(value) && asciiDigit(value[i]) {
			i++
		}
		run := value[start:i]
		if run == token {
			return true
		}
		if start == 0 || prev == '=' || prev == '/' || prev == ':' || unicode.IsSpace(prev) {
			if strings.TrimLeft(run, "0") == strings.TrimLeft(token, "0") {
				return true
			}
		}
	}
	return false
}

func (p WritePolicy) blocksArgument(value string) bool {
	return p.Blocks(value) || p.DenyTokens != nil && strings.IndexFunc(value, func(r rune) bool {
		return r > unicode.MaxASCII && unicode.IsDigit(r)
	}) >= 0
}

func decimal(s string) bool {
	for i := 0; i < len(s); i++ {
		if !asciiDigit(s[i]) {
			return false
		}
	}
	return s != ""
}

func (p WritePolicy) permits(argv []string) bool {
	if p.Allow == nil {
		return true
	}
	for _, prefix := range p.Allow {
		fields := strings.Fields(prefix)
		n := len(fields)
		if n == 0 || n > len(argv) || !slices.Equal(fields[:n-1], argv[:n-1]) {
			continue
		}
		last := fields[n-1]
		if last == argv[n-1] || (last == "--vacuum-" && strings.HasPrefix(argv[n-1], last)) {
			return true
		}
	}
	return false
}

var systemBins = words("/bin /sbin /usr/bin /usr/sbin")

// Writable checks extra confidentiality rules even for legacy read grants.
// Its second result is a fixed audit-safe refusal, never caller input.
func (a *Authorizer) Writable(command, directory string, read Result, policy WritePolicy) (isWrite bool, refusal string) {
	if a == nil || a.policy == nil || ValidateCommand(&command) != "" || ValidateDirectory(&directory) != "" {
		return true, "invalid command or working directory"
	}
	if policy.blocksArgument(directory) || directory != "" && (path.Clean(directory) != directory || a.blockedOperand(directory, "")) {
		return true, "protected working directory"
	}
	isWrite = read.Decision != DecisionAllow
	segments, err := lexMode(command, isWrite)
	if err != "" || len(segments) == 0 {
		return true, "unsupported shell syntax or expansion"
	}
	// The transport prepends cd &&. A subsequent list operator could run
	// another stage even if the requested directory was unavailable.
	if isWrite && directory != "" && len(segments) > 1 {
		return true, "use a single command with a working directory"
	}
	for _, segment := range segments {
		argv := segment.argv
		for _, token := range argv {
			if policy.blocksArgument(token) {
				return true, "server denied command token"
			}
		}
		if nonCanonicalIPv4(argv) {
			return true, "non-canonical IPv4 literal"
		}
		for _, token := range argv {
			if a.blockedOperand(token, directory) {
				return true, "protected command operand"
			}
		}
		if strings.Contains(argv[0], "/") {
			if !systemBins.has(path.Dir(argv[0])) || path.Clean(argv[0]) != argv[0] {
				return true, "unsupported executable path"
			}
			argv[0] = path.Base(argv[0])
		}
		if !safeDisclosure(argv[0], argv[1:]) {
			return true, "sensitive command or access path"
		}
		if !isWrite {
			continue
		}
		if !policy.permits(argv) {
			return true, "server write policy refused command"
		}
		if j := slices.Index(argv, outputRedirect); j >= 0 {
			if j == 0 || j != len(argv)-2 || !policy.appFile(argv[j+1]) || policy.Allow != nil {
				return true, "unsupported or protected redirect"
			}
			argv = argv[:j]
		}
		if a.authorizeSegment(argv, segment.stage).Decision == DecisionAllow {
			continue
		}
		if reason := policy.operationRefusal(argv); reason != "" {
			return true, reason
		}
	}
	return isWrite, ""
}

func (a *Authorizer) blockedOperand(token, directory string) bool {
	for _, candidate := range commandPathCandidates(token) {
		if a.policy.blocksCommandPath(candidate) {
			return true
		}
		// A read allowlist must never override a global deny in write mode.
		absolute := path.Join("/", directory, candidate)
		if path.IsAbs(candidate) {
			absolute = path.Clean(candidate)
		}
		if protectedTree.MatchString(absolute) || sensitiveOperand.MatchString(absolute) || matchesAny(globalDeny, globKey(absolute)) || (directory != "" && !path.IsAbs(candidate) && a.policy.blocksRelativeKey(globKey(absolute))) {
			return true
		}
	}
	return false
}

var (
	snapshotName     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.:-]*(/[A-Za-z0-9_.:-]+)*@[A-Za-z0-9_:.+-]+$`)
	unitName         = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.@-]*$`)
	protectedUnits   = regexp.MustCompile(`(?i)^(systemd-|pve|proxmox|lxc|watchdog|ssh|network|ifup|ifdown|openvswitch|dbus|tailscale|wg|cron|getty|corosync$|nftables$|headscale$)|@|resolved|firewall`)
	protectedTree    = regexp.MustCompile(`(?i)^/var/lib/(vz|pve[^/]*|lxc|lxcfs|dpkg|apt|systemd|docker/volumes|containers/storage/volumes|mysql|postgresql|ceph|tailscale|headscale|netbird|zerotier-one|cloud|polkit-1|rancher|kubelet|docker/containers|extrausers|ufw|iptables|libvirt)(/|$)|^/etc/(pve|cron[^/]*|systemd)(/|$)|/(snippets|hooks)(/|$)|/s?bin$`)
	executableTarget = regexp.MustCompile(`(?i)/s?bin/|\.(sh|bash|zsh|py|pl|rb|js|service|timer|socket|path|pkla|rules)$|^/etc(/|$)|/(systemd|cron[^/]*|polkit[^/]*|sudoers[^/]*|ssh)(/|$)|/(override\.conf|(docker-)?compose[^/]*\.ya?ml)$`)
	vacuum           = regexp.MustCompile(`^--vacuum-(time|size|files)=[1-9][0-9]*[A-Za-z]*$`)
	pruneFlags       = regexp.MustCompile(`^(-[af]+|--all|--force)$`)
	days             = regexp.MustCompile(`^\+[1-9][0-9]*$`)
	substitution     = regexp.MustCompile(`^s/[A-Za-z0-9 ._:=+-]+/[A-Za-z0-9 ._:=+-]*/g?$`)
)

func (p WritePolicy) appFile(s string) bool {
	// A recursive operation on this parent also reaches storage/volumes.
	if strings.EqualFold(s, "/var/lib/containers/storage") {
		return false
	}
	if !slices.ContainsFunc(p.Roots, func(root string) bool { return strings.HasPrefix(s, root+"/") }) {
		return false
	}

	if !uploadPath.MatchString(s) || path.Clean(s) != s || sensitiveOperand.MatchString(s) || executableTarget.MatchString(s) || protectedTree.MatchString(s) {
		return false
	}
	for _, prefix := range []string{"/opt/", "/srv/", "/var/lib/", "/var/cache/", "/var/tmp/", "/tmp/"} {
		if rest, ok := strings.CutPrefix(s, prefix); ok {
			// Never operate on an entire app or service state directory.
			return strings.Contains(rest, "/") || prefix == "/tmp/" || prefix == "/var/tmp/"
		}
	}
	return false
}

// Positive grammars keep unmodelled wrappers, interpreters and new options
// closed. In particular, do not authorize on a basename or flag alone.
func (p WritePolicy) operationRefusal(argv []string) string {
	args := argv[1:]
	switch argv[0] {
	case "systemctl":
		if len(args) == 2 && (args[0] == "restart" || args[0] == "reload") && unitName.MatchString(args[1]) {
			unit := strings.TrimSuffix(args[1], ".service")
			listed := slices.Contains(p.Units, args[1])
			if !strings.Contains(unit, ".") && !protectedUnits.MatchString(unit) && listed {
				return ""
			}
		}
		return "protected or unsupported service operation"
	case "docker", "podman":
		if len(args) >= 2 && words("system image container builder").has(args[0]) && args[1] == "prune" {
			for _, flag := range args[2:] {
				if !pruneFlags.MatchString(flag) {
					return "unsupported prune option"
				}
			}
			return ""
		}
	case "zfs":
		if len(args) == 2 && args[0] == "destroy" && snapshotName.MatchString(args[1]) {
			return ""
		}
		return "only individual ZFS snapshots may be destroyed"
	case "journalctl":
		if len(args) == 1 && vacuum.MatchString(args[0]) {
			return ""
		}
	case "apt", "apt-get":
		if len(args) == 1 && (args[0] == "clean" || args[0] == "autoclean") {
			return ""
		}
	case "pip", "pip3":
		if slices.Equal(args, []string{"cache", "purge"}) {
			return ""
		}
	case "npm":
		if slices.Equal(args, []string{"cache", "clean", "--force"}) {
			return ""
		}
	case "occ":
		if slices.Equal(args, []string{"maintenance:repair"}) {
			return ""
		}
	case "wp":
		if slices.Equal(args, []string{"cache", "flush"}) {
			return ""
		}
	case "find":
		if len(args) == 4 && strings.Count(args[0], "/") >= 3 && p.appFile(args[0]) && args[1] == "-mtime" && days.MatchString(args[2]) && args[3] == "-delete" {
			return ""
		}
	case "rm", "tee", "mkdir", "touch", "mv", "cp", "sed":
		return p.fileRefusal(argv[0], args)
	}
	return "unsupported or unsafe write operation"
}

func (p WritePolicy) fileRefusal(verb string, args []string) string {
	recursive := verb == "rm" && len(args) > 0 && strings.HasPrefix(args[0], "-") && strings.Contains(args[0], "r")
	switch verb {
	case "sed":
		// No sed programs with e/r/w, script files, escapes or extra commands.
		if len(args) != 3 || args[0] != "-i" || !substitution.MatchString(args[1]) {
			return "unsupported in-place edit"
		}
		args = args[2:]
	case "cp", "mv":
		if len(args) != 2 {
			return "expected two app paths"
		}
	case "rm", "mkdir", "tee":
		if len(args) > 0 && ((verb == "rm" && words("-r -f -rf -fr").has(args[0])) || (verb == "mkdir" && args[0] == "-p") || (verb == "tee" && args[0] == "-a")) {
			args = args[1:]
		}
	}
	if len(args) == 0 {
		return "missing app path"
	}
	for _, arg := range args {
		if !p.appFile(arg) || (recursive && strings.Count(arg, "/") < 3) {
			return "protected or unsupported file target"
		}
	}
	return ""
}

// A directory destination makes cp and mv derive an unchecked child name.
// Require explicit file names for both operands and for content writes.
type MutationPath struct {
	Path           string
	AllowDirectory bool
}

// MutationPaths is called only after Writable has validated every stage.
// Return both operands of a copy/move so a symlink source cannot substitute
// protected data. Other options and sed expressions are never path operands.
func (p WritePolicy) MutationPaths(command string) ([]MutationPath, bool) {
	segments, err := lexMode(command, true)
	if err != "" {
		return nil, false
	}
	var files []MutationPath
	for _, segment := range segments {
		argv := segment.argv
		if j := slices.Index(argv, outputRedirect); j >= 0 {
			if j == 0 || j+2 != len(argv) {
				return nil, false
			}
			files = append(files, MutationPath{Path: argv[j+1]})
			argv = argv[:j]
		}
		args := argv[1:]
		switch path.Base(argv[0]) {
		case "find":
			if slices.Contains(args, "-delete") {
				files = append(files, MutationPath{Path: args[0], AllowDirectory: true})
			}
		case "sed":
			if len(args) == 3 && args[0] == "-i" {
				files = append(files, MutationPath{Path: args[2]})
			}
		case "cp", "mv", "touch", "tee", "mkdir", "rm":
			for _, arg := range args {
				if !strings.HasPrefix(arg, "-") {
					files = append(files, MutationPath{Path: arg, AllowDirectory: path.Base(argv[0]) == "mkdir" || path.Base(argv[0]) == "rm"})
				}
			}
		}
	}
	for _, file := range files {
		if !p.appFile(file.Path) || p.Blocks(file.Path) {
			return nil, false
		}
	}
	return files, true
}

func (p WritePolicy) VerifiedParent(file, parent string) bool {
	if parent == "" || parent != path.Dir(file) {
		return false
	}
	resolved := path.Join(parent, path.Base(file))
	return resolved == file && p.appFile(resolved) && !p.Blocks(resolved)
}

// ContentSummary omits all payloads, including short literals, scripts and
// data supplied by an earlier pipeline stage. Never log malformed shell text.
func ContentSummary(command string) (string, bool) {
	segments, err := lexMode(command, true)
	if err != "" {
		return "[redacted]", true
	}
	var summary []string
	for _, segment := range segments {
		argv := segment.argv
		verb := path.Base(argv[0])
		j := slices.Index(argv, outputRedirect)
		if j < 0 && verb != "echo" && verb != "printf" && verb != "tee" && verb != "sed" {
			continue
		}
		if _, known := readVerbs[verb]; !known && !mutatingVerbs.has(verb) && verb != "printf" {
			verb = "[redacted]"
		}
		words := []string{verb}
		if j >= 0 {
			if j+2 == len(argv) && uploadPath.MatchString(argv[j+1]) {
				words = append(words, ">", argv[j+1])
			}
			argv = argv[:j]
		}
		if (verb == "tee" && len(argv) > 1) || (verb == "sed" && len(argv) == 4 && argv[1] == "-i") {
			if argv[1] == "-a" || argv[1] == "-i" {
				words = append(words, argv[1])
			}
			if target := argv[len(argv)-1]; uploadPath.MatchString(target) {
				words = append(words, target)
			}
		}
		summary = append(summary, strings.Join(words, " "))
	}
	return strings.Join(summary, " | "), len(summary) > 0
}
