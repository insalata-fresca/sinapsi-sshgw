package sshgw

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/hostkey"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

type target struct {
	entry    registry.ServerEntry
	policy   v.Policy
	server   v.Server
	revision string
}

func serverTarget(e registry.ServerEntry, r rules.Snapshot) target {
	p := r.Policy
	if cfg := e.ReadFilePolicy; cfg != nil {
		p.Allow = slices.Concat(p.Allow, cfg.Allow)
		p.Deny = slices.Concat(p.Deny, cfg.Deny)
	}
	s := v.Server{Only: true, Words: slices.Concat(e.SiteDeniedWords, e.WriteDenyTokens), Roots: e.WriteRoots, Units: e.WriteUnits, Uploads: e.UploadPaths}
	if len(e.Disks) > 0 {
		s.Disks = e.Disks
	}
	if e.Writable {
		for _, w := range e.WriteAllow {
			s.Writes = append(s.Writes, strings.Split(w, " "))
		}
	}
	for _, run := range e.WriteRuns {
		s.Runs = append(s.Runs, v.RunEntry{Words: strings.Split(run.Command, " "), Effect: run.Effect, Options: run.Options, Args: run.Args})
	}
	b, _ := json.Marshal([]any{r.ID(), e.Name, e.Host, e.Port, e.Username, e.HostKeyFingerprints, p, s})
	return target{e, p, s, fmt.Sprintf("%x", sha256.Sum256(b))}
}

func (s target) question(op byte, id [32]byte) v.Request {
	return v.Request{Op: op, Policy: s.policy, Server: s.server, TableID: id, Context: serverContext(s.entry.Name, s.revision)}
}

// Isolate bad fields with the same protocol encoder, only on an error.
func diagnose(q v.Request, cause error) error {
	var problems []error
	test := func(field string, p v.Policy, s v.Server, help string) {
		if _, err := core.Encode(v.Request{Op: v.File, Path: "/", Policy: p, Server: s}); err != nil {
			problems = append(problems, fmt.Errorf("%s: %w. %s", field, err, help))
		}
	}
	s := q.Server
	test("readFilePolicy.allow / readFilePolicy.deny", q.Policy, v.Server{}, "Use up to 1024 globs per list, 256 bytes each and 2048 in all including the table.")
	test("deniedWords + writeDenyTokens", v.Policy{}, v.Server{Words: s.Words}, "Use up to 256 nonempty words of at most 256 bytes.")
	test("writeUnits", v.Policy{}, v.Server{Units: s.Units}, "Use up to 256 nonempty names of at most 256 bytes.")
	test("writeRoots", v.Policy{}, v.Server{Roots: s.Roots}, "Use up to 256 clean absolute folders below /, each at most 256 bytes.")
	test("writeAllow", v.Policy{}, v.Server{Only: true, Writes: s.Writes}, "Use up to 256 paths of 1 to 4 words separated by single spaces.")
	test("writeRuns", v.Policy{}, v.Server{Runs: s.Runs}, "Use up to 64 entries with effect 1 or 2, 32 options and 32 argument patterns.")
	test("disks", v.Policy{}, v.Server{Disks: s.Disks}, "Use up to 256 exact whole-disk aliases under /dev/disk/by-id/, at most 256 bytes each.")
	test("uploadPaths", v.Policy{}, v.Server{Uploads: s.Uploads}, "Use up to 256 nonempty patterns of at most 256 bytes.")
	if len(problems) == 0 {
		return fmt.Errorf("readFilePolicy and server lists: %w. Check the core and combined frame size", cause)
	}
	return errors.Join(problems...)
}

const NoShadow = "SSHGW_AUTHZ_MODE=shadow was removed because it ran refused commands. Use enforce, check before upgrading and SSHGW_CORE=compare to compare cores"

