package sshgw

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

// AuditSummary describes the configuration without opening the sink.
func (p *Publisher) AuditSummary() string {
	switch {
	case p == nil:
		return "audit: none"
	case p.local != nil:
		return "audit: file (" + p.local.path + ")"
	default:
		return "audit: nats (jetstream)"
	}
}

const patternNotice = "not checked, it is a pattern"

// writePrefixes is only for diagnostics. An effect can come from the row,
// one of its options or a group on its path.
func writePrefixes(table v.Table) map[string]bool {
	nodes := make(map[string]v.Node, len(table.Nodes))
	for _, row := range table.Nodes {
		nodes[strings.Join(row.Path, " ")] = row
	}
	prefixes := make(map[string]bool)
rows:
	for _, row := range table.Nodes {
		if row.Kind != v.Leaf && row.Flags&v.Bare == 0 {
			continue
		}
		writes := false
		for i := range row.Path {
			node, ok := nodes[strings.Join(row.Path[:i+1], " ")]
			if !ok || i+1 < len(row.Path) && node.Kind != v.Group || node.Effect == v.Forbidden {
				continue rows
			}
			writes = writes || node.Effect != v.Read || slices.ContainsFunc(node.Options, func(o v.Option) bool {
				return o.Effect == v.Reversible || o.Effect == v.Irreversible
			})
		}
		if writes {
			for j := range row.Path {
				prefixes[strings.Join(row.Path[:j+1], " ")] = true
			}
		}
	}
	return prefixes
}

func (s target) summary(ctx context.Context, w io.Writer, hasPublisher, pinned bool, prefixes map[string]bool, d *core.Decider, r rules.Snapshot) error {
	var parts []string
	var problems []error
	if s.entry.Writable || s.entry.WriteDenyTokens != nil {
		parts = append(parts, "more files can be read here than with v0.3.1, see docs/upgrading.md")
	}
	if len(s.server.Disks) > 0 {
		parts = append(parts, fmt.Sprintf("disks=%d (device identity checked at write time)", len(s.server.Disks)))
	}
	if len(s.server.Writes) > 0 {
		parts = append(parts, fmt.Sprintf("writeAllow=%q needs approval (unavailable) except matching writeRuns", s.entry.WriteAllow))
	} else if len(s.server.Uploads) == 0 && len(s.server.Runs) == 0 {
		parts = append(parts, "reads only")
	}
	for i, prefix := range s.entry.WriteAllow {
		if !prefixes[prefix] {
			parts = append(parts, fmt.Sprintf("problem in writeAllow[%d]: no command of the table that writes begins with %q. Only the words of the row count, not its arguments.", i, prefix))
		}
	}
	if !pinned {
		parts = append(parts, "no host key pin")
	}
	// No tickets, SSH, publications or audit records during the check.
	probe := func(q v.Request, field string) (v.Response, string, error) {
		q.Now = uint64(time.Now().Unix())
		a, err := d.Ask(ctx, q)
		if err != nil {
			problems = append(problems, fmt.Errorf("server %q %s: %w", s.entry.Name, field, err))
			return a, "core error, cannot start", err
		}
		switch {
		case a.Decision == v.Allow && a.Code == v.RunsUnasked:
			return a, fmt.Sprintf("runs without asking (entry %d)", a.Detail), nil
		case a.Decision == v.Approval && q.Op == v.Upload:
			return a, uploadReason, nil
		case a.Decision == v.Approval:
			return a, approvalReason, nil
		case a.Decision == v.Allow:
			return a, "The core classified this as a read.", nil
		default:
			return a, reasons[a.Code], nil
		}
	}

	for i, run := range s.server.Runs {
		field := fmt.Sprintf("writeRuns[%d]", i)
		entry, _ := json.Marshal(s.entry.WriteRuns[i])
		verdict := patternNotice
		if !slices.ContainsFunc(run.Args, func(arg string) bool { return strings.ContainsAny(arg, "*?") }) {
			q := s.question(v.Decide, r.TableID)
			for j, sample := range sampleCommands(run, r.Table) {
				q.Command = sample
				q.Table = r.Table.RowsFor(sample)
				a, reason, err := probe(q, field)
				if err != nil {
					verdict = reason
					break
				}
				if a.Decision == v.Allow && a.Code == v.RunsUnasked {
					verdict = fmt.Sprintf("sample %q %s", sample, reason)
					break
				}
				if a.Stage == 0 && (a.Code == v.WriteNotListed || a.Code == v.ServerWord && int(a.Word) < len(run.Words)) {
					verdict = "can't run. " + reason
					break
				}
				if j == 0 {
					verdict = fmt.Sprintf("not confirmed. Sample %q: %s Another order or spelling may run without asking.", sample, reason)
				}
			}
		}
		parts = append(parts, fmt.Sprintf("%s %s: %s", field, entry, verdict))
	}
	if len(s.server.Runs) == 0 && len(s.server.Uploads) == 0 && (s.entry.Writable || len(s.entry.WriteAllow) > 0) {
		if len(s.server.Writes) == 0 {
			parts = append(parts, "no command can write (set writable and list command prefixes in writeAllow)")
		} else {
			parts = append(parts, "no command can write without a ticket (add writeRuns)")
		}
	}
	if len(s.server.Runs) > 0 && !hasPublisher {
		parts = append(parts, "command writes require an audit publisher (missing)")
	}
	for i, path := range s.server.Uploads {
		field := fmt.Sprintf("uploadPaths[%d]", i)
		verdict := patternNotice
		if !strings.ContainsAny(path, "*?") {
			q := s.question(v.Upload, r.TableID)
			q.Path = path
			_, verdict, _ = probe(q, field)
		}
		parts = append(parts, fmt.Sprintf("%s %q: %s", field, path, verdict))
	}
	if len(s.server.Uploads) > 0 {
		parts = append(parts, "uploads also require an enabled listener, host key pin and uploadEventTarget")
	}
	fmt.Fprintf(w, "server %q: %s\n", s.entry.Name, strings.Join(parts, "; "))
	return errors.Join(problems...)
}
