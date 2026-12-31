package sshgw

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nats-io/nats.go"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
)

// completionConnection acknowledges every intent. The test decides what happens
// to the completion.
type completionConnection struct {
	auditConnection
	lost       atomic.Bool
	completion func(ctx context.Context, stream string) (*nats.PubAck, error)
}

func (c *completionConnection) IsClosed() bool { return c.lost.Load() }

func (c *completionConnection) publish(ctx context.Context, stream, _ string, payload []byte) (*nats.PubAck, error) {
	if strings.Contains(string(payload), `"phase":"completion"`) {
		return c.completion(ctx, stream)
	}
	return &nats.PubAck{Stream: stream, Sequence: 1}, nil
}

// duringTransport does something while the command runs, after the intent.
type duringTransport struct {
	*fakeTransport
	during func()
}

func (f *duringTransport) ExecuteDispatch(ctx context.Context, e registry.ServerEntry, command string, timeout *int, directory string, d sshclient.Dispatch) (sshclient.ExecResult, error) {
	if err := d.Before(ctx, nil); err != nil {
		return sshclient.ExecResult{Phase: sshclient.NotStarted, ExitCode: -1}, err
	}
	f.during()
	return f.fakeTransport.ExecuteDispatch(ctx, e, command, timeout, directory, sshclient.Dispatch{})
}

func stored(_ context.Context, stream string) (*nats.PubAck, error) {
	return &nats.PubAck{Stream: stream, Sequence: 2}, nil
}

func runWrite(ctx context.Context, tools *Tools) (any, error) {
	command := "apt-get clean"
	a := arguments{text: map[string]*string{"cmd": &command}}
	return tools.execute(ctx, a, "", "192.0.2.1", func() error { return nil })
}

func TestCompletionConfirmation(t *testing.T) {
	type fixture struct {
		p      *Publisher
		c      *completionConnection
		stop   context.CancelFunc // ends the worker as a forced shutdown does
		during func()
	}
	failed := func(ack *nats.PubAck, err error) func(*fixture) {
		return func(f *fixture) {
			f.c.completion = func(context.Context, string) (*nats.PubAck, error) { return ack, err }
		}
	}
	for name, tt := range map[string]struct {
		set       func(*fixture)
		confirmed bool
	}{
		"stored": {func(*fixture) {}, true},
		"lost": {func(f *fixture) {
			f.c.completion = func(ctx context.Context, _ string) (*nats.PubAck, error) {
				<-ctx.Done()
				return nil, ctx.Err()
			}
		}, false},
		"late": {func(f *fixture) {
			f.p.completionWait = 50 * time.Millisecond
			f.c.completion = func(ctx context.Context, stream string) (*nats.PubAck, error) {
				time.Sleep(500 * time.Millisecond)
				return stored(ctx, stream)
			}
		}, false},
		"refused":      {failed(nil, nats.ErrNoResponders), false},
		"empty":        {failed(nil, nil), false},
		"other stream": {failed(&nats.PubAck{Stream: "other", Sequence: 2}, nil), false},
		"duplicate":    {failed(&nats.PubAck{Stream: "fixture", Sequence: 2, Duplicate: true}, nil), false},
		// Dropped before it reaches the broker.
		"queue closed":   {func(f *fixture) { f.during = f.p.StopAccepting }, false},
		"worker stopped": {func(f *fixture) { f.during = f.stop }, false},
		"disconnected":   {func(f *fixture) { f.during = func() { f.c.lost.Store(true) } }, false},
	} {
		for _, client := range []string{"waits", "cancels"} {
			t.Run(name+"/client "+client, func(t *testing.T) {
				t.Parallel()
				workerCtx, stop := context.WithCancel(t.Context())
				defer stop()
				f := &fixture{p: &Publisher{queue: make(chan brokerEvent, 4)}, c: &completionConnection{completion: stored}, stop: stop, during: func() {}}
				tt.set(f)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				transport := &duringTransport{&fakeTransport{exec: sshclient.ExecResult{ExitCode: 3, Stdout: "text"}}, func() {
					if client == "cancels" {
						cancel()
					}
					f.during()
				}}
				tools := writeTools(t, transport, f.p)
				done := make(chan struct{})
				connected := false
				go func() {
					defer close(done)
					f.p.run(workerCtx, func(context.Context) (eventConnection, error) {
						if connected {
							return nil, errors.New("offline")
						}
						connected = true
						return f.c, nil
					})
				}()
				start := time.Now()
				value, err := runWrite(ctx, tools)
				if took := time.Since(start); took > 10*time.Second {
					t.Errorf("answered after %s", took)
				}
				out, ok := value.(execOutput)
				if err != nil || !ok || out.ExitCode != 3 || out.Stdout != "text" {
					t.Fatalf("the result changed: %+v %v", value, err)
				}
				if out.CompletionAuditUnconfirmed == tt.confirmed {
					t.Errorf("completion_audit_unconfirmed = %v", out.CompletionAuditUnconfirmed)
				}
				// A late acknowledgement must not hold the worker.
				f.p.StopAccepting()
				waitForPublisher(t, done)
			})
		}
	}
}

