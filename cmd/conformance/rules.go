//go:build linux

package main

import (
	"maps"
	"slices"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

func (e *exam) ruleCases() {
	r := rules.Default
	cmd := func(s string) {
		e.compare("rules", commands(p.CommandsQuestion{Command: s, Stages: gate.Words(s).Stages}))
	}
	for _, verb := range slices.Sorted(maps.Keys(r.ReadVerbs)) {
		v := r.ReadVerbs[verb]
		cmd(verb)
		for _, rows := range [][]rules.Row{v.Read, v.Mutating, v.WriteFlags} {
			for _, row := range rows {
				cmd(verb + " " + row.Name)
				if verb == "find" {
					cmd(verb + " /var/log/orchid " + row.Name)
				}
				if row.Name == "inspect" {
					cmd(verb + " inspect --format '{{.Name}}'")
				}
			}
		}
	}
	for _, rows := range [][]rules.Row{r.MutatingVerbs, r.ReversibleVerbs, r.AutoApprovedCommands} {
		for _, row := range rows {
			cmd(row.Name)
		}
	}
	for _, rows := range [][]rules.Row{r.ProtectedPaths, r.GlobalDeny, r.SafeDevPaths, r.GlobalAllowOverride} {
		for _, row := range rows {
			name := strings.NewReplacer("**", "orchid", "*", "a", "?", "b").Replace(row.Name)
			if !strings.HasPrefix(name, "/") {
				name = "/" + name
			}
			// Exercise the override against a matching server denial.
			e.compare("rules", commands(p.CommandsQuestion{Command: "cat " + name, Stages: [][]string{{"cat", name}}, Deny: []string{name}}))
			e.compare("rules", paths(name, gate.Lists(gate.PolicyConfig{Deny: []string{name}})))
			e.compare("rules", paths(name, gate.Lists(gate.PolicyConfig{})))
			cmd("cat " + name)
			e.compare("rules", commands(p.CommandsQuestion{Command: "cat " + name, Stages: [][]string{{"cat", name}}, Allow: []string{name}}))
			e.compare("rules", uploads(p.UploadsQuestion{Path: name}))
		}
	}
}

func (e *exam) fileRules() {
	r := rules.Default
	ask := func(b []byte) { e.compare("rules", b) }
	parent := func(path string, root string) {
		ask(parents(p.ParentsQuestion{File: path, Parent: path[:strings.LastIndex(path, "/")], Roots: []string{root}}))
		ask(writes(p.WritesQuestion{Command: "touch " + path, Policy: p.WritePolicy{Roots: []string{root}}}))
	}
	for _, row := range r.ProtectedUploadRoots {
		ask(uploads(p.UploadsQuestion{Path: row.Name + "/note"}))
	}
	for _, row := range r.WriteRoots {
		root := strings.TrimSuffix(row.Name, "/")
		parent(row.Name+"orchid/note", root)
		parent(row.Name+"note", root)
	}
	for _, row := range r.ExecutableEndings {
		parent(file+"."+row.Name, folder)
	}
	for _, row := range r.ProtectedStateFolders {
		parent("/var/lib/"+row.Name+"/note", "/var/lib")
	}
	for _, row := range r.ProtectedComponents {
		parent(folder+"/"+row.Name+"/note", folder)
	}
	for _, rows := range [][]rules.Row{r.SecretParts, r.SecretEndings, r.StoreFolders, r.CredentialPackages, r.GeneratedPackages} {
		for _, row := range rows {
			for _, s := range []string{file + row.Name, folder + "/" + row.Name + "blue", row.Name + "/note", "/var/etc/" + row.Name, "/etc/config/" + row.Name} {
				ask(names(s, nil))
				ask(uploads(p.UploadsQuestion{Path: s}))
				ask(commands(p.CommandsQuestion{Command: "cat " + s, Stages: [][]string{{"cat", s}}}))
			}
		}
	}
	for i, rows := range [][]rules.Row{r.ProtectedUnitNames, r.ProtectedUnitPrefixes, r.ProtectedUnitParts} {
		for _, row := range rows {
			unit := row.Name
			if i == 1 {
				unit += "orchid"
			} else if i == 2 {
				unit = "orchid" + unit + "blue"
			}
			ask(writes(p.WritesQuestion{Command: "systemctl restart " + unit, Policy: p.WritePolicy{Units: []string{unit}}}))
		}
	}
}

// Exercise the table entries in their argument positions. The strings
// below are protocol data. Nothing in a question is executed.
func (e *exam) optionRules() {
	r := rules.Default
	cmd := func(s string) {
		e.compare("rules", commands(p.CommandsQuestion{Command: s, Stages: gate.Words(s).Stages}))
	}
	write := func(s string, read byte) {
		e.compare("rules", writes(p.WritesQuestion{Command: s, Read: read, Policy: p.WritePolicy{Roots: []string{folder}}}))
	}
	rows := func(v []rules.Row, before, after string) {
		for _, row := range v {
			cmd(before + row.Name + after)
		}
	}
	for _, g := range []struct {
		verb, tail string
		table      rules.Grammar
	}{
		{"apt-cache", "", r.AptCacheGrammar}, {"curl", "", r.CurlGrammar}, {"date", "", r.DateGrammar},
		{"getent", "", r.GetentGrammar}, {"git count-objects", "", r.GitCountObjectsGrammar},
		{"git for-each-ref", " --format=blue", r.GitForEachRefGrammar}, {"git rev-parse", "", r.GitRevParseGrammar},
		{"git symbolic-ref", " HEAD", r.GitSymbolicRefGrammar}, {"grep", " blue", r.GrepGrammar},
		{"headscale nodes list", "", r.HeadscaleGrammar}, {"hostnamectl status", "", r.HostnamectlGrammar},
		{"journalctl", "", r.JournalctlGrammar}, {"locate", "", r.LocateGrammar}, {"logread", "", r.LogreadGrammar},
		{"nats server list", "", r.NatsGrammar}, {"opkg list", "", r.OpkgGrammar}, {"rg", " blue /var/log/orchid", r.RgGrammar},
		{"sensors", "", r.SensorsGrammar}, {"skopeo inspect", "", r.SkopeoGrammar}, {"systemctl status", "", r.SystemctlGrammar},
		{"systemd-analyze", "", r.SystemdAnalyzeGrammar}, {"zstdcat", "", r.ZstdcatGrammar},
	} {
		t := g.table
		for _, letter := range t.Switches + t.Attached {
			cmd(g.verb + " '-" + string(letter) + "'" + g.tail)
		}
		for _, letter := range t.Values {
			cmd(g.verb + " -" + string(letter) + " blue" + g.tail)
			cmd(g.verb + " -" + string(letter) + "2" + g.tail)
		}
		rows(t.Long, g.verb+" --", g.tail)
		rows(t.Valued, g.verb+" --", "=blue"+g.tail)
		if t.Negated {
			cmd(g.verb + " --no-orchid" + g.tail)
		}
	}
	for _, item := range []struct {
		v              []rules.Row
		prefix, suffix string
	}{
		{r.AptCacheReads, "apt-cache ", ""}, {r.GetentDatabases, "getent ", ""}, {r.SystemdAnalyzeReads, "systemd-analyze ", ""},
		{r.SystemdAnalyzeUnsafe, "systemd-analyze ", ""}, {r.CurlFileFlags, "curl ", " blue"}, {r.CurlUnsafeOptions, "curl ", " blue"},
		{r.DateValueOptions, "date ", " blue"}, {r.DockerComposeConfigUnsafe, "docker compose config ", " blue"},
		{r.EngineLong, "docker ps --", ""}, {r.FfprobeSwitches, "ffprobe -", ""}, {r.FfprobeValues, "ffprobe -", " blue"},
		{r.FileUnsafeOptions, "file ", " blue"}, {r.GitBranchListFlags, "git branch ", " orchid"}, {r.GitBranchUnsafe, "git branch ", ""},
		{r.GitConfigReadModes, "git config ", ""}, {r.GitConfigReadOptions, "git config ", " --list"},
		{r.GitDiffSummary, "git diff ", " --stat"}, {r.GitPatchFlags, "git log ", ""},
		{r.GitReflogReadSubcommands, "git reflog ", " HEAD"}, {r.GitRemoteReadSubcommands, "git remote ", ""},
		{r.GitTagListFlags, "git tag ", " orchid"}, {r.GitTagUnsafe, "git tag ", ""}, {r.GitUnsafeOptions, "git log ", ""},
		{r.GitObjectFlags, "git cat-file ", " HEAD"}, {r.GitDeleteFlags, "git symbolic-ref ", " HEAD"},
		{r.GrepValueLongOptions, "grep -r ", " blue needle /var/log/orchid"}, {r.RgValueLongOptions, "rg ", " blue needle /var/log/orchid"},
		{r.HostnameReadOptions, "hostname ", ""}, {r.JournalFields, "journalctl -F ", ""}, {r.JournalLineModes, "journalctl -o ", ""},
		{r.LsValueLongOptions, "ls -R ", " blue /var/log/orchid"}, {r.TreeValueOptions, "tree ", " blue /var/log/orchid"},
		{r.NatsServerChecks, "nats server check ", ""}, {r.NatsSubUnsafe, "nats sub ", ""}, {r.NatsUnsafe, "nats server check conn ", ""},
		{r.NetcatUnsafeOptions, "nc ", ""}, {r.PsValued, "ps ", " echo,x"}, {r.RecordMetadata, "", " /var/log/orchid.journal"},
		{r.RefusesPipedInput, "echo blue | ", ""}, {r.RgUnsafeOptions, "rg ", " blue /var/log/orchid"},
		{r.WgShowUnsafe, "wg show ", ""}, {r.WgetReadSwitches, "wget --spider ", " https://orchid.invalid"},
		{r.WgetReadValues, "wget --spider ", " 2 https://orchid.invalid"},
		{r.UniqOptions.Switches, "uniq ", ""}, {r.UniqOptions.Values, "uniq ", " 2"},
		{r.XxdOptions.Switches, "xxd ", ""}, {r.XxdOptions.Values, "xxd ", " 2"},
		{r.InitScripts, "/etc/init.d/", " status"}, {r.SystemBins, "", "/echo blue"},
		{r.UciSecrets, "uci get orchid.blue.", ""}, {r.UciCredentialParts, "uci get " + r.CredentialPackages[0].Name + ".blue.", ""},
		{r.UciCredentialEndings, "uci get " + r.CredentialPackages[0].Name + ".blue.", ""},
		{r.NetworkSchemes, "echo ", "orchid.invalid/blue"}, {r.ProxmoxTools, "", " status -output"},
	} {
		rows(item.v, item.prefix, item.suffix)
	}
	for _, s := range []string{"git for-each-ref --format=blue --sort=refname", "git show -s", "git var ORCHID", "uci get orchid.blue", "uci show orchid.blue", "systemctl show -p Name", "curl -b blue=orchid", "grep --recursive blue /var/log/orchid"} {
		cmd(s)
	}
	for _, s := range []string{"rg -e blue /var/log/orchid", "rg -f blue /var/log/orchid", "rg --file=blue /var/log/orchid", "rg --regexp=blue /var/log/orchid", "rg --files /var/log/orchid", "pveversion -log"} {
		cmd(s)
	}
	for _, v := range r.UciSecrets {
		write("uci get orchid.blue."+v.Name, p.Allow)
	}
	for _, v := range r.RefusedOptions["tree"].Long {
		cmd("tree " + v.Name + " /var/log/orchid")
	}
	for _, v := range r.RefusedOptions["tree"].Short {
		cmd("tree -" + string(v) + " /var/log/orchid")
	}
	for _, row := range r.NetworkSchemes {
		s := "echo " + row.Name + "orchid.invalid@" + file
		e.compare("rules", commands(p.CommandsQuestion{Command: s, Stages: gate.Words(s).Stages, Deny: []string{file}}))
	}
	for _, c := range r.EngineShort[0].Name {
		cmd("docker history -" + string(c))
	}
	for _, verb := range slices.Sorted(maps.Keys(r.GlobalReadOptions)) {
		opt := r.GlobalReadOptions[verb]
		tail := " " + r.ReadVerbs[verb].Read[0].Name
		switch verb {
		case "systemctl", "hostnamectl":
			tail = " status"
		case "headscale":
			tail = " nodes list"
		case "docker", "podman":
			tail = " ps"
		}
		rows(opt.Switches, verb+" ", tail)
		rows(opt.Values, verb+" ", " blue"+tail)
	}
	for _, verb := range slices.Sorted(maps.Keys(r.NestedReads)) {
		for _, sub := range slices.Sorted(maps.Keys(r.NestedReads[verb])) {
			rows(r.NestedReads[verb][sub], verb+" "+sub+" ", "")
			for _, row := range r.NestedReads[verb][sub] {
				switch row.Name {
				case "inspect":
					cmd(verb + " " + sub + " inspect --format '{{.Name}}'")
				case "time":
					cmd(verb + " " + sub + " time get")
				}
			}
		}
	}
	for _, verb := range slices.Sorted(maps.Keys(r.ReversibleSubcommands)) {
		rows(r.ReversibleSubcommands[verb], verb+" ", "")
	}
	for _, verb := range slices.Sorted(maps.Keys(r.OutputFormatOptions)) {
		rows(r.OutputFormatOptions[verb], verb+" ", " blue")
		if v := r.ReadVerbs[verb]; len(v.Read) > 0 {
			rows(r.OutputFormatOptions[verb], verb+" "+v.Read[0].Name+" ", " blue")
		}
	}
	for _, sub := range slices.Sorted(maps.Keys(r.TailscaleFlags)) {
		rows(r.TailscaleFlags[sub], "tailscale "+sub+" --", "")
	}
	refusal := func(verb string, v rules.Refusal) {
		for _, letter := range v.Short {
			cmd(verb + " -" + string(letter))
		}
		for _, letter := range v.TakesValue {
			for _, forbidden := range v.Short {
				cmd(verb + " -" + string(letter) + string(forbidden))
			}
		}
		rows(v.Long, verb+" ", "")
		rows(v.Safe, verb+" ", "")
	}
	refusal("git log", r.GitHistoryRefusal)
	refusal("git status", r.GitStatusRefusal)
	refusal("zpool status", r.ZpoolRefusal)
	for _, verb := range slices.Sorted(maps.Keys(r.RefusedOptions)) {
		refusal(verb, r.RefusedOptions[verb])
	}
	for _, row := range r.NetworkClients {
		write(row.Name+" 7", p.Allow)
	}
	for _, verb := range slices.Sorted(maps.Keys(r.ClientValues)) {
		for _, row := range r.ClientValues[verb] {
			write(verb+" "+row.Name+" 7 orchid.invalid", p.Allow)
		}
	}
	for _, row := range r.PruneKinds {
		write("docker "+row.Name+" prune", p.Deny)
	}
	for _, row := range r.RemoveFlags {
		write("rm "+row.Name+" "+file, p.Deny)
	}
}
