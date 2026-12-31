package core

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"sync"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

// Health is a snapshot. Failure keys contain only operation and category.
type Health struct {
	Name          string            `json:"name"`
	Version       string            `json:"version"`
	Compare       bool              `json:"compare"`
	Running       bool              `json:"running"`
	State         string            `json:"state"`
	Restarts      uint64            `json:"restarts"`
	Agreements    uint64            `json:"agreements"`
	Disagreements uint64            `json:"disagreements"`
	Busy          uint64            `json:"busy"`
	Failures      map[string]uint64 `json:"failures"`
}

func (d *Decider) Health() *Health {
	e := d.external
	if e == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	h := e.health
	h.Failures = maps.Clone(h.Failures)
	return &h
}

func (e *external) Name() string {
	name := "external:" + e.hello.Name
	if e.compare {
		return "go+" + name
	}
	return name
}

func (e *external) Exchange(ctx context.Context, body []byte) ([]byte, error) {
	if len(body) == 0 || !slices.Contains(e.hello.Ops, body[0]) || len(body) > p.MaxFrame {
		return nil, ErrRefused
	}
	var answer []byte
	err := e.ask(ctx, body, func(b []byte) error { answer = b; return validateBody(body, b) })
	if err != nil {
		return nil, err
	}
	return answer, nil
}

func (d *Decider) Close() {
	if e := d.external; e != nil {
		e.cancel()
		<-e.done
	}
}

type external struct {
	settings
	hello  p.Response
	cancel context.CancelFunc
	done   chan struct{}
	jobs   chan job

	mu     sync.Mutex
	health Health
	live   int
	// Closing this channel releases callers queued for a failed generation.
	down chan struct{}
}

func (e *external) failure(op byte, kind string) {
	e.mu.Lock()
	e.health.Failures[operation(op)+"."+kind]++
	e.mu.Unlock()
	log.Printf("decision core op=%s kind=%s", operation(op), kind)
}

type disagreement struct{ digest string }

func (disagreement) Error() string { return ErrDisagree.Error() }
func (disagreement) Unwrap() error { return ErrDisagree }

// QuestionSHA256 identifies a mismatched request body, including its opcode.
func QuestionSHA256(err error) string {
	var d disagreement
	if errors.As(err, &d) {
		return d.digest
	}
	return ""
}

func (e *external) disagree(op byte, body []byte) error {
	digest := fmt.Sprintf("%x", sha256.Sum256(body))
	e.mu.Lock()
	e.health.Failures[operation(op)+".disagreement"]++
	e.health.Disagreements++
	e.mu.Unlock()
	log.Printf("decision core op=%s kind=disagreement question_sha256=%s", operation(op), digest)
	return disagreement{digest}
}

var ErrBusy = errors.New("decision core busy")

// Only the gateway's queue deadline indicates a shortage of slots.
func (e *external) queueRefusal(caller context.Context, op byte) error {
	if expired(caller) {
		return ErrRefused
	}
	e.mu.Lock()
	e.health.Busy++
	e.mu.Unlock()
	log.Printf("decision core op=%s kind=busy", operation(op))
	return ErrBusy
}

type job struct {
	queue  context.Context
	ctx    context.Context
	body   []byte
	check  func([]byte) error
	result chan error
	down   <-chan struct{}
}

// A delayed timer callback must not make a late response eligible.
func expired(ctx context.Context) bool {
	deadline, ok := ctx.Deadline()
	return ctx.Err() != nil || ok && !time.Now().Before(deadline)
}

func timeoutKind(ctx context.Context) string {
	if errors.Is(ctx.Err(), context.Canceled) {
		return "cancelled"
	}
	return "timeout"
}

func (e *external) ask(parent context.Context, body []byte, check func([]byte) error) error {
	queue, cancel := context.WithTimeout(parent, 10*time.Second)
	defer cancel()
	op := p.Operation4(body[0])
	e.mu.Lock()
	down := e.down
	e.mu.Unlock()
	j := job{queue, parent, body, check, make(chan error, 1), down}
	select {
	case <-down:
		e.failure(op, "unavailable")
	case <-queue.Done():
		return e.queueRefusal(parent, op)
	case e.jobs <- j:
		// The supervisor now owns the validation callback until it replies.
		err := <-j.result
		if err == nil && expired(parent) {
			e.failure(op, timeoutKind(parent))
			return ErrRefused
		}
		return err
	}
	return ErrMissing
}

// Only unsuccessful sessions incur backoff. Keep the rolling budget even
// across successful questions. A hello alone does not reset the delay.
type retries struct {
	delay  time.Duration
	starts []time.Time
}

func (r *retries) next(now time.Time) time.Duration {
	r.delay = min(max(100*time.Millisecond, r.delay*2), 30*time.Second)
	for len(r.starts) > 0 && !r.starts[0].After(now.Add(-time.Minute)) {
		r.starts = r.starts[1:]
	}
	if len(r.starts) >= 5 {
		return max(r.delay, r.starts[0].Add(time.Minute).Sub(now))
	}
	return r.delay
}
