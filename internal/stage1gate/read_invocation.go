//go:build stage1oracle

// Frozen at 5e1c782 for the Stage 1 benchmark.
package gate

import "strings"

type optionSpec struct {
	switches stringSet
	values   stringSet
}

var globalReadOptions = map[string]optionSpec{
	"ip":          {switches: words("-4 -6 -s -d -o -j -br -h -r -p")},
	"git":         {switches: words("--no-pager --no-optional-locks --literal-pathspecs"), values: words("-C --git-dir --work-tree --namespace")},
	"docker":      {values: words("--context --host -H")},
	"podman":      {},
	"ipmitool":    {},
	"nats":        {},
	"tailscale":   {},
	"systemctl":   {switches: words("--no-pager --no-legend --plain --full --all -a --system --user --quiet -q --failed --reverse --recursive -r --value --no-ask-password -l"), values: words("-t --type --state -p --property -n --lines -o --output")},
	"hostnamectl": {switches: words("--static --transient --pretty --no-ask-password --version --help"), values: words("--json")},
	"uci":         {switches: words("-q -X -n -N")},
	"wg":          {},
	"mwan3":       {},
	"opkg":        {},
	"dnsmasq":     {},
	"firewall":    {},
	"network":     {},
	"skopeo":      {},
	"zfs":         {},
	"zpool":       {},
	"pvesm":       {},
	"pct":         {},
	"qm":          {},
	"headscale":   {values: words("-o --output")},
}

// globalOptionCount stops at the first positional argument. Unknown options
// could consume a following word and change which subcommand actually runs.
func globalOptionCount(args []string, spec optionSpec) (int, bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			return i, true
		}
		if spec.switches.has(arg) {
			continue
		}
		name, _, attached := strings.Cut(arg, "=")
		if !spec.values.has(name) {
			return 0, false
		}
		if !attached {
			i++
			if i == len(args) {
				return 0, false
			}
		}
	}
	return len(args), true
}

// These command families require an exact action within a namespace.
var nestedReads = map[string]map[string]stringSet{
	"docker": {
		"compose":   words("ls ps images logs top version config"),
		"container": words("ls list ps inspect logs port stats top diff"),
		"image":     words("ls list inspect history"),
		"network":   words("ls list inspect"),
		"system":    words("df info"),
		"volume":    words("ls list inspect"),
	},
	"podman": {
		"container": words("ls list ps inspect logs port stats top diff exists"),
		"image":     words("ls list inspect history exists tree"),
		"manifest":  words("inspect exists"),
		"network":   words("ls list inspect exists"),
		"pod":       words("ls list ps inspect stats top exists"),
		"system":    words("df info"),
		"volume":    words("ls list inspect exists"),
	},
	"nats": {
		"account":  words("info"),
		"consumer": words("info list ls report"),
		"context":  words("info list ls"),
		"kv":       words("get history keys list ls status watch"),
		"object":   words("info list ls status watch"),
		"schema":   words("info list ls"),
		"server":   words("check info list ls ping report"),
		"stream":   words("info list ls report view"),
	},
	"ipmitool": {
		"chassis": words("status"),
		"fru":     words("print"),
		"lan":     words("print"),
		"mc":      words("info selftest"),
		"sdr":     words("info list elist get type"),
		"sel":     words("info list elist get time"),
		"sensor":  words("list get"),
		"user":    words("list summary"),
	},
	"tailscale": {
		"dns":     words("status"),
		"lock":    words("status"),
		"metrics": words("print"),
	},
}

