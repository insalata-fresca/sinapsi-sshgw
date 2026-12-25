package gate

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// optionGrammar defines the exact option names and values of one verb.
type optionGrammar struct {
	switches string // short options without a value
	values   string // short options with a value, attached or in the next word
	attached string // short options whose optional value is always attached
	long     stringSet
	valued   stringSet // long options with a mandatory value
	negated  bool      // every --no-NAME is a plain switch
}

type parsedOption struct{ name, value string }

func (g optionGrammar) parse(args []string) (options []parsedOption, operands []string, ok bool) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			return options, append(operands, args[i+1:]...), true
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			operands = append(operands, arg)
			continue
		}
		if strings.HasPrefix(arg, "--") {
			name, value, hasValue := strings.Cut(arg, "=")
			switch {
			case g.valued.has(name[2:]):
				if !hasValue {
					i++
					if i == len(args) {
						return nil, nil, false
					}
					value = args[i]
				}
			case g.long.has(name[2:]):
			case g.negated && !hasValue && negatedSwitch.MatchString(name):
			default:
				return nil, nil, false
			}
			options = append(options, parsedOption{name, value})
			continue
		}
		for k := 1; k < len(arg); k++ {
			c, value := arg[k], arg[k+1:]
			name := "-" + string(rune(c))
			if strings.IndexByte(g.switches, c) >= 0 {
				options = append(options, parsedOption{name, ""})
				continue
			}
			if strings.IndexByte(g.values, c) >= 0 {
				if value == "" {
					i++
					if i == len(args) {
						return nil, nil, false
					}
					value = args[i]
				}
			} else if strings.IndexByte(g.attached, c) < 0 {
				return nil, nil, false
			}
			options = append(options, parsedOption{name, value})
			break
		}
	}
	return options, operands, true
}

var negatedSwitch = regexp.MustCompile(`^--no-[a-z0-9-]+$`)

var grepGrammar = grammar(policy.GrepGrammar)

var rgGrammar = grammar(policy.RgGrammar)

var dateGrammar = grammar(policy.DateGrammar)

var getentGrammar = grammar(policy.GetentGrammar)

var getentDatabases = names(policy.GetentDatabases)

var aptCacheGrammar = grammar(policy.AptCacheGrammar)

var aptCacheReads = names(policy.AptCacheReads)

var zstdcatGrammar = grammar(policy.ZstdcatGrammar)

var systemctlGrammar = grammar(policy.SystemctlGrammar)

var systemdAnalyzeGrammar = grammar(policy.SystemdAnalyzeGrammar)

var systemdAnalyzeReads = names(policy.SystemdAnalyzeReads)

var hostnamectlGrammar = grammar(policy.HostnamectlGrammar)

var logreadGrammar = grammar(policy.LogreadGrammar)

var sensorsGrammar = grammar(policy.SensorsGrammar)

var opkgGrammar = grammar(policy.OpkgGrammar)

var curlGrammar = grammar(policy.CurlGrammar)

