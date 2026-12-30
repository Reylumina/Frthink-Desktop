package app

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"frthink/internal/engine/workspace"
)

func waitCoalescedIdle[T any](t *testing.T, w *workspace.CoalescedWriter[T]) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !w.Idle() {
		if time.Now().After(deadline) {
			t.Fatal("coalesced writer did not become idle")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestCoalescedWriterCoalescesPendingWrites(t *testing.T) {
	type batch struct {
		name  string
		count int
	}
	var w workspace.CoalescedWriter[batch]
	started := make(chan struct{})
	release := make(chan struct{})
	var mu sync.Mutex
	var writes []batch
	write := func(_ uint64, item batch) {
		if item.name == "first" {
			close(started)
			<-release
		}
		mu.Lock()
		writes = append(writes, item)
		mu.Unlock()
	}
	merge := func(prev, next batch) batch {
		return batch{name: next.name, count: prev.count + next.count}
	}

	w.Enqueue(batch{name: "first", count: 1}, merge, write)
	<-started
	w.Enqueue(batch{name: "second", count: 1}, merge, write)
	w.Enqueue(batch{name: "third", count: 1}, merge, write)
	close(release)
	waitCoalescedIdle(t, &w)

	mu.Lock()
	defer mu.Unlock()
	if len(writes) != 2 {
		t.Fatalf("writes = %+v, want the in-flight write and one coalesced write", writes)
	}
	if writes[0].name != "first" || writes[0].count != 1 {
		t.Fatalf("first write = %+v", writes[0])
	}
	if writes[1].name != "third" || writes[1].count != 2 {
		t.Fatalf("coalesced write = %+v, want third with both waiting items", writes[1])
	}
}

func TestCoalescedWriterInvalidateDropsPendingAndSkipsStale(t *testing.T) {
	var w workspace.CoalescedWriter[int]
	started := make(chan struct{})
	release := make(chan struct{})
	var written atomic.Int64
	write := func(seq uint64, item int) {
		if item == 1 {
			close(started)
			<-release
		}
		if w.IsCurrent(seq) {
			written.Add(int64(item))
		}
	}

	w.Enqueue(1, nil, write)
	<-started
	w.Enqueue(2, nil, write)
	seq := w.Invalidate()
	if w.IsCurrent(seq) != true {
		t.Fatal("invalidate returned a stale sequence")
	}
	close(release)
	waitCoalescedIdle(t, &w)

	if got := written.Load(); got != 0 {
		t.Fatalf("stale writes = %d, want none", got)
	}
}

func TestCoalescedWriterChecksCurrentInsideWriteLock(t *testing.T) {
	var w workspace.CoalescedWriter[int]
	var domainMu sync.Mutex
	started := make(chan struct{})
	var written atomic.Int64
	write := func(seq uint64, item int) {
		if item == 1 {
			close(started)
		}
		domainMu.Lock()
		if w.IsCurrent(seq) {
			written.Add(int64(item))
		}
		domainMu.Unlock()
	}

	domainMu.Lock()
	w.Enqueue(1, nil, write)
	<-started
	w.Invalidate()
	w.Enqueue(3, nil, write)
	domainMu.Unlock()
	waitCoalescedIdle(t, &w)

	if got := written.Load(); got != 3 {
		t.Fatalf("written = %d, want only the post-invalidate item", got)
	}
}

func TestCoalescedWriterConcurrentEnqueue(t *testing.T) {
	const workers = 64
	const perWorker = 8

	var w workspace.CoalescedWriter[int]
	started := make(chan struct{})
	release := make(chan struct{})
	var startOnce sync.Once
	var total atomic.Int64
	write := func(seq uint64, item int) {
		startOnce.Do(func() {
			close(started)
			<-release
		})
		if w.IsCurrent(seq) {
			total.Add(int64(item))
		}
	}
	merge := func(prev, next int) int { return prev + next }

	w.Enqueue(1, merge, write)
	<-started

	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range perWorker {
				w.Enqueue(1, merge, write)
			}
		})
	}
	wg.Wait()
	close(release)
	waitCoalescedIdle(t, &w)

	// The first callback is already in flight when the concurrent enqueues
	// advance the sequence, so only the coalesced pending batch is current.
	if got, want := total.Load(), int64(workers*perWorker); got != want {
		t.Fatalf("total merged items = %d, want %d", got, want)
	}
}

func TestCoalescedWriterConcurrentEnqueueAndInvalidate(t *testing.T) {
	var w workspace.CoalescedWriter[int]
	var written atomic.Int64
	write := func(seq uint64, item int) {
		if w.IsCurrent(seq) {
			written.Add(int64(item))
		}
	}
	merge := func(prev, next int) int { return prev + next }

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for i := range 100 {
				if i%13 == 0 {
					w.Invalidate()
					continue
				}
				w.Enqueue(1, merge, write)
			}
		})
	}
	wg.Wait()
	waitCoalescedIdle(t, &w)
	if w.Idle() != true {
		t.Fatal("writer is not idle after concurrent enqueues")
	}
}

func TestCoalescedWriterSequencesAdvance(t *testing.T) {
	var w workspace.CoalescedWriter[int]
	if got := w.NextSeq(); got != 1 {
		t.Fatalf("first sequence = %d, want 1", got)
	}
	started := make(chan struct{})
	release := make(chan struct{})
	w.Enqueue(10, nil, func(seq uint64, item int) {
		if seq != 2 || item != 10 {
			t.Errorf("write = (%d, %d), want (2, 10)", seq, item)
		}
		close(started)
		<-release
	})
	<-started
	if got := w.Invalidate(); got != 3 {
		t.Fatalf("invalidate sequence = %d, want 3", got)
	}
	close(release)
	waitCoalescedIdle(t, &w)
	if got := w.NextSeq(); got != 4 {
		t.Fatalf("final sequence = %d, want 4", got)
	}
}
