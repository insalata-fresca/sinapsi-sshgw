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

var grepGrammar = optionGrammar{
	switches: "EFGPiywxzsvVbnHhoqaIrRLlcTZuU0123456789",
	values:   "efmABCdD",
	long: words("extended-regexp fixed-strings basic-regexp perl-regexp ignore-case no-ignore-case word-regexp " +
		"line-regexp null-data no-messages invert-match version help byte-offset line-number line-buffered " +
		"with-filename no-filename only-matching quiet silent text recursive dereference-recursive " +
		"files-without-match files-with-matches count initial-tab null no-group-separator color colour binary"),
	valued: words("regexp file max-count after-context before-context context label binary-files directories " +
		"devices include exclude exclude-from exclude-dir group-separator"),
}

var rgGrammar = optionGrammar{
	switches: "sFivxUPSawzLuubnN0opqHIclhV.",
	values:   "efgtTABCmdEMjr",
	long: words("case-sensitive crlf fixed-strings ignore-case invert-match line-regexp mmap multiline " +
		"multiline-dotall null-data pcre2 smart-case stop-on-nonmatch text word-regexp auto-hybrid-regex binary " +
		"follow glob-case-insensitive hidden ignore-file-case-insensitive one-file-system unrestricted " +
		"block-buffered byte-offset column heading include-zero line-buffered line-number max-columns-preview " +
		"null only-matching passthru pretty quiet trim vimgrep with-filename sort-files count count-matches " +
		"files-with-matches files-without-match json debug stats trace files pcre2-version type-list version help " +
		"search-zip unicode messages ignore"),
	valued: words("regexp file dfa-size-limit encoding engine max-count regex-size-limit threads glob iglob " +
		"ignore-file max-depth max-filesize type type-not type-add type-clear after-context before-context color " +
		"colors context context-separator field-context-separator field-match-separator max-columns " +
		"path-separator replace sort sortr"),
	negated: true,
}

var dateGrammar = optionGrammar{
	switches: "uR",
	values:   "drf",
	attached: "I",
	long:     words("utc universal rfc-email rfc-2822 rfc-822 iso-8601 debug resolution help version"),
	valued:   words("date reference file rfc-3339"),
}

var getentGrammar = optionGrammar{
	switches: "Ai?V",
	long:     words("no-addrconfig no-idn help usage version"),
}

var getentDatabases = words("ahosts ahostsv4 ahostsv6 aliases ethers group hosts initgroups netgroup networks " +
	"passwd protocols rpc services")

var aptCacheGrammar = optionGrammar{
	switches: "qiafnvh",
	long:     words("quiet important all-versions names-only full recurse installed version help"),
	negated:  true,
}

var aptCacheReads = words("show showpkg showsrc policy search depends rdepends pkgnames madison stats dump " +
	"dumpavail unmet dotty xvcg")

var zstdcatGrammar = optionGrammar{
	switches: "dcfqvkhHVlt",
	attached: "TM",
	long: words("decompress uncompress stdout force quiet verbose keep list test version help progress check " +
		"sparse pass-through asyncio single-thread ultra long memory memlimit memlimit-decompress"),
	negated: true,
}

var systemctlGrammar = optionGrammar{
	switches: "alqrhT",
	values:   "pPtno",
	long: words("all full quiet recursive reverse failed value plain no-pager no-legend no-ask-password no-warn " +
		"system user show-types before after with-dependencies help version legend"),
	valued: words("type state property lines output timestamp"),
}

var systemdAnalyzeGrammar = optionGrammar{
	switches: "qhm",
	long:     words("no-pager no-legend system user global order require table detailed tldr version help quiet mask man"),
	valued: words("fuzz from-pattern to-pattern json threshold iterations base-time scale-svg recursive-errors " +
		"offline unit instance"),
}

var systemdAnalyzeReads = words("time blame critical-chain plot dot log-level log-target unit-files unit-paths " +
	"exit-status capability syscall-filter filesystems architectures condition compare-versions image-policy " +
	"calendar timestamp timespan verify security fdstore malloc inspect-elf has-tpm2 pcrs")

