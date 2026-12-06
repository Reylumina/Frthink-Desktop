// Package kit provides shared, desk-styled native MyGo UI components built
// on top of MyGo's base primitives and internal/design tokens. Both internal/app
// and internal/filedialog consume these helpers so controls stay consistent
// across every window and dialog.
package kit

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Motion tokens shared across all surfaces and dialogs.
var (
	MotionHover = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond, Bounce: 0.0}},
		Colors:    true,
		Shadows:   true,
	}
	MotionPress = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 200 * time.Millisecond, Bounce: 0.06}},
		Colors:    true,
		Shadows:   true,
	}
	MotionSurface = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.0}},
		Colors:    true,
		Shadows:   true,
	}
	MotionSwitch = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.08}},
		Colors:    true,
		Shadows:   true,
		Position:  true,
	}
	MotionOverlay = ui.ElementTransition{
		Animation:    &ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.04}},
		ExitDuration: 120 * time.Millisecond,
		ExitEase:     ui.EaseIn,
		Colors:       true,
		Shadows:      true,
		Enter:        &ui.Motion{Y: 4, Opacity: 0, Scale: 0.985},
		Exit:         &ui.Motion{Y: 2, Opacity: 0, Scale: 0.99},
	}
	MotionTabSwap = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 200 * time.Millisecond, Bounce: 0.0}},
		Colors:    true,
		Enter:     &ui.Motion{Opacity: 0},
	}
	MotionCollapse = ui.ElementTransition{
		Animation:    &ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.0}},
		ExitDuration: 160 * time.Millisecond,
		ExitEase:     ui.EaseIn,
		Enter:        &ui.Motion{Collapse: true, Opacity: 0},
		Exit:         &ui.Motion{Collapse: true, Opacity: 0},
	}
	SpringRoute  = ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0.0}}
	SpringSheet  = ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.06}}
	MotionScroll = ui.Animation{Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.0}}
)
