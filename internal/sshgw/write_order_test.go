package sshgw

import (
	"context"
	"errors"
	"fmt"
	"math"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/insalata-fresca/sinapsi-sshgw/internal/approver"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/config"
	v "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/registry"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshclient"
	"github.com/insalata-fresca/sinapsi-sshgw/internal/sshtest"
)

const orderCommand = "touch /srv/demo/note"

// seam is a point between two steps where a test can stop the write.
type seam string

const (
	intentStored    seam = "intent stored"
	channelOpen     seam = "channel open"
	useAsked        seam = "use asked"
	useDone         seam = "use done"
	limitsRechecked seam = "limits checked again"
	execReceived    seam = "exec received"
)

// orderFixture is a gateway over the real SSH client and a loopback server. The
// approver and the audit worker are stand-ins.
type orderFixture struct {
	tools    *Tools
	approver *contractApprover
	approval string // the approved order command, empty for a standing permission
	used     atomic.Bool
	mu       sync.Mutex
	steps    []string
	records  []object
	at       map[seam]func(context.Context)
	// noAck stands for a broker that is down.
	noAck atomic.Bool
	// serve answers the exec request. Nil accepts it with exit status 0.
	serve func(*ssh.ServerConn, ssh.Channel, *ssh.Request)
}

func (f *orderFixture) step(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.steps = append(f.steps, name)
}

func (f *orderFixture) reach(ctx context.Context, s seam) {
	if stop := f.at[s]; stop != nil {
		stop(ctx)
	}
}

// orderApprover is the approver with seams around its use.
type orderApprover struct {
	*contractApprover
	f *orderFixture
}

func (o orderApprover) Use(ctx context.Context, g approver.Grant, eventID string) (approver.Receipt, error) {
	o.f.step("use")
	o.f.reach(ctx, useAsked)
	if ctx.Err() != nil {
		return approver.Receipt{}, ErrUseRefused
	}
	r, err := o.contractApprover.Use(ctx, g, eventID)
	if err == nil {
		o.f.used.Store(true)
		o.f.reach(ctx, useDone)
	}
	return r, err
}

// orderTransport is the real client with seams around the hook. The parent
// check needs no server here.
type orderTransport struct {
	*sshclient.Client
	f *orderFixture
}

func (o orderTransport) ResolveWriteParent(_ context.Context, _ registry.ServerEntry, file string, _ bool, _ *int) (string, error) {
	return path.Dir(file), nil
}

func (o orderTransport) ExecuteDispatch(ctx context.Context, e registry.ServerEntry, command string, timeout *int, directory string, d sshclient.Dispatch) (sshclient.ExecResult, error) {
	before := d.Before
	d.Before = func(ctx context.Context, read sshclient.ReadDisk) error {
		o.f.step("channel")
		o.f.reach(ctx, channelOpen)
		if before != nil {
			if err := before(ctx, read); err != nil {
				return err
			}
		}
		o.f.reach(ctx, limitsRechecked)
		return nil
	}
	return o.Client.ExecuteDispatch(ctx, e, command, timeout, directory, d)
}

