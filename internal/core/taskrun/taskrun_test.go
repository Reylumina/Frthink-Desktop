package taskrun

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSlotLifecycleAndSupersede(t *testing.T) {
	var slot Slot
	if slot.Active() {
		t.Fatal("new slot should not be active")
	}

	ctx1, run1, cancel1 := slot.Start(t.Context())
	defer cancel1()
	if !slot.Active() || !slot.Current(run1) {
		t.Fatal("expected run1 to be active and current")
	}

	var prevCanceled atomic.Bool
	run2 := slot.Begin(func() { prevCanceled.Store(true) })
	if run2 <= run1 {
		t.Fatalf("expected monotonic run ids, got run1=%d run2=%d", run1, run2)
	}
	if ctx1.Err() != context.Canceled {
		t.Fatalf("expected run1 context to be canceled, got %v", ctx1.Err())
	}
	if slot.Current(run1) || !slot.Current(run2) {
		t.Fatal("expected only run2 to be current")
	}
	if slot.Finish(run1) {
		t.Fatal("Finish must return false for stale run1")
	}

	slot.Stop()
	if !prevCanceled.Load() {
		t.Fatal("expected Stop to invoke run2 cancel func")
	}
	if slot.Active() || slot.Current(run2) {
		t.Fatal("expected Stop to deactivate run2")
	}
	if slot.Finish(run2) {
		t.Fatal("Finish must return false after Stop")
	}
}

func TestSlotStartTimeoutAndFinish(t *testing.T) {
	var slot Slot
	ctx, run, cancel := slot.StartTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		t.Fatal("expected StartTimeout context to have a deadline")
	}
	if !slot.Current(run) {
		t.Fatal("expected timed run to be current")
	}
	if !slot.Finish(run) {
		t.Fatal("expected Finish to succeed for current run")
	}
	if slot.Active() || slot.Current(run) {
		t.Fatal("expected slot inactive after Finish")
	}
	if ctx.Err() != context.Canceled {
		t.Fatalf("expected Finish to cancel context, got %v", ctx.Err())
	}
	if slot.Finish(run) {
		t.Fatal("second Finish must return false")
	}
}

func TestSlotConcurrentReads(t *testing.T) {
	var slot Slot
	var wg sync.WaitGroup
	done := make(chan struct{})
	for range 4 {
		wg.Go(func() {
			for {
				select {
				case <-done:
					return
				default:
					_ = slot.Active()
					_ = slot.Current(1)
				}
			}
		})
	}
	for range 50 {
		_, run, cancel := slot.Start(t.Context())
		_ = slot.Current(run)
		slot.Finish(run)
		cancel()
	}
	close(done)
	wg.Wait()
}

func TestRegistryLifecycleAndStaleRuns(t *testing.T) {
	var changes atomic.Int32
	var reg *Registry
	reg = NewRegistry(func() {
		changes.Add(1)
		// Calling back into Registry must not deadlock.
		_ = reg.ActiveCount()
		_ = reg.Snapshot()
	})

	reg.Start(KindWorldRefresh, 1, "刷新")
	if reg.ActiveCount() != 1 {
		t.Fatalf("ActiveCount = %d, want 1", reg.ActiveCount())
	}
	reg.Progress(KindWorldRefresh, 1, 2, 5, "extract", "正在提取")
	reg.Progress(KindWorldRefresh, 99, 4, 5, "stale", "ignored")
	reg.Complete(KindWorldRefresh, 99, "stale")
	reg.Fail(KindWorldRefresh, 99, "stale error")
	reg.Cancel(KindWorldRefresh, 99)

	snap := reg.Snapshot()
	if len(snap) != 1 {
		t.Fatalf("len(Snapshot) = %d, want 1", len(snap))
	}
	if snap[0].Status != StatusRunning || snap[0].Done != 2 || snap[0].Total != 5 || snap[0].Stage != "extract" || snap[0].Message != "正在提取" {
		t.Fatalf("unexpected entry after stale calls: %+v", snap[0])
	}

	// Mutating snapshot must not affect internal state.
	snap[0].Message = "mutated"
	if got := reg.Snapshot()[0].Message; got != "正在提取" {
		t.Fatalf("snapshot mutation leaked into registry: %q", got)
	}

	reg.Complete(KindWorldRefresh, 1, "done")
	if reg.ActiveCount() != 0 {
		t.Fatalf("ActiveCount after Complete = %d, want 0", reg.ActiveCount())
	}
	if got := reg.Snapshot()[0]; got.Status != StatusCompleted || got.Message != "done" {
		t.Fatalf("unexpected completed entry: %+v", got)
	}

	reg.Start(KindDistillation, 2, "重型蒸馏")
	reg.Fail(KindDistillation, 2, "boom")
	if got := reg.Snapshot()[0]; got.Kind != KindDistillation || got.Status != StatusFailed || got.Err != "boom" {
		t.Fatalf("unexpected failed entry: %+v", got)
	}

	reg.Start(KindCorpusExtract, 3, "语料提取")
	reg.Cancel(KindCorpusExtract, 0)
	if reg.ActiveCount() != 0 {
		t.Fatalf("ActiveCount after Cancel(0) = %d, want 0", reg.ActiveCount())
	}

	// Verify deterministic ordering by Kind and Summary counts.
	sum := reg.Summary()
	if sum.Active != 0 || sum.Failed != 1 || sum.Finished != 3 {
		t.Fatalf("Summary counts = (active=%d failed=%d finished=%d), want (0, 1, 3)", sum.Active, sum.Failed, sum.Finished)
	}
	order := sum.Entries
	if len(order) != 3 ||
		order[0].Kind != KindCorpusExtract ||
		order[1].Kind != KindDistillation ||
		order[2].Kind != KindWorldRefresh {
		t.Fatalf("unexpected snapshot ordering: %+v", order)
	}
	if changes.Load() != 7 {
		t.Fatalf("onChange count = %d, want 7", changes.Load())
	}
}