func allowsSubcommand(verb, command string, args []string, found, validOptions, bare bool) bool {
	if !found {
		switch verb {
		case "wg":
			return bare
		case "systemctl", "hostnamectl":
			return validOptions
		default:
			_, strict := globalReadOptions[verb]
			return !strict
		}
	}
	if actions, nested := nestedReads[verb][command]; nested {
		if len(args) == 0 || !actions.has(args[0]) {
			return false
		}
		if verb == "ipmitool" && command == "sel" && args[0] == "time" {
			return len(args) == 2 && args[1] == "get"
		}
		if verb == "docker" && command == "compose" && args[0] == "config" {
			for _, arg := range args[1:] {
				if matchingWriteFlag(arg, dockerComposeConfigUnsafe) != "" {
					return false
				}
			}
		}
	}
	switch verb {
	case "ip":
		if len(args) == 0 {
			return true // Exact objects have a read-only default.
		}
		if command == "netns" {
			return args[0] == "list" || args[0] == "list-id"
		}
		return args[0] == "show" || args[0] == "list" || (command == "route" && args[0] == "get")
	case "git":
		return allowsGit(command, args)
	case "hostnamectl":
		for _, arg := range args {
			if !strings.HasPrefix(arg, "-") {
				return false
			}
		}
		return true
	case "nats":
		if command == "sub" {
			for _, arg := range args {
				if matchingWriteFlag(arg, natsSubUnsafe) != "" {
					return false
				}
			}
		}
		return true
	case "wg":
		if command == "show" {
			for _, arg := range args {
				if wgShowUnsafe.has(arg) {
					return false
				}
			}
		}
		return true
	default:
		return true
	}
}

var dockerComposeConfigUnsafe = words("-o --output")
var natsSubUnsafe = words("--dump --ack --queue")
var wgShowUnsafe = words("private-key preshared-keys dump")

var gitConfigReadModes = words("--get --get-all --get-regexp --get-urlmatch --list -l")
var gitConfigReadOptions = words("--global --local --system --worktree --show-origin --show-scope --name-only --null -z --includes --no-includes")
var gitBranchUnsafe = words("-d -D -m -M -c -C -u -f --delete --move --copy --set-upstream-to --unset-upstream --edit-description --create-reflog --force")
var gitBranchListFlags = words("-l --list --contains --no-contains --merged --no-merged --points-at")
var gitTagUnsafe = words("-a -s -u -f -d -m -F --annotate --sign --local-user --force --delete --message --file --cleanup")
var gitTagListFlags = words("-l --list -v --verify -n --contains --no-contains --merged --no-merged --points-at")
var gitRemoteReadSubcommands = words("show get-url")
var gitReflogReadSubcommands = words("show exists")

func allowsGit(command string, args []string) bool {
	switch command {
	case "config":
		readMode, operand := false, false
		for _, arg := range args {
			switch {
			case gitConfigReadModes.has(arg) || (!operand && (arg == "get" || arg == "list")):
				if readMode || operand {
					return false
				}
				readMode = true
			case !operand && gitConfigReadOptions.has(arg):
			case strings.HasPrefix(arg, "-"):
				return false
			default:
				operand = true
			}
		}
		return readMode
	case "remote":
		for _, arg := range args {
			if arg == "-v" || arg == "--verbose" {
				continue
			}
			if strings.HasPrefix(arg, "-") {
				return false
			}
			return gitRemoteReadSubcommands.has(arg)
		}
		return true
	case "branch":
		listMode, positionals := false, 0
		for _, arg := range args {
			if matchingWriteFlag(arg, gitBranchUnsafe) != "" {
				return false
			}
			head, _, _ := strings.Cut(arg, "=")
			if gitBranchListFlags.has(head) {
				listMode = true
				continue
			}
			if !strings.HasPrefix(arg, "-") {
				positionals++
			}
		}
		return positionals == 0 || listMode
	case "tag":
		listMode, positionals := false, 0
		for _, arg := range args {
			if matchingWriteFlag(arg, gitTagUnsafe) != "" {
				return false
			}
			head, _, _ := strings.Cut(arg, "=")
			if gitTagListFlags.has(head) {
				listMode = true
				continue
			}
			if !strings.HasPrefix(arg, "-") {
				positionals++
			}
		}
		return positionals == 0 || listMode
	case "symbolic-ref":
		positionals := 0
		for _, arg := range args {
			if matchingWriteFlag(arg, words("-d --delete")) != "" {
				return false
			}
			if !strings.HasPrefix(arg, "-") {
				positionals++
			}
		}
		return positionals <= 1
	case "reflog":
		for _, arg := range args {
			if strings.HasPrefix(arg, "-") {
				continue
			}
			return gitReflogReadSubcommands.has(arg)
		}
		return true
	}
	for _, arg := range args {
		if matchingWriteFlag(arg, gitUnsafeOptions) != "" {
			return false
		}
	}
	return true
}

var gitUnsafeOptions = words("--ext-diff --textconv --output")

