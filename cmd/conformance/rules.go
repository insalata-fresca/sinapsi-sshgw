//go:build linux

package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/rulefile"
)

// realRules are the rules of this repository. Random questions use them beside invented ones.
type realRules struct {
	id       [32]byte
	table    table
	policy   policy
	commands []string // the examples of the rule files
}

func readRules(folder string) (*realRules, error) {
	files, err := filepath.Glob(filepath.Join(folder, "*.txt"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, errors.New("no *.txt in the folder, name it with -rules")
	}
	rules, err := rulefile.Read(files...)
	if err != nil {
		return nil, err
	}
	b, st := corev3.TableBody(rules.TableID, rules.Table)
	if st != stOK {
		return nil, errors.New("the table doesn't fit into one frame")
	}
	q, err := readQuestion(b)
	if err != nil {
		return nil, err
	}
	r := &realRules{id: rules.TableID, table: q.Table}
	for i, l := range rules.Policy.Lists() {
		r.policy[i] = *l
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			line = strings.TrimLeft(line, " ")
			for _, k := range []string{"pass ", "refuse "} {
				if c, ok := strings.CutPrefix(line, k); ok {
					r.commands = append(r.commands, c)
				}
			}
		}
	}
	return r, nil
}

// rowsFor keeps the rows whose verb is in the set (section 11.5).
func rowsFor(t table, verbs map[string]bool) table {
	n := table{VerbDirs: t.VerbDirs}
	for _, m := range t.Nodes {
		if verbs[m.Path[0]] {
			n.Nodes = append(n.Nodes, m)
		}
	}
	return n
}

// verbs are the first words of the stages, found without the rules of the lexer.
func verbs(command string) map[string]bool {
	l := map[string]bool{}
	first := true
	for _, w := range strings.Fields(strings.NewReplacer(";", " ; ", "&&", " ; ", "|", " ; ").Replace(command)) {
		if w == ";" {
			first = true
			continue
		}
		if first {
			w = strings.Trim(w, `'"`)
			l[w[strings.LastIndexByte(w, '/')+1:]] = true
		}
		first = false
	}
	return l
}
