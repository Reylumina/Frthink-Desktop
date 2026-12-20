package app

import (
	"context"
	"sync"
	"sync/atomic"
)

// bgTask owns the lifetime of one background operation: a cancel func for the
// current run, a monotonic run id so stale callbacks can be ignored, and the
// running flag the UI renders. All methods except current are called on the UI
// thread.
type bgTask struct {
	mu      sync.Mutex
	cancel  context.CancelFunc
	run     atomic.Uint64
	running atomic.Bool
}

// start cancels any previous run and begins a new one derived from parent.
// The returned cancel func is safe to defer in the worker goroutine.
func (t *bgTask) start(parent context.Context) (context.Context, uint64, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	run := t.begin(cancel)
	return ctx, run, cancel
}

// begin records an already derived context and cancel func as the active run.
func (t *bgTask) begin(cancel context.CancelFunc) uint64 {
	t.mu.Lock()
	previous := t.cancel
	t.cancel = cancel
	run := t.run.Add(1)
	t.running.Store(true)
	t.mu.Unlock()
	if previous != nil {
		previous()
	}
	return run
}

// stop cancels the active run, advances the run id so late callbacks are
// ignored, and clears the running flag.
func (t *bgTask) stop() {
	t.mu.Lock()
	cancel := t.cancel
	t.cancel = nil
	t.run.Add(1)
	t.running.Store(false)
	t.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// current reports whether run is still the active run.
func (t *bgTask) current(run uint64) bool {
	return t.running.Load() && t.run.Load() == run
}

// active reports whether a run is in flight.
func (t *bgTask) active() bool {
	return t.running.Load()
}

// finish releases the resources of run when it is still current. It reports
// whether the run was current.
func (t *bgTask) finish(run uint64) bool {
	t.mu.Lock()
	if t.run.Load() != run || !t.running.Load() {
		t.mu.Unlock()
		return false
	}
	cancel := t.cancel
	t.cancel = nil
	t.running.Store(false)
	t.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return true
}
