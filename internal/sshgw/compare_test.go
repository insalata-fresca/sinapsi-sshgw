package sshgw

import (
	"crypto/sha256"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/core"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
)

// Supply a trusted protocol 3 executable to repeat ordinary gateway tests
// in compare mode. Fault injection tests still use their own engines.
var compareCore = flag.String("compare-core", "", "absolute path of a trusted protocol 3 core")

func testGateway(t *testing.T, reg *registry.Registry, ssh Transport, opts config.Options, shadow bool, emit func(DecisionEvent)) (*Tools, error) {
	t.Helper()
	if *compareCore == "" {
		return NewTools(reg, ssh, opts, shadow, emit)
	}
	return NewToolsWithDecider(reg, ssh, opts, shadow, emit, suiteDecider(t))
}

func suiteDecider(t *testing.T) *core.Decider {
	t.Helper()
	if *compareCore == "" {
		return core.Builtin()
	}
	b, err := os.ReadFile(*compareCore)
	if err != nil {
		t.Fatal(err)
	}
	if !filepath.IsAbs(*compareCore) {
		t.Fatal("need an absolute core path")
	}
	t.Setenv("SSHGW_CORE", "compare")
	t.Setenv("SSHGW_CORE_PATH", *compareCore)
	t.Setenv("SSHGW_CORE_SHA256", fmt.Sprintf("%x", sha256.Sum256(b)))
	d, err := core.FromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	// A mismatch must fail even a negative test that expects a refusal.
	t.Cleanup(func() {
		d.Close()
		if h := d.Health(); h == nil || !h.Compare || h.Disagreements != 0 {
			t.Errorf("comparison failed: %+v", h)
		}
	})
	return d
}

func TestCompareCore(t *testing.T) {
	if *compareCore == "" {
		t.Skip("pass -compare-core with a trusted protocol 3 program")
	}
	d := testTools(t).decider
	if h := d.Health(); h == nil || !h.Compare || h.Agreements != 4 || h.Disagreements != 0 {
		t.Fatal(h)
	}
}
