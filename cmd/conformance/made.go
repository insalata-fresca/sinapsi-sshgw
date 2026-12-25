//go:build linux

package main

import (
	"fmt"
	"math/rand"
	"strings"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func (e *exam) generate() {
	for _, op := range e.ops {
		r := rand.New(rand.NewSource(e.seed + int64(op)))
		for i := range e.made {
			e.compare("made", made(r, op, i))
		}
	}
}

func made(r *rand.Rand, op p.Op, i int) []byte {
	id := fmt.Sprintf("item%08x", r.Uint32())
	name := folder + "/" + id
	list := repeat("other", 1+r.Intn(24))
	if i%2 == 1 {
		list[r.Intn(len(list))] = strings.ToUpper(id)
	}
	switch op {
	case 1:
		l := p.Lists{Deny: list}
		if i%2 == 1 {
			l.Deny[r.Intn(len(list))] = "**/" + id
		}
		if i%4 >= 2 {
			l.Allow = rootGlob()
		}
		return paths(folder+"/./"+name[len(folder)+1:], l)
	case 2:
		s := "echo '" + id + "'" + strings.Repeat("|cat", r.Intn(8))
		if i%2 == 1 {
			s += []string{" |", " '", " #", " *", " ;"}[r.Intn(5)]
		}
		return words(s)
	case 3:
		n := 1 + r.Intn(24)
		cl := make([]byte, n)
		if i%3 != 0 {
			cl[r.Intn(n)] = byte(1 + r.Intn(2))
			if i%3 == 2 {
				cl[r.Intn(n)] = byte(3 + r.Intn(3))
			}
		}
		return verdict(strings.Join(repeat(id, n), "|"), byte(r.Intn(2)), cl)
	case 4:
		verb := []string{"cat", "touch", id, "cat"}[i%4]
		q := p.CommandsQuestion{Command: verb + " " + name, Stages: [][]string{{verb, name}}}
		if i%4 == 3 {
			q.Deny = []string{name}
		}
		return commands(q)
	case 5:
		q := p.WritesQuestion{Command: "touch " + name, Policy: p.WritePolicy{Roots: []string{folder}, SiteWords: list}}
		if i%4 == 2 {
			q.Read = p.Allow
			q.Command = "cat " + name
		}
		return writes(q)
	case 6:
		return names(name, list)
	case 7:
		return uploads(p.UploadsQuestion{Path: name, Words: list, Allow: rootGlob()})
	default:
		parent := folder
		if i%4 == 3 {
			parent += "/blue"
		}
		return parents(p.ParentsQuestion{File: name, Parent: parent, Words: list, Roots: []string{folder}})
	}
}
