// Package kit provides shared, desk-styled native MyGo UI components built
// on top of MyGo's base primitives and internal/design tokens. internal/app,
// internal/filedialog and the setup program consume these helpers so controls
// stay consistent across every window and dialog.
package kit

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func spring(duration time.Duration, bounce float64) ui.Animation {
	return ui.Animation{
		Spring: ui.SpringOptions{Duration: duration, Bounce: bounce},
	}
}

// Motion tokens shared across all surfaces and dialogs.
var (
	MotionHover = s.Of(ui.Animate(&ui.Transition{
		Animation: spring(160*time.Millisecond, 0),
		Colors:    true,
		Shadow:    true,
	}))
	MotionPress = s.Of(ui.Animate(&ui.Transition{
		Animation: spring(200*time.Millisecond, 0.06),
		Colors:    true,
		Shadow:    true,
	}))
	MotionSurface = s.Of(ui.Animate(&ui.Transition{
		Animation: spring(220*time.Millisecond, 0),
		Colors:    true,
		Shadow:    true,
	}))
	MotionSwitch = s.Of(ui.Animate(&ui.Transition{
		Animation: spring(260*time.Millisecond, 0.08),
		Colors:    true,
		Shadow:    true,
		Position:  true,
	}))
	MotionOverlay = s.Of(
		ui.Animate(&ui.Transition{
			Animation:    spring(120*time.Millisecond, 0),
			ExitDuration: 70 * time.Millisecond,
			ExitEase:     ui.EaseIn,
			Colors:       true,
			Opacity:      true,
			Shadow:       true,
			Pose:         true,
		}),
		s.Enter(s.Y(2), s.Opacity(0), s.Scale(0.99)),
		s.Exit(s.Y(1), s.Opacity(0), s.Scale(0.995)),
	)
	MotionTabSwap = s.Of(
		ui.Animate(&ui.Transition{
			Animation: spring(200*time.Millisecond, 0),
			Colors:    true,
			Opacity:   true,
		}),
		s.Enter(s.Opacity(0)),
	)
	MotionCollapse = s.Of(
		ui.Animate(&ui.Transition{
			Animation:    spring(260*time.Millisecond, 0),
			ExitDuration: 160 * time.Millisecond,
			ExitEase:     ui.EaseIn,
			Opacity:      true,
			Pose:         true,
			Size:         true,
		}),
		s.Enter(s.Collapse(true), s.Opacity(0)),
		s.Exit(s.Collapse(true), s.Opacity(0)),
	)
	SpringSheet  = spring(280*time.Millisecond, 0.06)
	MotionScroll = spring(260*time.Millisecond, 0)

	motionSheet = ui.Animate(&ui.Transition{
		Animation: SpringSheet,
		Colors:    true,
		Opacity:   true,
		Shadow:    true,
		Pose:      true,
	})
)
