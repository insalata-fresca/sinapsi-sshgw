package sshgw

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

// DiffOptions names the snapshots and the invented or private corpus to compare.
type DiffOptions struct {
	OldRules, NewRules     string
	OldServers, NewServers string
	OldSite, NewSite       string
	Corpus, OldDecisions   string
	Details                string
}

type diffSide struct {
	rules rules.Snapshot
	names map[string]target
	hosts map[string][]target
}

func loadDiffSide(ruleDir, servers, site string) (diffSide, error) {
	side := diffSide{names: map[string]target{}, hosts: map[string][]target{}}
	if ruleDir != "" {
		var err error
		side.rules, err = rules.LoadDir(ruleDir)
		if err != nil {
			return side, errors.New("cannot load rule directory (expected ordered, valid .txt sources)")
		}
	}
	reg, err := registry.LoadOffline(servers, site)
	if err != nil {
		return side, errors.New("cannot load server registry and site policy")
	}
	for i, entry := range reg.All() {
		t := serverTarget(entry, side.rules)
		if ruleDir != "" {
			probe := t.question(v.File, side.rules.TableID)
			probe.Path = "/"
			if _, err := core.Encode(probe); err != nil {
				return side, fmt.Errorf("server entry %d has invalid core policy: %w", i+1, err)
			}
			if err := v.CheckRuns(side.rules.Table, t.server.Runs); err != nil {
				return side, fmt.Errorf("server entry %d has invalid writeRuns: %w", i+1, err)
			}
		}
		side.names[entry.Name] = t
		if entry.Host != "" {
			side.hosts[entry.Host] = append(side.hosts[entry.Host], t)
		}
	}
	return side, nil
}

func (s diffSide) lookup(host string) (target, bool, error) {
	t, ok := s.names[host]
	if ok {
		return t, true, nil
	}
	switch matches := s.hosts[host]; len(matches) {
	case 0:
		return target{}, false, nil
	case 1:
		return matches[0], true, nil
	default:
		return target{}, false, errors.New("ambiguous configured hostname; use a registry name")
	}
}

func (s diffSide) evaluate(t target, form diffForm, exercised map[string]bool) (diffAnswer, error) {
	op := map[string]byte{"decide": v.Decide, "file": v.File, "upload": v.Upload}[form.Op]
	q := t.question(op, s.rules.TableID)
	q.Command, q.Path, q.Directory = form.Command, form.Path, form.Directory
	if op == v.Decide {
		q.Table = s.rules.Table.RowsFor(q.Command)
	}
	if _, err := core.Encode(q); err != nil {
		return diffAnswer{}, err
	}
	// The built-in protocol handler calls Explain after validating the same
	// request. Keep the original rows here so the report can name the policy.
	answer, stages := v.Explain(q)
	result := diffAnswer{Decision: diffDecisions[answer.Decision], Code: v.CodeName(answer.Code), Class: diffClasses[answer.Class]}
	for _, stage := range stages {
		for _, node := range stage.Chain {
			exercised[strings.Join(node.Path, " ")] = true
		}
	}
	stage := int(answer.Stage)
	if answer.Stage == v.Absent && len(stages) == 1 {
		stage = 0
	}
	if stage < len(stages) && len(stages[stage].Chain) > 0 {
		chain := stages[stage].Chain
		result.Row = strings.Join(chain[len(chain)-1].Path, " ")
	}
	return result, nil
}

type diffDetail struct {
	diffForm
	QuestionSHA256 string      `json:"question_sha256"`
	Old            *diffAnswer `json:"old,omitempty"`
	New            *diffAnswer `json:"new,omitempty"`
	OldEngine      *diffEngine `json:"old_engine,omitempty"`
	Missing        string      `json:"missing,omitempty"`
	Irreproducible bool        `json:"irreproducible,omitempty"`
}

func (d diffDetail) comparable() bool {
	return d.Missing == "" && !d.Irreproducible
}

