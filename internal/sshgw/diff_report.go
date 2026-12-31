package sshgw

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

const diffLimit = "The result covers only the commands in the corpus. No change found is not proof that nothing changed."

var diffDecisions = [3]string{"refuse", "approval", "allow"}
var diffClasses = [...]string{"read", "write-reversible", "write-irreversible", "forbidden", "unknown", "secret"}

func decisionIndex(decision string) int { return slices.Index(diffDecisions[:], decision) }
func diffClassLabel(class string) bool  { return slices.Contains(diffClasses[:], class) }

func diffCodeLabel(code string) bool {
	return len(code) > 0 && len(code) <= 64 && !strings.ContainsFunc(code, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_'
	})
}

type diffAnswer struct {
	Decision string `json:"decision"`
	Code     string `json:"code"`
	Class    string `json:"class,omitempty"`
	Row      string `json:"row,omitempty"`
}

type diffCount struct {
	Weighted uint64 `json:"weighted"`
	Distinct uint64 `json:"distinct"`
}

func (c *diffCount) add(weight uint64) {
	c.Weighted += weight
	c.Distinct++
}

type diffServer struct {
	Host           string          `json:"host"`
	Questions      diffCount       `json:"questions"`
	Matrix         [3][3]diffCount `json:"matrix"`
	Changed        diffCount       `json:"changed_decision"`
	SameDecision   diffCount       `json:"changed_code_or_class"`
	Missing        string          `json:"missing,omitempty"`
	Irreproducible diffCount       `json:"irreproducible"`
}

type diffChangeKey struct {
	Host string     `json:"host"`
	Kind string     `json:"kind"`
	Old  diffAnswer `json:"old"`
	New  diffAnswer `json:"new"`
	Row  string     `json:"row,omitempty"`
}

type diffChange struct {
	diffChangeKey
	Count diffCount `json:"count"`
}

// DiffReport contains policy row names and outcomes. Per-question text is
// available only through DiffOptions.Details.
type DiffReport struct {
	DecisionOrder  [3]string    `json:"decision_order"`
	Questions      diffCount    `json:"questions"`
	Servers        []diffServer `json:"servers"`
	Changes        []diffChange `json:"changes"`
	Unexercised    []string     `json:"changed_not_exercised,omitempty"`
	IncludesEngine bool         `json:"includes_engine_differences"`
	CoverageLimit  string       `json:"coverage_limit"`
	serverIndex    map[string]*diffServer
	changeIndex    map[diffChangeKey]diffCount
}

func newDiffReport(replay bool) DiffReport {
	return DiffReport{
		DecisionOrder: diffDecisions, IncludesEngine: replay, CoverageLimit: diffLimit,
		serverIndex: map[string]*diffServer{}, changeIndex: map[diffChangeKey]diffCount{},
		Changes: []diffChange{},
	}
}

func (r *DiffReport) add(detail diffDetail) {
	s := r.serverIndex[detail.Host]
	if s == nil {
		s = &diffServer{Host: detail.Host, Missing: detail.Missing}
		r.serverIndex[detail.Host] = s
	}
	r.Questions.add(detail.Count)
	s.Questions.add(detail.Count)
	if detail.Irreproducible {
		s.Irreproducible.add(detail.Count)
	}
	if !detail.comparable() {
		return
	}

	old, next := *detail.Old, *detail.New
	from, to := decisionIndex(old.Decision), decisionIndex(next.Decision)
	s.Matrix[from][to].add(detail.Count)
	key := diffChangeKey{Host: detail.Host, Old: old, New: next, Row: next.Row}
	key.Old.Row, key.New.Row = "", ""
	switch {
	case from < to:
		s.Changed.add(detail.Count)
		key.Kind = "wider"
		if old.Row != "" {
			key.Row = old.Row
		}
	case from > to:
		s.Changed.add(detail.Count)
		key.Kind = "narrower"
	case old.Code != next.Code || old.Class != "" && old.Class != next.Class:
		s.SameDecision.add(detail.Count)
		key.Kind = "code/class"
	default:
		return
	}
	if key.Row == "" {
		key.Row = old.Row
	}
	count := r.changeIndex[key]
	count.add(detail.Count)
	r.changeIndex[key] = count
}

func (r DiffReport) finish() DiffReport {
	for _, s := range r.serverIndex {
		r.Servers = append(r.Servers, *s)
	}
	slices.SortFunc(r.Servers, func(a, b diffServer) int { return strings.Compare(a.Host, b.Host) })
	for key, count := range r.changeIndex {
		r.Changes = append(r.Changes, diffChange{key, count})
	}
	order := []string{"wider", "narrower", "code/class"}
	slices.SortFunc(r.Changes, func(a, b diffChange) int {
		rank := slices.Index(order, a.Kind) - slices.Index(order, b.Kind)
		if rank != 0 {
			return rank
		}
		// For narrowing, report smaller drops before larger drops.
		drop := func(c diffChange) int { return decisionIndex(c.Old.Decision) - decisionIndex(c.New.Decision) }
		if delta := drop(a) - drop(b); delta != 0 {
			return delta
		}
		return slices.Compare(
			[]string{a.Host, a.Row, a.Old.Decision, a.New.Decision, a.Old.Code, a.New.Code, a.Old.Class, a.New.Class},
			[]string{b.Host, b.Row, b.Old.Decision, b.New.Decision, b.Old.Code, b.New.Code, b.Old.Class, b.New.Class},
		)
	})
	r.serverIndex, r.changeIndex = nil, nil
	return r
}

