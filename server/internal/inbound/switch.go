package inbound

import (
	"context"
	"sync"
	"time"
)

// Switch is the mailbox email to task reads, which an admin can change while
// Mila runs (Settings, Admin, Email): the reader in use is stopped and the
// new one started, or none, which turns email to task off.
type Switch struct {
	mu      sync.Mutex
	ctx     context.Context
	cur     *running
	pending *Reader
}

type running struct {
	r      *Reader
	cancel context.CancelFunc
	done   chan struct{}
}

// stopWait is how long Use waits for a reader to stop before starting the
// next: a check cut short ends at once, though a message being written as a
// task finishes first. Delivering one twice makes one task, so the next may
// start meanwhile.
const stopWait = 15 * time.Second

// NewSwitch starts with r in use, or none.
func NewSwitch(r *Reader) *Switch { return &Switch{pending: r} }

// Run reads the mailbox in use until ctx ends, then stops it and returns once
// it has stopped.
func (s *Switch) Run(ctx context.Context) {
	s.mu.Lock()
	s.ctx = ctx
	s.start(s.pending)
	s.pending = nil
	s.mu.Unlock()
	<-ctx.Done()
	s.mu.Lock()
	cur := s.cur
	s.cur = nil
	s.mu.Unlock()
	if cur != nil {
		cur.cancel()
		<-cur.done
	}
}

// Use stops the reader in use and starts r, or none.
func (s *Switch) Use(r *Reader) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx == nil {
		s.pending = r // Run starts it.
		return
	}
	if s.ctx.Err() != nil {
		return
	}
	if cur := s.cur; cur != nil {
		s.cur = nil
		cur.cancel()
		select {
		case <-cur.done:
		case <-time.After(stopWait):
		}
	}
	s.start(r)
}

// start runs r, with s.mu held.
func (s *Switch) start(r *Reader) {
	if r == nil {
		return
	}
	ctx, cancel := context.WithCancel(s.ctx)
	cur := &running{r: r, cancel: cancel, done: make(chan struct{})}
	s.cur = cur
	go func() {
		defer close(cur.done)
		r.Run(ctx)
	}()
}

// Current is the reader in use, or nil when email to task is off.
func (s *Switch) Current() *Reader {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx == nil {
		return s.pending
	}
	if s.cur == nil {
		return nil
	}
	return s.cur.r
}

// Status says how the reader in use last checked, and whether one is in use.
func (s *Switch) Status() (Status, bool) {
	r := s.Current()
	if r == nil {
		return Status{}, false
	}
	return r.Status(), true
}

// Microsoft is how the reader in use signs in to a Microsoft mailbox, or nil.
func (r *Reader) Microsoft() *Microsoft { return r.ms }
