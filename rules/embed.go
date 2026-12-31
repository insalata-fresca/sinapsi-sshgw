// Package rules loads an immutable snapshot of the operator's table.
package rules

import (
	"crypto/sha256"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/rulefile"
)

//go:embed table/00-policy.txt table/10-text.txt table/20-system.txt table/30-services.txt
var builtin embed.FS

type Snapshot struct {
	rulefile.Rules
	Sources []string
}

func (s Snapshot) ID() string { return fmt.Sprintf("%x", s.TableID) }

var Builtin = sync.OnceValues(func() (Snapshot, error) {
	return read([]string{"table/00-policy.txt", "table/10-text.txt", "table/20-system.txt", "table/30-services.txt"}, "embedded:", builtin.ReadFile)
})

func Load() (Snapshot, error) {
	value, ok := os.LookupEnv("SSHGW_RULES")
	if !ok {
		return Builtin()
	}
	return read(strings.Split(value, ":"), "", os.ReadFile)
}

// LoadDir reads the regular .txt files in a directory in filename order.
// It takes its inputs from the named directory independently of the environment.
func LoadDir(dir string) (Snapshot, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Snapshot{}, err
	}
	var files []string
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) != ".txt" {
			continue
		}
		if !entry.Type().IsRegular() {
			return Snapshot{}, fmt.Errorf("rule source %q must be a regular file", entry.Name())
		}
		files = append(files, filepath.Join(dir, entry.Name()))
	}
	return read(files, "", os.ReadFile)
}

func read(files []string, prefix string, load func(string) ([]byte, error)) (Snapshot, error) {
	var s Snapshot
	data := make(map[string][]byte)
	for _, name := range files {
		if name == "" {
			return s, fmt.Errorf("SSHGW_RULES: supply colon-separated file names")
		}
		if _, ok := data[name]; !ok {
			b, err := load(name)
			if err != nil {
				return s, fmt.Errorf("SSHGW_RULES: %w", err)
			}
			data[name] = b
		}
		s.Sources = append(s.Sources, fmt.Sprintf("%s%q sha256=%x", prefix, name, sha256.Sum256(data[name])))
	}
	var err error
	s.Rules, err = rulefile.ReadSources(files, func(name string) []byte { return data[name] })
	if err != nil {
		return s, fmt.Errorf("SSHGW_RULES: %w", err)
	}
	return s, nil
}
