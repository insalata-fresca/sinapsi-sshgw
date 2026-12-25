//go:build linux

package main

import (
	"strings"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func (e *exam) boundaries() {
	for _, delta := range []int{-1, 0, 1} {
		ask := func(q []byte) {
			if delta > 0 {
				e.check("limits", "spec", q, []byte{3})
			} else {
				e.compare("limits", q)
			}
		}
		sized := func(n int) string { return "/" + strings.Repeat("a", n+delta-1) }
		path, cmd := sized(p.MaxPath), sized(p.MaxCommand)
		ask(paths(sized(p.MaxStage1Path), p.Lists{}))
		ask(words(cmd))
		ask(verdict(cmd, 0, []byte{0}))
		ask(commands(p.CommandsQuestion{Command: cmd}))
		ask(commands(p.CommandsQuestion{Stages: [][]string{{cmd}}}))
		ask(commands(p.CommandsQuestion{Directory: path}))
		ask(writes(p.WritesQuestion{Command: cmd}))
		ask(writes(p.WritesQuestion{Directory: path}))
		ask(names(path, nil))
		ask(uploads(p.UploadsQuestion{Path: path}))
		ask(parents(p.ParentsQuestion{File: path}))
		ask(parents(p.ParentsQuestion{Parent: path}))
		// Additional application limits inside the wire domain.
		e.compare("limits", uploads(p.UploadsQuestion{Path: sized(4096)}))
		e.compare("limits", writes(p.WritesQuestion{Command: "echo " + strings.Repeat("x", 8192+delta-5), Read: p.Allow}))
		e.compare("limits", writes(p.WritesQuestion{Command: "echo", Directory: sized(4096), Read: p.Allow}))
		n := p.MaxStages + delta
		ask(verdict("a", 0, make([]byte, n)))
		stages := make([][]string, n)
		for i := range stages {
			stages[i] = []string{"echo"}
		}
		ask(commands(p.CommandsQuestion{Stages: stages}))
		m := p.MaxWords + delta
		ask(commands(p.CommandsQuestion{Stages: [][]string{repeat("echo", m)}}))
		ask(commands(p.CommandsQuestion{Stages: [][]string{repeat("echo", 256), repeat("echo", m-256)}}))
		for _, s := range []string{pipeline(n, 1), pipeline(1, m), pipeline(1, 256) + "|" + pipeline(1, m-256)} {
			ask(words(s))
			ask(verdict(s, 0, make([]byte, strings.Count(s, "|")+1)))
			ask(commands(p.CommandsQuestion{Command: s}))
			ask(writes(p.WritesQuestion{Command: s}))
		}
		for _, f := range fields() {
			if !e.selected(f.op) {
				continue
			}
			limit := p.MaxText
			if f.op == p.OpPaths {
				limit = p.MaxStage1Glob
			}
			ask(f.encode([]string{sized(limit)}))
			ask(f.encode(repeat("/other", f.limit+delta)))
		}
		ask(paths(file, p.Lists{GlobalAllowOverride: repeat("a", 256+delta)}))
		ask(paths(file, p.Lists{Protected: repeat("a", 100), Allow: repeat("b", 100), Deny: repeat("c", 56+delta)}))
		for _, op := range e.ops {
			size := p.FrameLimit(op) + delta
			if size > int(e.h.MaxFrame) {
				continue
			}
			if op == 2 || op == 3 {
				e.check("limits", "spec", append([]byte{byte(op)}, make([]byte, size-1)...), []byte{1 + byte(max(delta, 0))*2})
				continue
			}
			for _, f := range fields() {
				if f.op != op {
					continue
				}
				width := p.MaxText
				if op == 1 {
					width = p.MaxStage1Glob
				}
				left := size - len(f.encode(nil))
				var v []string
				for left > 0 {
					k := min(width+2, left)
					if left-k == 1 {
						k--
					}
					v = append(v, strings.Repeat("z", k-2))
					left -= k
				}
				ask(f.encode(v))
				break
			}
		}
	}
}
