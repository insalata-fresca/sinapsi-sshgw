package sshgw

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Policy decisions cross the core protocol, including transport rechecks.
func TestGateBoundary(t *testing.T) {
	for _, dir := range []string{".", "../sshclient"} {
		files, err := filepath.Glob(filepath.Join(dir, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatal(dir, err)
		}
		for _, name := range files {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range f.Imports {
				pkg, _ := strconv.Unquote(imp.Path.Value)
				if !strings.HasSuffix(pkg, "/internal/gate") {
					continue
				}
				if imp.Name != nil {
					t.Errorf("%s: gate alias", name)
				}
				ast.Inspect(f, func(n ast.Node) bool {
					sel, ok := n.(*ast.SelectorExpr)
					if !ok {
						return true
					}
					id, ok := sel.X.(*ast.Ident)
					if !ok || id.Name != "gate" {
						return true
					}
					switch sel.Sel.Name {
					case "ValidateDirectory", "ValidateCommand", "ValidatePath", "ValidateConnectionName", "Sanitize", "ContentSummary":
					default:
						t.Errorf("%s: gate.%s outside core", name, sel.Sel.Name)
					}
					return true
				})
			}
		}
	}
}
