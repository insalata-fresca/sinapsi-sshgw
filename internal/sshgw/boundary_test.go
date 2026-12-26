package sshgw

import (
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
			f, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range f.Imports {
				pkg, _ := strconv.Unquote(imp.Path.Value)
				if strings.HasSuffix(pkg, "/internal/gate") || strings.HasSuffix(pkg, "/internal/protocol") {
					t.Errorf("%s: retired decision package %s", name, pkg)
				}
			}
		}
	}
}