func (r DiffReport) Widening() bool {
	return len(r.Changes) > 0 && r.Changes[0].Kind == "wider"
}

func (r DiffReport) Changed() bool { return len(r.Changes) > 0 }

func (r DiffReport) Write(w io.Writer, format string) error {
	if format == "json" {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(r)
	}
	var b bytes.Buffer
	if r.IncludesEngine {
		fmt.Fprintln(&b, "Old decisions supplied. This comparison includes engine differences.")
	}
	for _, s := range r.Servers {
		if s.Missing != "" {
			continue
		}
		fmt.Fprintf(&b, "server %-17s %s questions, %s changed\n", displayDiffHost(s.Host), diffNumber(s.Questions.Weighted), diffNumber(s.Changed.Weighted))
		fmt.Fprintf(&b, "  %-12s %8s %10s %7s\n", "old \\ new", "refuse", "approval", "allow")
		for i, row := range s.Matrix {
			fmt.Fprintf(&b, "  %-12s %8s %10s %7s", r.DecisionOrder[i],
				diffNumber(row[0].Weighted), diffNumber(row[1].Weighted), diffNumber(row[2].Weighted))
			if slices.ContainsFunc(row[i+1:], func(c diffCount) bool { return c.Weighted > 0 }) {
				fmt.Fprint(&b, "   <- wider")
			}
			if slices.ContainsFunc(row[:i], func(c diffCount) bool { return c.Weighted > 0 }) {
				fmt.Fprint(&b, "   <- narrower")
			}
			fmt.Fprintln(&b)
		}
		fmt.Fprintln(&b)
	}
	for _, c := range r.Changes {
		transition := c.Old.Decision + " -> " + c.New.Decision
		fmt.Fprintf(&b, "%-9s %-20s %s", c.Kind+":", transition, diffNumber(c.Count.Weighted))
		if c.Row != "" {
			row := strconv.Quote(c.Row)
			if c.Old.Decision == "refuse" || c.New.Decision == "refuse" {
				row = fmt.Sprintf("%-12s", row)
			}
			fmt.Fprintf(&b, "   row %s", row)
		}
		if c.Kind == "code/class" {
			fmt.Fprintf(&b, "   %s (%s) -> %s (%s)", c.Old.Code, c.Old.Class, c.New.Code, c.New.Class)
		} else {
			if c.Old.Decision == "refuse" {
				fmt.Fprintf(&b, "   was %s", c.Old.Code)
			}
			if c.New.Decision == "refuse" {
				fmt.Fprintf(&b, "   now %s", c.New.Code)
			}
		}
		if len(r.Servers) > 1 {
			fmt.Fprintf(&b, "   server %s", displayDiffHost(c.Host))
		}
		if c.Count.Weighted != c.Count.Distinct {
			fmt.Fprintf(&b, "   (%s distinct)", diffNumber(c.Count.Distinct))
		}
		fmt.Fprintln(&b)
	}
	if len(r.Changes) > 0 {
		fmt.Fprintln(&b)
	}
	for _, s := range r.Servers {
		if s.Missing != "" {
			fmt.Fprintf(&b, "server %s missing from %s inputs: %s weighted questions (%s distinct forms)\n",
				displayDiffHost(s.Host), s.Missing, diffNumber(s.Questions.Weighted), diffNumber(s.Questions.Distinct))
		} else {
			fmt.Fprintf(&b, "server %s: %s distinct forms, %s changed decision; code/class only: %s weighted (%s distinct)\n",
				displayDiffHost(s.Host), diffNumber(s.Questions.Distinct), diffNumber(s.Changed.Distinct),
				diffNumber(s.SameDecision.Weighted), diffNumber(s.SameDecision.Distinct))
		}
		if s.Irreproducible.Weighted > 0 {
			fmt.Fprintf(&b, "server %s irreproducible: %s weighted questions (%s distinct forms)\n",
				displayDiffHost(s.Host), diffNumber(s.Irreproducible.Weighted), diffNumber(s.Irreproducible.Distinct))
		}
	}
	for _, row := range r.Unexercised {
		fmt.Fprintf(&b, "changed, not exercised: row %q\n", row)
	}
	fmt.Fprintln(&b, r.CoverageLimit)
	_, err := io.Copy(w, &b)
	return err
}

func displayDiffHost(host string) string {
	if strings.ContainsFunc(host, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune(".-_:[]", r)
	}) {
		return strconv.QuoteToASCII(host)
	}
	return host
}

func diffNumber(n uint64) string {
	text := strconv.FormatUint(n, 10)
	var b strings.Builder
	for i, c := range text {
		if i > 0 && (len(text)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}
