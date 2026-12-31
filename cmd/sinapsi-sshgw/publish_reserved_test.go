//go:build unix

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// The POSIX path that macOS and the BSDs use, and the one of this system.
var publishers = map[string]func(stage, dest string) error{"reserved": publishReserved, "native": publishProfile}

func newStage(t *testing.T, parent string) string {
	t.Helper()
	stage, err := os.MkdirTemp(parent, ".sshgw-init-")
	if err == nil {
		err = os.WriteFile(filepath.Join(stage, "config.env"), []byte("new"), 0600)
	}
	if err != nil {
		t.Fatal(err)
	}
	return stage
}

func TestPublishNewDirectory(t *testing.T) {
	for name, publish := range publishers {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			stage, dest := newStage(t, parent), filepath.Join(parent, "sshgw")
			if err := publish(stage, dest); err != nil {
				t.Fatal(err)
			}
			info, err := os.Lstat(dest)
			if err != nil || !info.IsDir() || info.Mode().Perm() != 0700 {
				t.Fatal(info, err)
			}
			file := filepath.Join(dest, "config.env")
			body, err := os.ReadFile(file)
			info, statErr := os.Lstat(file)
			if err != nil || statErr != nil || string(body) != "new" || info.Mode().Perm() != 0600 {
				t.Fatal(string(body), info, err, statErr)
			}
			if entries, err := os.ReadDir(parent); err != nil || len(entries) != 1 {
				t.Fatal("the stage was left behind", entries, err)
			}
		})
	}
}

func TestPublishRefusesExisting(t *testing.T) {
	for name, publish := range publishers {
		for kind, create := range map[string]func(parent, dest string) error{
			"file":              func(_, dest string) error { return os.WriteFile(dest, []byte("old"), 0600) },
			"empty directory":   func(_, dest string) error { return os.Mkdir(dest, 0755) },
			"dangling symlink":  func(_, dest string) error { return os.Symlink("missing", dest) },
			"directory symlink": func(parent, dest string) error { return os.Symlink(parent, dest) },
			"full directory": func(_, dest string) error {
				return errors.Join(os.Mkdir(dest, 0755), os.WriteFile(filepath.Join(dest, "config.env"), []byte("old"), 0600))
			},
		} {
			t.Run(name+"/"+kind, func(t *testing.T) {
				parent := t.TempDir()
				stage, dest := newStage(t, parent), filepath.Join(parent, "sshgw")
				if err := create(parent, dest); err != nil {
					t.Fatal(err)
				}
				before, err := os.Lstat(dest)
				if err != nil {
					t.Fatal(err)
				}
				if err := publish(stage, dest); !errors.Is(err, os.ErrExist) {
					t.Fatal(err)
				}
				after, err := os.Lstat(dest)
				if err != nil || !os.SameFile(before, after) || before.Mode() != after.Mode() {
					t.Fatal("the destination changed", after, err)
				}
				if kind == "file" || kind == "full directory" {
					if kind == "full directory" {
						dest = filepath.Join(dest, "config.env")
					}
					if body, err := os.ReadFile(dest); err != nil || string(body) != "old" {
						t.Fatal(string(body), err)
					}
				}
				if _, err := os.Lstat(filepath.Join(parent, "missing")); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("wrote through a dangling symlink")
				}
				if _, err := os.Stat(filepath.Join(stage, "config.env")); err != nil {
					t.Fatal("the stage was touched", err)
				}
			})
		}
	}
}

func TestPublishFailureRemovesClaim(t *testing.T) {
	parent := t.TempDir()
	dest := filepath.Join(parent, "sshgw")
	if err := publishReserved(filepath.Join(parent, "missing"), dest); err == nil {
		t.Fatal("published a missing stage")
	}
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("left the claimed directory", err)
	}
}
