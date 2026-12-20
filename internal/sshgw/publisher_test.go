package sshgw

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nkeys"
)

func TestPublisherConfigOffline(t *testing.T) {
	for _, name := range []string{
		"SSHGW_AUTHZ_NATS_SEED_PATH", "SSHGW_AUTHZ_NATS_NKEY", "SSHGW_AUTHZ_EVENT_SOURCE",
		"NATS_NKEY", "NATS_NKEY_SEED_PATH", "NATS_CLIENT_NAME", "NATS_URL", "NATS_TLS_DISABLE",
		"NATS_CONNECT_TIMEOUT_MS", "NATS_TLS_CA_FILE", "CLOUDEVENTS_TYPE_PREFIX",
	} {
		t.Setenv(name, "")
	}
	dir := t.TempDir()
	key, err := nkeys.CreateUser()
	if err != nil {
		t.Fatal(err)
	}
	defer key.Wipe()
	seed, err := key.Seed()
	if err != nil {
		t.Fatal(err)
	}
	defer clear(seed)
	keyPath := filepath.Join(dir, "fixture.seed")
	if err := os.WriteFile(keyPath, seed, 0600); err != nil {
		t.Fatal(err)
	}
	public, err := key.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	other, err := nkeys.CreateUser()
	if err != nil {
		t.Fatal(err)
	}
	defer other.Wipe()
	otherPublic, err := other.PublicKey()
	if err != nil {
		t.Fatal(err)
	}
	badFile := filepath.Join(dir, "invalid.txt")
	if err := os.WriteFile(badFile, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SSHGW_AUTHZ_NATS_SEED_PATH", keyPath)
	t.Setenv("SSHGW_AUTHZ_NATS_NKEY", public)
	for _, c := range []struct {
		name      string
		env       map[string]string
		wantError string
		disabled  bool
	}{
		{name: "valid defaults"},
		{name: "valid explicit", env: map[string]string{"NATS_URL": "tls://fixture.invalid:4222", "NATS_CONNECT_TIMEOUT_MS": " 120000 ", "SSHGW_AUTHZ_EVENT_SOURCE": "fixture://audit/", "CLOUDEVENTS_TYPE_PREFIX": "test."}},
		{name: "unconfigured seed", env: map[string]string{"SSHGW_AUTHZ_NATS_SEED_PATH": "", "NATS_URL": "invalid"}, disabled: true},
		{name: "unconfigured nkey", env: map[string]string{"SSHGW_AUTHZ_NATS_NKEY": " "}, disabled: true},
		{name: "invalid scoped public", env: map[string]string{"SSHGW_AUTHZ_NATS_NKEY": "fixture"}, wantError: "invalid SSHGW_AUTHZ_NATS_NKEY"},
		{name: "mismatched public", env: map[string]string{"SSHGW_AUTHZ_NATS_NKEY": otherPublic}, wantError: "does not match"},
		{name: "missing seed file", env: map[string]string{"SSHGW_AUTHZ_NATS_SEED_PATH": filepath.Join(dir, "absent")}, wantError: "cannot read SSHGW_AUTHZ_NATS_SEED_PATH"},
		{name: "invalid seed file", env: map[string]string{"SSHGW_AUTHZ_NATS_SEED_PATH": badFile}, wantError: "invalid SSHGW_AUTHZ_NATS_SEED_PATH"},
		{name: "URL credentials", env: map[string]string{"NATS_URL": "nats://reader@fixture.invalid"}, wantError: "invalid NATS_URL"},
		{name: "TLS conflict", env: map[string]string{"NATS_URL": "tls://fixture.invalid", "NATS_TLS_DISABLE": "true"}, wantError: "NATS_TLS_DISABLE conflicts"},
		{name: "timeout above bound", env: map[string]string{"NATS_CONNECT_TIMEOUT_MS": "120001"}, wantError: "invalid NATS_CONNECT_TIMEOUT_MS"},
		{name: "empty source", env: map[string]string{"SSHGW_AUTHZ_EVENT_SOURCE": " "}, wantError: "invalid SSHGW_AUTHZ_EVENT_SOURCE"},
		{name: "invalid CA", env: map[string]string{"NATS_TLS_CA_FILE": badFile}, wantError: "invalid NATS_TLS_CA_FILE"},
		{name: "plaintext ignores CA", env: map[string]string{"NATS_TLS_DISABLE": "true", "NATS_TLS_CA_FILE": badFile}},
	} {
		t.Run(c.name, func(t *testing.T) {
			for k, v := range c.env {
				t.Setenv(k, v)
			}
			p, err := PublisherFromEnvironment()
			if p != nil {
				defer p.key.Wipe()
			}
			if c.wantError != "" {
				if p != nil || err == nil || !strings.Contains(err.Error(), c.wantError) {
					t.Fatalf("publisher = %v, err = %v", p != nil, err)
				}
				return
			}
			if err != nil || (p == nil) != c.disabled {
				t.Fatalf("publisher = %v, err = %v", p != nil, err)
			}
			if p == nil {
				return
			}
			opts := nats.GetDefaultOptions()
			for _, opt := range p.options {
				if err := opt(&opts); err != nil {
					t.Fatal(err)
				}
			}
			nonce := []byte("offline fixture")
			if opts.Nkey != public || opts.SignatureCB == nil {
				t.Fatal("scoped signer missing")
			}
			sig, err := opts.SignatureCB(nonce)
			if err != nil || key.Verify(nonce, sig) != nil {
				t.Fatal("scoped signer failed")
			}
			if opts.Name != "sshgw-mcp-authz" || cap(p.queue) != queueCapacity || opts.Timeout != p.timeout {
				t.Fatal("publisher options differ")
			}
			if c.name == "valid explicit" && (p.source != "fixture://audit/" || p.prefix != "test." || p.timeout != 120*time.Second) {
				t.Fatal("explicit publisher options differ")
			}
		})
	}
}

type fakeEventConnection struct {
	commands        []string
	flushed, closed bool
	flush           func(context.Context) error
}

func (f *fakeEventConnection) Publish(_ string, payload []byte) error {
	var envelope struct{ Data struct{ Command string } }
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return err
	}
	f.commands = append(f.commands, envelope.Data.Command)
	return nil
}