var hostnamectlGrammar = optionGrammar{
	switches: "hj",
	long:     words("static transient pretty no-ask-password version help json"),
}

var logreadGrammar = optionGrammar{switches: "ft", values: "lezZh"}

var sensorsGrammar = optionGrammar{
	switches: "hfAujvn",
	long:     words("help fahrenheit no-adapter bus-list version allow-no-sensors"),
}

var opkgGrammar = optionGrammar{
	switches: "Ai",
	attached: "V",
	long:     words("query-all nocase size short-description"),
}

var curlGrammar = optionGrammar{
	switches: "#0123469BfgGiIjkLlMNpqRsSvVZ",
	values:   "AbeCHmruUwxyYz",
	attached: "h",
	long: words("silent show-error fail fail-early fail-with-body head include show-headers insecure verbose " +
		"globoff no-globoff get location location-trusted compressed ipv4 ipv6 http0.9 http1.0 http1.1 http2 " +
		"http2-prior-knowledge http3 http3-only no-buffer disable version help manual progress-bar " +
		"no-progress-meter basic digest anyauth path-as-is raw tcp-nodelay tcp-fastopen tlsv1 tlsv1.0 tlsv1.1 " +
		"tlsv1.2 tlsv1.3 sslv2 sslv3 ssl ssl-reqd no-keepalive no-sessionid no-alpn no-npn retry-all-errors " +
		"retry-connrefused parallel parallel-immediate post301 post302 post303 styled-output no-styled-output " +
		"suppress-connect-headers trace-time trace-ids cert-status proxytunnel proxy-insecure ca-native " +
		"disallow-username-in-url ignore-content-length haproxy-protocol junk-session-cookies remote-time " +
		"use-ascii list-only"),
	valued: words("max-time connect-timeout header resolve connect-to user user-agent referer write-out proxy " +
		"noproxy retry retry-delay retry-max-time max-redirs max-filesize range url url-query interface " +
		"local-port limit-rate speed-limit speed-time time-cond cacert capath crlfile ciphers tls13-ciphers " +
		"curves sigalgs tls-max dns-servers dns-interface dns-ipv4-addr dns-ipv6-addr doh-url oauth2-bearer " +
		"proxy-user proxy-header proxy-cacert pinnedpubkey keepalive-time keepalive-cnt expect100-timeout " +
		"happy-eyeballs-timeout-ms continue-at request-target aws-sigv4 rate parallel-max haproxy-clientip " +
		"ip-tos trace-config"),
}