// Match explicit and inferred URL schemes.
var (
	curlGuessedScheme = regexp.MustCompile(`(?i)^([^/?#]*@)?(ftp|dict|ldap|imap|smtp|pop3)\.|^[^/?#]*%`)
	curlAnyScheme     = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:/`)
	curlHTTPScheme    = regexp.MustCompile(`(?i)^https?:/`)
)

var skopeoGrammar = grammar(policy.SkopeoGrammar)

var natsGrammar = grammar(policy.NatsGrammar)

// Server checks have a fixed action set and variable thresholds.
var natsServerChecks = names(policy.NatsServerChecks)
var natsUnsafe = names(policy.NatsUnsafe)
var natsContextName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

var headscaleGrammar = grammar(policy.HeadscaleGrammar)

// Go flags take one or two dashes and a full name.
var tailscaleFlags = sets(policy.TailscaleFlags)

var engineShort = policy.EngineShort[0].Name

var engineShortValue = regexp.MustCompile(`^-(n[0-9]+|i[0-9]+|w[0-9]+|f[a-z]+!?=.*)$`)
var engineLong = names(policy.EngineLong)

var ffprobeSwitches = names(policy.FfprobeSwitches)
var ffprobeValues = names(policy.FfprobeValues)

// Git reads are limited to version, reference and repository metadata.
var gitRevParseGrammar = grammar(policy.GitRevParseGrammar)

var gitForEachRefGrammar = grammar(policy.GitForEachRefGrammar)

var gitSymbolicRefGrammar = grammar(policy.GitSymbolicRefGrammar)

var gitCountObjectsGrammar = grammar(policy.GitCountObjectsGrammar)

var (
	// Allow plain references and selected suffixes.
	gitRefName   = regexp.MustCompile(`^([A-Za-z0-9_][A-Za-z0-9_/-]*(\.[A-Za-z0-9_/-]+)*|@)?(@\{(u|upstream|push|[0-9]+)\})?$`)
	gitShortHash = regexp.MustCompile(`^[0-9a-fA-F]{4,}(@|$)`)
	gitFullHash  = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	gitRefAtom   = regexp.MustCompile(`%\((HEAD|symref|worktreepath|then|else|end|if(:(not)?equals=[^()]*)?|(color|align):[^()]*|` +
		`refname(:(short|l?strip=-?[0-9]+|rstrip=-?[0-9]+))?|objectname(:short(=[0-9]+)?)?|` +
		`(upstream|push)(:(short|remotename|remoteref|l?strip=-?[0-9]+|rstrip=-?[0-9]+))?)\)`)
	gitRefSort = regexp.MustCompile(`^-?((version|v):)?refname$`)
)

// Journal line modes display individual messages.
var journalLineModes = names(policy.JournalLineModes)

// Limit field selection to known message and metadata fields.
var journalFields = names(policy.JournalFields)

var journalctlGrammar = grammar(policy.JournalctlGrammar)

var journalBootOption = regexp.MustCompile(`^(--boot|-[afeqmkrlxNhI]*b)$`)
var journalBootOffset = regexp.MustCompile(`^-[0-9]+$`)

// Normalize a separate numeric boot offset before parsing.
func parseJournalctl(args []string) ([]parsedOption, bool) {
	var joined []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if journalBootOption.MatchString(arg) && i+1 < len(args) && journalBootOffset.MatchString(args[i+1]) {
			i++
			if arg == "--boot" {
				arg += "="
			}
			arg += args[i]
		}
		joined = append(joined, arg)
	}
	options, _, ok := journalctlGrammar.parse(joined)
	return options, ok
}

// journalShowsRecord checks output modes against the selected fields.
func journalShowsRecord(args []string) bool {
	options, ok := parseJournalctl(args)
	if !ok {
		return false
	}
	var modes, fields []string
	for _, option := range options {
		switch option.name {
		case "-o", "--output":
			modes = append(modes, option.value)
		case "--output-fields":
			fields = append(fields, strings.Split(option.value, ",")...)
		case "-F", "--field":
			if !journalFields.has(option.value) {
				return true
			}
		}
	}
	unknown := slices.ContainsFunc(fields, func(field string) bool { return !journalFields.has(field) })
	return slices.ContainsFunc(modes, func(mode string) bool {
		switch {
		case journalLineModes.has(mode):
			return false
		case mode == "cat" && len(fields) == 0:
			return false
		}
		return len(fields) == 0 || unknown
	})
}

// Match journal and crash storage under any root.
var recordStore = compileRecordStore()

// Allow metadata queries and the journal reader.
var recordMetadata = names(policy.RecordMetadata)

// RecordStore identifies journal and crash data paths.
func RecordStore(s string) bool { return recordStore.MatchString(path.Clean("/" + s)) }

func readsRecordStore(verb string, args []string, dir string) bool {
	if spec, known := readVerbs[verb]; !known || spec.read != nil || recordMetadata.has(verb) {
		return false
	}
	for _, arg := range args {
		for _, candidate := range commandPathCandidates(arg) {
			if !path.IsAbs(candidate) {
				candidate = path.Join(dir, candidate)
			}
			if RecordStore(candidate) {
				return true
			}
		}
	}
	// Apply the same policy to recursive text searches.
	targets, recursive, _ := recursiveSearchTargets(verb, args, 0)
	return recursive && searchesBinaryAsText(verb, args) && slices.ContainsFunc(targets, func(target string) bool {
		return path.Clean(target) == "/var/log"
	})
}

func searchesBinaryAsText(verb string, args []string) bool {
	grammar := grepGrammar
	switch verb {
	case "grep", "egrep", "fgrep":
	case "rg":
		grammar = rgGrammar
	default:
		return false
	}
	options, _, ok := grammar.parse(args)
	return !ok || slices.ContainsFunc(options, func(option parsedOption) bool {
		switch option.name {
		case "-a", "--text", "--null-data":
			return true
		case "-z":
			return verb != "rg"
		case "--binary-files":
			return option.value != "binary" && option.value != "without-match"
		}
		return false
	})
}

var locateGrammar = grammar(policy.LocateGrammar)

// Distinguish output file options from supported formatting options.
var outputFileOption = regexp.MustCompile(`^--(o|ou|out.*|(log|save|write|append|dump|record|export)([-_]?(file|to|path|dir|directory))?)$`)

var outputFormatOptions = sets(policy.OutputFormatOptions)

func namesOutputFile(verb string, args []string) bool {
	if verb == "echo" {
		return false
	}
	proxmox := proxmoxTools.has(verb)
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		name, _, _ := strings.Cut(arg, "=")
		if proxmox && strings.HasPrefix(name, "-") && !strings.HasPrefix(name, "--") {
			name = "-" + name
		}
		if outputFileOption.MatchString(name) && !outputFormatOptions[verb].has(name) {
			return true
		}
	}
	return false
}

// refusal checks option clusters up to the first value.
type refusal struct {
	short, takesValue string
	long              stringSet
	safe              stringSet
}

var refusedOptions = refusals(policy.RefusedOptions)

func (r refusal) matches(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			continue
		}
		if strings.HasPrefix(arg, "--") {
			name, _, _ := strings.Cut(arg, "=")
			if r.safe.has(name) {
				continue
			}
			for flag := range r.long {
				if strings.HasPrefix(flag, name) {
					return true
				}
			}
			continue
		}
		for k := 1; k < len(arg); k++ {
			if strings.IndexByte(r.short, arg[k]) >= 0 {
				return true
			}
			if strings.IndexByte(r.takesValue, arg[k]) >= 0 {
				break
			}
		}
	}
	return false
}

var refusesPipedInput = names(policy.RefusesPipedInput)

// Allow system executables and selected service status scripts.
func trustedExecutable(argv []string) bool {
	if !strings.Contains(argv[0], "/") {
		return true
	}
	if path.Clean(argv[0]) != argv[0] {
		return false
	}
	dir, verb := path.Split(argv[0])
	if dir == "/etc/init.d/" {
		return initScripts.has(verb) && slices.Equal(argv[1:], []string{"status"})
	}
	return systemBins.has(path.Dir(argv[0]))
}

// strictRead checks each invocation against its read grammar.
func strictRead(verb string, args []string, stage int) bool {
	if stage > 0 && refusesPipedInput.has(verb) {
		return false
	}
	if r, ok := refusedOptions[verb]; ok && r.matches(args) {
		return false
	}
	switch verb {
	case "grep", "egrep", "fgrep":
		return fits(grepGrammar, args) && !slices.Contains(args, "--group-separator")
	case "zgrep", "zstdgrep":
		return strictCompressedGrep(args)
	case "rg":
		return fits(rgGrammar, args)
	case "date":
		return fits(dateGrammar, args)
	case "zstdcat":
		return fits(zstdcatGrammar, args)
	case "sensors":
		return fits(sensorsGrammar, args)
	case "locate":
		return fits(locateGrammar, args)
	case "find":
		return !slices.Contains(args, "-files0-from") && !namesOutputFile(verb, args)
	case "getent":
		_, operands, ok := getentGrammar.parse(args)
		return ok && (len(operands) == 0 || getentDatabases.has(operands[0]))
	case "apt-cache":
		_, operands, ok := aptCacheGrammar.parse(args)
		return ok && (len(operands) == 0 || aptCacheReads.has(operands[0]))
	case "logread":
		_, operands, ok := logreadGrammar.parse(args)
		return ok && len(operands) == 0
	case "ffprobe":
		return strictFFprobe(args)
	case "curl":
		return strictCurl(args)
	case "ifstatus":
		return len(args) <= 1 && !slices.ContainsFunc(args, func(s string) bool { return strings.HasPrefix(s, "-") })
	case "journalctl":
		_, ok := parseJournalctl(args)
		return ok
	case "systemctl":
		return fits(systemctlGrammar, args)
	case "systemd-analyze":
		_, operands, ok := systemdAnalyzeGrammar.parse(args)
		if !ok || len(operands) == 0 {
			return ok
		}
		setter := operands[0] == "log-level" || operands[0] == "log-target"
		return systemdAnalyzeReads.has(operands[0]) && (!setter || len(operands) == 1)
	case "hostnamectl":
		return fits(hostnamectlGrammar, args)
	case "mwan3", "dnsmasq", "firewall", "network":
		return len(args) == 1
	case "opkg":
		return fits(opkgGrammar, args)
	case "docker", "podman":
		return strictEngine(args)
	case "skopeo":
		_, operands, ok := skopeoGrammar.parse(args)
		return ok && !slices.ContainsFunc(operands[min(1, len(operands)):], func(s string) bool {
			return !strings.HasPrefix(s, "docker://")
		})
	case "nats":
		return strictNats(args)
	case "headscale":
		return fits(headscaleGrammar, args)
	case "ipmitool":
		return !slices.ContainsFunc(args, func(s string) bool {
			return strings.HasPrefix(s, "-") && s != "-v" && s != "-c"
		})
	case "tailscale":
		return strictTailscale(args)
	case "zpool":
		if len(args) > 0 && (args[0] == "status" || args[0] == "iostat") &&
			zpoolRefusal.matches(args) {
			return false
		}
	case "git":
		return strictGit(args)
	}
	return !namesOutputFile(verb, args)
}

func fits(g optionGrammar, args []string) bool {
	_, _, ok := g.parse(args)
	return ok
}

// Compressed searches use a restricted set of grep options.
func strictCompressedGrep(args []string) bool {
	if _, recursive, _ := grepRecursiveTargets(args); recursive || !fits(grepGrammar, args) {
		return false
	}
	for i, arg := range args {
		if arg == "--" {
			break
		}
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		if strings.ContainsAny(arg, " \t") || grepGrammar.valued.has(strings.TrimPrefix(arg, "--")) {
			return false
		}
		if arg != "-e" && len(arg) == 2 && strings.Contains(grepGrammar.values, arg[1:]) &&
			i+1 < len(args) && strings.ContainsAny(args[i+1], " \t") {
			return false
		}
	}
	return true
}

func strictFFprobe(args []string) bool {
	inputs := 0
	input := func(s string) bool {
		inputs++
		return strings.HasPrefix(s, "/") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") ||
			!strings.Contains(s, ":")
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			if !input(arg) {
				return false
			}
			continue
		}
		name := arg[1:]
		if ffprobeSwitches.has(name) {
			continue
		}
		if !ffprobeValues.has(name) || i+1 == len(args) {
			return false
		}
		i++
		if name == "i" && !input(args[i]) {
			return false
		}
	}
	return inputs <= 1
}

func strictCurl(args []string) bool {
	options, operands, ok := curlGrammar.parse(args)
	if !ok {
		return false
	}
	for _, option := range options {
		switch {
		case strings.HasPrefix(option.value, "@"):
			return false
		case option.name == "-b" && !strings.Contains(option.value, "="):
			return false
		case option.name == "--url", option.name == "-x", option.name == "--proxy":
			operands = append(operands, option.value)
		}
	}
	return !slices.ContainsFunc(operands, func(s string) bool {
		if curlAnyScheme.MatchString(s) {
			return !curlHTTPScheme.MatchString(s)
		}
		return strings.HasPrefix(s, "@") || curlGuessedScheme.MatchString(s)
	})
}

func strictEngine(args []string) bool {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return false
	}
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			continue
		}
		if long, ok := strings.CutPrefix(arg, "--"); ok {
			name, _, _ := strings.Cut(long, "=")
			if !engineLong.has(name) {
				return false
			}
			continue
		}
		if strings.Trim(arg[1:], engineShort) != "" && !engineShortValue.MatchString(arg) {
			return false
		}
		if strings.Contains(arg, "H") && !slices.Contains(args, "history") {
			return false
		}
	}
	return true
}

func strictNats(args []string) bool {
	if len(args) >= 2 && args[0] == "server" && args[1] == "check" {
		if len(args) < 3 || !natsServerChecks.has(args[2]) {
			return false
		}
		for _, arg := range args[3:] {
			if strings.HasPrefix(arg, "-s") || matchingWriteFlag(arg, natsUnsafe) != "" {
				return false
			}
		}
		return true
	}
	options, operands, ok := natsGrammar.parse(args)
	if !ok || len(operands) == 0 {
		return false
	}
	for _, option := range options {
		if option.name == "--context" && !natsContextName.MatchString(option.value) {
			return false
		}
		if operands[0] == "sub" && (option.name == "--all" || option.name == "--since") {
			return false
		}
	}
	return true
}

func strictTailscale(args []string) bool {
	if len(args) == 0 {
		return false
	}
	for _, arg := range args[1:] {
		if arg == "-" || !strings.HasPrefix(arg, "-") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimPrefix(arg[1:], "-"), "=")
		if !tailscaleFlags[args[0]].has(name) {
			return false
		}
	}
	return args[0] != "nc"
}

func strictGit(args []string) bool {
	command, rest, found, _ := resolveSubcommand("git", args)
	if !found {
		return false
	}
	if slices.ContainsFunc(args[:len(args)-len(rest)-1], func(s string) bool { return strings.HasPrefix(s, "--git-dir") }) {
		return false
	}
	switch command {
	case "version":
		return len(rest) == 0 || slices.Equal(rest, []string{"--build-options"})
	case "help", "remote":
		return len(rest) == 0
	case "var":
		return true
	case "branch":
		return slices.Equal(rest, []string{"--show-current"})
	case "reflog":
		return len(rest) == 2 && rest[0] == "exists" && plainGitRef(rest[1])
	case "count-objects":
		_, operands, ok := gitCountObjectsGrammar.parse(rest)
		return ok && len(operands) == 0
	case "symbolic-ref":
		_, operands, ok := gitSymbolicRefGrammar.parse(rest)
		return ok && len(operands) == 1
	case "rev-parse":
		_, operands, ok := gitRevParseGrammar.parse(rest)
		return ok && !slices.ContainsFunc(operands, func(s string) bool { return !plainGitRef(s) })
	case "for-each-ref":
		return strictForEachRef(rest)
	}
	return false
}

func plainGitRef(s string) bool {
	return gitFullHash.MatchString(s) || (s != "" && gitRefName.MatchString(s) && !gitShortHash.MatchString(s))
}

// Require explicit reference metadata formatting and sorting by name.
func strictForEachRef(args []string) bool {
	options, _, ok := gitForEachRefGrammar.parse(args)
	formatted := false
	for _, option := range options {
		switch option.name {
		case "--format":
			formatted = true
			if strings.Contains(gitRefAtom.ReplaceAllString(option.value, ""), "%(") {
				return false
			}
		case "--sort":
			if !gitRefSort.MatchString(option.value) {
				return false
			}
		}
	}
	return ok && formatted
}

var (
	uciCredentialOption = compileUciCredentialOption()
	systemdProperties   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(,[A-Za-z][A-Za-z0-9]*)*$`)
	systemdCommandLine  = regexp.MustCompile(`(?i)exec(start|stop|reload|condition)|credential`)
	historyFormat       = regexp.MustCompile(`^(table +)?(\{\{ *\.(ID|Created|CreatedAt|CreatedSince|CreatedBy|Size|Tags|Comment) *\}\}|\\t|[ \t|,:/-])+$`)
	psValued            = names(policy.PsValued)
)

