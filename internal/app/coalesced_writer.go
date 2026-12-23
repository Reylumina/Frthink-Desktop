package app

import (
	"sync"
	"sync/atomic"
)

// coalescedWriter runs one background writer at a time and keeps at most one
// waiting item. New items merge into that pending slot so a slow write cannot
// build up a queue of stale snapshots. Monotonic sequence numbers let a write
// callback recheck isCurrent under its own write lock before touching disk.
type coalescedWriter[T any] struct {
	mu sync.Mutex

	seq atomic.Uint64

	pending      T
	pendingSeq   uint64
	pendingWrite func(seq uint64, item T)
	hasPending   bool
	draining     bool
}

// nextSeq advances and returns the writer's monotonic sequence number.
func (w *coalescedWriter[T]) nextSeq() uint64 {
	return w.seq.Add(1)
}

// invalidate advances the sequence and drops any waiting item. An in-flight
// write observes the new sequence through isCurrent and skips its stale data.
func (w *coalescedWriter[T]) invalidate() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	seq := w.nextSeq()
	var zero T
	w.pending = zero
	w.pendingSeq = 0
	w.pendingWrite = nil
	w.hasPending = false
	return seq
}

// isCurrent reports whether seq is still the newest sequence. Write callbacks
// call it while holding their domain write lock so a synchronous save that
// invalidated the sequence cannot be overwritten by a stale snapshot.
func (w *coalescedWriter[T]) isCurrent(seq uint64) bool {
	return w.seq.Load() == seq
}

// updatePending mutates the waiting item without changing its sequence and
// reports whether a pending item existed.
func (w *coalescedWriter[T]) updatePending(update func(*T)) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.hasPending {
		return false
	}
	update(&w.pending)
	return true
}

// enqueue stores item as the newest pending write, merging it with an already
// waiting item when merge is non-nil, and starts the single draining goroutine
// if none is active. The write callback receives the pending item's sequence
// and should check isCurrent under its domain write lock.
func (w *coalescedWriter[T]) enqueue(item T, merge func(prev, next T) T, write func(seq uint64, item T)) {
	w.mu.Lock()
	seq := w.nextSeq()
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

func (w *coalescedWriter[T]) drain() {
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

		if write != nil && w.isCurrent(seq) {
			write(seq, item)
		}
	}
}

// idle reports whether no write is in flight and no item is waiting.
func (w *coalescedWriter[T]) idle() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return !w.hasPending && !w.draining
}
