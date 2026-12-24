package kit

// Ported and rewritten from Onevra (MIT, https://github.com/oneo-me/onevra).

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

const (
	// HoldToConfirmDefaultDuration is the hold time when Duration is zero.
	HoldToConfirmDefaultDuration = 1200 * time.Millisecond

	holdConfirmRewindDuration = 180 * time.Millisecond
	holdConfirmSlack          = float32(20)
)

// HoldToConfirmOptions customizes a hold-to-confirm action.
type HoldToConfirmOptions struct {
	// ConfirmedLabel replaces the label once the hold completes. Empty uses
	// "已完成".
	ConfirmedLabel string
	// Duration is how long the button must be held. Zero uses
	// HoldToConfirmDefaultDuration.
	Duration time.Duration
	// Tone colors the progress fill and completed state. The zero value is
	// StatusNeutral; destructive actions should use StatusDanger.
	Tone StatusTone
	// Icon leads the label before completion. Nil uses IconTrash.
	Icon *ui.SVG
	// OnConfirm runs once when the hold completes and confirmed becomes true.
	OnConfirm func()
}

type holdSource uint8

const (
	holdIdle holdSource = iota
	holdPointer
	holdKey
)

type holdState struct {
	source      holdSource
	start       time.Time
	startValue  float32
	shown       float32
	rewinding   bool
	rewindStart time.Time
	rewindValue float32
	width       float32
	height      float32
}

func (state *holdState) progress(now time.Time, duration time.Duration) float32 {
	if state.source != holdIdle {
		elapsed := max(now.Sub(state.start), 0)
		return clamp01(state.startValue + float32(elapsed)/float32(duration))
	}
	if state.rewinding {
		elapsed := max(now.Sub(state.rewindStart), 0)
		if elapsed >= holdConfirmRewindDuration {
			return 0
		}
		t := float32(elapsed) / float32(holdConfirmRewindDuration)
		eased := 1 - (1-t)*(1-t)*(1-t)
		return state.rewindValue * (1 - eased)
	}
	return state.shown
}

type holdConfirm struct {
	c           *ui.Context
	confirmed   *ui.Signal[bool]
	label       string
	opts        HoldToConfirmOptions
	button      ui.Element
	state       holdState
	cancelTimer func()
}

// HoldToConfirm renders a button that sets confirmed only after the pointer,
// Space or Enter is held for the configured duration. The linear track fills
// while held, rewinds on early release, and settles into a done state after
// completion. Set confirmed back to false to reset the button.
func HoldToConfirm(
	confirmed *ui.Signal[bool],
	label string,
	options ...HoldToConfirmOptions,
) ui.Element {
	if confirmed == nil {
		panic("kit.HoldToConfirm: confirmed signal must not be nil")
	}
	var opts HoldToConfirmOptions
	if len(options) > 0 {
		opts = options[0]
	}
	opts = normalizeHoldOptions(opts)
	h := &holdConfirm{
		c:         ui.Current(),
		confirmed: confirmed,
		label:     label,
		opts:      opts,
	}
	h.button = h.newButton()
	h.bindInput()
	ui.OnCleanup(h.cancelPending)
	ui.Effect(h.resetWhenCleared)
	h.buildChildren()
	h.button.Draw(h.draw)
	return h.button
}

func normalizeHoldOptions(opts HoldToConfirmOptions) HoldToConfirmOptions {
	if opts.ConfirmedLabel == "" {
		opts.ConfirmedLabel = "已完成"
	}
	if opts.Duration <= 0 {
		opts.Duration = HoldToConfirmDefaultDuration
	}
	if opts.Icon == nil {
		opts.Icon = IconTrash
	}
	return opts
}

func (h *holdConfirm) newButton() ui.Element {
	b := ui.ButtonBase().
		Label(func() string {
			if h.confirmed.Get() {
				return h.opts.ConfirmedLabel
			}
			return h.label
		}).
		Description("按住以确认")
	b.Style(
		s.Height(design.ControlHeightComfort),
		s.MinWidth(140),
		s.Padding(0, design.Space4, design.Space2, design.Space4),
		s.Gap(design.Space2),
		s.Radius(design.RadiusPill),
		s.Cursor(s.CursorPointer),
		s.NoShrink(true),
		MotionPress,
		h.style(),
	)
	return b
}

func (h *holdConfirm) style() s.Attr {
	return DeskStyle(h.c, func(p design.Palette) s.Attr {
		tokens := resolveTone(p, h.opts.Tone)
		if h.confirmed.Get() {
			return s.Of(
				s.Background(tokens.surface),
				s.BorderWidth(1),
				s.BorderColor(tokens.border),
				s.TextColor(tokens.ink),
				s.Hover(s.Background(tokens.surface), s.BorderColor(tokens.border)),
				s.Pressed(s.Background(tokens.surface), s.Scale(0.99)),
			)
		}
		return s.Of(
			s.Background(p.Sheet),
			s.BorderWidth(1),
			s.BorderColor(p.FieldBorder),
			s.TextColor(p.Ink),
			s.Hover(s.Background(p.Hover), s.BorderColor(p.ControlHoverBorder)),
			s.Pressed(s.Background(p.Pressed), s.Scale(0.985)),
		)
	})
}

func (h *holdConfirm) bindInput() {
	h.button.OnPointer(h.onPointer)
	h.button.OnKey(func(ev ui.KeyEvent) bool {
		if ev.Key != ui.KeySpace && ev.Key != ui.KeyEnter {
			return false
		}
		if !ev.Repeat && !h.confirmed.Peek() {
			h.begin(holdKey, h.c.Now())
		}
		return true
	})
	h.button.OnKeyUp(func(ev ui.KeyEvent) bool {
		if ev.Key != ui.KeySpace && ev.Key != ui.KeyEnter {
			return false
		}
		h.release(holdKey)
		return true
	})
	h.button.OnFocus(func(focused bool) {
		if !focused {
			h.release(holdKey)
		}
	})
}

