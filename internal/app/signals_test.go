package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"frthink/internal/core/taskrun"
)

func TestRunSlotTaskCompletesAndFinishesSlot(t *testing.T) {
	var slot taskrun.Slot
	reg := taskrun.NewRegistry(nil)
	a := &App{tasks: reg}

	done := make(chan slotTaskResult[string], 1)
	var calledOnBg atomic.Bool
	run := runSlotTask(a, &slot, taskrun.KindCorpusExtract, "test extract", 0, func(ctx context.Context, r uint64) (string, error) {
		calledOnBg.Store(true)
		if !slot.Current(r) {
			return "", errors.New("expected run to be current in worker")
		}
		return "ok", nil
	}, func(res slotTaskResult[string]) {
		done <- res
	})

	select {
	case res := <-done:
		if !calledOnBg.Load() {
			t.Fatal("expected work to execute")
		}
		if res.Run != run {
			t.Fatalf("got run %d, want %d", res.Run, run)
		}
		if !res.Current || res.Canceled || res.Err != nil || res.Value != "ok" {
			t.Fatalf("unexpected result: %+v", res)
		}
		if slot.Active() {
			t.Fatal("expected slot to be finished after onDone delivery")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for runSlotTask")
	}
}

func TestRunSlotTaskCancelAndDropStale(t *testing.T) {
	var slot taskrun.Slot
	a := &App{tasks: taskrun.NewRegistry(nil)}

	started1 := make(chan struct{})
	release1 := make(chan struct{})
	done1 := make(chan slotTaskResult[string], 1)
	done2 := make(chan slotTaskResult[string], 1)

	run1 := runSlotTask(a, &slot, taskrun.KindLongTermRules, "run1", 0, func(ctx context.Context, _ uint64) (string, error) {
		close(started1)
		<-ctx.Done()
		<-release1
		return "stale", ctx.Err()
	}, func(res slotTaskResult[string]) {
		done1 <- res
	})

	<-started1

	run2 := runSlotTask(a, &slot, taskrun.KindLongTermRules, "run2", 5*time.Second, func(ctx context.Context, _ uint64) (string, error) {
		return "fresh", nil
	}, func(res slotTaskResult[string]) {
		done2 <- res
	})

	if run2 == run1 {
		t.Fatalf("expected distinct run ids, both %d", run1)
	}
	close(release1)

	var res1, res2 slotTaskResult[string]
	for range 2 {
		select {
		case res1 = <-done1:
		case res2 = <-done2:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for overlapping runSlotTask calls")
		}
	}

	if res1.Current {
		t.Fatalf("expected first run to be stale, got %+v", res1)
	}
	if !res1.Canceled {
		t.Fatalf("expected first run to observe cancellation, got %+v", res1)
	}
	if !res2.Current || res2.Canceled || res2.Err != nil || res2.Value != "fresh" {
		t.Fatalf("expected second run to succeed as current, got %+v", res2)
	}
	if slot.Active() {
		t.Fatal("expected slot to be inactive after both runs finished")
	}
}