// strictDisclosure checks the fields and paths selected by a read.
func strictDisclosure(verb string, args []string) bool {
	if readsRecordStore(verb, args, "/") {
		return false
	}
	switch verb {
	case "getent":
		return !slices.Contains(args, "shadow") && !slices.Contains(args, "gshadow")
	case "uci":
		action, rest, _, _ := resolveSubcommand(verb, args)
		if (action != "show" && action != "get") || len(rest) != 1 {
			return true
		}
		field := strings.Split(rest[0], ".")
		if !credentialPackages.has(field[0]) {
			return true
		}
		return len(field) == 3 && !uciCredentialOption.MatchString(field[2])
	case "ps":
		return !psShowsEnvironment(args)
	case "docker", "podman":
		if !slices.Contains(args, "history") {
			return true
		}
		for i, arg := range args {
			format, attached := strings.CutPrefix(arg, "--format")
			if !attached {
				continue
			}
			if format == "" && i+1 < len(args) {
				format = args[i+1]
			}
			if !historyFormat.MatchString(strings.TrimPrefix(format, "=")) {
				return false
			}
		}
	case "systemctl":
		options, _, ok := systemctlGrammar.parse(args)
		if !ok {
			return true
		}
		if command, _, _, _ := resolveSubcommand(verb, args); command == "status" {
			for _, option := range options {
				if (option.name == "-o" || option.name == "--output") && option.value != "cat" && !journalLineModes.has(option.value) {
					return false
				}
			}
		}
		if !slices.Contains(args, "show") {
			return true
		}
		for _, option := range options {
			if (option.name == "-p" || option.name == "-P" || option.name == "--property") &&
				(!systemdProperties.MatchString(option.value) || systemdCommandLine.MatchString(option.value)) {
				return false
			}
		}
	case "journalctl":
		return !slices.ContainsFunc(args, func(s string) bool { return strings.Contains(s, "COREDUMP_ENVIRON") }) &&
			!journalShowsRecord(args)
	case "nats":
		return len(args) < 2 || args[0] != "context" || args[1] != "info"
	case "git":
		command, rest, _, _ := resolveSubcommand(verb, args)
		switch command {
		case "show", "log", "reflog":
			return !gitHistoryRefusal.matches(rest)
		case "status":
			return !gitStatusRefusal.matches(rest)
		}
	}
	return true
}

// Check process flags and selected output columns.
func psShowsEnvironment(args []string) bool {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.Contains(strings.ToLower(arg), "environ") {
			return true
		}
		if strings.HasPrefix(arg, "--") {
			if psValued.has(arg) {
				i++
			}
		} else if letters, unix := strings.CutPrefix(arg, "-"); unix {
			if strings.IndexAny(letters, "CGgOopqstuUkn") == len(letters)-1 && letters != "" {
				i++
			}
		} else {
			end := strings.IndexAny(arg, "OokpqtU,")
			if end < 0 {
				end = len(arg)
			}
			if strings.Contains(arg[:end], "e") {
				return true
			}
			if end == len(arg)-1 {
				i++
			}
		}
		if i < len(args) && strings.Contains(strings.ToLower(args[i]), "environ") {
			return true
		}
	}
	return false
}

func compileUciCredentialOption() *regexp.Regexp {
	return regexp.MustCompile("(?i)" + literals(policy.UciCredentialParts) + "|(" + literals(policy.UciCredentialEndings) + ")$")
}

func compileRecordStore() *regexp.Regexp {
	return regexp.MustCompile(`(` + literals(policy.StoreFolders) + `)(/|$)|\.journal~?$`)
}
