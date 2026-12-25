//go:build linux

package main

import (
	"path"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

// Each pair has one permitted and one refused answer. These are protocol
// inputs only. The exam never runs the commands.
type pairFunc func(suite string, a, b []byte)

func decisionPairs(pair pairFunc) {
	commandPairs(pair)
	writePairs(pair)
	clientPairs(pair)
	pair("words", words(`echo a"="~`), words("echo a=~"))
	pair("numbers", names("/00108", []string{"0107"}), names("/00107", []string{"0107"}))
	parent := func(f string) []byte {
		return parents(p.ParentsQuestion{File: f, Parent: path.Dir(f), Roots: []string{folder, "/var/lib", "/home"}})
	}
	for _, row := range rules.Default.ExecutableEndings {
		end := "." + strings.ToUpper(row.Name)
		pair("endings", parent(file+end+"x"), parent(file+end))
	}
	pair("roots", parent("/var/lib/containers/orchid"), parent("/var/lib/containers/storage"))
	pair("roots", parent(file), parent("/home/orchid/note"))
}

func commandPairs(pair pairFunc) {
	cmd := func(s, dir string, deny ...string) []byte {
		return commands(p.CommandsQuestion{Command: s, Directory: dir, Stages: gate.Words(s).Stages, Deny: deny})
	}
	for _, prefix := range []string{"", "item=", "-x", "a@", "a@b@", "a:"} {
		for _, suffix := range []string{"note", "n%6fte", "n%xy"} {
			host, target := "", file
			if suffix == "n%xy" {
				host = "orchid.invalid"
				target = "/" + host + folder + "/" + suffix
			}
			s := "echo " + prefix + "file://" + host + folder + "/" + suffix
			pair("urls", cmd(s, "", target+"x"), cmd(s, "", target))
		}
	}
	for _, prefix := range []string{"a:b:", "a@b@"} {
		s := "cat " + prefix + "note"
		pair("operands", cmd(s, folder, file+"x"), cmd(s, folder, file))
	}
	for _, row := range rules.Default.SafeDevPaths {
		pair("directories", cmd("echo", row.Name), cmd("echo", row.Name+"x"))
	}
	for _, row := range rules.Default.StoreFolders {
		pair("directories", cmd("cat note", folder), cmd("cat note", row.Name))
	}
	for _, row := range rules.Default.SecretParts {
		if dir, name, ok := strings.Cut(row.Name, "/"); ok && name != "" {
			s := "cat " + name
			pair("directories", cmd(s, folder), cmd(s, folder+"/"+dir))
		}
	}
	const log = "/var/log/orchid"
	for _, head := range []string{
		"grep --directories recurse -- blue", "grep -d recurse blue", "rg -- blue",
		"find -P -D blue", "ls --recursive --",
		"ls -RI blue", "tree --",
	} {
		pair("targets", cmd(head+" "+log, ""), cmd(head+" "+folder, ""))
	}
	for _, v := range [][2]string{
		{"grep -r -- -x " + log, "grep -r -x " + log},
		{"rg -- -x " + log, "rg -x " + log},
		{"grep -- --orchid", "grep --orchid"},
		{"ls -- -R", "ls -R"},
		{"ls -RIL " + log, "ls -RL " + log},
		{"tree -- " + log, "tree -- " + log + " -l"},
		{"zcat -- -r", "zcat -r"},
		{"zcat /var/log", "zcat --recursive /var/log"},
		{"zcat -- " + log, "zcat -r -- " + log},
		{"zcat " + log, "zcat --recursive " + log},
		{"find -P " + log, "find -L " + log},
		{"find " + log, "find " + log + " -follow"},
		{"ls --recursive " + log, "ls --recursive --dereference " + log},
		{"ls -R " + log, "ls -RL " + log},
		{"tree " + log, "tree -l " + log},
		{"echo blue | rg blue", "rg blue"},
		{"grep -m 1", "grep -m"},
		{"grep --max-count 1", "grep --max-count"},
	} {
		pair("targets", cmd(v[0], ""), cmd(v[1], ""))
	}
}

func writePairs(pair pairFunc) {
	w := func(s string) []byte {
		return writes(p.WritesQuestion{Command: s, Read: p.Approval, Policy: p.WritePolicy{
			Roots: []string{folder}, Units: []string{"orchid"},
		}})
	}
	for _, engine := range []string{"docker", "podman"} {
		for _, row := range rules.Default.PruneKinds {
			s := engine + " " + row.Name + " prune "
			pair("prune", w(s+"--all"), w(s+"--blue"))
		}
	}
	for _, s := range []string{
		"journalctl --vacuum-time=7d", "journalctl --vacuum-size=4M", "journalctl --vacuum-files=3",
		"apt clean", "apt-get autoclean", "pip cache purge", "pip3 cache purge",
		"npm cache clean --force", "occ maintenance:repair", "wp cache flush",
	} {
		pair("maintenance", w(s), w(s+" blue"))
	}
	for _, v := range [][2]string{
		{"systemctl restart orchid", "systemctl restart iris"},
		{"zfs destroy orchid@blue", "zfs destroy orchid"},
		{"find " + file + " -mtime +7 -delete", "find " + file + " -mtime +0 -delete"},
		{"sed -i s/a/b/ " + file, "sed -i blue " + file},
		{"cp " + file + " " + file + "x", "cp " + file},
		{"mv " + file + " " + file + "x", "mv " + file},
		{"touch " + file, "touch"},
		{"echo blue > " + file, "echo blue > " + folder},
	} {
		pair("mutations", w(v[0]), w(v[1]))
	}
	for _, verb := range []string{"mkdir -p", "rm -r", "tee -a", "touch", "sed -i s/a/b/"} {
		pair("mutations", w(verb+" "+file), w(verb+" "+folder))
	}
	for _, op := range []string{";", "&&", "||"} {
		s := "touch " + file + " "
		pair("stages", w(s+op+" top"), w(s+"| top"))
	}
}

func clientPairs(pair pairFunc) {
	read := func(s string) []byte {
		return writes(p.WritesQuestion{Command: s, Read: p.Allow, Policy: p.WritePolicy{Tokens: []string{}}})
	}
	for _, v := range [][2]string{
		{"echo ²", "echo ٢"},
		{"echo blue 2>&1", "echo blue 2>&x"},
		{"echo blue &>/dev/null", "echo blue &>&1"},
		{"echo blue >/dev/null", "echo blue >note"},
		{"echo blue | echo plum", "echo blue ; echo plum"},
		{"echo blue | echo plum", "echo blue & echo plum"},
		{`echo "a\\b"`, `echo "a\"b"`},
		{"echo a#b", "echo a #b"},
	} {
		pair("syntax", read(v[0]), read(v[1]))
	}
	quoted := func(token string) []byte {
		return writes(p.WritesQuestion{Command: `echo "a\\b"`, Read: p.Allow, Policy: p.WritePolicy{Tokens: []string{token}}})
	}
	pair("syntax", quoted(`a\\b`), quoted(`a\b`))
	for _, template := range []string{
		"curl --resolve orchid.invalid:80:192.0.2.1,X", "curl --resolve=+X:80:192.0.2.1",
		"curl --connect-to=orchid.invalid:80:X:80", "nc X 80", "scp X:blue:note", "rsync X:blue:note",
		"echo --host=X", "openssl s_client -connect X",
	} {
		pair("hosts", read(strings.ReplaceAll(template, "X", "orchid.invalid")), read(strings.ReplaceAll(template, "X", "7")))
	}
	for _, v := range [][2]string{
		{"echo -x192.0.2.1", "echo -x192.0.2"},
		{"echo ::1", "echo ::ffff:192.0.2.1"},
		{"nc orchid.invalid 80", "nc orchid.invalid 080"},
	} {
		pair("hosts", read(v[0]), read(v[1]))
	}
}
