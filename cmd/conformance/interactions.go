//go:build linux

package main

import (
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/gate"
	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

// Crossing policies exposes shortcuts that a single positive or negative
// example cannot distinguish. Derive test names from the embedded tables.
func (e *exam) interactions() {
	ask := func(q []byte) { e.compare("interactions", q) }
	root := []string{folder}
	for _, read := range []byte{p.Deny, p.Approval, p.Allow} {
		for _, prefix := range [][]string{nil, {}, {"touch"}, {"touch " + file}, {"touch note"}, {"touchx"}} {
			for _, tokens := range [][]string{nil, {}, {"note"}, {"17"}} {
				for _, s := range []string{"touch " + file, "echo ١٧", "echo 017", "echo note"} {
					ask(writes(p.WritesQuestion{Command: s, Read: read, Policy: p.WritePolicy{Roots: root, Prefixes: prefix, Tokens: tokens}}))
				}
			}
		}
	}
	for _, s := range []string{
		"cp " + file + " " + folder + "/blue", "mv " + file + " " + file, "mkdir " + file,
		"touch " + file + " " + file, "echo blue > " + file, "echo blue | tee " + file,
		"mkdir " + file + " && touch " + file + "/blue", "touch " + file + " > " + folder + "/blue",
	} {
		ask(writes(p.WritesQuestion{Command: s, Policy: p.WritePolicy{Roots: root}}))
	}
	// Exercise independent and combined name bits and numeric boundaries.
	for _, s := range []string{"17", "017", "170", "x17", "x017", "x-17", "x:017", "x=017", "１７", "OrChId", "note"} {
		for _, v := range [][]string{nil, {"17"}, {"017"}, {"orchid"}, {"NOTE"}, {""}} {
			name := folder + "/" + s
			ask(names(name, v))
			ask(uploads(p.UploadsQuestion{Path: name, Words: v}))
			ask(parents(p.ParentsQuestion{File: name, Parent: folder, Roots: root, Words: v}))
		}
	}
	r := rules.Default
	for _, s := range []string{r.SecretParts[0].Name, r.StoreFolders[0].Name + "/blue", "/etc/config/" + r.CredentialPackages[0].Name} {
		for _, prefix := range []string{"", folder + "/", folder + "/" + r.SecretParts[0].Name + "/"} {
			ask(names(prefix+s, []string{"blue", r.CredentialPackages[0].Name, r.SecretParts[0].Name}))
		}
	}
	for _, dir := range []string{"", folder, folder + "/" + r.SecretParts[0].Name} {
		for _, s := range []string{"", "cat note", "cat ./note", "cat " + file, "echo blue | cat note", "echo blue |", "cat note '", "cat note > " + file} {
			for _, deny := range [][]string{nil, {file}, {"**/note"}} {
				ask(commands(p.CommandsQuestion{Command: s, Directory: dir, Deny: deny, Stages: gate.Words(s).Stages}))
				ask(writes(p.WritesQuestion{Command: s, Directory: dir, Deny: deny, Policy: p.WritePolicy{Roots: root}}))
			}
		}
	}
	for _, s := range []string{file, folder + "/./note", folder + "//note", folder + "/blue/../note", file + "/", folder, folder + "/blue/note"} {
		for _, parent := range []string{"", folder, folder + "/", folder + "/blue", strings.ToUpper(folder)} {
			ask(parents(p.ParentsQuestion{File: s, Parent: parent, Roots: root}))
		}
	}
	for a := byte(0); a <= 5; a++ {
		for b := byte(0); b <= 5; b++ {
			for c := byte(0); c <= 5; c++ {
				ask(verdict("a|b|c", 0, []byte{a, b, c}))
			}
		}
	}
	for _, n := range []int{1, 2, 3, 4, 7, 8, 9, 15, 16, 17, 31, 32, 33, 63, 64} {
		s := pipeline(n, 1)
		for i := 0; i < n; i++ {
			cl := make([]byte, n)
			cl[i] = byte(1 + i%5)
			ask(verdict(s, 1, cl))
		}
	}
}
