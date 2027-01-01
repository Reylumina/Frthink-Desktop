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
		header := collapsibleHeader{label: label, rotation: rotation, leading: opts.Leading}
		renderCollapsibleHeader(collapsibleHeaderView{
			context:  c,
			trigger:  parts.Trigger,
			header:   header,
			trailing: opts.Trailing,
		})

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

type collapsibleHeader struct {
	label    string
	rotation *ui.Animated
	leading  func()
}

type collapsibleHeaderView struct {
	context  *ui.Context
	trigger  ui.Element
	header   collapsibleHeader
	trailing func()
}

type collapsibleTrigger struct {
	context *ui.Context
	element ui.Element
	header  collapsibleHeader
	grow    bool
}

func renderCollapsibleHeader(view collapsibleHeaderView) {
	if view.trailing == nil {
		collapsibleTrigger{context: view.context, element: view.trigger, header: view.header}.build()
		return
	}
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(design.Space2),
	).Children(func() {
		collapsibleTrigger{context: view.context, element: view.trigger, header: view.header, grow: true}.build()
		ui.Row().Style(
			s.NoShrink(true),
			s.Align(s.Center),
		).Children(view.trailing)
	})
}

func (t collapsibleTrigger) build() {
	attrs := collapsibleTriggerStyle(t.context)
	if t.grow {
		attrs = append(attrs, s.Grow(1))
	} else {
		attrs = append(attrs, s.Width(s.Fill))
	}
	t.element.Label(t.header.label).Group().Style(attrs...)
	t.element.Children(func() {
		collapsibleChevron(t.context, t.header.rotation)
		if t.header.leading != nil {
			t.header.leading()
		}
		ui.Text(t.header.label).Style(
			s.FontSize(design.TypeUISize),
			s.LineHeight(design.TypeUILine),
			s.FontWeight(500),
			s.MaxLines(1),
			s.Grow(1),
			DeskStyle(t.context, func(p design.Palette) s.Attr {
				return s.TextColor(p.Ink)
			}),
		)
	})
}

func collapsibleTriggerStyle(c *ui.Context) []s.Attr {
	return []s.Attr{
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
	}
}

func collapsibleChevron(c *ui.Context, rotation *ui.Animated) {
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