func TestCompletionHoldsTheAnswer(t *testing.T) {
	p := &Publisher{queue: make(chan brokerEvent, 4)}
	arrived, release := make(chan struct{}), make(chan struct{})
	c := &completionConnection{completion: func(ctx context.Context, stream string) (*nats.PubAck, error) {
		close(arrived)
		<-release
		return stored(ctx, stream)
	}}
	tools := writeTools(t, &fakeTransport{}, p)
	done, answered := make(chan struct{}), make(chan any, 1)
	go func() {
		defer close(done)
		p.run(t.Context(), func(context.Context) (eventConnection, error) { return c, nil })
	}()
	go func() {
		value, _ := runWrite(t.Context(), tools)
		answered <- value
	}()
	<-arrived
	select {
	case value := <-answered:
		t.Errorf("answered before the acknowledgement: %+v", value)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	p.StopAccepting()
	waitForPublisher(t, done)
}

// The wait has its own limit when the worker never answers.
func TestCompletionWaitLimit(t *testing.T) {
	if defaultCompletionWait != 12*time.Second {
		t.Fatal(defaultCompletionWait)
	}
	p := &Publisher{queue: make(chan brokerEvent, 1), reserved: 1, completionWait: 20 * time.Millisecond}
	if p.finishWrite(writeEvent{target: "fixture", data: object{}}, true, "") || p.reserved != 0 || len(p.queue) != 1 {
		t.Fatal("confirmed without a worker")
	}
}

func TestCompletionOnTheWire(t *testing.T) {
	const flag = "completion_audit_unconfirmed"
	var logs bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(previous)
	for _, tt := range []struct {
		name      string
		transport *fakeTransport
		isError   bool
	}{
		{"exit", &fakeTransport{exec: sshclient.ExecResult{ExitCode: 3}}, false},
		{"output cap", &fakeTransport{exec: sshclient.ExecResult{StdoutTruncated: true}}, true},
		{"host key", &fakeTransport{err: &sshclient.HostKeyRejectedError{}}, false},
		{"transport", &fakeTransport{err: errors.New("connection lost")}, true},
	} {
		for _, acked := range []bool{true, false} {
			p := &Publisher{queue: make(chan brokerEvent, 4)}
			c := &completionConnection{completion: stored}
			if !acked {
				c.completion = func(context.Context, string) (*nats.PubAck, error) { return nil, nats.ErrNoResponders }
			}
			tools := writeTools(t, tt.transport, p)
			done := make(chan struct{})
			go func() {
				defer close(done)
				p.run(t.Context(), func(context.Context) (eventConnection, error) { return c, nil })
			}()
			logs.Reset()
			out, isError := callTool(t, tools, "execute-command", `{"cmd":"apt-get clean"}`)
			p.StopAccepting()
			waitForPublisher(t, done)
			text, _ := out["error"].(string)
			_, present := out[flag]
			if present = present || strings.Contains(text, flag); present == acked || isError != tt.isError || strings.Contains(text, "connection lost") {
				t.Errorf("%s, acknowledged %v: %v", tt.name, acked, out)
			}
			if strings.Contains(logs.String(), "WRITE_AUDIT_BACKFILL_REQUIRED") == acked {
				t.Errorf("%s, acknowledged %v: log %q", tt.name, acked, logs.String())
			}
		}
	}
}

// uploadOnlyTools sets up the publisher in the order of the serving process.
func uploadOnlyTools(t *testing.T, servers string, listener bool) (*Tools, *Publisher) {
	t.Helper()
	reg, err := testSite(t).ParseJSON([]byte(servers))
	if err != nil {
		t.Fatal(err)
	}
	tools, err := testGateway(t, reg, &fakeTransport{}, config.Defaults(), false, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := &Publisher{queue: make(chan brokerEvent, 4), timeout: time.Second}
	tools.SetWritePublisher(p)
	if listener {
		if _, err := tools.EnableUploads(config.UploadOptions{Limit: 1 << 20, TTL: 60, Peer: netip.MustParseAddr("192.0.2.1")}, p); err != nil {
			t.Fatal(err)
		}
	}
	return tools, p
}

// A server for uploads only is not Writable, but its publisher needs the stream.
func TestUploadOnlyDiscovery(t *testing.T) {
	upload := `{"name":"fixture","uploadEventTarget":"999","uploadPaths":["/srv/demo/note"],"writeRoots":["/srv/demo"],"hostKeyFingerprint":"` + strings.Repeat("a", 64) + `"}`
	for _, tt := range []struct {
		name, servers    string
		listener, wanted bool
	}{
		{"uploads only", "[" + upload + "]", true, true},
		{"listener off", "[" + upload + "]", false, false},
		{"reads only", `[{"name":"fixture"}]`, true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tools, publisher := uploadOnlyTools(t, tt.servers, tt.listener)
			if tools.hasWritableServer() {
				t.Fatal("fixture has a writable server")
			}
			conn := &pendingAuditConnection{discovering: make(chan time.Duration, 1), published: make(chan string, 1)}
			ctx, cancel := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() {
				defer close(done)
				publisher.run(ctx, func(context.Context) (eventConnection, error) { return conn, nil })
			}()
			wait := 5 * time.Second
			if !tt.wanted {
				wait = 100 * time.Millisecond
			}
			found := false
			select {
			case <-conn.discovering:
				found = true
			case <-time.After(wait):
			}
			cancel()
			waitForPublisher(t, done)
			if found != tt.wanted {
				t.Errorf("stream discovery at start = %v", found)
			}
		})
	}
}