var hostnameReadOptions = words("-a -A -d -f -i -I -s -y --alias --all-fqdns --domain --fqdn --long --ip-address --all-ip-addresses --short --yp --nis --version --help")
var netcatUnsafeOptions = words("-e -c -o -x -l --exec --sh-exec --lua-exec --output --hex-dump --listen --broker --chat")
var rgUnsafeOptions = words("--pre --pre-glob")
var fileUnsafeOptions = words("-f --files-from")
var curlUnsafeOptions = words("--variable --expand-url --expand-header --expand-user --expand-cookie --expand-referer --expand-url-query --proto --proto-default --proto-redir")
var systemdAnalyzeUnsafe = words("set-log-level set-log-target service-watchdogs")
var dateValueOptions = words("-d --date -f --file -r --reference")

var uniqOptions = optionSpec{
	switches: words("-c -d -D -i -u -z --count --repeated --all-repeated --ignore-case --unique --zero-terminated"),
	values:   words("-f -s -w --skip-fields --skip-chars --check-chars"),
}

var xxdOptions = optionSpec{
	switches: words("-a -b -C -E -e -g0 -i -p -u -v"),
	values:   words("-c -g -l -o -s"),
}

func allowsLeafInvocation(verb string, args []string) bool {
	switch verb {
	case "command":
		return len(args) >= 2 && (args[0] == "-v" || args[0] == "-V")
	case "dotnet":
		return len(args) == 1 && (args[0] == "--info" || args[0] == "--version" || args[0] == "--list-runtimes" || args[0] == "--list-sdks")
	case "nc", "ncat":
		for _, arg := range args {
			if matchingWriteFlag(arg, netcatUnsafeOptions) != "" {
				return false
			}
		}
	case "rg":
		for _, arg := range args {
			if matchingWriteFlag(arg, rgUnsafeOptions) != "" {
				return false
			}
		}
	case "ffprobe":
		for _, arg := range args {
			if arg == "-o" || arg == "-output" {
				return false
			}
		}
	case "sort", "wc", "du":
		for _, arg := range args {
			head, _, _ := strings.Cut(arg, "=")
			if len(head) >= 5 && strings.HasPrefix("--files0-from", head) {
				return false
			}
		}
	case "file":
		for _, arg := range args {
			if matchingWriteFlag(arg, fileUnsafeOptions) != "" {
				return false
			}
		}
	case "zstdcat":
		for _, arg := range args {
			head, _, _ := strings.Cut(arg, "=")
			if len(head) >= 4 && strings.HasPrefix("--filelist", head) {
				return false
			}
		}
	case "tree":
		for _, arg := range args {
			head, _, _ := strings.Cut(arg, "=")
			if len(head) >= 4 && strings.HasPrefix("--fromfile", head) {
				return false
			}
		}
	case "systemd-analyze":
		for i, arg := range args {
			if strings.HasPrefix(arg, "-") {
				continue
			}
			if systemdAnalyzeUnsafe.has(arg) {
				return false
			}
			if (arg == "log-level" || arg == "log-target") && i+1 < len(args) {
				return false
			}
			break
		}
	case "date":
		return readOnlyDate(args)
	case "hostname":
		for _, arg := range args {
			if !hostnameReadOptions.has(arg) {
				return false
			}
		}
	case "uniq", "xxd":
		spec := uniqOptions
		if verb == "xxd" {
			spec = xxdOptions
		}
		return hasAtMostOneFile(args, spec)
	case "curl":
		return readOnlyCurl(args)
	case "wget":
		return readOnlyWget(args)
	}
	return true
}

// Quoting stops shell expansion but curl also expands URL ranges and lists.
// Only trust a standalone globoff switch in an unambiguous option position.
func curlGloboff(args []string) bool {
	off, options := false, true
	for _, arg := range args {
		switch arg {
		case "--no-globoff", "--next", "-:":
			return false
		case "-g", "--globoff":
			if options {
				off = true
			}
		case "-s", "-S", "-sS", "--silent", "--show-error", "-L", "--location", "-I", "--head", "-f", "--fail":
		default:
			if strings.HasPrefix(arg, "-") {
				options = false // An unknown option could consume the next word.
			}
		}
	}
	return off
}