func (f *fakeEventConnection) IsClosed() bool { return f.closed }
func (f *fakeEventConnection) Close()         { f.closed = true }
func (f *fakeEventConnection) FlushWithContext(ctx context.Context) error {
	f.flushed = true
	if f.flush != nil {
		return f.flush(ctx)
	}
	return nil
}

func TestPublisherQueueAndDrainOffline(t *testing.T) {
	p := &Publisher{queue: make(chan brokerEvent, 2)}
	p.Emit(DecisionEvent{Command: "first"})
	p.Emit(DecisionEvent{Command: "second"})
	p.Emit(DecisionEvent{Command: "over capacity"})
	p.StopAccepting()
	p.StopAccepting()
	p.Emit(DecisionEvent{Command: "closed"})
	f := &fakeEventConnection{}
	connects := 0
	p.run(t.Context(), func() (eventConnection, error) { connects++; return f, nil })
	if connects != 1 || !reflect.DeepEqual(f.commands, []string{"first", "second"}) || !f.flushed || !f.closed {
		t.Fatalf("drain returned %+v, %d connections", f, connects)
	}
}

func TestPublisherDrainCancellationOffline(t *testing.T) {
	p := &Publisher{queue: make(chan brokerEvent, 1)}
	p.Emit(DecisionEvent{Command: "fixture"})
	p.StopAccepting()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	flushing := make(chan struct{})
	f := &fakeEventConnection{flush: func(ctx context.Context) error {
		close(flushing)
		<-ctx.Done()
		return ctx.Err()
	}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.run(ctx, func() (eventConnection, error) { return f, nil })
	}()
	select {
	case <-flushing:
	case <-time.After(time.Second):
		t.Fatal("publisher did not flush")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("publisher did not stop after cancellation")
	}
	if !f.closed {
		t.Fatal("connection remained open")
	}
}

func TestPublisherConcurrentStopOffline(t *testing.T) {
	p := &Publisher{queue: make(chan brokerEvent, queueCapacity)}
	var producers sync.WaitGroup
	for range 8 {
		producers.Add(1)
		go func() {
			defer producers.Done()
			for range queueCapacity {
				p.Emit(DecisionEvent{})
			}
		}()
	}
	p.StopAccepting()
	producers.Wait()
	count := 0
	for range p.queue {
		count++
	}
	if count > queueCapacity {
		t.Fatalf("received %d items", count)
	}
}

func TestPublisherCancellationMarksQueuedUploads(t *testing.T) {
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(prev)
	p := &Publisher{queue: make(chan brokerEvent, 4)}
	p.enqueue(uploadEvent{target: "999", id: "first", success: true})
	p.enqueue(uploadEvent{target: "999", id: "failed"})
	p.Emit(DecisionEvent{})
	p.enqueue(uploadEvent{target: "999", id: "last", success: true})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	p.run(ctx, func() (eventConnection, error) { t.Fatal("connected after cancellation"); return nil, nil })
	p.DiscardPending() // A concurrent process shutdown must not double-report.
	const marker = "CANON_0006_EMIT_STATUS=NOT_EMITTED_BACKFILL_REQUIRED"
	got := logs.String()
	if len(p.queue) != 0 || strings.Count(got, marker) != 2 || !strings.Contains(got, marker+" target=999 id=first") || !strings.Contains(got, marker+" target=999 id=last") {
		t.Fatalf("unexpected shutdown audit: %q", got)
	}
}