func newOrderFixture(t *testing.T, window time.Duration, standing bool, edit func(*registry.ServerEntry)) *orderFixture {
	t.Helper()
	f := &orderFixture{at: map[seam]func(context.Context){}, approver: newContractApprover()}
	entry := sshtest.Loopback(t, registry.ServerEntry{}, 2, nil, func(conn *ssh.ServerConn, ch ssh.Channel, reqs <-chan *ssh.Request) {
		for req := range reqs {
			if req.Type != "exec" {
				_ = req.Reply(false, nil)
				continue
			}
			f.step("exec")
			f.reach(t.Context(), execReceived)
			if f.serve != nil {
				f.serve(conn, ch, req)
				return
			}
			_ = req.Reply(true, nil)
			_, _ = ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
			return
		}
	})
	if edit != nil {
		edit(&entry)
	}
	runs := ""
	if standing {
		runs = `,"writeRuns":[{"command":"touch","effect":2,"options":[],"args":["/srv/demo/note"]}]`
	}
	reg, err := testSite(t).ParseJSON(fmt.Appendf(nil, `[{"name":"demo","username":"fixture","host":%q,"port":%d,"privateKey":%q,"hostKeyFingerprint":[%q],"writable":true,"writeUnits":[],"writeRoots":["/srv/demo"],"writeAllow":["touch"]%s}]`,
		entry.Host, entry.Port, entry.PrivateKey, entry.HostKeyFingerprints[0], runs))
	if err != nil {
		t.Fatal(err)
	}
	opts := config.Defaults()
	if window > 0 {
		opts.ApprovedStartWindowMs = int(window.Milliseconds())
	}
	client, err := sshclient.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if f.tools, err = testGateway(t, reg, orderTransport{client, f}, opts, false, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.tools.EnableApprovals(orderApprover{f.approver, f}, testIdentity); err != nil {
		t.Fatal(err)
	}
	if !standing {
		f.approval = approve(t, f.tools, f.approver, testCaller, "demo", orderCommand)
	}
	p := &Publisher{queue: make(chan brokerEvent, 8)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for e := range p.queue {
			f.mu.Lock()
			f.records = append(f.records, e.envelope("", ""))
			f.mu.Unlock()
			switch x := e.(type) {
			case writeIntent:
				if f.noAck.Load() {
					x.ready <- false
					continue
				}
				f.step("intent")
				f.reach(t.Context(), intentStored)
				x.ready <- true
			case writeCompletion:
				f.step("completion")
				x.ready <- true
			}
		}
	}()
	t.Cleanup(func() { close(p.queue); <-done })
	f.tools.SetWritePublisher(p)
	return f
}

func (f *orderFixture) args() arguments {
	command, server, step := orderCommand, "demo", 0
	a := arguments{arrived: time.Now(), identity: testCaller, text: map[string]*string{"cmd": &command, "server": &server}, number: map[string]*int{}}
	if f.approval != "" {
		a.text["approvalId"], a.number["seq_index"] = &f.approval, &step
	}
	return a
}

func (f *orderFixture) run(ctx context.Context) (any, error) {
	return f.tools.execute(ctx, f.args(), "", "192.0.2.1", func() error { return nil })
}

// runV040 is the order of v0.4.0: use the approval, store the intent, connect.
func (f *orderFixture) runV040(ctx context.Context) (any, error) {
	s := f.tools.targets["demo"]
	q := s.question(v.Decide, f.tools.rules.TableID)
	q.Command, q.Table = orderCommand, f.tools.rules.Table.RowsFor(orderCommand)
	d := f.tools.askApproved(ctx, s, f.args(), q)
	event := newWriteEvent(s, arguments{}, "192.0.2.1", q.Command, f.tools.event(s, d, q.Command, "", ""))
	if err := f.tools.permission(s, d, event.data); err != nil {
		return failure("approval ticket unavailable"), nil
	}
	if _, err := f.tools.approver.Use(ctx, d.step.grant, event.data["id"].(string)); err != nil {
		return failure("approval ticket unavailable"), nil
	}
	if !f.tools.publisher.beginWrite(ctx, event) {
		return failure("write audit unavailable"), nil
	}
	r, err := f.tools.ssh.ExecuteDispatch(ctx, s.entry, q.Command, nil, "", sshclient.Dispatch{})
	f.tools.publisher.finishWrite(event, true, "")
	return s.commandResult(r, err)
}

func (f *orderFixture) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.steps)
}

func TestWriteOrder(t *testing.T) {
	for name, tt := range map[string]struct {
		standing bool
		old      bool
		want     string
	}{
		"approved": {want: "intent channel use exec completion"},
		"standing": {standing: true, want: "intent channel exec completion"},
		"v0.4.0":   {old: true, want: "use intent channel exec completion"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newOrderFixture(t, 0, tt.standing, nil)
			run := f.run
			if tt.old {
				run = f.runV040
			}
			out, err := run(t.Context())
			if r, ok := out.(execOutput); err != nil || !ok || !r.OK || r.CompletionAuditUnconfirmed {
				t.Fatalf("%+v, %v", out, err)
			}
			if got := strings.Join(f.seen(), " "); got != tt.want {
				t.Fatalf("order %q, want %q", got, tt.want)
			}
		})
	}
}

