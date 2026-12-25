package gate

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

// Install one compiled table for a sequential subtest and always restore it.
type installRule func(*testing.T, any)

func swapRule[T any](t *testing.T, dst *T, next T) {
	old := *dst
	t.Cleanup(func() { *dst = old })
	*dst = next
}

func bind[S, T any](dst *T, compile func(S) T) installRule {
	return func(t *testing.T, section any) { swapRule(t, dst, compile(section.(S))) }
}

func rebuild[T any](dst *T, compile func() T) installRule {
	return func(t *testing.T, _ any) { swapRule(t, dst, compile()) }
}

// Keep each probe independent. All questions are evaluated locally.
func TestRuleChange(t *testing.T) {
	raw, err := os.ReadFile("../../rules/rules.json")
	if err != nil {
		t.Fatal(err)
	}
	sections := map[string]json.RawMessage{}
	if err = json.Unmarshal(raw, &sections); err != nil {
		t.Fatal(err)
	}
	missing := maps.Clone(sections)
	delete(missing, "format")
	delete(missing, "version")
	files := &ReadFilePolicy{}
	a := NewAuthorizer(files)
	scoped := NewAuthorizer(&ReadFilePolicy{deny: defaultGlobs("/srv/demo")})
	w := WritePolicy{Units: []string{"demo"}, Roots: []string{"/srv", "/example", "/var/lib"}}
	globs := func(rows []rules.Row) []*regexp.Regexp { return defaultGlobs(rules.Names(rows)...) }
	protected := func(rows []rules.Row) []*regexp.Regexp { return append(slices.Clone(packagePaths), globs(rows)...) }
	firstName := func(rows []rules.Row) string { return rows[0].Name }
	packages := func(t *testing.T, _ any) {
		swapRule(t, &credentialPackages, names(policy.CredentialPackages))
		swapRule(t, &packagePaths, credentialPackagePaths())
		swapRule(t, &protectedPaths, protected(policy.ProtectedPaths))
	}
	evaluate := func(s string) string { _, reason := files.Evaluate(s); return reason }
	queryName := func(s string) byte { return Names(s, nil) }
	write := func(s string) func() any {
		return func() any {
			_, reason := a.Writable(s, "", Result{Decision: DecisionDeny}, w)
			return reason
		}
	}
	command := func(s string) func() any { return func() any { return a.Authorize(s) } }
	// The disclosure check decides before dockerComposeConfigUnsafe,
	// gitConfigReadModes, gitConfigReadOptions, gitRemoteReadSubcommands
	// and wgShowUnsafe. Ask those parsers directly. sensitiveKeys affects
	// the sanitizer alone. All other probes use a policy question.
	query := func(fn func(string, []string) any) func(string) func() any {
		return func(s string) func() any {
			args := strings.Fields(s)
			return func() any { return fn(args[0], args[1:]) }
		}
	}
	gitSubQuery := query(func(v string, args []string) any { return allowsGit(v, args) })
	subQuery := query(func(v string, args []string) any { return allowsSubcommand(v, args[0], args[1:], true, true, false) })
	addressQuery := func(s string) func() any {
		return func() any { _, reason := a.Writable(s, "", Result{Decision: DecisionAllow}, w); return reason }
	}
	cases := []struct {
		section, from, to string
		install           installRule
		ask               func() any
	}{
		{"aptCacheGrammar", "all-versions", "demo", bind(&aptCacheGrammar, grammar), command("apt-cache --demo")},
		{"aptCacheReads", "depends", "demo", bind(&aptCacheReads, names), command("apt-cache demo")},
		{"autoApprovedCommands", "tailscale reload", "tailscale demo", bind(&autoApprovedCommands, names), command("tailscale demo")},
		{"clientValues", "--connect-timeout", "--demo", bind(&clientValues, sets), addressQuery("curl --demo 1")},
		{"credentialPackages", "acme", "demo", packages, func() any { return queryName("/etc/config/demo") }},
		{"curlFileFlags", "--alt-svc", "--demo", bind(&curlFileFlags, names), command("curl --demo")},
		{"curlGrammar", "anyauth", "demo", bind(&curlGrammar, grammar), command("curl --demo")},
		{"curlUnsafeOptions", "--expand-cookie", "--help", bind(&curlUnsafeOptions, names), command("curl --help")},
		{"dateGrammar", "debug", "demo", bind(&dateGrammar, grammar), command("date --demo")},
		{"dateValueOptions", "--date", "--demo", bind(&dateValueOptions, names), command("date --date today")},
		{"dockerComposeConfigUnsafe", "--output", "--demo", bind(&dockerComposeConfigUnsafe, names), subQuery("docker compose config --demo")},
		{"engineLong", "all", "demo", bind(&engineLong, names), command("docker ps --demo")},
		{"engineShort", "aqnlspftivhwH", "Q", bind(&engineShort, firstName), command("docker ps -Q")},
		{"executableEndings", "sh", "demo", rebuild(&executableTarget, compileExecutableTarget), write("touch /srv/app/a.demo")},
		{"ffprobeSwitches", "bitexact", "demo", bind(&ffprobeSwitches, names), command("ffprobe -demo")},
		{"ffprobeValues", "analyzeduration", "demo", bind(&ffprobeValues, names), command("ffprobe -demo 1")},
		{"fileUnsafeOptions", "--files-from", "--demo", bind(&fileUnsafeOptions, names), command("file --demo")},
		{"generatedPackages", "httpd", "demo", packages, func() any { return evaluate("/run/demo.conf") }},
		{"getentDatabases", "ahosts", "demo", bind(&getentDatabases, names), command("getent demo")},
		{"getentGrammar", "help", "demo", bind(&getentGrammar, grammar), command("getent --demo")},
		{"gitBranchListFlags", "--contains", "--demo", bind(&gitBranchListFlags, names), command("git branch --demo x")},
		{"gitBranchUnsafe", "--copy", "--show-current", bind(&gitBranchUnsafe, names), command("git branch --show-current")},
		{"gitConfigReadModes", "--get", "--demo", bind(&gitConfigReadModes, names), gitSubQuery("config --demo")},
		{"gitConfigReadOptions", "--global", "--demo", bind(&gitConfigReadOptions, names), gitSubQuery("config --demo --list")},
		{"gitCountObjectsGrammar", "human-readable", "demo", bind(&gitCountObjectsGrammar, grammar), command("git count-objects --demo")},
		{"gitDeleteFlags", "-d", "--short", bind(&gitDeleteFlags, names), command("git symbolic-ref --short HEAD")},
		{"gitDiffSummary", "--exit-code", "--demo", bind(&gitDiffSummary, names), command("git diff --demo")},
		{"gitForEachRefGrammar", "color", "demo", bind(&gitForEachRefGrammar, grammar), command("git for-each-ref --format=example --demo")},
		{"gitHistoryRefusal", "--binary", "--demo", bind(&gitHistoryRefusal, refused), command("git log --demo")},
		{"gitObjectFlags", "-t", "--demo", bind(&gitObjectFlags, names), command("git cat-file --demo HEAD")},
		{"gitPatchFlags", "--cc", "--demo", bind(&gitPatchFlags, names), command("git log --demo")},
		{"gitReflogReadSubcommands", "exists", "demo", bind(&gitReflogReadSubcommands, names), command("git reflog exists HEAD")},
		{"gitRemoteReadSubcommands", "get-url", "demo", bind(&gitRemoteReadSubcommands, names), gitSubQuery("remote demo")},
		{"gitRevParseGrammar", "abbrev-ref", "demo", bind(&gitRevParseGrammar, grammar), command("git rev-parse --demo")},
		{"gitStatusRefusal", "--verbose", "--demo", bind(&gitStatusRefusal, refused), command("git status --demo")},
		{"gitSymbolicRefGrammar", "no-recurse", "demo", bind(&gitSymbolicRefGrammar, grammar), command("git symbolic-ref HEAD --demo")},
		{"gitTagListFlags", "--contains", "--demo", bind(&gitTagListFlags, names), command("git tag --demo x")},
		{"gitTagUnsafe", "--annotate", "--demo", bind(&gitTagUnsafe, names), command("git tag --demo")},
		{"gitUnsafeOptions", "--ext-diff", "--verbose", bind(&gitUnsafeOptions, names), command("git count-objects --verbose")},
		{"globalAllowOverride", "**/nginx/**/*.conf", "/srv/config.env", bind(&globalAllowOverride, globs), func() any { return evaluate("/srv/config.env") }},
		{"globalDeny", "**/config.env", "/srv/demo", bind(&globalDeny, globs), func() any { return evaluate("/srv/demo") }},
		{"globalReadOptions", "--literal-pathspecs", "--demo", bind(&globalReadOptions, optionTable), command("git --demo version")},
		{"grepGrammar", "basic-regexp", "demo", bind(&grepGrammar, grammar), command("grep --demo")},
		{"grepValueLongOptions", "--after-context", "--demo", bind(&grepValueLongOptions, names), command("grep -r --after-context 1 text /var/log")},
		{"headscaleGrammar", "help", "demo", bind(&headscaleGrammar, grammar), command("headscale version --demo")},
		{"hostnameReadOptions", "--alias", "--demo", bind(&hostnameReadOptions, names), command("hostname --demo")},
		{"hostnamectlGrammar", "help", "demo", bind(&hostnamectlGrammar, grammar), command("hostnamectl status --demo")},
		{"initScripts", "dnsmasq", "demo", bind(&initScripts, names), command("/etc/init.d/dnsmasq status")},
		{"journalFields", "CODE_FILE", "DEMO", bind(&journalFields, names), command("journalctl -F DEMO")},
		{"journalLineModes", "help", "demo", bind(&journalLineModes, names), command("journalctl -o demo")},
		{"journalctlGrammar", "all", "demo", bind(&journalctlGrammar, grammar), command("journalctl --demo")},
		{"locateGrammar", "all", "demo", bind(&locateGrammar, grammar), command("locate --demo")},
		{"logreadGrammar", "ft", "Q", bind(&logreadGrammar, grammar), command("logread -Q")},
		{"lsValueLongOptions", "--block-size", "--demo", bind(&lsValueLongOptions, names), command("ls -R --block-size 1 /var/log")},
		{"mutatingVerbs", "apt", "demo", bind(&mutatingVerbs, names), command("demo")},
		{"natsGrammar", "all", "demo", bind(&natsGrammar, grammar), command("nats sub x --demo")},
		{"natsServerChecks", "conn", "demo", bind(&natsServerChecks, names), command("nats server check demo")},
		{"natsSubUnsafe", "--ack", "--help", bind(&natsSubUnsafe, names), command("nats sub --help")},
		{"natsUnsafe", "--ack", "--demo", bind(&natsUnsafe, names), command("nats server check conn --demo")},
		{"nestedReads", "config", "demo", bind(&nestedReads, nested), command("docker compose demo")},
		{"netcatUnsafeOptions", "--broker", "--demo", bind(&netcatUnsafeOptions, names), command("nc --demo")},
		{"networkClients", "curl", "demo", bind(&networkClients, names), addressQuery("demo 1")},
		{"networkSchemes", "http://", "demo:", bind(&networkSchemes, rules.Names), func() any { return scoped.Authorize("ls demo:/srv/demo") }},
		{"opkgGrammar", "nocase", "demo", bind(&opkgGrammar, grammar), command("opkg list --demo")},
		{"outputFormatOptions", "--output-separator", "--output-demo", bind(&outputFormatOptions, sets), command("column --output-demo")},
		{"protectedComponents", "snippets", "demo", rebuild(&protectedTree, compileProtectedTree), write("touch /srv/app/demo/file")},
		{"protectedPaths", "**/id_*", "/srv/demo", bind(&protectedPaths, protected), func() any { return evaluate("/srv/demo") }},
		{"protectedStateFolders", "vz", "demo", rebuild(&protectedTree, compileProtectedTree), write("touch /var/lib/demo/file")},
		{"protectedUnitNames", "corosync", "demo", rebuild(&protectedUnits, compileProtectedUnits), write("systemctl restart demo")},
		{"protectedUnitParts", "@", "demo", rebuild(&protectedUnits, compileProtectedUnits), write("systemctl restart demo")},
		{"protectedUnitPrefixes", "systemd-", "demo", rebuild(&protectedUnits, compileProtectedUnits), write("systemctl restart demo")},
		{"protectedUploadRoots", "/proc", "/demo", bind(&protectedUploadRoots, rules.Names), func() any { return files.AllowsUpload("/demo/file") }},
		{"proxmoxTools", "pvesm", "column", bind(&proxmoxTools, names), command("column -output")},
		{"pruneKinds", "system", "demo", bind(&pruneKinds, names), write("docker demo prune")},
		{"psValued", "--Group", "--demo", bind(&psValued, names), command("ps --demo example,foo")},
		{"readVerbs", "ls", "demo", bind(&readVerbs, verbs), func() any { return []Result{a.Authorize("ls"), a.Authorize("demo")} }},
		{"recordMetadata", "basename", "cat", bind(&recordMetadata, names), command("cat /srv/example.journal")},
		{"refusedOptions", "--sync", "--demo", bind(&refusedOptions, refusals), command("df --demo")},
		{"refusesPipedInput", "htop", "cat", bind(&refusesPipedInput, names), command("ls | cat")},
		{"removeFlags", "-r", "--demo", bind(&removeFlags, names), write("rm --demo /srv/app/file")},
		{"reversibleSubcommands", "reload", "demo", bind(&reversibleSubcommands, sets), command("dnsmasq reload")},
		{"reversibleVerbs", "mkdir", "demo", bind(&reversibleVerbs, names), command("mkdir")},
		{"rgGrammar", "auto-hybrid-regex", "demo", bind(&rgGrammar, grammar), command("ls | rg --demo pattern")},
		{"rgUnsafeOptions", "--pre", "--help", bind(&rgUnsafeOptions, names), command("ls | rg --help")},
		{"rgValueLongOptions", "--after-context", "--demo", bind(&rgValueLongOptions, names), command("rg --after-context 1 text /var/log")},
		{"safeDevPaths", "/dev/null", "/dev/demo", bind(&safeDevPaths, names), func() any { return evaluate("/dev/null") }},
		{"secretEndings", "_history", ".demo", rebuild(&sensitiveOperand, compileSensitiveOperand), func() any { return queryName("/srv/example.demo") }},
		{"secretParts", "secret", "demo", rebuild(&sensitiveOperand, compileSensitiveOperand), func() any { return queryName("/srv/demo") }},
		{"sensitiveKeys", "api-key", "demo", bind(&sensitiveKeys, names), func() any { return Sanitize("api-key=sample") }},
		{"sensorsGrammar", "allow-no-sensors", "demo", bind(&sensorsGrammar, grammar), command("sensors --demo")},
		{"shallowWriteRoots", "/tmp/", "/srv/", bind(&shallowWriteRoots, names), write("touch /srv/file")},
		{"skopeoGrammar", "config", "demo", bind(&skopeoGrammar, grammar), command("skopeo inspect --demo")},
		{"storeFolders", "/var/log/journal", "/srv/demo", rebuild(&recordStore, compileRecordStore), func() any { return queryName("/srv/demo/entry") }},
		{"systemBins", "/bin", "/example", bind(&systemBins, names), command("/example/ls")},
		{"systemctlGrammar", "after", "demo", bind(&systemctlGrammar, grammar), command("systemctl status --demo")},
		{"systemdAnalyzeGrammar", "detailed", "demo", bind(&systemdAnalyzeGrammar, grammar), command("systemd-analyze --demo")},
		{"systemdAnalyzeReads", "architectures", "demo", bind(&systemdAnalyzeReads, names), command("systemd-analyze demo")},
		{"systemdAnalyzeUnsafe", "service-watchdogs", "blame", bind(&systemdAnalyzeUnsafe, names), command("systemd-analyze blame")},
		{"tailscaleFlags", "all", "demo", bind(&tailscaleFlags, sets), command("tailscale dns status --demo")},
		{"treeValueOptions", "--charset", "--demo", bind(&treeValueOptions, names), command("tree --charset ascii /var/log")},
		{"uciCredentialEndings", "pin", "demo", rebuild(&uciCredentialOption, compileUciCredentialOption), command("uci get acme.lan.demo")},
		{"uciCredentialParts", "key", "demo", rebuild(&uciCredentialOption, compileUciCredentialOption), command("uci get acme.lan.demo")},
		{"uciSecrets", "key", "demo", rebuild(&uciSecret, compileUciSecret), command("uci get network.lan.demo")},
		{"uniqOptions", "--all-repeated", "--demo", bind(&uniqOptions, options), command("uniq --demo")},
		{"wgShowUnsafe", "dump", "demo", bind(&wgShowUnsafe, names), subQuery("wg show demo")},
		{"wgetReadSwitches", "--no-config", "--demo", bind(&wgetReadSwitches, names), command("wget --demo --spider https://example.org")},
		{"wgetReadValues", "--connect-timeout", "--demo", bind(&wgetReadValues, names), command("wget --demo 1 --spider https://example.org")},
		{"writeRoots", "/opt/", "/example/", bind(&writeRoots, rules.Names), write("touch /example/app/file")},
		{"xxdOptions", "-C", "--demo", bind(&xxdOptions, options), command("xxd --demo")},
		{"zpoolRefusal", "c", "Q", bind(&zpoolRefusal, refused), command("zpool status -Q")},
		{"zstdcatGrammar", "asyncio", "demo", bind(&zstdcatGrammar, grammar), command("zstdcat --demo")},
	}
	for _, tc := range cases {
		t.Run(tc.section, func(t *testing.T) {
			row := sections[tc.section]
			from, to := []byte(`"`+tc.from+`"`), []byte(`"`+tc.to+`"`)
			if tc.section == "readVerbs" {
				from = append(from, ':')
				to = append(to, ':')
			}
			if !bytes.Contains(row, from) {
				t.Fatal("missing row")
			}
			mutant := maps.Clone(sections)
			mutant[tc.section] = bytes.Replace(row, from, to, 1)
			changed, err := json.Marshal(mutant)
			if err != nil {
				t.Fatal(err)
			}
			f, err := rules.Load(changed)
			if err != nil {
				t.Fatal(err)
			}
			before := tc.ask()
			swapRule(t, &policy, &f)
			value := reflect.ValueOf(f)
			for i := range value.NumField() {
				if value.Type().Field(i).Tag.Get("json") == tc.section {
					tc.install(t, value.Field(i).Interface())
					after := tc.ask()
					if tc.section == "readVerbs" {
						b, c := before.([]Result), after.([]Result)
						if b[0].Decision != DecisionAllow || b[1].Decision == DecisionAllow || c[0].Decision == DecisionAllow || c[1].Decision != DecisionAllow {
							t.Fatal("verb replacement")
						}
					}
					if reflect.DeepEqual(after, before) {
						t.Fatalf("answer unchanged: %v", before)
					}
					return
				}
			}
			t.Fatal("unknown section")
		})
		delete(missing, tc.section)
	}
	for key := range missing {
		t.Errorf("missing rule probe for %s", key)
	}
}
