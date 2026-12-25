package core

import (
	"bytes"
	"context"
	"errors"
	"os"
	"runtime"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/protocol"
	"github.com/insalata-fresca/sinapsi-sshgw/rules"
)

func startExternal(s settings) (*Decider, error) {
	e := &external{settings: s, done: make(chan struct{}), jobs: make(chan job), down: make(chan struct{}), health: Health{Compare: s.compare, Failures: make(map[string]uint64)}}
	image, err := pin(s)
	if err != nil {
		e.failure(p.OpHello, "executable")
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	e.cancel = cancel
	ready := make(chan error)
	go func() {
		// Linux delivers Pdeathsig when the thread that started the child
		// exits. Keep that thread alive for the supervisor's lifetime.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(e.done)
		defer image.Close()
		defer e.state("closed")
		c, err := e.handshake(ctx, image)
		if err != nil {
			ready <- err
			return
		}
		e.state("ready")
		ready <- nil
		e.serve(ctx, image, c)
	}()
	if err := <-ready; err != nil {
		cancel()
		<-e.done
		return nil, err
	}
	d := NewDecider(e.route)
	d.external = e
	return d, nil
}

func (e *external) handshake(parent context.Context, image *os.File) (*process, error) {
	ctx, cancel := context.WithTimeout(parent, e.timeout)
	defer cancel()
	c, err := launch(image)
	if err != nil {
		e.failure(p.OpHello, "start")
		return nil, err
	}
	e.running(1)
	// The core must report its own rules, independently of the request.
	// A nonzero challenge differs from both permitted response digests.
	challenge := rules.Digest
	challenge[0] ^= 1
	if challenge == [32]byte{} {
		challenge[1] = 1
	}
	b, kind := c.frame(ctx, p.HelloRequest(challenge), false)
	h, err := p.DecodeHello(b)
	want, _ := e.hello.Encode()
	switch {
	case expired(ctx):
		kind = timeoutKind(ctx)
	case kind != "":
	case err != nil:
		kind = "malformed"
	case h.Protocol != p.Version:
		kind = "protocol"
	case h.Rules != [32]byte{} && h.Rules != rules.Digest:
		kind = "rules"
	case want != nil && !bytes.Equal(want, b):
		kind = "changed"
	default:
		if want == nil {
			e.hello = h
			e.health.Name, e.health.Version = h.Name, h.Version
		}
		return c, nil
	}
	e.reap(c)
	if parent.Err() != nil {
		return nil, parent.Err()
	}
	e.failure(p.OpHello, kind)
	return nil, errors.New("SSHGW_CORE_PATH: hello failed: " + kind)
}

func (e *external) running(delta int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.live += delta
	e.health.Running = e.live > 0
}

func (e *external) reap(c *process) error {
	return c.stop(func() { e.running(-1) })
}

func (e *external) state(state string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.health.State = state
	switch state {
	case "backoff", "closed":
		select {
		case <-e.down:
		default:
			close(e.down)
		}
	case "ready":
		select {
		case <-e.down:
			e.down = make(chan struct{})
		default:
		}
	}
}

// Keep one process ready when idle. Concurrent questions can start their
// own sessions, up to a fixed cap. The supervisor alone admits work and
// schedules recovery. An unhealthy generation drains before the next one.
var maxSessions = min(16, max(4, runtime.NumCPU()))

type completion struct {
	job    job
	err    error
	broken bool
}

func (e *external) serve(ctx context.Context, image *os.File, standby *process) {
	var retry retries
	done := make(chan completion)
	for ctx.Err() == nil {
		broken := e.batch(ctx, image, standby, done)
		standby = nil
		if ctx.Err() != nil {
			return
		}
		if !broken {
			retry.delay = 0
			e.state("starting")
			c, err := e.handshake(ctx, image)
			if err == nil {
				standby = c
				e.state("ready")
				continue
			}
		}
		for {
			e.state("backoff")
			select {
			case <-ctx.Done():
				return
			case <-time.After(retry.next(time.Now())):
			}
			retry.starts = append(retry.starts, time.Now())
			e.mu.Lock()
			e.health.Restarts++
			e.health.State = "recovering"
			e.mu.Unlock()
			c, err := e.handshake(ctx, image)
			if err == nil {
				standby = c
				e.state("ready")
				break
			}
		}
	}
	if standby != nil {
		e.reap(standby)
	}
}

func (e *external) batch(ctx context.Context, image *os.File, standby *process, done chan completion) bool {
	exited := standby.exited
	stopping := ctx.Done()
	active := 0
	broken := false
	for standby != nil || active > 0 {
		var incoming <-chan job
		if !broken && active < maxSessions && ctx.Err() == nil {
			incoming = e.jobs
		}
		select {
		case <-stopping:
			stopping = nil
			e.state("closed")
			if standby != nil {
				e.reap(standby)
				return false
			}
		case <-exited:
			e.reap(standby)
			e.failure(p.OpHello, "idle_exit")
			return true
		case j := <-incoming:
			if expired(j.queue) {
				j.result <- e.queueRefusal(j.ctx, p.Op(j.body[0]))
				continue
			}
			if j.down != e.down {
				e.failure(p.Op(j.body[0]), "unavailable")
				j.result <- ErrRefused
				continue
			}
			e.state("busy")
			active++
			go func(c *process) {
				err, failed := e.decide(ctx, image, c, j)
				done <- completion{j, err, failed}
			}(standby)
			standby = nil
			exited = nil
		case result := <-done:
			active--
			if result.broken {
				broken = true
				e.state("backoff")
			}
			result.job.result <- result.err
		}
	}
	return broken
}

func (e *external) decide(parent context.Context, image *os.File, c *process, j job) (error, bool) {
	ctx, cancel := context.WithTimeout(j.ctx, e.timeout)
	defer cancel()
	stop := context.AfterFunc(parent, cancel)
	defer stop()
	op := p.Op(j.body[0])
	if c == nil {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		var err error
		c, err = e.handshake(ctx, image)
		if err != nil {
			kind := "handshake"
			if expired(ctx) {
				kind = timeoutKind(ctx)
			}
			e.failure(op, kind)
			return ErrRefused, !expired(j.ctx) && parent.Err() == nil
		}
	}
	answer, kind := c.frame(ctx, j.body, true)
	if err := e.reap(c); err != nil && kind == "" {
		kind = "exit"
	}
	if expired(ctx) {
		kind = timeoutKind(ctx)
	}
	if kind != "" {
		e.failure(op, kind)
		// A caller that explicitly withdrew its question did not observe
		// a broken core. Retire this process without failing the queue.
		return ErrRefused, kind != "cancelled" && !expired(j.ctx)
	}
	err := checkAnswer(j.check, answer)
	var status p.StatusError
	broken := err != nil && !errors.As(err, &status)
	if broken {
		e.failure(op, "malformed")
	} else if err != nil && status.Status != p.StatusLimit {
		e.failure(op, "status")
	}
	if e.compare {
		goAnswer := compareAnswer(ctx, j.body)
		if expired(ctx) {
			e.failure(op, timeoutKind(ctx))
			return ErrRefused, broken
		}
		if goAnswer == nil {
			e.failure(op, "comparison_failed")
			return ErrRefused, broken
		}
		if !bytes.Equal(goAnswer, answer) {
			return e.disagree(op, j.body), broken
		}
		e.mu.Lock()
		e.health.Agreements++
		e.mu.Unlock()
	}
	if expired(ctx) {
		e.failure(op, timeoutKind(ctx))
		return ErrRefused, broken
	}
	return err, broken
}

// Validation runs in a worker, outside the caller's panic handler.
func checkAnswer(check func([]byte) error, answer []byte) (err error) {
	defer func() {
		if recover() != nil {
			err = ErrRefused
		}
	}()
	return check(answer)
}

// A Go comparison can still be computing after the external program exits.
// Keep the same deadline for both. The pure worker owns no process or pipe.
func compareAnswer(ctx context.Context, body []byte) []byte {
	result := make(chan []byte, 1)
	go func() {
		defer func() {
			if recover() != nil {
				result <- nil
			}
		}()
		b, _ := (GoCore{}).Exchange(ctx, body)
		result <- b
	}()
	select {
	case <-ctx.Done():
		return nil
	case b := <-result:
		return b
	}
}
