// Command mutate plants small bugs in the program, one at a time, and runs the
// tests on each. It lists the bugs that no test finds. The sources stay as they
// are: the changed file is given to the compiler with -overlay.
// Usage, inside the container: go run ./mutate [file ...]
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type mutant struct {
	file       string
	line       int
	start, end int
	text       string
	was        string
}

var otherOperators = map[token.Token][]string{
	token.EQL: {"!="}, token.NEQ: {"=="}, token.LSS: {"<=", ">"}, token.LEQ: {"<"}, token.GTR: {">=", "<"}, token.GEQ: {">"},
	token.LAND: {"||"}, token.LOR: {"&&"}, token.ADD: {"-"}, token.SUB: {"+"}, token.AND: {"|"}, token.OR: {"&"}, token.SHL: {">>"},
}

// constantRE matches the constants of the specification; each is exchanged with
// the next one of its family.
var constantRE = regexp.MustCompile(`^(code|class|status|node|option|mode|arg|kind)[A-Z][A-Za-z]*$`)

func main() {
	files := os.Args[1:]
	if len(files) == 0 {
		files = []string{"main.go", "core/core.go", "core/wire.go", "core/table.go", "core/reading.go", "core/classify.go"}
	}
	families := map[string][]string{}
	var mutants []mutant
	for pass := range 2 { // the first pass only collects the constants
		for _, file := range files {
			mutants = append(mutants, plant(file, families, pass == 0)...)
		}
	}
	jobs := make(chan mutant)
	var group sync.WaitGroup
	var mutex sync.Mutex
	count := map[string]int{}
	for range 8 {
		group.Go(func() {
			for m := range jobs {
				result := try(m)
				mutex.Lock()
				count[result]++
				if result == "survived" {
					fmt.Printf("survived %s:%d: %q -> %q\n", m.file, m.line, m.was, m.text)
				}
				mutex.Unlock()
			}
		})
	}
	for _, m := range mutants {
		jobs <- m
	}
	close(jobs)
	group.Wait()
	fmt.Println(len(mutants), "planted:", count)
}

func plant(file string, families map[string][]string, collect bool) (mutants []mutant) {
	source, err := os.ReadFile(file)
	if err != nil {
		panic(err)
	}
	set := token.NewFileSet()
	tree, err := parser.ParseFile(set, file, source, 0)
	if err != nil {
		panic(err)
	}
	add := func(from, to token.Pos, text string) {
		start, end := set.Position(from).Offset, set.Position(to).Offset
		was := string(source[start:end])
		mutants = append(mutants, mutant{file, set.Position(from).Line, start, end, text, was})
	}
	ast.Inspect(tree, func(n ast.Node) bool {
		if spec, ok := n.(*ast.ValueSpec); ok {
			for _, name := range spec.Names {
				if m := constantRE.FindStringSubmatch(name.Name); m != nil && collect {
					families[m[1]] = append(families[m[1]], name.Name)
				}
			}
		}
		if collect {
			return true
		}
		switch n := n.(type) {
		case *ast.ImportSpec:
			return false
		case *ast.BinaryExpr:
			for _, op := range otherOperators[n.Op] {
				add(n.OpPos, n.OpPos+token.Pos(len(n.Op.String())), op)
			}
		case *ast.UnaryExpr:
			if n.Op == token.NOT {
				add(n.OpPos, n.OpPos+1, "")
			}
		case *ast.BasicLit:
			if n.Kind == token.INT {
				v, _ := strconv.ParseInt(n.Value, 0, 64)
				add(n.Pos(), n.End(), fmt.Sprint(v+1))
				if v > 0 {
					add(n.Pos(), n.End(), fmt.Sprint(v-1))
				}
			}
		case *ast.IfStmt:
			add(n.Cond.Pos(), n.Cond.End(), "false && ("+string(source[set.Position(n.Cond.Pos()).Offset:set.Position(n.Cond.End()).Offset])+")")
		case *ast.CaseClause:
			for _, c := range n.List {
				if _, ok := c.(*ast.BinaryExpr); ok {
					add(c.Pos(), c.End(), "false && ("+string(source[set.Position(c.Pos()).Offset:set.Position(c.End()).Offset])+")")
				}
			}
		case *ast.AssignStmt:
			if n.Tok != token.DEFINE {
				add(n.Pos(), n.End(), "")
			}
		case *ast.ExprStmt:
			add(n.Pos(), n.End(), "")
		case *ast.IncDecStmt:
			add(n.Pos(), n.End(), "")
		case *ast.BranchStmt:
			add(n.Pos(), n.End(), "")
		case *ast.Ident:
			switch n.Name {
			case "true":
				add(n.Pos(), n.End(), "false")
			case "false":
				add(n.Pos(), n.End(), "true")
			}
			if m := constantRE.FindStringSubmatch(n.Name); m != nil {
				family := families[m[1]]
				for i, name := range family {
					if name == n.Name && len(family) > 1 {
						add(n.Pos(), n.End(), family[(i+1)%len(family)])
					}
				}
			}
		}
		return true
	})
	return mutants
}

func try(m mutant) string {
	dir, err := os.MkdirTemp("", "mutant")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	source, _ := os.ReadFile(m.file)
	changed := filepath.Join(dir, "changed.go")
	os.WriteFile(changed, []byte(string(source[:m.start])+m.text+string(source[m.end:])), 0o600)
	original, _ := filepath.Abs(m.file)
	overlay, _ := json.Marshal(map[string]map[string]string{"Replace": {original: changed}})
	os.WriteFile(filepath.Join(dir, "overlay.json"), overlay, 0o600)
	test := func(args ...string) (string, error) {
		limit, cancel := context.WithTimeout(context.Background(), 4*time.Minute)
		defer cancel()
		command := exec.CommandContext(limit, "go", append([]string{"test", "-vet=off", "-failfast", "-count=1", "-timeout=120s",
			"-exec=prlimit --as=1500000000", // an endless loop must not take the memory of the others
			"-overlay=" + filepath.Join(dir, "overlay.json")}, args...)...)
		command.Env = append(os.Environ(), "GOMAXPROCS=2")
		out, err := command.CombinedOutput()
		return string(out), err
	}
	for _, args := range [][]string{{"-run=Examples|Variants|Statuses|Limits|Tables|Malformed|Arguments|Names|Offsets", "./core"}, {"./..."}} {
		if out, err := test(args...); err != nil {
			if strings.Contains(out, "[build failed]") {
				return "not compiled"
			}
			return "found"
		}
	}
	return "survived"
}
