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
	if _, err := conn.discover(t.Context()); err == nil {
		t.Fatal("accepted missing stream")
	}
	_, err = js.AddStream(&nats.StreamConfig{Name: "FIXTURE", Subjects: []string{"sinapsi.>"}, Storage: nats.MemoryStorage})
	if err != nil {
		t.Fatal(err)
	}
	stream, err := conn.discover(t.Context())
	if err != nil || stream != "FIXTURE" {
		t.Fatalf("stream=%q err=%v", stream, err)
	}
	p := &Publisher{queue: make(chan brokerEvent, 4)}
	f := &fakeTransport{}
	tools := writeTools(t, f, p)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); p.run(ctx, func() (eventConnection, error) { return conn, nil }) }()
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
}
