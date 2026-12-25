//go:build linux

package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
)

func TestDecisionProfile(t *testing.T) {
	if os.Getenv("CONFORMANCE_PROFILE") != "1" {
		t.Skip("run by TestDecisionCoverage")
	}
	t.Chdir("../..")
	e := exam{
		options: options{seed: 1, made: defaultMade},
		h:       p.Hello{MaxFrame: p.MaxFrame},
		ops:     []p.Op{p.OpCommands, p.OpWrites, p.OpNames, p.OpUploads, p.OpParents},
		emit: func(x question) {
			if x.source != "Go" {
				reference(x.q)
			}
		},
	}
	e.questions()
	e.legacy()
}

// Collect a separate profile so other tests cannot fill holes in the exam.
func TestDecisionCoverage(t *testing.T) {
	t.Chdir("../..")
	profile := filepath.Join(t.TempDir(), "gate.out")
	cmd := exec.Command("go", "test", "-run=^TestDecisionProfile$", "-coverpkg=./internal/gate", "-coverprofile="+profile, "./cmd/conformance")
	cmd.Env = append(os.Environ(), "CONFORMANCE_PROFILE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	data, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	exceptions := map[string]string{
		"authorizer.go:289": "the suffix after the last colon cannot contain a colon",
		"disclosure.go:26":  "Commands skips an empty directory",
		"lexer.go:72":       "split supplies details only for codes 2 and 8",
		"lexer.go:79":       "split supplies only valid expansion details",
		"lexer.go:94":       "split supplies only valid control details",
		"write.go:319":      "Writable already parsed the same text in write mode",
		"write.go:326":      "Writable already checked redirect placement",
		"write.go:351":      "Writable already checked each target and token",
	}
	lines := decisionLines(t)
	total, missed := 0, 0
	for _, row := range strings.Split(string(data), "\n") {
		_, block, ok := strings.Cut(row, "/internal/gate/")
		if !ok {
			continue
		}
		file, counts, _ := strings.Cut(block, ":")
		var line, col, end, last, n, hits int
		if _, err := fmt.Sscanf(counts, "%d.%d,%d.%d %d %d", &line, &col, &end, &last, &n, &hits); err != nil {
			t.Fatal(err)
		}
		key := fmt.Sprintf("%s:%d", file, line)
		if fn := lines[key]; fn != "" && n > 0 {
			total += n
			if hits == 0 {
				missed += n
				if n != 1 || exceptions[key] == "" {
					t.Errorf("%s %s has %d unreached statements", key, fn, n)
				}
				delete(exceptions, key)
			}
		}
	}
	if total == 0 || len(exceptions) != 0 {
		t.Fatalf("empty profile or stale exceptions: %v", exceptions)
	}
	t.Logf("%d of %d statements unreached", missed, total)
}

// Follow calls by name within gate, including both forms of CheckDirectory.
// Matching all methods with the same name errs on the side of extra checks.
func decisionLines(t *testing.T) map[string]string {
	files, err := filepath.Glob("internal/gate/*.go")
	if err != nil {
		t.Fatal(err)
	}
	fs := token.NewFileSet()
	funcs := map[string][]*ast.FuncDecl{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fs, file, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok {
				funcs[fn.Name.Name] = append(funcs[fn.Name.Name], fn)
			}
		}
	}
	lines := map[string]string{}
	queue := []string{"operationRefusal", "MutationPaths", "CheckDirectory", "commandPathCandidates", "nonCanonicalIPv4"}
	for _, name := range queue {
		if len(funcs[name]) == 0 {
			t.Fatalf("missing gate function %s", name)
		}
	}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		for _, fn := range funcs[name] {
			start, end := fs.Position(fn.Pos()), fs.Position(fn.End())
			for i := start.Line; i <= end.Line; i++ {
				lines[fmt.Sprintf("%s:%d", filepath.Base(start.Filename), i)] = name
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					switch f := call.Fun.(type) {
					case *ast.Ident:
						queue = append(queue, f.Name)
					case *ast.SelectorExpr:
						queue = append(queue, f.Sel.Name)
					}
				}
				return true
			})
		}
		delete(funcs, name)
	}
	return lines
}