// Diff evaluates both snapshots without dialing hosts, obtaining credentials,
// starting external cores or using a ticket.
func Diff(options DiffOptions) (DiffReport, error) {
	if options.NewRules == "" || options.OldServers == "" || options.NewServers == "" ||
		options.OldSite == "" || options.NewSite == "" || options.Corpus == "" {
		return DiffReport{}, errors.New("--new-rules, --old-servers, --new-servers, --old-site, --new-site and --corpus are required")
	}
	if (options.OldRules == "") == (options.OldDecisions == "") {
		return DiffReport{}, errors.New("supply exactly one of --old-rules and --old-decisions")
	}
	forms, err := loadDiffCorpus(options.Corpus)
	if err != nil {
		return DiffReport{}, err
	}
	var replay map[[32]byte]diffReplay
	if options.OldDecisions != "" {
		replay, err = loadDiffReplay(options.OldDecisions)
		if err != nil {
			return DiffReport{}, err
		}
	}
	old, err := loadDiffSide(options.OldRules, options.OldServers, options.OldSite)
	if err != nil {
		return DiffReport{}, fmt.Errorf("old inputs: %w", err)
	}
	next, err := loadDiffSide(options.NewRules, options.NewServers, options.NewSite)
	if err != nil {
		return DiffReport{}, fmt.Errorf("new inputs: %w", err)
	}
	report := newDiffReport(replay != nil)
	exercised := map[string]bool{}
	var details []diffDetail
	for i, form := range forms {
		detail, err := compareDiffForm(old, next, form, replay, exercised)
		if err != nil {
			return DiffReport{}, fmt.Errorf("question form %d: %w", i+1, err)
		}
		report.add(detail)
		if options.Details != "" {
			details = append(details, detail)
		}
	}
	if replay == nil {
		report.Unexercised = unexercisedDiffRows(old.rules.Table, next.rules.Table, exercised)
	}
	if options.Details != "" {
		if err := writeDiffDetails(options.Details, details); err != nil {
			return DiffReport{}, err
		}
	}
	return report.finish(), nil
}

func compareDiffForm(old, next diffSide, form diffForm, replay map[[32]byte]diffReplay, exercised map[string]bool) (diffDetail, error) {
	id := form.digest()
	detail := diffDetail{diffForm: form, QuestionSHA256: hex.EncodeToString(id[:])}
	from, oldOK, err := old.lookup(form.Host)
	if err != nil {
		return detail, fmt.Errorf("old inputs: %w", err)
	}
	to, newOK, err := next.lookup(form.Host)
	if err != nil {
		return detail, fmt.Errorf("new inputs: %w", err)
	}
	switch {
	case !oldOK && !newOK:
		detail.Missing = "both"
	case !oldOK:
		detail.Missing = "old"
	case !newOK:
		detail.Missing = "new"
	}
	if replay != nil {
		entry := replay[id]
		detail.Irreproducible = entry.count != 1
		if entry.count == 1 {
			detail.Old = &entry.first.diffAnswer
			detail.OldEngine = &entry.first.Engine
		}
	} else if oldOK {
		a, err := old.evaluate(from, form, exercised)
		if err != nil {
			return detail, fmt.Errorf("old core request: %w", err)
		}
		detail.Old = &a
	}
	if newOK {
		a, err := next.evaluate(to, form, exercised)
		if err != nil {
			return detail, fmt.Errorf("new core request: %w", err)
		}
		detail.New = &a
	}
	return detail, nil
}

func unexercisedDiffRows(old, next v.Table, exercised map[string]bool) []string {
	rows := make(map[string]v.Node, len(old.Nodes))
	for _, row := range old.Nodes {
		row.Row = v.Location{}
		rows[strings.Join(row.Path, " ")] = row
	}
	changed := []string{}
	for _, row := range next.Nodes {
		key := strings.Join(row.Path, " ")
		row.Row = v.Location{}
		if previous, present := rows[key]; !exercised[key] && (!present || !reflect.DeepEqual(previous, row)) {
			changed = append(changed, key)
		}
		delete(rows, key)
	}
	for key := range maps.Keys(rows) {
		if !exercised[key] {
			changed = append(changed, key)
		}
	}
	slices.Sort(changed)
	return changed
}

func writeDiffDetails(path string, details []diffDetail) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return errors.New("cannot create a new details file")
	}
	committed := false
	defer func() {
		if !committed {
			_ = f.Close()
			_ = os.Remove(path)
		}
	}()
	if err := f.Chmod(0600); err != nil {
		return errors.New("cannot set details file mode to 0600")
	}
	buf := bufio.NewWriter(f)
	enc := json.NewEncoder(buf)
	for _, detail := range details {
		if err := enc.Encode(detail); err != nil {
			return errors.New("cannot write details file")
		}
	}
	if err := buf.Flush(); err != nil {
		return errors.New("cannot write details file")
	}
	if err := f.Close(); err != nil {
		return errors.New("cannot close details file")
	}
	committed = true
	return nil
}
