package gate

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReadGrammars(t *testing.T) {
	a := NewAuthorizer(mustPolicy(t, nil))
	for _, cmd := range []string{
		"cat /etc/hostname", "/usr/bin/cat /etc/hostname", "grep -n example /var/log/app.log",
		"rg --no-ignore -n example /var/log", "date --iso-8601=seconds", "getent hosts example.org",
		"apt-cache policy example", "zstdcat /tmp/example.zst", "systemctl status example --no-pager",
		"systemd-analyze blame", "hostnamectl status", "logread -l 20", "sensors -j",
		"curl --max-time 5 https://example.org/", "skopeo inspect --no-tags docker://example.org/app",
		"nats stream info example --json", "headscale nodes list", "git branch --show-current",
		"git count-objects -H", "git symbolic-ref --short HEAD", "git rev-parse --verify HEAD",
		"git for-each-ref --format='%(refname)' --sort=refname", "dotnet --list-sdks", "docker compose ls",
		"journalctl --no-pager -n 10", "journalctl --boot -1 --output=short-iso", "journalctl -o json --output-fields=MESSAGE,_PID",
		"locate -i -l 5 example", "ps -ef", "uci show dhcp.guest", "cat /etc/config/system",
	} {
		if got := a.Authorize(cmd); got.Decision != DecisionAllow {
			t.Errorf("%q: %+v", cmd, got)
		}
		if !strings.HasPrefix(cmd, "/") && a.Authorize("/example/bin/"+cmd).Decision == DecisionAllow {
			t.Errorf("accepted alternate executable for %q", cmd)
		}
	}
	for name, g := range map[string]optionGrammar{
		"grep": grepGrammar, "rg": rgGrammar, "date": dateGrammar, "getent": getentGrammar, "apt-cache": aptCacheGrammar,
		"zstdcat": zstdcatGrammar, "systemctl": systemctlGrammar, "systemd-analyze": systemdAnalyzeGrammar,
		"hostnamectl": hostnamectlGrammar, "logread": logreadGrammar, "sensors": sensorsGrammar, "opkg": opkgGrammar,
		"curl": curlGrammar, "skopeo": skopeoGrammar, "nats": natsGrammar, "headscale": headscaleGrammar,
		"git rev-parse": gitRevParseGrammar, "git for-each-ref": gitForEachRefGrammar,
		"git symbolic-ref": gitSymbolicRefGrammar, "git count-objects": gitCountObjectsGrammar, "journalctl": journalctlGrammar, "locate": locateGrammar,
	} {
		t.Run(name, func(t *testing.T) {
			reject := func(opts ...string) {
				t.Helper()
				if fits(g, opts) {
					t.Errorf("accepted %q", opts)
				}
			}
			reject("--unknown-" + strings.ReplaceAll(name, " ", "-"))
			for _, long := range slices.Concat(slices.Collect(maps.Keys(g.long)), slices.Collect(maps.Keys(g.valued))) {
				for end := 1; end < len(long); end++ {
					prefix := long[:end]
					if g.long.has(prefix) || g.valued.has(prefix) || g.negated && strings.HasPrefix(prefix, "no-") {
						continue
					}
					opt := "--" + prefix
					reject(opt)
					reject(opt + "=sample")
					reject(opt, "sample")
				}
			}
			for key := range g.valued {
				reject("--" + key)
			}
			for _, key := range g.values {
				reject("-" + string(key))
			}
		})
	}
}

func checkRecordReads(t *testing.T, check func(string) Result) {
	t.Helper()
	for verb, spec := range readVerbs {
		if spec.read != nil {
			continue
		}
		got := check(verb)
		if recordMetadata.has(verb) {
			if got.Decision != DecisionAllow {
				t.Errorf("%s: expected metadata access, got %+v", verb, got)
			}
		} else if got.Decision != DecisionDeny || got.Deny != DenySecretPath {
			t.Errorf("%s: expected record refusal, got %+v", verb, got)
		}
	}
}

func TestRecordReadPolicy(t *testing.T) {
	a := NewAuthorizer(mustPolicy(t, nil))
	checkRecordReads(t, func(verb string) Result {
		return a.Authorize(verb + " /var/log/journal/report")
	})
}