func TestRegistrySetCancelRequestCancelAndClearFinished(t *testing.T) {
	var changes atomic.Int32
	var canceled atomic.Int32
	var reg *Registry
	reg = NewRegistry(func() {
		changes.Add(1)
		_ = reg.ActiveCount()
	})

	reg.Start(KindDistillation, 1, "重型蒸馏")
	if got := reg.Snapshot()[0]; got.CanCancel {
		t.Fatal("expected CanCancel=false before SetCancel")
	}

	// Stale run id ignored.
	reg.SetCancel(KindDistillation, 99, func() { canceled.Add(1) })
	if got := reg.Snapshot()[0]; got.CanCancel {
		t.Fatal("expected stale SetCancel to be ignored")
	}

	reg.SetCancel(KindDistillation, 1, func() {
		// Calling back into Registry inside cancel callback must not deadlock.
		_ = reg.Snapshot()
		canceled.Add(1)
	})
	if got := reg.Snapshot()[0]; !got.CanCancel {
		t.Fatal("expected CanCancel=true after SetCancel")
	}

	// Stale RequestCancel must return false and not invoke callback.
	if reg.RequestCancel(KindDistillation, 99) {
		t.Fatal("expected stale RequestCancel to return false")
	}
	if canceled.Load() != 0 {
		t.Fatalf("canceled = %d, want 0", canceled.Load())
	}

	if !reg.RequestCancel(KindDistillation, 1) {
		t.Fatal("expected RequestCancel to return true")
	}
	if canceled.Load() != 1 {
		t.Fatalf("canceled = %d, want 1", canceled.Load())
	}
	if got := reg.Snapshot()[0]; got.Status != StatusCanceled || got.CanCancel {
		t.Fatalf("unexpected entry after RequestCancel: %+v", got)
	}

	// Calling RequestCancel again on non-running entry returns false.
	if reg.RequestCancel(KindDistillation, 1) {
		t.Fatal("expected second RequestCancel to return false")
	}

	// ClearFinished removes non-running entries while keeping running ones.
	reg.Start(KindTranslation, 2, "全文翻译")
	reg.Start(KindRewrite, 3, "改写选中正文")
	reg.Complete(KindRewrite, 3, "done")
	before := changes.Load()
	removed := reg.ClearFinished()
	if removed != 2 {
		t.Fatalf("ClearFinished() = %d, want 2", removed)
	}
	if changes.Load() != before+1 {
		t.Fatalf("expected onChange to fire once on ClearFinished, before=%d after=%d", before, changes.Load())
	}
	snap := reg.Snapshot()
	if len(snap) != 1 || snap[0].Kind != KindTranslation || snap[0].Status != StatusRunning {
		t.Fatalf("unexpected snapshot after ClearFinished: %+v", snap)
	}
	if got := reg.ClearFinished(); got != 0 {
		t.Fatalf("second ClearFinished() = %d, want 0", got)
	}
}