// A failure before the command can start must leave the approval for another
// try. The order of v0.4.0 spent it.
func TestFailureLeavesApprovalUnspent(t *testing.T) {
	for name, edit := range map[string]func(*registry.ServerEntry){
		"broker down":    nil,
		"wrong host key": func(e *registry.ServerEntry) { e.HostKeyFingerprints = []string{"SHA256:" + strings.Repeat("A", 43)} },
		"nobody listens": func(e *registry.ServerEntry) { e.Port = 1 },
	} {
		for _, order := range []string{"current", "v0.4.0"} {
			t.Run(name+"/"+order, func(t *testing.T) {
				t.Parallel()
				f := newOrderFixture(t, 0, false, edit)
				f.noAck.Store(edit == nil)
				run := f.run
				if order == "v0.4.0" {
					run = f.runV040
				}
				out, err := run(t.Context())
				if r, ok := out.(execOutput); ok && r.OK || slices.Contains(f.seen(), "exec") {
					t.Fatalf("ran: %+v, %v, %v", out, err, f.seen())
				}
				if spent, want := f.used.Load(), order == "v0.4.0"; spent != want {
					t.Fatalf("approval spent %v, want %v", spent, want)
				}
				if order == "v0.4.0" {
					if edit == nil {
						// Even with the broker back and no command run, the
						// approver rejects another attempt at this step.
						f.noAck.Store(false)
						retry, err := f.run(t.Context())
						if r, ok := retry.(toolFailure); err != nil || !ok || r.Code != "step_used" || slices.Contains(f.seen(), "exec") {
							t.Fatalf("unexpected recovery with the old order: %+v, %v, %v", retry, err, f.seen())
						}
					}
					return
				}
				if r, ok := out.(toolFailure); err != nil || !ok || r.OK || r.Outcome != outcomeNotStarted || r.ApprovalState != approvalUnspent {
					t.Fatalf("%+v, %v", out, err)
				}
				if edit != nil {
					return
				}
				if slices.Contains(f.seen(), "channel") {
					t.Fatal("connected without a stored intent")
				}
				f.noAck.Store(false)
				if out, err = f.run(t.Context()); err != nil || !out.(execOutput).OK || !f.used.Load() {
					t.Fatalf("the same approval did not run later: %+v, %v", out, err)
				}
			})
		}
	}
}

// The same through a publisher that has no broker at all.
func TestNoConnectionLeavesApprovalUnspent(t *testing.T) {
	f := newOrderFixture(t, 0, false, nil)
	p := &Publisher{queue: make(chan brokerEvent, 8)}
	f.tools.SetWritePublisher(p)
	done := make(chan struct{})
	go func() {
		defer close(done)
		p.run(t.Context(), func(context.Context) (eventConnection, error) { return nil, errors.New("offline") })
	}()
	defer func() { p.StopAccepting(); <-done }()
	out, err := f.run(t.Context())
	if r, ok := out.(toolFailure); err != nil || !ok || r.Error != "write audit unavailable" || r.ApprovalState != approvalUnspent || f.used.Load() || len(f.seen()) != 0 {
		t.Fatalf("%+v, %v, %v", out, err, f.seen())
	}
}

func TestWriteStopsBetweenSteps(t *testing.T) {
	const window = 2 * time.Second
	for _, tt := range []struct {
		at       seam
		kinds    string
		approval string
		steps    string
	}{
		{intentStored, "cancel expire", approvalUnspent, "intent"},
		{channelOpen, "cancel expire revision", approvalUnspent, "intent channel completion"},
		{useAsked, "cancel expire", approvalRefused, "intent channel use completion"},
		{useDone, "cancel expire revision", approvalSpent, "intent channel use completion"},
		{limitsRechecked, "cancel expire", approvalSpent, "intent channel use completion"},
	} {
		for _, kind := range strings.Fields(tt.kinds) {
			t.Run(string(tt.at)+"/"+kind, func(t *testing.T) {
				t.Parallel()
				limit := time.Duration(0)
				if kind == "expire" {
					limit = window
				}
				f := newOrderFixture(t, limit, false, nil)
				ctx, cancel := context.WithCancel(t.Context())
				defer cancel()
				begin := time.Now()
				f.at[tt.at] = func(context.Context) {
					switch kind {
					case "cancel":
						cancel()
					case "expire":
						time.Sleep(time.Until(begin.Add(window + 50*time.Millisecond)))
					case "revision":
						s := f.tools.targets["demo"]
						s.revision = "other"
						f.tools.targets["demo"] = s
					}
				}
				out, err := f.run(ctx)
				r, ok := out.(toolFailure)
				if err != nil || !ok || r.OK || r.Outcome != outcomeNotStarted || r.ApprovalState != tt.approval || r.CompletionAuditUnconfirmed {
					t.Fatalf("%+v, %v", out, err)
				}
				if f.used.Load() != (tt.approval == approvalSpent) {
					t.Fatal("the reported approval state is wrong")
				}
				// Let a request that slipped through arrive.
				time.Sleep(50 * time.Millisecond)
				if got := strings.Join(f.seen(), " "); got != tt.steps {
					t.Fatalf("steps %q, want %q", got, tt.steps)
				}
				if tt.at == intentStored {
					return
				}
				f.mu.Lock()
				defer f.mu.Unlock()
				if len(f.records) != 2 {
					t.Fatal(f.records)
				}
				if e := f.records[0]; e["phase"] != "intent" || e["approval_state"] != approvalUnspent || e["outcome"] != nil {
					t.Fatal(e)
				}
				if e := f.records[1]; e["phase"] != "completion" || e["id"] != f.records[0]["id"] || e["outcome"] != outcomeNotStarted || e["approval_state"] != tt.approval || e["reason"] == "" {
					t.Fatal(e)
				}
			})
		}
	}
}