func readOnlyCurl(args []string) bool {
	globoff := curlGloboff(args)
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--expand-") || matchingWriteFlag(arg, curlUnsafeOptions) != "" {
			return false
		}
		head, value, attached := strings.Cut(arg, "=")
		if head == "--url-query" || (strings.HasPrefix("--url-query", head) && len(head) >= 6) {
			if !attached {
				if i+1 >= len(args) {
					return false
				}
				i++
				value = args[i]
			}
			if strings.ContainsRune(value, '@') {
				return false
			}
			continue
		}
		if !globoff && strings.ContainsAny(arg, "{}[]") {
			// A write-out format is data, not a URL.
			format := i > 0 && (args[i-1] == "-w" || args[i-1] == "--write-out") && strings.HasPrefix(arg, "%{")
			if !format && (!strings.HasPrefix(arg, "-") || head == "--url") {
				return false
			}
		}
		if hasDisallowedCurlScheme(arg) || (attached && hasDisallowedCurlScheme(value)) {
			return false
		}
	}
	return true
}

func hasDisallowedCurlScheme(s string) bool {
	if len(s) >= len("file:") && strings.EqualFold(s[:len("file:")], "file:") {
		return true
	}
	idx := strings.Index(s, "://")
	if idx < 0 {
		return false
	}
	scheme := s[:idx]
	if !isURIScheme(scheme) {
		return false
	}
	return !strings.EqualFold(scheme, "http") && !strings.EqualFold(scheme, "https")
}

func isURIScheme(s string) bool {
	if s == "" || !isASCIIAlpha(s[0]) {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !isASCIIAlpha(c) && !asciiDigit(c) && c != '+' && c != '-' && c != '.' {
			return false
		}
	}
	return true
}

// Only list flags that unconditionally require a mandatory non-path argument.
// Optional-value flags (such as --color) and boolean flags must never consume
// the following positional token.
var grepValueLongOptions = words(
	"--regexp --file --max-count --after-context --before-context --context " +
		"--directories --devices --include --exclude --exclude-from --exclude-dir " +
		"--label --binary-files",
)

var rgValueLongOptions = words(
	"--regexp --file --glob --iglob --type --type-not --type-add --type-clear " +
		"--after-context --before-context --context --max-count --max-depth " +
		"--max-filesize --max-columns --color --colors --encoding --engine " +
		"--path-separator --threads --sort --sortr --replace " +
		"--field-context-separator --field-match-separator --context-separator " +
		"--hostname-bin --ignore-file --pre --pre-glob",
)

var lsValueLongOptions = words(
	"--ignore --hide --tabsize --width --block-size --format --indicator-style " +
		"--quoting-style --sort --time --time-style",
)

var treeValueOptions = words("-L -P -I -o -H -T --charset --filelimit --timefmt --sort --infofile")

func recursiveSearchTargets(verb string, args []string, stageIndex int) ([]string, bool, bool) {
	switch verb {
	case "grep", "egrep", "fgrep", "zgrep", "zstdgrep":
		return grepRecursiveTargets(args)
	case "rg":
		return rgRecursiveTargets(args, stageIndex)
	case "find":
		targets, follow := findTargets(args)
		return targets, true, follow
	case "ls":
		return lsRecursiveTargets(args)
	case "tree":
		targets, follow := treeTargets(args)
		return targets, true, follow
	case "zcat", "gzcat", "bzcat", "xzcat", "lzcat", "zstdcat":
		targets, recursive := compressedCatRecursiveTargets(args)
		return targets, recursive, recursive
	default:
		return nil, false, false
	}
}

func isRecurseActionPrefix(val string) bool {
	return val != "" && strings.HasPrefix("recurse", val)
}

