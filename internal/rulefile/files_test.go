package rulefile

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	c "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// Each line of testdata/files.tsv names a file that nobody may read and an ordinary
// neighbour that stays readable. Both also stand below the root of a container.
func TestProtectedFilesAndTheirNeighbours(t *testing.T) {
	names, _ := filepath.Glob("../../rules/table/*.txt")
	rules, err := Read(names...)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("testdata/files.tsv")
	if err != nil {
		t.Fatal(err)
	}
	ask := func(q c.Request) bool {
		q.Policy = rules.Policy
		a, _ := c.Explain(q)
		return a.Decision == c.Allow
	}
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		refused, allowed, _ := strings.Cut(line, "\t")
		for _, root := range []string{"", "/rpool/data/subvol-900-disk-0"} {
			for file, want := range map[string]bool{root + refused: false, root + strings.ToUpper(refused): false, root + allowed: true} {
				if ask(c.Request{Op: c.File, Path: file}) != want {
					t.Errorf("file %s: %v", file, !want)
				}
				for _, name := range spellings(file) {
					if ask(c.Request{Op: c.Decide, Table: rules.Table, Command: "cat " + name}) != want {
						t.Errorf("cat %s: %v", name, !want)
					}
				}
				dir, base := filepath.Split(file)
				if dir = strings.TrimSuffix(dir, "/"); dir != "" && ask(c.Request{Op: c.Decide, Table: rules.Table, Directory: dir, Command: "cat " + spellings(base)[0]}) != want {
					t.Errorf("cat %s in %s: %v", base, dir, !want)
				}
			}
		}
	}
}

// spellings gives the name in quotes, and as it is when it has no sign that means something to a shell.
func spellings(name string) []string {
	quoted := []string{"'" + name + "'"}
	if strings.ContainsAny(name, " #~=") {
		return quoted
	}
	return append(quoted, name)
}

// An owner who lists allowed places lifts the default list, but not the protected one.
func TestCredentialEndingsStayClosedInAllowedPlaces(t *testing.T) {
	names, _ := filepath.Glob("../../rules/table/*.txt")
	rules, err := Read(names...)
	if err != nil {
		t.Fatal(err)
	}
	policy := rules.Policy
	policy.Allow = []string{"/srv/demo/**"}
	for file, want := range map[string]bool{
		"user.nk": false, "user.nk~": false, "user.nk.bak": false, "user.creds": false, "user.creds~": false, "user.creds.bak": false,
		"user.cred": false, "user.cred~": false, "user.cred.bak": false, "user.seed": false, "user.seed~": false, "user.seed.bak1": false,
		"site.jwk": false, "site.jwk~": false, "site.jwk.bak": false, "site.pem": false, "site.p8.old": false, "site.p8-old": false,
		"site.p12~": false, "site.p12-old": false, "x.age-old": false,
		"site.jwks": true, "users.seed.ts": true, "demo.seed.sql": true, "x.credit": true, "app.db": true, "schema.rdbms.sql": true, "x.p80": true,
	} {
		a, _ := c.Explain(c.Request{Op: c.File, Path: "/srv/demo/" + file, Policy: policy})
		if (a.Decision == c.Allow) != want {
			t.Errorf("%s: %v", file, !want)
		}
	}
}

// A copy of a protected file is refused like the file. A pattern that ends with the end of a name needs its copies in the
// list, or it is a folder, or a place where nobody makes a copy. Of the names that end in _history only those with a dot at
// the start need them: release_history.md is an ordinary file.
func TestCopiesOfProtectedFiles(t *testing.T) {
	names, _ := filepath.Glob("../../rules/table/*.txt")
	rules, err := Read(names...)
	if err != nil {
		t.Fatal(err)
	}
	folders := map[string]bool{"**/var/log/mysql": true}
	for _, list := range [][]string{rules.Policy.Protected, rules.Policy.GlobalDeny} {
		for _, glob := range list {
			if strings.HasSuffix(glob, "*") || folders[glob] || slices.Contains(list, glob+"/**") || strings.HasPrefix(glob, "/proc/") ||
				glob == "**/trace_pipe" || glob == "**/trace_pipe_raw" || glob == "**_history" || glob == "**/proc/bootconfig" || glob == "**/chosen/bootargs" {
				continue
			}
			name := strings.NewReplacer("**/", "/srv/demo/", "**", "/srv/demo/x", "*", "x", "?", "x").Replace(glob)
			for _, end := range []string{"", "~", ".bak", ".old", "-old", ".1", "_bak", ".save", ".orig", ".dpkg-old", ".2026-12-25", ".gz"} {
				if a, _ := c.Explain(c.Request{Op: c.File, Path: name + end, Policy: rules.Policy}); a.Decision == c.Allow {
					t.Errorf("%s from %s: allowed", name+end, glob)
				}
			}
		}
	}
}

func TestCopiesWriteFiveEntries(t *testing.T) {
	r, err := Read(sourceFile(t, "policy globalDeny copies **/x \"/srv/y\"\npolicy walk copies\npolicy globalDeny \"copies\"\n"))
	want := []string{"**/x", "**/x~*", "**/x.*", "**/x-*", "**/x_*", "/srv/y", "/srv/y~*", "/srv/y.*", "/srv/y-*", "/srv/y_*", "copies"}
	if err != nil || !slices.Equal(r.Policy.GlobalDeny, want) || !slices.Equal(r.Policy.Walk, []string{"copies"}) {
		t.Fatal(r.Policy.GlobalDeny, r.Policy.Walk, err)
	}
}