func (h *holdConfirm) onPointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 || h.confirmed.Peek() {
			return
		}
		bounds := h.button.LayoutBounds()
		h.state.width, h.state.height = bounds.W, bounds.H
		h.begin(holdPointer, h.c.Now())
	case ui.PointerMove:
		if h.state.source != holdPointer {
			return
		}
		if ev.X < -holdConfirmSlack || ev.Y < -holdConfirmSlack ||
			ev.X > h.state.width+holdConfirmSlack ||
			ev.Y > h.state.height+holdConfirmSlack {
			h.release(holdPointer)
		}
	case ui.PointerRelease, ui.PointerCancel:
		h.release(holdPointer)
	}
}

func (h *holdConfirm) begin(source holdSource, now time.Time) {
	if h.state.source != holdIdle || h.confirmed.Peek() {
		return
	}
	current := h.state.progress(now, h.opts.Duration)
	h.cancelPending()
	h.state.source = source
	h.state.start = now
	h.state.startValue = current
	h.state.shown = current
	h.state.rewinding = false
	remaining := max(
		h.opts.Duration-time.Duration(float64(current)*float64(h.opts.Duration)),
		time.Millisecond,
	)
	h.cancelTimer = h.c.After(remaining, func() {
		h.cancelTimer = nil
		h.complete()
	})
}

func (h *holdConfirm) complete() {
	if h.state.source == holdIdle || h.confirmed.Peek() {
		return
	}
	h.state.source = holdIdle
	h.state.rewinding = false
	h.state.shown = 1
	h.confirmed.Set(true)
	if h.opts.OnConfirm != nil {
		h.opts.OnConfirm()
	}
	h.c.Announce(h.opts.ConfirmedLabel)
	h.button.Repaint()
}

func (h *holdConfirm) release(source holdSource) {
	if h.state.source != source {
		return
	}
	now := h.c.Now()
	shown := h.state.progress(now, h.opts.Duration)
	h.cancelPending()
	h.state.source = holdIdle
	h.state.shown = shown
	if shown > 0 && !h.confirmed.Peek() {
		h.state.rewinding = true
		h.state.rewindStart = now
		h.state.rewindValue = shown
	} else {
		h.state.rewinding = false
	}
	h.button.Repaint()
}

func (h *holdConfirm) cancelPending() {
	if h.cancelTimer != nil {
		h.cancelTimer()
		h.cancelTimer = nil
	}
}

func (h *holdConfirm) resetWhenCleared() {
	if h.confirmed.Get() {
		return
	}
	h.cancelPending()
	h.state.source = holdIdle
	h.state.rewinding = false
	h.state.shown = 0
	h.state.startValue = 0
	h.button.Repaint()
}

func (h *holdConfirm) buildChildren() {
	h.button.Children(func() {
		ui.Show(h.confirmed, func() {
			h.icon(IconCheck, true)
		}, func() {
			h.icon(h.opts.Icon, false)
		})
		ui.Text(func() string {
			if h.confirmed.Get() {
				return h.opts.ConfirmedLabel
			}
			return h.label
		}).Style(
			s.FontSize(design.TypeUISize),
			s.LineHeight(design.TypeUILine),
			s.FontWeight(600),
			s.MaxLines(1),
			s.NoShrink(true),
			DeskStyle(h.c, func(p design.Palette) s.Attr {
				if h.confirmed.Get() {
					return s.TextColor(resolveTone(p, h.opts.Tone).ink)
				}
				return s.TextColor(p.Ink)
			}),
		)
	})
}

func (h *holdConfirm) icon(glyph *ui.SVG, done bool) {
	if glyph == nil {
		return
	}
	ui.Icon(glyph).Style(
		s.Width(16),
		s.Height(16),
		s.NoShrink(true),
		DeskStyle(h.c, func(p design.Palette) s.Attr {
			if done {
				return s.TextColor(resolveTone(p, h.opts.Tone).ink)
			}
			return s.TextColor(p.Ink)
		}),
	)
}

func (h *holdConfirm) draw(p *ui.Painter, r ui.Rect) {
	pal := design.For(p.Theme())
	tokens := resolveTone(pal, h.opts.Tone)
	now := p.Now()
	switch {
	case h.confirmed.Peek():
		h.state.source = holdIdle
		h.state.rewinding = false
		h.state.shown = 1
	case h.state.source != holdIdle:
		h.state.shown = h.state.progress(now, h.opts.Duration)
		p.AnimationFrame()
	case h.state.rewinding:
		if p.ReduceMotion() || now.Sub(h.state.rewindStart) >= holdConfirmRewindDuration {
			h.state.rewinding = false
			h.state.shown = 0
		} else {
			h.state.shown = h.state.progress(now, h.opts.Duration)
			p.AnimationFrame()
		}
	}

	const (
		inset  float32 = 12
		trackH float32 = 4
	)
	track := ui.Rect{
		X: r.X + inset,
		Y: r.Y + r.H - trackH - 6,
		W: max(r.W-2*inset, 0),
		H: trackH,
	}
	if track.W <= 0 {
		return
	}
	p.Fill(track, pal.Rule, trackH/2)
	if h.state.shown > 0 {
		p.Fill(ui.Rect{
			X: track.X,
			Y: track.Y,
			W: track.W * clamp01(h.state.shown),
			H: track.H,
		}, tokens.dot, trackH/2)
	}
}
