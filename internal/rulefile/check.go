package rulefile

import (
	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"strings"
)

func (p *parser) finish() {
	if p.block != nil {
		p.bad(p.block.at, "missing end")
	}
	for _, defs := range []map[string]*definition{p.lists, p.blocks} {
		for name, d := range defs {
			if !d.used {
				p.bad(d.at, "unused "+name)
			}
		}
	}
	for name, t := range p.tools {
		if !t.source {
			p.bad(t.at, name+" needs source")
		}
		if !t.trial {
			p.bad(t.at, name+" needs trial")
		}
		if t.rows == 0 {
			p.bad(t.at, name+" has no row")
		}
	}
	nodes := map[string]c.Node{}
	for _, r := range p.rows {
		pass, refuse := false, false
		for _, e := range r.examples {
			pass = pass || e.pass
			refuse = refuse || !e.pass
		}
		if !pass && r.Effect != 3 {
			p.bad(r.Row, "missing pass")
		}
		if !refuse {
			p.bad(r.Row, "missing refuse")
		}
		for _, path := range append([][]string{r.Path}, r.aliases...) {
			n := r.Node
			n.Path = path
			p.Table.Nodes = append(p.Table.Nodes, n)
			nodes[strings.Join(path, " ")] = n
		}
	}
	invalid := make(map[c.Location]bool)
	p.Table.Problems(func(i int, s string) {
		if i < 0 {
			p.bad(p.dirs[-i-1], s)
		} else {
			invalid[p.Table.Nodes[i].Row] = true
			p.bad(p.Table.Nodes[i].Row, s)
		}
	})
	for _, n := range p.Table.Nodes {
		sends := n.Flags&c.Sends != 0
		for i := 1; i < len(n.Path); i++ {
			a, ok := nodes[strings.Join(n.Path[:i], " ")]
			if !ok || a.Kind != c.Group {
				p.bad(n.Row, "unreachable "+strings.Join(n.Path, " "))
				break
			}
			sends = sends || a.Flags&c.Sends != 0
		}
		check := func(a c.Arg) {
			if !sends && (a.Kind == c.Host || a.Kind == c.URL) {
				p.bad(n.Row, "host or url needs sends on the chain")
			}
		}
		for _, a := range n.Slots {
			check(a)
		}
		for _, o := range n.Options {
			check(o.Arg)
		}
	}

	body := c.TableBody
	if p.v4 {
		body = c.TableBody4
	}
	if _, st := body(p.TableID, p.Table); st != c.OK {
		p.bad(p.at, "table exceeds a wire limit or is malformed")
	}
	if len(invalid) > 0 {
		good := p.Table.Nodes[:0]
		for _, n := range p.Table.Nodes {
			if !invalid[n.Row] {
				good = append(good, n)
			}
		}
		p.Table.Nodes = good
		rows := p.rows[:0]
		for _, r := range p.rows {
			if !invalid[r.Row] {
				rows = append(rows, r)
			}
		}
		p.rows = rows
	}
	if c.PolicyStatus(p.Policy) != c.OK {
		p.bad(p.at, "policy exceeds a wire limit")
	}
}