// Match explicit and inferred URL schemes.
var (
	curlGuessedScheme = regexp.MustCompile(`(?i)^([^/?#]*@)?(ftp|dict|ldap|imap|smtp|pop3)\.|^[^/?#]*%`)
	curlAnyScheme     = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:/`)
	curlHTTPScheme    = regexp.MustCompile(`(?i)^https?:/`)
)

var skopeoGrammar = optionGrammar{
	switches: "nh",
	values:   "f",
	long:     words("raw config no-tags tls-verify no-creds debug help"),
	valued:   words("format retry-times command-timeout"),
}

var natsGrammar = optionGrammar{
	switches: "janromltdRi",
	values:   "I",
	long: words("json names all raw state no-select headers-only subjects-only consumers messages name storage " +
		"leaders reverse compact no-compact id graph yaml history deletes no-deletes updates report-subjects " +
		"report-subscriptions match-replies inbox timestamp delta-time trace help"),
	valued: words("count subject since cluster sort timeout format report-top wait ignore-subject revision " +
		"context namespace"),
}

// Server checks have a fixed action set and variable thresholds.
var natsServerChecks = words("connection conn stream consumer message msg meta jetstream js server srv kv")
var natsUnsafe = words("--outfile --dot --dump --translate --ack --queue --durable --connect --server --creds " +
	"--nkey --tlscert --tlskey --tlsca --jwt --seed --user --password --token --socks-proxy --config")
var natsContextName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

var headscaleGrammar = optionGrammar{
	switches: "th",
	values:   "ouin",
	long:     words("tags help"),
	valued:   words("output user identifier namespace name"),
}

// Go flags take one or two dashes and a full name.
var tailscaleFlags = map[string]stringSet{
	"status":   words("json self peers active header"),
	"ip":       words("4 6 1 assert"),
	"netcheck": words("format every verbose"),
	"ping":     words("c timeout until-direct verbose icmp tsmp peerapi size"),
	"whois":    words("json proto"),
	"version":  words("json daemon upstream track"),
	"dns":      words("json all"),
	"lock":     words("json"),
}

const engineShort = "aqnlspftivhwH"

var engineShortValue = regexp.MustCompile(`^-(n[0-9]+|i[0-9]+|w[0-9]+|f[a-z]+!?=.*)$`)
var engineLong = words("all quiet no-trunc format filter digests last latest size ns pod sort noheading " +
	"since until tail timestamps follow details names color no-color no-log-prefix index status services orphans " +
	"stream no-stream no-reset interval human external limit list-tags tls-verify verbose compatible platform " +
	"help tree whatrequires watch short")

var ffprobeSwitches = words("hide_banner pretty show_data show_error show_format show_frames show_packets " +
	"show_programs show_streams show_stream_groups show_chapters show_program_version show_library_versions " +
	"show_versions show_pixel_formats show_private_data private noprivate bitexact unit prefix " +
	"byte_binary_prefix sexagesimal count_frames count_packets version")
var ffprobeValues = words("v loglevel of print_format output_format show_entries select_streams read_intervals " +
	"show_optional_fields show_log show_data_hash i analyzeduration probesize")

// Git reads are limited to version, reference and repository metadata.
var gitRevParseGrammar = optionGrammar{
	switches: "q",
	long: words("abbrev-ref short verify quiet symbolic symbolic-full-name all branches tags remotes show-toplevel " +
		"show-cdup show-prefix is-inside-work-tree is-inside-git-dir is-bare-repository is-shallow-repository git-dir " +
		"absolute-git-dir git-common-dir show-object-format show-ref-format path-format"),
	valued: words("git-path"),
}

var gitForEachRefGrammar = optionGrammar{
	long:   words("ignore-case omit-empty include-root-refs color shell perl python tcl"),
	valued: words("format sort count exclude"),
}

var gitSymbolicRefGrammar = optionGrammar{switches: "q", long: words("quiet short recurse no-recurse")}

var gitCountObjectsGrammar = optionGrammar{switches: "vH", long: words("verbose human-readable")}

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
var journalLineModes = words("short short-full short-iso short-iso-precise short-precise short-monotonic short-delta " +
	"short-unix with-unit help")

// Limit field selection to known message and metadata fields.
var journalFields = words("MESSAGE MESSAGE_ID PRIORITY ERRNO CODE_FILE CODE_LINE CODE_FUNC UNIT USER_UNIT UNIT_RESULT " +
	"INVOCATION_ID USER_INVOCATION_ID JOB_ID JOB_TYPE JOB_RESULT EXIT_CODE EXIT_STATUS N_RESTARTS TID " +
	"SYSLOG_IDENTIFIER SYSLOG_PID SYSLOG_FACILITY SYSLOG_TIMESTAMP " +
	"CPU_USAGE_NSEC MEMORY_PEAK MEMORY_SWAP_PEAK IO_METRIC_READ_BYTES IO_METRIC_WRITE_BYTES " +
	"IP_METRIC_INGRESS_BYTES IP_METRIC_EGRESS_BYTES " +
	"CONTAINER_ID CONTAINER_ID_FULL CONTAINER_NAME CONTAINER_TAG IMAGE_NAME " +
	"COREDUMP_PID COREDUMP_UID COREDUMP_GID COREDUMP_COMM COREDUMP_EXE COREDUMP_UNIT COREDUMP_SIGNAL " +
	"COREDUMP_SIGNAL_NAME COREDUMP_TIMESTAMP " +
	"_PID _UID _GID _COMM _EXE _TRANSPORT _STREAM_ID _HOSTNAME _MACHINE_ID _BOOT_ID _NAMESPACE _RUNTIME_SCOPE " +
	"_SYSTEMD_UNIT _SYSTEMD_USER_UNIT _SYSTEMD_SLICE _SYSTEMD_USER_SLICE _SYSTEMD_CGROUP _SYSTEMD_SESSION " +
	"_SYSTEMD_OWNER_UID _SYSTEMD_INVOCATION_ID _SOURCE_REALTIME_TIMESTAMP _SOURCE_MONOTONIC_TIMESTAMP " +
	"_SOURCE_BOOTTIME_TIMESTAMP _KERNEL_DEVICE _KERNEL_SUBSYSTEM _UDEV_SYSNAME _UDEV_DEVNODE _UDEV_DEVLINK " +
	"__CURSOR __REALTIME_TIMESTAMP __MONOTONIC_TIMESTAMP __SEQNUM __SEQNUM_ID")

var journalctlGrammar = optionGrammar{
	switches: "afeqmkrlxNhI",
	values:   "SUcutTpgDiMoF",
	attached: "nb",
	long: words("system user merge boot case-sensitive dmesg lines reverse show-cursor utc catalog no-hostname " +
		"full no-full all follow no-tail truncate-newline quiet no-pager pager-end help version fields list-boots " +
		"list-invocations list-namespaces disk-usage verify header list-catalog dump-catalog"),
	valued: words("machine directory file root namespace since until cursor after-cursor unit user-unit invocation " +
		"identifier exclude-identifier priority facility grep output output-fields field interval verify-key"),
}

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
var recordStore = regexp.MustCompile(`/(var|run)/log/journal(/|$)|\.journal~?$|/var/lib/(systemd|apport)/coredump(/|$)|` +
	`/var/crash(/|$)|/var/(spool|cache)/abrt(/|$)`)

// Allow metadata queries and the journal reader.
var recordMetadata = words("ls du df stat find tree readlink realpath basename dirname sha256sum md5sum wc lsof " +
	"journalctl echo")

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

var locateGrammar = optionGrammar{
	switches: "0AbceEiLmPHpqswNShV",
	values:   "dln",
	attached: "r",
	long: words("all basename count existing non-existing ignore-case follow nofollow null print statistics quiet " +
		"regex regexp wholename literal mmap stdio ignore-spaces transliterate help version"),
	valued: words("database limit max-database-age"),
}

// Distinguish output file options from supported formatting options.
var outputFileOption = regexp.MustCompile(`^--(o|ou|out.*|(log|save|write|append|dump|record|export)([-_]?(file|to|path|dir|directory))?)$`)

var outputFormatOptions = map[string]stringSet{
	"df":      words("--output"),
	"cut":     words("--output-delimiter"),
	"comm":    words("--output-delimiter"),
	"column":  words("--output-width --output-separator"),
	"od":      words("--output-duplicates"),
	"strings": words("--output-separator"),
	"lsblk":   words("--output --output-all"),
	"lscpu":   words("--output-all"),
	"pvesm":   words("--output-format"),
	"pct":     words("--output-format"),
	"qm":      words("--output-format"),
}

func namesOutputFile(verb string, args []string) bool {
	if verb == "echo" {
		return false
	}
	proxmox := words("pvesm pct qm pveversion").has(verb)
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

var refusedOptions = map[string]refusal{
	"file":  {short: "Cmfpo", takesValue: "eFP", long: words("--compile --magic-file --files-from --preserve-date")},
	"tree":  {short: "Ro", long: words("--fromfile --fromtabfile --hintro --houtro --gitfile --scheme --authority")},
	"lsof":  {short: "D", takesValue: "cdeFipuA"},
	"ss":    {short: "KD", takesValue: "fFAN", long: words("--kill --diag")},
	"dig":   {short: "fo", takesValue: "bckpqtxy"},
	"mtr":   {short: "F", takesValue: "IafmUPLsBiGQZMcoy", long: words("--filename")},
	"nc":    {short: "ecolxkUf", long: words("--unixsock --vsock --append-output --keep-open")},
	"ncat":  {short: "ecolxkUf", long: words("--unixsock --vsock --append-output --keep-open")},
	"xzcat": {short: "o", takesValue: "STMCF", long: words("--files --files0")},
	"df":    {short: "o", takesValue: "Btx", long: words("--sync")},

	"cat":           {short: "o"},
	"head":          {short: "o", takesValue: "cn"},
	"tail":          {short: "o", takesValue: "cns"},
	"wc":            {short: "o"},
	"nl":            {short: "o", takesValue: "bdfhilnsvw"},
	"sha256sum":     {short: "o"},
	"md5sum":        {short: "o"},
	"stat":          {short: "o", takesValue: "c"},
	"readlink":      {short: "o"},
	"realpath":      {short: "o"},
	"basename":      {short: "o", takesValue: "s"},
	"dirname":       {short: "o"},
	"du":            {short: "o", takesValue: "dBtX"},
	"zcat":          {short: "o", takesValue: "S"},
	"bzcat":         {short: "o"},
	"tr":            {short: "o"},
	"cut":           {short: "o", takesValue: "bcdf"},
	"fold":          {short: "o", takesValue: "w"},
	"rev":           {short: "o"},
	"comm":          {short: "o"},
	"paste":         {short: "o", takesValue: "d"},
	"dpkg-query":    {short: "o", takesValue: "f"},
	"systemd-cgtop": {short: "o", takesValue: "dnM"},
	"htop":          {short: "o", takesValue: "dFHnpsu"},
	"uptime":        {short: "o"},
	"vmstat":        {short: "o", takesValue: "pS"},
	"lscpu":         {short: "o", takesValue: "Ceps"},
	"nproc":         {short: "o"},
	"id":            {short: "o"},
	"whoami":        {short: "o"},
	"who":           {short: "o"},
	"last":          {short: "o", takesValue: "fnpst"},
	"dmesg":         {short: "o", takesValue: "FKLflns"},
	"arp":           {short: "o", takesValue: "iHApt"},
	"traceroute":    {short: "o", takesValue: "OMPfgimNptlwqsz"},
	"host":          {short: "o", takesValue: "cmtNpRW"},
	"pg_isready":    {short: "o", takesValue: "dhptU"},
	"pg_lsclusters": {short: "o"},
	"pveversion":    {short: "o"},
}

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

var refusesPipedInput = words("nc ncat nslookup top htop")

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
		return words("dnsmasq firewall network tailscale").has(verb) && slices.Equal(argv[1:], []string{"status"})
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
			(refusal{short: "c", takesValue: "T"}).matches(args) {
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
	uciCredentialOption = regexp.MustCompile(`(?i)key|psk|pass|pwd|secret|private|token|pin$|r[01]kh|auth|hash|credential|eap|identity|community|url|param|proxy$|iv$`)
	systemdProperties   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9]*(,[A-Za-z][A-Za-z0-9]*)*$`)
	systemdCommandLine  = regexp.MustCompile(`(?i)exec(start|stop|reload|condition)|credential`)
	historyFormat       = regexp.MustCompile(`^(table +)?(\{\{ *\.(ID|Created|CreatedAt|CreatedSince|CreatedBy|Size|Tags|Comment) *\}\}|\\t|[ \t|,:/-])+$`)
	psValued            = words("--Group --User --cols --columns --context --format --group --lines --pid --ppid " +
		"--quick-pid --rows --sid --sort --tty --user --width")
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
			return !refusal{long: words("--binary --check"), safe: words("--branches")}.matches(rest)
		case "status":
			return !refusal{short: "v", takesValue: "uM", long: words("--verbose")}.matches(rest)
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
