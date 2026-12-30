package workspace

import (
	"sync"
	"sync/atomic"
)

// CoalescedWriter runs one background writer at a time and keeps at most one
// waiting item. New items merge into that pending slot so a slow write cannot
// build up a queue of stale snapshots. Monotonic sequence numbers let a write
// callback recheck IsCurrent under its own write lock before touching disk.
type CoalescedWriter[T any] struct {
	mu sync.Mutex

	seq atomic.Uint64

	pending      T
	pendingSeq   uint64
	pendingWrite func(seq uint64, item T)
	hasPending   bool
	draining     bool
}

// NextSeq advances and returns the writer's monotonic sequence number.
func (w *CoalescedWriter[T]) NextSeq() uint64 {
	return w.seq.Add(1)
}

// CancelPending advances the sequence and drops any waiting item. An in-flight
// write observes the new sequence through IsCurrent and skips its stale data.
func (w *CoalescedWriter[T]) CancelPending() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	seq := w.NextSeq()
	var zero T
	w.pending = zero
	w.pendingSeq = 0
	w.pendingWrite = nil
	w.hasPending = false
	return seq
}

// Invalidate is an alias for CancelPending.
func (w *CoalescedWriter[T]) Invalidate() uint64 {
	return w.CancelPending()
}

// IsCurrent reports whether seq is still the newest sequence. Write callbacks
// call it while holding their domain write lock so a synchronous save that
// invalidated the sequence cannot be overwritten by a stale snapshot.
func (w *CoalescedWriter[T]) IsCurrent(seq uint64) bool {
	return w.seq.Load() == seq
}

// UpdatePending mutates the waiting item without changing its sequence and
// reports whether a pending item existed.
func (w *CoalescedWriter[T]) UpdatePending(update func(*T)) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.hasPending {
		return false
	}
	update(&w.pending)
	return true
}

// Enqueue stores item as the newest pending write, merging it with an already
// waiting item when merge is non-nil, and starts the single draining goroutine
// if none is active. The write callback receives the pending item's sequence
// and should check IsCurrent under its domain write lock.
func (w *CoalescedWriter[T]) Enqueue(item T, merge func(prev, next T) T, write func(seq uint64, item T)) {
	w.mu.Lock()
	seq := w.NextSeq()
	if w.hasPending && merge != nil {
		w.pending = merge(w.pending, item)
	} else {
		w.pending = item
	}
	w.pendingSeq = seq
	w.pendingWrite = write
	w.hasPending = true
	start := !w.draining
	if start {
		w.draining = true
	}
	w.mu.Unlock()
	if start {
		go w.drain()
	}
}

func (w *CoalescedWriter[T]) drain() {
	for {
		w.mu.Lock()
		if !w.hasPending {
			w.draining = false
			w.mu.Unlock()
			return
		}
		seq := w.pendingSeq
		item := w.pending
		write := w.pendingWrite
		var zero T
		w.pending = zero
		w.pendingSeq = 0
		w.pendingWrite = nil
		w.hasPending = false
		w.mu.Unlock()

		if write != nil && w.IsCurrent(seq) {
			write(seq, item)
		}
	}
}

// Idle reports whether no write is in flight and no item is waiting.
func (w *CoalescedWriter[T]) Idle() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return !w.hasPending && !w.draining
}
