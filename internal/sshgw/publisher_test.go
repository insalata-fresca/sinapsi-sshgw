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
		"SSHGW_SUBJECT_PREFIX", "SSHGW_UPLOAD_EMIT_LOG_MARKER",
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
		{name: "explicit nats", env: map[string]string{"SSHGW_AUDIT_SINK": "nats"}},
		{name: "nats requires key", env: map[string]string{"SSHGW_AUDIT_SINK": "nats", "SSHGW_AUTHZ_NATS_NKEY": ""}, wantError: "SSHGW_AUDIT_SINK"},
		{name: "nats requires seed", env: map[string]string{"SSHGW_AUDIT_SINK": "nats", "SSHGW_AUTHZ_NATS_SEED_PATH": ""}, wantError: "SSHGW_AUDIT_SINK"},
		{name: "file with credentials", env: map[string]string{"SSHGW_AUDIT_FILE": badFile}, wantError: "conflicts"},
		{name: "explicit file with credentials", env: map[string]string{"SSHGW_AUDIT_SINK": "file", "SSHGW_AUDIT_FILE": badFile}, wantError: "conflicts"},
		{name: "file with seed", env: map[string]string{"SSHGW_AUDIT_FILE": badFile, "SSHGW_AUTHZ_NATS_NKEY": ""}, wantError: "conflicts"},
		{name: "file with key", env: map[string]string{"SSHGW_AUDIT_FILE": badFile, "SSHGW_AUTHZ_NATS_SEED_PATH": ""}, wantError: "conflicts"},
		{name: "custom audit routing", env: map[string]string{"SSHGW_SUBJECT_PREFIX": "fixture.zone", "SSHGW_UPLOAD_EMIT_LOG_MARKER": "FIXTURE_EMIT_STATUS"}},
		{name: "invalid subject wildcard", env: map[string]string{"SSHGW_SUBJECT_PREFIX": "fixture.*"}, wantError: "invalid SSHGW_SUBJECT_PREFIX"},
		{name: "invalid subject token", env: map[string]string{"SSHGW_SUBJECT_PREFIX": "fixture..zone"}, wantError: "invalid SSHGW_SUBJECT_PREFIX"},
		{name: "invalid log marker", env: map[string]string{"SSHGW_UPLOAD_EMIT_LOG_MARKER": "marker\nforged"}, wantError: "invalid SSHGW_UPLOAD_EMIT_LOG_MARKER"},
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
			if c.name == "custom audit routing" {
				checkCustomAuditRouting(t, p)
			}
		})
	}
}

func checkCustomAuditRouting(t *testing.T, p *Publisher) {
	t.Helper()
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)

	p.auditEnabled = true
	p.Emit(DecisionEvent{Verdict: "requiresApproval"})
	p.enqueue(uploadEvent{target: "fixture", id: "stored", success: true})
	p.enqueue(uploadEvent{target: "fixture", id: "denied"})
	intent := writeIntent{writeEvent: writeEvent{target: "fixture", data: object{"phase": "intent"}}, ready: make(chan bool, 1)}
	p.enqueue(intent)
	completion := writeCompletion{writeEvent: writeEvent{target: "fixture", data: object{"phase": "completion"}}, ready: make(chan bool, 1)}
	p.enqueue(completion)
	p.StopAccepting()
	p.enqueue(uploadEvent{target: "fixture", id: "dropped", success: true})
	conn := &auditConnection{}
	p.run(t.Context(), func(context.Context) (eventConnection, error) { return conn, nil })

	want := []string{
		"fixture.zone.security.authz.q2.requires-approval.cse",
		"fixture.zone.config.fixture.file.upload",
		"fixture.zone.security.authz.q2.deny.upload",
		"fixture.zone.audit.sshgw.write.fixture",
		"fixture.zone.audit.sshgw.write.fixture",
	}
	if !reflect.DeepEqual(conn.subjects, want) || !reflect.DeepEqual(conn.jetSubjects, want[3:]) || !<-intent.ready || !<-completion.ready {
		t.Fatalf("published subjects = %v, JetStream subjects = %v", conn.subjects, conn.jetSubjects)
	}
	for i, subject := range want[:3] {
		var data object
		if err := json.Unmarshal([]byte(conn.payloads[i]), &data); err != nil || data["type"] != "com.example."+subject {
			t.Fatalf("CloudEvent for %s = %s", subject, conn.payloads[i])
		}
	}
	if !strings.Contains(logs.String(), "FIXTURE_EMIT_STATUS=NOT_EMITTED_BACKFILL_REQUIRED target=fixture id=dropped") {
		t.Fatalf("unexpected log: %q", logs.String())
	}
}

type fakeEventConnection struct {
	commands        []string
	flushed, closed bool
	flush           func(context.Context) error
}

type pendingAuditConnection struct {
	auditConnection
	discovering chan time.Duration
	published   chan string
}

func (c *pendingAuditConnection) discover(ctx context.Context, _ string) (string, error) {
	deadline, _ := ctx.Deadline()
	c.discovering <- time.Until(deadline)
	<-ctx.Done()
	return "", ctx.Err()
}

func (c *pendingAuditConnection) Publish(subject string, _ []byte) error {
	c.published <- subject
	return nil
}

func TestPublisherDiscoveryDoesNotBlockDecisionTelemetry(t *testing.T) {
	p := &Publisher{queue: make(chan brokerEvent, 1), auditEnabled: true, timeout: 3 * time.Second}
	conn := &pendingAuditConnection{discovering: make(chan time.Duration, 1), published: make(chan string, 1)}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	t.Cleanup(func() {
		cancel()
		waitForPublisher(t, done)
	})
	go func() {
		defer close(done)
		p.run(ctx, func(context.Context) (eventConnection, error) { return conn, nil })
	}()
	select {
	case budget := <-conn.discovering:
		if budget <= 7*time.Second || budget > 8*time.Second {
			t.Errorf("discovery budget = %s, want 8s", budget)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("discovery did not start before the first event")
	}
	p.Emit(DecisionEvent{Verdict: "deny"})
	select {
	case subject := <-conn.published:
		if subject != "sinapsi.security.authz.q2.deny.cse" {
			t.Fatalf("decision subject = %q", subject)
		}
	case <-time.After(time.Second):
		t.Fatal("decision telemetry waited for discovery")
	}
	p.StopAccepting()
	waitForPublisher(t, done)
	if !conn.closed || !conn.flushed {
		t.Fatal("shutdown did not flush and close the connection")
	}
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
	p.run(t.Context(), func(context.Context) (eventConnection, error) { connects++; return f, nil })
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
		p.run(ctx, func(context.Context) (eventConnection, error) { return f, nil })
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
	p.run(ctx, func(context.Context) (eventConnection, error) {
		t.Fatal("connected after cancellation")
		return nil, nil
	})
	p.DiscardPending() // A concurrent process shutdown must not double-report.
	const marker = "UPLOAD_EMIT_STATUS=NOT_EMITTED_BACKFILL_REQUIRED"
	got := logs.String()
	if len(p.queue) != 0 || strings.Count(got, marker) != 2 || !strings.Contains(got, marker+" target=999 id=first") || !strings.Contains(got, marker+" target=999 id=last") {
		t.Fatalf("unexpected shutdown audit: %q", got)
	}
}
