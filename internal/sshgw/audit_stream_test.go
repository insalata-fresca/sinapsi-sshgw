package sshgw

import (
	"context"
	"os"
	"testing"

	"github.com/nats-io/nats.go"
)

// Opt in only inside a disposable loopback-only network namespace with
// a fresh JetStream server. No SSH connections are made.
func TestWriteJetStreamLoopback(t *testing.T) {
	if os.Getenv("SSHGW_TEST_DISPOSABLE_JETSTREAM") != "1" {
		t.Skip("requires disposable JetStream")
	}
	nc, err := nats.Connect("nats://127.0.0.1:4222", nats.NoReconnect())
	if err != nil {
		t.Fatal(err)
	}
	defer nc.Close()
	js, err := nc.JetStream()
	if err != nil {
		t.Fatal(err)
	}
	conn := &streamConnection{nc, js}
	p := &Publisher{queue: make(chan brokerEvent, 4), subjectPrefix: "fixture.zone"}
	const writePrefix = "fixture.zone.audit.sshgw.write."
	if _, err := conn.discover(t.Context(), writePrefix); err == nil {
		t.Fatal("accepted missing stream")
	}
	_, err = js.AddStream(&nats.StreamConfig{Name: "FIXTURE", Subjects: []string{"fixture.zone.>"}, Storage: nats.MemoryStorage})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := conn.discover(t.Context(), writePrefix)
	if err != nil || stream != "FIXTURE" {
		t.Fatalf("stream=%q err=%v", stream, err)
	}
	f := &fakeTransport{}
	tools := writeTools(t, f, p)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.run(ctx, func(context.Context) (eventConnection, error) { return conn, nil })
	}()
	out, _ := callTool(t, tools, "execute-command", `{"cmdString":"apt-get clean"}`)
	p.StopAccepting()
	<-done
	if out["ok"] != true || len(f.calls) != 1 {
		t.Fatal(out)
	}
	// The worker owns and closes the first connection. Verify persisted
	// records from a separate client.
	verify, err := nats.Connect("nats://127.0.0.1:4222", nats.NoReconnect())
	if err != nil {
		t.Fatal(err)
	}
	defer verify.Close()
	reader, err := verify.JetStream()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.DeleteStream(stream)
	state, err := reader.StreamInfo(stream)
	if err != nil || state.State.Msgs != 2 {
		t.Fatalf("expected intent and completion: %+v %v", state, err)
	}
	for seq := state.State.FirstSeq; seq <= state.State.LastSeq; seq++ {
		msg, err := reader.GetMsg(stream, seq)
		if err != nil || msg.Subject != writePrefix+"default" {
			t.Fatalf("unexpected audit message: %+v %v", msg, err)
		}
	}
}

// The stream disappears while the command runs. Opt in as above.
func TestCompletionJetStreamLoopback(t *testing.T) {
	if os.Getenv("SSHGW_TEST_DISPOSABLE_JETSTREAM") != "1" {
		t.Skip("requires disposable JetStream")
	}
	admin, err := nats.Connect("nats://127.0.0.1:4222", nats.NoReconnect())
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	js, err := admin.JetStream()
	if err != nil {
		t.Fatal(err)
	}
	for _, removed := range []bool{false, true} {
		if _, err := js.AddStream(&nats.StreamConfig{Name: "COMPLETION", Subjects: []string{"sinapsi.audit.>"}, Storage: nats.MemoryStorage}); err != nil {
			t.Fatal(err)
		}
		p := &Publisher{queue: make(chan brokerEvent, 4)}
		ctx, cancel := context.WithCancel(t.Context())
		tools := writeTools(t, &duringTransport{&fakeTransport{}, func() {
			cancel()
			if removed {
				if err := js.DeleteStream("COMPLETION"); err != nil {
					t.Error(err)
				}
			}
		}}, p)
		done := make(chan struct{})
		go func() {
			defer close(done)
			p.run(t.Context(), func(context.Context) (eventConnection, error) {
				nc, err := nats.Connect("nats://127.0.0.1:4222", nats.NoReconnect())
				if err != nil {
					return nil, err
				}
				js, err := nc.JetStream()
				return &streamConnection{nc, js}, err
			})
		}()
		value, err := runWrite(ctx, tools)
		p.StopAccepting()
		<-done
		cancel()
		if out, ok := value.(execOutput); err != nil || !ok || !out.OK || out.CompletionAuditUnconfirmed != removed {
			t.Fatalf("stream removed %v: %+v %v", removed, value, err)
		}
		if !removed {
			if err := js.DeleteStream("COMPLETION"); err != nil {
				t.Fatal(err)
			}
		}
	}
}