func NewTools(reg *registry.Registry, ssh Transport, opts config.Options, shadow bool, emit func(DecisionEvent)) (*Tools, error) {
	return NewToolsWithDecider(reg, ssh, opts, shadow, emit, core.Builtin())
}
func NewToolsWithDecider(reg *registry.Registry, ssh Transport, opts config.Options, shadow bool, emit func(DecisionEvent), d *core.Decider) (*Tools, error) {
	if shadow {
		return nil, errors.New(NoShadow)
	}
	r, err := rules.Load()
	if err != nil {
		return nil, err
	}
	return start(reg, ssh, opts, emit, d, r, nil, nil)
}

// Start is shared by the offline check and the serving process.
func Start(reg *registry.Registry, ssh Transport, opts config.Options, d *core.Decider, r rules.Snapshot, publisher *Publisher, report io.Writer) (*Tools, error) {
	if report == nil {
		report = io.Discard
	}
	var emit func(DecisionEvent)
	if publisher != nil {
		emit = publisher.Emit
	}
	return start(reg, ssh, opts, emit, d, r, publisher, report)
}

func start(reg *registry.Registry, ssh Transport, opts config.Options, emit func(DecisionEvent), d *core.Decider, r rules.Snapshot, publisher *Publisher, report io.Writer) (*Tools, error) {
	if reg == nil || ssh == nil || d == nil {
		return nil, errors.New("registry, transport and core required")
	}
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	ctx := context.Background()
	if _, err := d.Ask(ctx, v.Request{Op: v.TableOp, TableID: r.TableID, Table: r.Table}); err != nil {
		return nil, fmt.Errorf("SSHGW_RULES: table: %w", err)
	}
	t := &Tools{targets: make(map[string]target), servers: []serverInfo{}, ssh: ssh, opts: opts, emit: emit, slots: make(chan struct{}, opts.MaxConcurrentCommands), decider: d, rules: r}
	var problems []error
	var prefixes map[string]bool
	if report != nil {
		prefixes = writePrefixes(r.Table)
	}
	for _, e := range reg.All() {
		before := len(problems)
		pins, err := hostkey.New(e.HostKeyFingerprints, opts.RequireHostKeyPin)
		if err != nil || opts.RequireHostKeyPin && !pins.HasPin() {
			problems = append(problems, fmt.Errorf("server %q hostKeyFingerprint: supply a verified SSH host key SHA-256 in hex or base64", e.Name))
		}
		s := serverTarget(e, r)
		q := s.question(v.File, r.TableID)
		q.Path = "/"
		if _, err := d.Ask(ctx, q); err != nil {
			problems = append(problems, fmt.Errorf("server %q: %w", e.Name, diagnose(q, err)))
		}
		for i, run := range s.server.Runs {
			if err := v.CheckRuns(r.Table, []v.RunEntry{run}); err != nil {
				problems = append(problems, fmt.Errorf("server %q writeRuns[%d]: %s. Use a complete write row with its options, effect and argument patterns", e.Name, i, strings.TrimPrefix(err.Error(), "runs[0]: ")))
			}
		}
		if report != nil {
			if len(problems) > before {
				problem := "invalid settings, cannot start"
				if !pins.HasPin() {
					problem += "; no host key pin"
				}
				fmt.Fprintf(report, "server %q: %s\n", e.Name, problem)
			} else {
				if err := s.summary(ctx, report, publisher != nil, pins.HasPin(), prefixes, d, r); err != nil {
					problems = append(problems, err)
				}
			}
		}
		for i, pattern := range s.server.Uploads {
			if !slices.ContainsFunc(s.server.Roots, func(root string) bool {
				return strings.HasPrefix(pattern, root+"/") && strings.HasPrefix(path.Clean(pattern), root+"/")
			}) {
				problems = append(problems, fmt.Errorf("server %q uploadPaths[%d] outside writeRoots: start the path with an allowed writeRoots folder followed by / or remove this entry", e.Name, i))
			}
		}
		t.targets[e.Name] = s
		t.servers = append(t.servers, serverInfo{e.Name, e.DisplayHost(), e.Port, e.DisplayUsername(), !e.Writable, "enforce"})
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	t.SetWritePublisher(publisher)
	return t, nil
}