// After the exec request only an explicit refusal proves that nothing ran.
func TestWriteAfterDispatch(t *testing.T) {
	for name, tt := range map[string]struct {
		serve   func(*ssh.ServerConn, ssh.Channel, *ssh.Request)
		outcome string
	}{
		"refused":         {func(_ *ssh.ServerConn, _ ssh.Channel, r *ssh.Request) { _ = r.Reply(false, nil) }, outcomeNotStarted},
		"connection lost": {func(c *ssh.ServerConn, _ ssh.Channel, _ *ssh.Request) { _ = c.Close() }, outcomeUnknown},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newOrderFixture(t, 0, false, nil)
			f.serve = tt.serve
			out, err := f.run(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if tt.outcome == outcomeNotStarted {
				if r, ok := out.(toolFailure); !ok || r.Outcome != tt.outcome || r.ApprovalState != approvalSpent {
					t.Fatalf("%+v", out)
				}
			} else if r, ok := out.(outputFailure); !ok || r.Outcome != tt.outcome || r.ExitCode != nil {
				t.Fatalf("%+v", out)
			}
			f.mu.Lock()
			defer f.mu.Unlock()
			if e := f.records[len(f.records)-1]; e["outcome"] != tt.outcome || e["approval_state"] != approvalSpent || e["exit_code"] != -1 {
				t.Fatal(e)
			}
		})
	}
}

// Without a definite answer the approval may be spent. It is not asked again.
func TestUnclearUse(t *testing.T) {
	f := newOrderFixture(t, 0, false, nil)
	a := &unclearApprover{contractApprover: f.approver}
	f.tools.approver = a
	out, err := f.run(t.Context())
	if r, ok := out.(toolFailure); err != nil || !ok || r.Outcome != outcomeNotStarted || r.ApprovalState != approvalUnknown || a.asked != 1 || slices.Contains(f.seen(), "exec") {
		t.Fatalf("%+v, %v, asked %d", out, err, a.asked)
	}
}

type unclearApprover struct {
	*contractApprover
	asked int
}

func (a *unclearApprover) Use(context.Context, approver.Grant, string) (approver.Receipt, error) {
	a.asked++
	return approver.Receipt{}, errors.New("reply lost")
}

func TestStartLimit(t *testing.T) {
	arrived := time.Now()
	soon := arrived.Unix() + 5
	ctx, cancel := context.WithDeadline(t.Context(), arrived.Add(2*time.Second))
	defer cancel()
	for name, tt := range map[string]struct {
		ctx     context.Context
		expires int64
		want    time.Time
	}{
		"window":           {t.Context(), soon + 60, arrived.Add(20 * time.Second)},
		"approval":         {t.Context(), soon, time.Unix(int64(soon), 0)},
		"request":          {ctx, soon, arrived.Add(2 * time.Second)},
		"distant approval": {t.Context(), math.MaxInt64, arrived.Add(20 * time.Second)},
	} {
		if got := startLimit(tt.ctx, arrived, 20_000, tt.expires); !got.Equal(tt.want) {
			t.Errorf("%s: %s, want %s", name, got, tt.want)
		}
	}
	// A request without an arrival time never starts.
	if got := startLimit(t.Context(), time.Time{}, 20_000, soon); got.IsZero() || got.After(arrived) {
		t.Error(got)
	}
}
