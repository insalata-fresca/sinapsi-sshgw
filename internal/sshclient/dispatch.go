package sshclient

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

// ErrStartExpired means Dispatch.NotAfter passed before the command was sent.
var ErrStartExpired = errors.New("command start window expired")

// Dispatch guards the moment a command is sent.
type Dispatch struct {
	// NotAfter is the latest time to send the command. It covers the whole
	// setup: dial, handshake, channel open and Before. Zero sets no limit.
	NotAfter time.Time
	// Before runs once, on an open channel, right before the command is sent.
	// An error stops the command and is returned to the caller. The context
	// ends at NotAfter, and Before must return when it does.
	Before func(context.Context, ReadDisk) error
	// After runs on the same connection after an attempted command, even on
	// a failed exit. It is never called for an explicit exec refusal.
	After func(ReadDisk)
}

const (
	startPending uint32 = iota
	startDispatched
	startExpired
)

// start decides once between sending the command and letting its start window
// expire. The timer cancels ctx, which closes the connection, only if it wins.
type start struct {
	Dispatch
	ctx     context.Context
	state   atomic.Uint32
	refusal error
}

func newStart(parent context.Context, d Dispatch) (*start, func()) {
	ctx, cancel := context.WithCancel(parent)
	s := &start{Dispatch: d, ctx: ctx}
	if d.NotAfter.IsZero() {
		return s, cancel
	}
	timer := time.AfterFunc(time.Until(d.NotAfter), func() {
		if s.state.CompareAndSwap(startPending, startExpired) {
			cancel()
		}
	})
	return s, func() {
		timer.Stop()
		cancel()
	}
}

// check also reads the clock: the timer may be late, and it does not follow
// changes to the wall clock.
func (s *start) check() error {
	if !s.NotAfter.IsZero() && !time.Now().Before(s.NotAfter) {
		s.state.CompareAndSwap(startPending, startExpired)
	}
	if s.state.Load() == startExpired {
		return ErrStartExpired
	}
	return s.ctx.Err()
}

// before runs the hook without a connection deadline, which would otherwise
// end the connection under a slow hook. NotAfter and the caller still apply.
func (s *start) before(conn *connection, read ReadDisk) error {
	if s.Before == nil {
		return nil
	}
	if err := s.check(); err != nil {
		return err
	}
	if err := conn.setDeadline(time.Time{}); err != nil {
		return err
	}
	s.refusal = s.Before(s.ctx, read)
	return s.refusal
}

func (s *start) dispatch() error {
	if err := s.check(); err != nil {
		return err
	}
	if !s.state.CompareAndSwap(startPending, startDispatched) {
		return ErrStartExpired
	}
	return nil
}

func (s *start) dispatched() bool { return s.state.Load() == startDispatched }

// explain names the reason a command was not sent. It keeps the hook's own
// error, and turns a cancellation by the timer back into ErrStartExpired.
func (s *start) explain(err error) error {
	expired := s.state.Load() == startExpired
	switch {
	case s.refusal != nil && expired:
		return fmt.Errorf("%w: %w", ErrStartExpired, s.refusal)
	case s.refusal != nil:
		return s.refusal
	case expired && errors.Is(err, context.Canceled):
		return ErrStartExpired
	}
	return err
}
