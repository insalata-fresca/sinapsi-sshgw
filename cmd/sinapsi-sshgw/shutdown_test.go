//go:build unix && go1.25

package main

import (
	"bytes"
	"context"
	"log"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshgw"
)

func TestFileShutdownDeadline(t *testing.T) {
	t.Setenv("SSHGW_AUTHZ_NATS_SEED_PATH", "")
	t.Setenv("SSHGW_AUTHZ_NATS_NKEY", "")
	t.Setenv("SSHGW_AUDIT_SINK", "file")
	t.Setenv("SSHGW_AUDIT_FILE", filepath.Join(t.TempDir(), "audit"))
	publisher, err := sshgw.PublisherFromEnvironment()
	if err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	defer log.SetOutput(log.Writer())
	log.SetOutput(&logs)
	// Leave done open to simulate a worker stuck in the final file sync.
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		start := time.Now()
		stopPublisher(publisher, cancel, make(chan struct{}))
		if elapsed := time.Since(start); elapsed != 12*time.Second || ctx.Err() == nil || !strings.Contains(logs.String(), "SSHGW_AUDIT_FILE: shutdown timed out") {
			t.Fatalf("waited %v, cancellation %v, logs %s", elapsed, ctx.Err(), logs.String())
		}
	})
}