func grepRecursiveTargets(args []string) ([]string, bool, bool) {
	recursive, follow, hasPattern, afterOptions := false, false, false, false
	var positionals []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !afterOptions && arg == "--" {
			afterOptions = true
			continue
		}
		if afterOptions || arg == "-" || !strings.HasPrefix(arg, "-") {
			positionals = append(positionals, arg)
			continue
		}
		if strings.HasPrefix(arg, "--") {
			name, val, attached := strings.Cut(arg, "=")
			switch {
			case len(name) >= 3 && strings.HasPrefix("--recursive", name):
				recursive = true
			case len(name) >= 5 && strings.HasPrefix("--dereference-recursive", name):
				recursive = true
				follow = true
			case len(name) >= 4 && strings.HasPrefix("--directories", name):
				if !attached && i+1 < len(args) {
					i++
					val = args[i]
				}
				if isRecurseActionPrefix(val) {
					recursive = true
				}
			case name == "--regexp" || name == "--file":
				hasPattern = true
				if !attached && i+1 < len(args) {
					i++
				}
			case grepValueLongOptions.has(name):
				if !attached && i+1 < len(args) {
					i++
				}
			}
			continue
		}
		for k := 1; k < len(arg); k++ {
			c := arg[k]
			switch c {
			case 'r':
				recursive = true
			case 'R':
				recursive = true
				follow = true
			case 'd':
				val := arg[k+1:]
				if val == "" && i+1 < len(args) {
					i++
					val = args[i]
				}
				if isRecurseActionPrefix(val) {
					recursive = true
				}
				k = len(arg)
			case 'e', 'f':
				hasPattern = true
				if k+1 == len(arg) && i+1 < len(args) {
					i++
				}
				k = len(arg)
			case 'm', 'A', 'B', 'C', 'D':
				if k+1 == len(arg) && i+1 < len(args) {
					i++
				}
				k = len(arg)
			}
		}
	}
	if !recursive {
		return nil, false, false
	}
	if hasPattern {
		return positionals, true, follow
	}
	if len(positionals) > 1 {
		return positionals[1:], true, follow
	}
	return nil, true, follow
}

func compressedCatRecursiveTargets(args []string) ([]string, bool) {
	recursive, afterOptions := false, false
	var targets []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !afterOptions && arg == "--" {
			afterOptions = true
			continue
		}
		if afterOptions || arg == "-" || !strings.HasPrefix(arg, "-") {
			targets = append(targets, arg)
			continue
		}
		if strings.HasPrefix(arg, "--") {
			name, _, _ := strings.Cut(arg, "=")
			if len(name) >= 3 && strings.HasPrefix("--recursive", name) {
				recursive = true
			}
			continue
		}
		for k := 1; k < len(arg); k++ {
			if arg[k] == 'r' || arg[k] == 'R' {
				recursive = true
			}
		}
	}
	if !recursive {
		return nil, false
	}
	return targets, true
}

func rgRecursiveTargets(args []string, stageIndex int) ([]string, bool, bool) {
	filesMode, follow, hasPattern, afterOptions := false, false, false, false
	var positionals []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !afterOptions && arg == "--" {
			afterOptions = true
			continue
		}
		if afterOptions || arg == "-" || !strings.HasPrefix(arg, "-") {
			positionals = append(positionals, arg)
			continue
		}
		if strings.HasPrefix(arg, "--") {
			name, _, attached := strings.Cut(arg, "=")
			switch {
			case name == "--files":
				filesMode = true
			case name == "--follow":
				follow = true
			case name == "--regexp" || name == "--file":
				hasPattern = true
				if !attached && i+1 < len(args) {
					i++
				}
			case rgValueLongOptions.has(name):
				if !attached && i+1 < len(args) {
					i++
				}
			}
			continue
		}
		for k := 1; k < len(arg); k++ {
			c := arg[k]
			switch c {
			case 'L':
				follow = true
			case 'e', 'f':
				hasPattern = true
				if k+1 == len(arg) && i+1 < len(args) {
					i++
				}
				k = len(arg)
			case 'g', 't', 'T', 'A', 'B', 'C', 'm', 'd', 'E', 'M', 'j', 'r':
				if k+1 == len(arg) && i+1 < len(args) {
					i++
				}
				k = len(arg)
			}
		}
	}
	var targets []string
	if filesMode || hasPattern {
		targets = positionals
	} else if len(positionals) > 1 {
		targets = positionals[1:]
	}
	if len(targets) == 0 && stageIndex > 0 && !filesMode {
		return nil, false, false
	}
	return targets, true, follow
}

func findTargets(args []string) ([]string, bool) {
	i, follow := 0, false
	for i < len(args) {
		arg := args[i]
		if arg == "-L" {
			follow = true
			i++
			continue
		}
		if arg == "-H" || arg == "-P" || strings.HasPrefix(arg, "-O") {
			i++
			continue
		}
		if arg == "-D" {
			i += 2
			continue
		}
		break
	}
	var targets []string
	for ; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") || arg == "!" || arg == "(" || arg == ")" {
			break
		}
		targets = append(targets, arg)
	}
	for ; i < len(args); i++ {
		if args[i] == "-follow" {
			follow = true
		}
	}
	return targets, follow
}