func TestRecordDirectoryPolicy(t *testing.T) {
	checkRecordReads(t, func(verb string) Result {
		return CheckDirectory(verb+" report", "/var/log/journal", Result{Decision: DecisionAllow})
	})
}

func TestComposeReads(t *testing.T) {
	if !maps.Equal(nestedReads["docker"]["compose"], set("ls", "version", "config")) {
		t.Error("unexpected compose read list")
	}
}

func TestDirectoryPolicy(t *testing.T) {
	a := NewAuthorizer(mustPolicy(t, &PolicyConfig{Deny: []string{"/srv/example/**"}}))
	cmd := "cat report"
	v := a.Authorize(cmd)
	if v.Decision != DecisionAllow || a.CheckDirectory(cmd, "/srv/public", v) != v || a.CheckDirectory(cmd, "/srv/example", v).Deny != DenySecretPath {
		t.Fatal("relative path policy mismatch")
	}
}

func TestPrivateCases(t *testing.T) {
	dir := os.Getenv("SSHGW_PRIVATE_CASES")
	if dir == "" {
		t.Skip("no local cases")
	}
	data, err := os.ReadFile(filepath.Join(dir, "strict-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Command, Dir, Want string }
	if err := json.Unmarshal(data, &cases); err != nil || len(cases) == 0 {
		t.Fatal("invalid local cases")
	}
	a := NewAuthorizer(mustPolicy(t, nil))
	scoped := NewAuthorizer(mustPolicy(t, &PolicyConfig{Deny: []string{"/srv/private/**"}}))
	for i, c := range cases {
		v := a.Authorize(c.Command)
		var ok bool
		switch c.Want {
		case "allow":
			ok = v.Decision == DecisionAllow
		case "refuse":
			write, reason := a.Writable(c.Command, "", v, WritePolicy{Units: []string{}, Roots: []string{}})
			ok = v.Decision != DecisionAllow && write && reason != ""
		case "secret":
			ok = v.Decision == DecisionDeny && v.Deny == DenySecretPath
		case "directory-allow", "directory-deny":
			result := scoped.CheckDirectory(c.Command, c.Dir, scoped.Authorize(c.Command))
			ok = (result.Decision == DecisionAllow) == (c.Want == "directory-allow")
		}
		if !ok {
			t.Errorf("case %d: expected %s", i+1, c.Want)
		}
	}
	t.Logf("%d local cases", len(cases))
}

func TestPackagePolicy(t *testing.T) {
	p := mustPolicy(t, &PolicyConfig{Allow: []string{"/**"}})
	a := NewAuthorizer(p)
	for pkg := range credentialPackages {
		for _, root := range []string{"/etc/config/", "/var/state/", "/tmp/.uci/"} {
			if _, reason := p.Evaluate(root + pkg); reason != "path blocked by read_file secret denylist" {
				t.Errorf("file policy for %s in %s", pkg, root)
			}
		}
		if v := a.Authorize("uci show " + pkg + ".example"); v.Deny != DenySecretPath {
			t.Errorf("section policy for %s", pkg)
		}
	}
}

func TestProtectedDirectoryChecks(t *testing.T) {
	for pkg := range credentialPackages {
		const root = "/etc/config"
		allowed := Result{Decision: DecisionAllow}
		if CheckDirectory("ls", root+"/"+pkg, allowed).Deny != DenySecretPath {
			t.Errorf("directory policy for %s", pkg)
		}
		if CheckDirectory("cat "+pkg, root, allowed).Deny != DenySecretPath {
			t.Errorf("joined path policy for %s", pkg)
		}
	}
}

func TestJournalFields(t *testing.T) {
	a := NewAuthorizer(mustPolicy(t, nil))
	for field := range journalFields {
		cmd := "journalctl --field=" + field
		if a.Authorize(cmd).Decision != DecisionAllow {
			t.Errorf("field %q refused", field)
		}
		if a.Authorize(cmd+"_EXAMPLE").Deny != DenySecretPath {
			t.Errorf("field policy for %q", field)
		}
	}
}
