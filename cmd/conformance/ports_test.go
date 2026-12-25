//go:build linux && conformancefaults

package main

import (
	"path"
	"strings"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

// Twelve independent porting mistakes. Keep their first run separate
// from the regression run after adding any missing contrasts.
var portModes = []string{
	"pathbuf-7", "wordbuf-6", "signedcount-8", "signedword-4",
	"unitfold-5", "simplefold-6", "prefixroot-8", "prefixunit-5",
	"earlymask-6", "earlyclass-3", "firstroot-5", "firstword-7",
}

func portFault(kind string, q, b []byte) []byte {
	switch kind {
	case "pathbuf":
		a, _ := p.DecodeUploadsQuestion(q[1:])
		if len(a.Path) > 511 {
			a.Path = a.Path[:511]
			return reference(uploads(a))
		}
	case "wordbuf":
		s, v, _ := p.DecodeNamesQuestion(q[1:])
		for i, w := range v {
			if len(w) > 63 {
				v[i] = w[:63]
			}
		}
		return reference(names(s, v))
	case "signedcount":
		a, _ := p.DecodeParentsQuestion(q[1:])
		if int8(len(a.Roots)) < 0 {
			a.Roots = nil
			return reference(parents(a))
		}
	case "signedword":
		a, _ := p.DecodeCommandsQuestion(q[1:])
		for _, stage := range a.Stages {
			for i, w := range stage {
				if int8(len(w)) < 0 {
					stage[i] = ""
				}
			}
		}
		return reference(commands(a))
	case "unitfold", "prefixunit":
		a, _ := p.DecodeWritesQuestion(q[1:])
		name, ok := strings.CutPrefix(a.Command, "systemctl restart ")
		if ok {
			for i, u := range a.Policy.Units {
				if kind == "unitfold" && strings.EqualFold(name, u) || kind == "prefixunit" && strings.HasPrefix(name, u) {
					a.Policy.Units[i] = name
				}
			}
			return reference(writes(a))
		}
	case "simplefold":
		s, v, _ := p.DecodeNamesQuestion(q[1:])
		base := path.Base(s)
		for i, w := range v {
			if strings.EqualFold(w, base) {
				v[i] = base
			}
		}
		return reference(names(s, v))
	case "prefixroot":
		a, _ := p.DecodeParentsQuestion(q[1:])
		for i, r := range a.Roots {
			if strings.HasPrefix(a.Parent, r) {
				a.Roots[i] = a.Parent
			}
		}
		return reference(parents(a))
	case "earlymask":
		return p.NamesAnswer(b[1] & -b[1])
	case "earlyclass":
		n := int(q[1])<<8 | int(q[2])
		for i, c := range q[n+6:] {
			if c != 0 {
				clear(q[n+7+i:])
				return reference(q)
			}
		}
	case "firstroot":
		a, _ := p.DecodeWritesQuestion(q[1:])
		if len(a.Policy.Roots) > 1 {
			a.Policy.Roots = a.Policy.Roots[:1]
			return reference(writes(a))
		}
	case "firstword":
		a, _ := p.DecodeUploadsQuestion(q[1:])
		if len(a.Words) > 1 {
			a.Words = a.Words[:1]
			return reference(uploads(a))
		}
	}
	return b
}