func lsRecursiveTargets(args []string) ([]string, bool, bool) {
	recursive, follow, afterOptions := false, false, false
	var targets []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !afterOptions && arg == "--" {
			afterOptions = true
			continue
		}
		if afterOptions || arg == "-" || !strings.HasPrefix(arg, "-") {
			targets = append(targets, arg)
			continue
		}
		if strings.HasPrefix(arg, "--") {
			name, _, attached := strings.Cut(arg, "=")
			switch {
			case name == "--recursive" || (len(name) >= 5 && strings.HasPrefix("--recursive", name)):
				recursive = true
			case len(name) >= 6 && strings.HasPrefix("--dereference", name):
				follow = true
			case lsValueLongOptions.has(name) && !attached && i+1 < len(args):
				i++
			}
			continue
		}
		for k := 1; k < len(arg); k++ {
			c := arg[k]
			switch c {
			case 'R':
				recursive = true
			case 'L':
				follow = true
			case 'I', 'T', 'w':
				if k+1 == len(arg) && i+1 < len(args) {
					i++
				}
				k = len(arg)
			}
		}
	}
	if !recursive {
		return nil, false, false
	}
	return targets, true, follow
}

func treeTargets(args []string) ([]string, bool) {
	follow, afterOptions := false, false
	var targets []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !afterOptions && arg == "--" {
			afterOptions = true
			continue
		}
		if afterOptions || arg == "-" || !strings.HasPrefix(arg, "-") {
			targets = append(targets, arg)
			continue
		}
		name, _, attached := strings.Cut(arg, "=")
		if treeValueOptions.has(name) {
			if !attached && i+1 < len(args) {
				i++
			}
			continue
		}
		if !strings.HasPrefix(arg, "--") && strings.ContainsRune(arg[1:], 'l') {
			follow = true
		}
	}
	return targets, follow
}

func readOnlyDate(args []string) bool {
	afterOptions := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !afterOptions && arg == "--" {
			afterOptions = true
			continue
		}
		if !afterOptions && strings.HasPrefix(arg, "-") {
			name, _, attached := strings.Cut(arg, "=")
			if dateValueOptions.has(name) && !attached {
				i++
				if i == len(args) {
					return false
				}
			}
			continue
		}
		if !strings.HasPrefix(arg, "+") {
			return false
		}
	}
	return true
}

// Accept positional input at most once, including after --. Options may be
// interspersed with operands. Handle attached values only for known options.
func hasAtMostOneFile(args []string, spec optionSpec) bool {
	files, afterOptions := 0, false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if !afterOptions && arg == "--" {
			afterOptions = true
			continue
		}
		if afterOptions || arg == "-" || !strings.HasPrefix(arg, "-") {
			files++
			continue
		}
		if spec.switches.has(arg) {
			continue
		}
		name, value, attached := strings.Cut(arg, "=")
		if !strings.HasPrefix(arg, "--") && len(arg) > 2 {
			name, value, attached = arg[:2], arg[2:], true
		}
		if !spec.values.has(name) {
			return false
		}
		if !attached {
			i++
			if i == len(args) {
				return false
			}
			value = args[i]
		}
		digits := strings.TrimPrefix(strings.TrimPrefix(value, "+"), "-")
		if digits == "" || strings.ContainsFunc(digits, func(r rune) bool { return r < '0' || r > '9' }) {
			return false
		}
	}
	return files <= 1
}

var wgetReadSwitches = words("--spider --quiet --no-verbose --server-response --no-config -q -nv -S")
var wgetReadValues = words("-T --timeout --connect-timeout --read-timeout -t --tries")

func readOnlyWget(args []string) bool {
	safeMode, urls := false, 0
	for i := 0; i < len(args); i++ {
		arg := args[i]
		name, value, attached := strings.Cut(arg, "=")
		switch {
		case wgetReadSwitches.has(arg):
			safeMode = safeMode || arg == "--spider"
		case arg == "-O-":
			safeMode = true
		case wgetReadValues.has(name):
			if !attached {
				i++
				if i == len(args) {
					return false
				}
				value = args[i]
			}
			if value == "" || strings.HasPrefix(value, "-") {
				return false
			}
		case strings.HasPrefix(arg, "http://") || strings.HasPrefix(arg, "https://"):
			urls++
		default:
			return false
		}
	}
	return safeMode && urls > 0
}
