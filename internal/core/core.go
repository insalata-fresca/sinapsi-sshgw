// Package core drives a complete protocol 4 decision engine.
package core

import (
	"context"
	"errors"
	"log"
	"time"

	p "github.com/insalata-fresca/sinapsi-sshgw/internal/corev3"
)

type Core interface {
	Exchange(context.Context, []byte) ([]byte, error)
}
type GoCore struct{}

func (GoCore) Exchange(ctx context.Context, b []byte) ([]byte, error) {
	if expired(ctx) {
		return nil, ErrTimeout
	}
	return p.Core4(b), nil
}

var (
	ErrRefused  = errors.New("decision core returned no usable answer")
	ErrTimeout  = errors.New("decision core timed out")
	ErrDisagree = errors.New("cores disagree")
	ErrFrame    = errors.New("gateway refused a question larger than 262144 bytes")
	ErrMissing  = errors.New("decision core did not answer")
)

func failureReason(kind string) error {
	switch kind {
	case "timeout":
		return ErrTimeout
	case "no_answer", "write", "unavailable":
		return ErrMissing
	}
	return ErrRefused
}
func operation(op byte) string {
	return map[byte]string{p.Hello: "hello", p.TableOp: "table", p.Decide: "decide", p.File: "file", p.Upload: "upload", p.Parent: "parent"}[op]
}

type Decider struct {
	engine   Core
	timeout  time.Duration
	external *external
}

func newDecider(c Core, timeout time.Duration) *Decider { return &Decider{engine: c, timeout: timeout} }
func NewDecider(c Core) *Decider                        { return newDecider(c, defaultTimeout) }
func Builtin() *Decider                                 { return NewDecider(GoCore{}) }
func (d *Decider) Name() string {
	if d.external != nil {
		return d.external.Name()
	}
	return "go"
}
func (d *Decider) CoreNames() map[string]string {
	names := map[string]string{}
	for op := byte(p.TableOp); op <= p.Parent; op++ {
		names[operation(op)] = d.Name()
	}
	return names
}

// A pure engine can finish after the deadline. Its result has no effect.
func exchange(ctx context.Context, c Core, body []byte) []byte {
	result := make(chan []byte, 1)
	go func() {
		var answer []byte
		defer func() {
			if recover() != nil {
				answer = nil
			}
			result <- answer
		}()
		b, err := c.Exchange(ctx, body)
		if err == nil {
			answer = b
		}
	}()
	select {
	case <-ctx.Done():
		return nil
	case b := <-result:
		return b
	}
}

func (d *Decider) Ask(ctx context.Context, q p.Request) (p.Response, error) {
	body, err := Encode(q)
	if err != nil {
		return p.Response{}, err
	}
	var b []byte
	if d.external != nil {
		b, err = d.engine.Exchange(ctx, body)
		if err != nil {
			return p.Response{}, err
		}
	} else {
		ctx, cancel := context.WithTimeout(ctx, d.timeout)
		defer cancel()
		b = exchange(ctx, d.engine, body)
		if expired(ctx) {
			err = ErrTimeout
		} else if len(b) == 0 {
			err = ErrMissing
		}
		if err != nil {
			log.Printf("decision core op=%s kind=%s", operation(q.Op), err)
			return p.Response{}, err
		}
	}
	r, err := validate(q, b)
	if err != nil {
		log.Printf("decision core op=%s kind=%s", operation(q.Op), err)
		return p.Response{}, err
	}
	return r, nil
}
