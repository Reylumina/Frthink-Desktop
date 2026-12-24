package kit

// Ported and rewritten from Onevra (MIT, https://github.com/oneo-me/onevra).

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// CollapsibleOptions adds optional content around the disclosure label.
// Leading sits inside the trigger before the label and toggles the panel;
// Trailing sits at the end of the header outside the trigger.
type CollapsibleOptions struct {
	Leading  func()
	Trailing func()
}

// Collapsible renders an animated disclosure controlled by open. The trigger
// keeps MyGo's RoleDisclosure semantics, toggles on click, Enter and Space, and
// rotates its chevron smoothly between closed and open states.
func Collapsible(label string, open *ui.Signal[bool], body func(), options ...CollapsibleOptions) ui.Element {
	if open == nil {
		panic("kit.Collapsible: open signal must not be nil")
	}
	var opts CollapsibleOptions
	if len(options) > 0 {
		opts = options[0]
	}
	c := ui.Current()
	root := ui.Column().Style(
		s.Width(s.Fill),
		s.NoShrink(true),
	)
	root.Children(func() {
		parts := ui.CollapsibleBase(open)
		rotation := ui.AnimateTo(func() float32 {
			if open.Get() {
				return 90
			}
			return 0
		}, ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut})

		chevron := func() {
			ui.Box().Style(
				s.Width(16),
				s.Height(16),
				s.NoShrink(true),
				s.Align(s.Center),
				s.Justify(s.Center),
				ui.LivePose(ui.AnimatedPose{Rotate: rotation}),
			).Children(func() {
				ui.Icon(IconChevronRight).Style(
					s.Width(16),
					s.Height(16),
					DeskStyle(c, func(p design.Palette) s.Attr {
						return s.Of(
							s.TextColor(p.InkMuted),
							s.GroupHover(s.TextColor(p.Ink)),
						)
					}),
				)
			})
		}

		buildTrigger := func(grow bool) {
			trigger := parts.Trigger.Label(label).Group().Style(
				s.Height(design.ControlHeight),
				s.Padding(0, design.Space2),
				s.Gap(design.Space2),
				s.Radius(design.RadiusTight),
				s.Align(s.Center),
				s.Justify(s.Start),
				s.MinWidth(0),
				s.Cursor(s.CursorPointer),
				MotionHover,
				DeskStyle(c, func(p design.Palette) s.Attr {
					return s.Of(
						s.Background(s.Transparent),
						s.Hover(s.Background(p.Hover)),
						s.Pressed(s.Background(p.Pressed)),
					)
				}),
			)
			if grow {
				trigger.Style(s.Grow(1))
			} else {
				trigger.Style(s.Width(s.Fill))
			}
			trigger.Children(func() {
				chevron()
				if opts.Leading != nil {
					opts.Leading()
				}
				ui.Text(label).Style(
					s.FontSize(design.TypeUISize),
					s.LineHeight(design.TypeUILine),
					s.FontWeight(500),
					s.MaxLines(1),
					s.Grow(1),
					DeskStyle(c, func(p design.Palette) s.Attr {
						return s.TextColor(p.Ink)
					}),
				)
			})
		}

		if opts.Trailing == nil {
			buildTrigger(false)
		} else {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Gap(design.Space2),
			).Children(func() {
				buildTrigger(true)
				ui.Row().Style(
					s.NoShrink(true),
					s.Align(s.Center),
				).Children(opts.Trailing)
			})
		}

		parts.Panel(func(panel ui.Element) {
			panel.Style(
				s.Padding(0, 0, design.Space1, design.Space5),
				s.Gap(design.Space2),
				MotionCollapse,
			).Children(func() {
				if body != nil {
					body()
				}
			})
		})
	})
	return root
}
