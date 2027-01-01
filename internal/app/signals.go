package app

import (
	"context"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/taskrun"
)

// slotTaskResult carries the outcome of a runSlotTask invocation back onto
// the UI thread.
type slotTaskResult[T any] struct {
	Run      uint64
	Value    T
	Err      error
	Current  bool
	Canceled bool
}

// runSlotTask starts a cancellable background task tracked by slot and the
// application's task registry, executes work off the UI thread, and delivers
// the result to onDone on the UI thread. Passing timeout > 0 uses
// slot.StartTimeout; otherwise slot.Start is used.
func runSlotTask[T any](
	a slotTaskHost,
	slot *taskrun.Slot,
	kind taskrun.Kind,
	label string,
	timeout time.Duration,
	work func(context.Context, uint64) (T, error),
	onDone func(slotTaskResult[T]),
) uint64 {
	parent := a.lifecycleContext()
	var (
		ctx    context.Context
		run    uint64
		cancel context.CancelFunc
	)
	if timeout > 0 {
		ctx, run, cancel = slot.StartTimeout(parent, timeout)
	} else {
		ctx, run, cancel = slot.Start(parent)
	}
	if tasks := a.taskRegistry(); tasks != nil && kind != "" {
		tasks.Start(kind, run, label)
		tasks.SetCancel(kind, run, cancel)
	}
	go func() {
		defer cancel()
		val, err := work(ctx, run)
		canceled := ctx.Err() == context.Canceled
		deliver := func() {
			current := slot.Current(run)
			if current {
				slot.Finish(run)
			}
			if onDone != nil {
				onDone(slotTaskResult[T]{
					Run:      run,
					Value:    val,
					Err:      err,
					Current:  current,
					Canceled: canceled,
				})
			}
		}
		a.Update(deliver)
	}()
	return run
}

// postSignal runs fn immediately on the UI thread, or posts it to the next UI
// frame when called from a background callback running inline for a headless
// test.
func (s *appLifecycleState) postSignal(fn func()) {
	if s.closed.Load() {
		return
	}
	if s.window == nil && s.uiCtx != nil && s.offUI.Load() > 0 {
		s.Update(fn)
		return
	}
	fn()
}

// writeSignal sets a UI signal from application code. A background callback
// running inline for a headless test queues the write for the next UI frame,
// so the reactive graph always runs on the UI goroutine.
type signalPoster interface {
	postSignal(func())
}

func writeSignal[T comparable](a signalPoster, sig *ui.Signal[T], v T) {
	if sig == nil {
		return
	}
	a.postSignal(func() {
		sig.Set(v)
	})
}

// bumpRevSignal increments a fine-grained revision signal without rebuilding
// the routed page. Safe to call from both UI handlers and worker goroutines.
func bumpRevSignal(a signalPoster, sig *ui.Signal[uint64]) {
	if sig == nil {
		return
	}
	a.postSignal(func() {
		sig.Set(sig.Peek() + 1)
	})
}

// syncSignal writes a changed persisted setting through an existing signal on
// the UI thread, leaving a nil signal for its lazily creating getter.
func syncSignal[T comparable](a signalPoster, slot **ui.Signal[T], value T) {
	if *slot == nil || (*slot).Peek() == value {
		return
	}
	writeSignal(a, *slot, value)
}
