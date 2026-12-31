package kit

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// fieldSurfaceStyle gives a form field the shared recessed rest state and the
// lifted focus state with an accent ring.
func fieldSurfaceStyle(c *ui.Context, radius float32) s.Attr {
	return DeskStyle(c, func(p design.Palette) s.Attr {
		return s.Of(
			s.Radius(radius),
			s.Background(p.Field),
			s.BorderWidth(1),
			s.BorderColor(p.FieldBorder),
			s.Hover(s.BorderColor(p.FieldHover)),
			s.Focused(
				s.Background(p.Sheet),
				s.BorderColor(p.Accent),
				s.Shadow(s.BoxShadow{
					X: 0, Y: 0, Blur: 0, Spread: 3, Color: p.FocusHalo,
				}),
			),
			MotionSurface,
		)
	})
}

// fieldTextStyle colors a form field's text and placeholder from the palette.
func fieldTextStyle(c *ui.Context) s.Attr {
	return DeskStyle(c, func(p design.Palette) s.Attr {
		return s.Of(
			s.TextColor(p.Ink),
			s.PlaceholderColor(p.InkTertiary),
		)
	})
}

// StringInput is a string field a text control can edit: a plain pointer, a
// store field, or a signal.
type StringInput interface {
	*string | *ui.Store[string] | *ui.Signal[string]
}

// TextInput renders the standard desk single-line input: recessed p.Field at rest,
// lifting to p.Sheet with an accent ring when focused. It accepts a *string or
// a *ui.Store[string] or *ui.Signal[string].
func TextInput[T StringInput](value T, onSubmit ...func()) ui.Element {
	return textInput(
		value,
		design.ControlHeightComfort,
		design.RadiusControl,
		false,
		onSubmit...,
	)
}

// PasswordInput renders TextInput with the characters masked.
func PasswordInput[T StringInput](value T, onSubmit ...func()) ui.Element {
	return textInput(
		value,
		design.ControlHeightComfort,
		design.RadiusControl,
		true,
		onSubmit...,
	)
}

// CompactTextInput renders a 32 DIP single-line input for toolbars and dialogs.
func CompactTextInput[T StringInput](value T, onSubmit ...func()) ui.Element {
	return textInput(
		value,
		design.ControlHeight,
		design.RadiusTight,
		false,
		onSubmit...,
	)
}

func textInput[T StringInput](
	value T,
	height, radius float32,
	password bool,
	onSubmit ...func(),
) ui.Element {
	sig, commit := bindString(value)
	return textInputSignal(sig, height, radius, password, commit, onSubmit...)
}

func textInputSignal(
	sig *ui.Signal[string],
	height, radius float32,
	password bool,
	commit func(),
	onSubmit ...func(),
) ui.Element {
	c := ui.Current()
	input := ui.TextInput(sig)
	if password {
		input = input.Password(true)
	}
	if len(onSubmit) > 0 && onSubmit[0] != nil {
		input.OnSubmit(onSubmit[0])
	}
	styled := input.Style(
		s.Height(height),
		s.Padding(0, design.Space3),
		s.FontSize(design.TypeSmallSize),
		fieldTextStyle(c),
		fieldSurfaceStyle(c, radius),
	)
	if commit != nil {
		styled.OnChange(commit)
	}
	return styled
}

// TextArea renders a desk-styled multi-line text area with consistent focus lift.
// It accepts a *string or a *ui.Store[string] field, or a *ui.Signal[string].
func TextArea[T StringInput](value T, onSubmit ...func()) ui.Element {
	sig, commit := bindString(value)
	return textAreaSignal(sig, commit, onSubmit...)
}

// storeSignal mirrors a store value into a signal so MyGo's signal-bound
// inputs can edit it and follow external updates.
func storeSignal[T comparable](store *ui.Store[T]) *ui.Signal[T] {
	sig := ui.NewSignal(store.Peek())
	ui.Watch(store.Get, func(v, _ T) {
		if sig.Peek() != v {
			sig.Set(v)
		}
	})
	return sig
}

func bindString[T StringInput](value T) (*ui.Signal[string], func()) {
	switch v := any(value).(type) {
	case *string:
		sig := ui.NewSignal(*v)
		return sig, func() { *v = sig.Peek() }
	case *ui.Store[string]:
		sig := storeSignal(v)
		return sig, func() { v.Set(sig.Peek()) }
	case *ui.Signal[string]:
		return v, nil
	default:
		panic("kit: unsupported string input")
	}
}

func textAreaSignal(sig *ui.Signal[string], commit func(), onSubmit ...func()) ui.Element {
	c := ui.Current()
	area := ui.TextArea(sig)
	if len(onSubmit) > 0 && onSubmit[0] != nil {
		area.OnSubmit(onSubmit[0])
	}
	styled := area.Style(
		s.Padding(design.Space2, design.Space3),
		s.FontSize(design.TypeSmallSize),
		s.LineHeight(design.TypeBodyLine),
		fieldTextStyle(c),
		fieldSurfaceStyle(c, design.RadiusControl),
	)
	if commit != nil {
		styled.OnChange(commit)
	}
	return styled
}

// SearchField renders a unified desk search input with recessed rest well and
// lifted focus state. An optional onSubmit runs when Enter is pressed.
func SearchField(query *ui.Signal[string], placeholder string, onSubmit ...func()) ui.Element {
	c := ui.Current()
	field := ui.SearchField(query)
	if placeholder != "" {
		field.Placeholder(placeholder)
	}
	if len(onSubmit) > 0 && onSubmit[0] != nil {
		field.OnSubmit(onSubmit[0])
	}
	styled := field.Style(
		s.Height(design.ControlHeight),
		s.Padding(0, 26, 0, 28),
		s.FontSize(design.TypeSmallSize),
		fieldTextStyle(c),
		fieldSurfaceStyle(c, design.RadiusControl),
	)
	return styled
}

// ApplyFieldSurface gives any form field the shared recessed rest state and
// the lifted focus state with an accent ring. Text inputs, text areas, search
// fields, select triggers and combo boxes all call it so their borders and
// focus feedback cannot drift apart.
func ApplyFieldSurface(field ui.Element, radius float32) ui.Element {
	return field.Style(fieldSurfaceStyle(ui.Current(), radius))
}
