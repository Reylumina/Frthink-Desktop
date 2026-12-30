// Package taskrun provides zero-UI background task lifetime tracking and an
// observable registry of active and recent task states.
package taskrun

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// Slot owns the lifetime of one background operation: a cancel func for the
// current run, a monotonic run id so stale callbacks can be ignored, and the
// running flag callers observe.
type Slot struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	run     atomic.Uint64
	running atomic.Bool
}

// Start cancels any previous run and begins a new one derived from parent.
// The returned cancel func is safe to defer in the worker goroutine.
func (s *Slot) Start(parent context.Context) (context.Context, uint64, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	run := s.Begin(cancel)
	return ctx, run, cancel
}

// StartTimeout cancels any previous run and begins a new one derived from
// parent with the given timeout. The returned cancel func is safe to defer in
// the worker goroutine.
func (s *Slot) StartTimeout(parent context.Context, timeout time.Duration) (context.Context, uint64, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	run := s.Begin(cancel)
	return ctx, run, cancel
}

// Begin records an already derived context cancel func as the active run.
// Any previous run's cancel func is invoked outside the lock.
func (s *Slot) Begin(cancel context.CancelFunc) uint64 {
	s.mu.Lock()
	previous := s.cancel
	s.cancel = cancel
	run := s.run.Add(1)
	s.running.Store(true)
	s.mu.Unlock()
	if previous != nil {
		previous()
	}
	return run
}

// Stop cancels the active run, advances the run id so late callbacks are
// ignored, and clears the running flag.
func (s *Slot) Stop() {
	s.mu.Lock()
	cancel := s.cancel
	s.cancel = nil
	s.run.Add(1)
	s.running.Store(false)
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// Current reports whether run is still the active run.
func (s *Slot) Current(run uint64) bool {
	return s.running.Load() && s.run.Load() == run
}

// Active reports whether a run is in flight.
func (s *Slot) Active() bool {
	return s.running.Load()
}

// Finish releases the resources of run when it is still current. It reports
// whether the run was current.
func (s *Slot) Finish(run uint64) bool {
	s.mu.Lock()
	if s.run.Load() != run || !s.running.Load() {
		s.mu.Unlock()
		return false
	}
	cancel := s.cancel
	s.cancel = nil
	s.running.Store(false)
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return true
}
