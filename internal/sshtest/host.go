package sshtest

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Main runs the tests of a package with a temporary directory without symlinks.
// On macOS os.TempDir names one through /var, a symlink that audit files and
// uploads refuse.
func Main(m *testing.M) {
	dir, err := filepath.EvalSymlinks(os.TempDir())
	if err == nil {
		err = os.Setenv("TMPDIR", dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "temporary directory:", err)
		os.Exit(1)
	}
	os.Exit(m.Run())
}

// NeedTarget is for tests in which this machine plays the Linux target and runs
// its commands. They need its tools and, with writes, a temporary directory that
// the embedded rules let a command write to. macOS has neither by default: put
// GNU coreutils first in PATH and set TMPDIR to a folder below /opt.
// Without them the test is skipped, but CI must not lose it unnoticed.
func NeedTarget(t *testing.T, writes bool) {
	t.Helper()
	missing := ""
	if exec.Command("sh", "-c", "realpath -e -- / && sha256sum </dev/null").Run() != nil {
		missing = "needs realpath -e and sha256sum, as on a Linux target"
	} else if writes && !slices.ContainsFunc([]string{"/opt/", "/srv/", "/tmp/", "/var/tmp/"}, func(root string) bool {
		return strings.HasPrefix(filepath.Clean(os.TempDir())+"/", root)
	}) {
		missing = "the rules allow no write below " + os.TempDir() + ", set TMPDIR"
	}
	if missing != "" && os.Getenv("CI") != "" {
		t.Fatal(missing)
	} else if missing != "" {
		t.Skip(missing)
	}
}
