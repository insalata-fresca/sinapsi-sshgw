package rulefile

import (
	"fmt"
	"slices"

	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// Check against the complete table. An alias has the same Row as its source.
func (p *parser) examples() {
	for _, r := range p.rows {
		q := c.Request{Op: c.Decide, Table: p.Table, Policy: p.Policy}
		if r.Effect != 0 || slices.ContainsFunc(r.Options, func(o c.Option) bool { return o.Effect != 0 }) {
			q.Server.Roots = []string{"/srv/demo"}
			q.Server.Units = []string{"demo.service"}
		}
		if p.v4 {
			q.Server.Disks = []string{"/dev/disk/by-id/example-disk-a"}
		}
		reached := func(s c.StageResult) bool {
			return slices.ContainsFunc(s.Chain, func(n *c.Node) bool { return n.Row == r.Row })
		}
		forbidden := false
		for _, e := range r.examples {
			if len(e.command) > 8192 {
				p.bad(e.at, "command exceeds 8192 bytes")
				continue
			}
			q.Command = e.command
			a, stages := c.Explain(q)
			detail := fmt.Sprintf("%s at stage %d word %d", c.CodeName(a.Code), a.Stage, a.Word)
			if e.pass {
				if a.Decision == c.Deny {
					p.bad(e.at, "pass refused: "+detail)
				} else if !slices.ContainsFunc(stages, reached) {
					p.bad(e.at, "pass did not reach this row")
				}
			} else {
				if a.Decision != c.Deny || a.Code == c.UnknownVerb || a.Code >= c.InvalidUTF8 && a.Code <= c.TooMuchText {
					p.bad(e.at, "invalid refuse: "+detail)
				}
				if a.Code == c.ForbiddenEffect && int(a.Stage) < len(stages) && reached(stages[a.Stage]) {
					forbidden = true
				}
			}
		}
		if r.Effect == 3 && !forbidden {
			p.bad(r.Row, "need a refuse with FORBIDDEN_EFFECT on this chain")
		}
	}
}
