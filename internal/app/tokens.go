package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
)

// The application re-exports the shared token scale so page code reads
// Space3 or RadiusSheet without a package qualifier on every call. The values
// themselves, and the rules that pick them, live in internal/design.

// Spacing scale, on the 4 pt grid.
const (
	Space1  float32 = design.Space1
	Space2  float32 = design.Space2
	Space3  float32 = design.Space3
	Space4  float32 = design.Space4
	Space5  float32 = design.Space5
	Space6  float32 = design.Space6
	Space8  float32 = design.Space8
	Space10 float32 = design.Space10
	Space12 float32 = design.Space12
)

// Corner radii.
const (
	RadiusMark    float32 = design.RadiusMark
	RadiusTight   float32 = design.RadiusTight
	RadiusControl float32 = design.RadiusControl
	RadiusSheet   float32 = design.RadiusSheet
	RadiusWindow  float32 = design.RadiusWindow
	RadiusPill    float32 = design.RadiusPill
)

// Control metrics.
const (
	ControlHeightSmall   float32 = design.ControlHeightSmall
	ControlHeight        float32 = design.ControlHeight
	ControlHeightLarge   float32 = design.ControlHeightLarge
	ControlHeightComfort float32 = design.ControlHeightComfort
	ControlHeightRow     float32 = design.ControlHeightRow
	ControlHeightTall    float32 = design.ControlHeightTall
)

// Type scale.
const (
	TypeTitleSize    float32 = design.TypeTitleSize
	TypeTitleLine    float32 = design.TypeTitleLine
	TypeFigureLine   float32 = design.TypeFigureLine
	TypeCompactLine  float32 = design.TypeCompactLine
	TypeSubtitleSize float32 = design.TypeSubtitleSize
	TypeSubtitleLine float32 = design.TypeSubtitleLine
	TypeHeadingSize  float32 = design.TypeHeadingSize
	TypeHeadingLine  float32 = design.TypeHeadingLine
	TypeBodySize     float32 = design.TypeBodySize
	TypeBodyLine     float32 = design.TypeBodyLine
	TypeUISize       float32 = design.TypeUISize
	TypeUILine       float32 = design.TypeUILine
	TypeSmallSize    float32 = design.TypeSmallSize
	TypeSmallLine    float32 = design.TypeSmallLine
	TypeCaptionSize  float32 = design.TypeCaptionSize
	TypeCaptionLine  float32 = design.TypeCaptionLine
	TypeMicroSize    float32 = design.TypeMicroSize
	TypeMicroLine    float32 = design.TypeMicroLine
	TypeTightLine    float32 = design.TypeTightLine
	TextOpticalRise  float32 = design.TextOpticalRise
)

// Weight steps. Three weights are enough; a fourth reads as noise.
const (
	WeightRegular  int = 400
	WeightMedium   int = 500
	WeightSemibold int = 600
)

// Layout metrics specific to the desk shell.
const (
	SidebarWidthWide   float32 = 240
	SidebarWidthNarrow float32 = 64
	SidebarMinWidth    float32 = 200
	SidebarMaxWidth    float32 = 360

	// InspectorWidth is the right column of the writing desk: the chapter
	// outline and the story graph. It takes the rail's width so the two
	// columns frame the conversation evenly, and the manuscript keeps the
	// middle of the window.
	InspectorWidth    float32 = SidebarWidthWide
	InspectorMinWidth float32 = 184
	InspectorMaxWidth float32 = 320

	// PreviewWidth is the manuscript column beside the conversation on a wide
	// window. It is wider than the inspector because it holds prose at the
	// body's own measure rather than a list of rows.
	PreviewWidth    float32 = 460
	PreviewMinWidth float32 = 320
	PreviewMaxWidth float32 = 720

	PageGutter      float32 = 32
	PageGutterTight float32 = 20
	PanelGutter     float32 = 24
	CardInset       float32 = 16
	RowGutter       float32 = 16
)

// bodyMeasure is the reading measure of the manuscript and the reader: 36
// characters at the body size, as the iOS reader caps its column. Both pages
// share it so switching between them keeps the page rhythm.
func bodyMeasure(size float64) float32 {
	if size <= 0 {
		size = 17
	}
	return float32(size * 36)
}

// palette is one theme's semantic colors, shared with the installer.
type palette = design.Palette

// deskPalette returns the token set for a theme, so components read tokens
// without threading the struct through every call.
func deskPalette(t *ui.Theme) palette { return design.For(t) }

// elevation returns the shadow arguments for one level of the ladder.
func elevation(p palette, level int) (dy, blur float32, color ui.Color) {
	return design.Elevation(p, level)
}

// Motion tokens. Durations and curves are named for the interaction, not for
// the property: a hover, a press, a panel and a sheet each have one motion that
// every page reuses.
//
// The curves follow the usual desktop conventions: easing out for anything the
// pointer starts (it should answer immediately and settle), easing in-out for
// anything that appears on its own. Panels and sheets use a spring so an
// interrupted motion keeps its velocity instead of restarting.
var (
	// motionHover is a color or border change under the pointer: short enough
	// to feel attached to the cursor.
	motionHover = ui.ElementTransition{
		Duration: 120 * time.Millisecond,
		Ease:     ui.EaseOut,
		Colors:   true,
	}
	// motionPress is the tactile press and release of a control, including the
	// 0.97-0.98 scale used by buttons, with a crisp spring settle.
	motionPress = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 160 * time.Millisecond, Bounce: 0.16}},
		Colors:    true,
		Shadows:   true,
		Position:  true,
		Size:      true,
	}
	// motionSurface resizes and recolors a surface as it changes shape, as a
	// panel opening beside the manuscript.
	motionSurface = ui.ElementTransition{
		Duration: 160 * time.Millisecond,
		Ease:     ui.EaseOut,
		Colors:   true,
		Shadows:  true,
		Position: true,
		Size:     true,
	}
	// motionSwitch carries a knob and its track together with physical spring
	// momentum.
	motionSwitch = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.14}},
		Colors:    true,
		Shadows:   true,
		Position:  true,
	}
	// motionOverlay brings a popover, toast or modal in from just below its
	// anchor with a subtle spring and takes it out cleanly.
	motionOverlay = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.12}},
		Colors:    true,
		Shadows:   true,
		Position:  true,
		Enter:     &ui.Motion{Y: 6, Opacity: 0, Scale: 0.97},
		Exit:      &ui.Motion{Y: 3, Opacity: 0, Scale: 0.98},
	}
	// motionTabSwap glides keyed tab/mode panels in and out with a non-linear
	// spring instead of snapping between states.
	motionTabSwap = ui.ElementTransition{
		Animation: &ui.Animation{Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.14}},
		Colors:    true,
		Position:  true,
		Enter:     &ui.Motion{Y: 6, Opacity: 0},
		Exit:      &ui.Motion{Opacity: 0},
	}
)

// animateExpand drives a smooth non-linear spring disclosure progress (0..1)
// on an existing element so reply bodies and panels unfold instead of popping.
func animateExpand(el ui.Element, open bool) float32 {
	target := float32(0)
	if open {
		target = 1
	}
	return el.AnimateTo("expand", target, ui.Smooth)
}

// Spring parameters for the two motions that may be interrupted mid-flight.
// They are expressed the way SwiftUI and Motion describe a spring so the
// numbers can be compared with the references: duration is the settle time,
// bounce the overshoot as a fraction.
var (
	// springSheet is a modal or a full page transition: slightly softer, so
	// the arrival reads as weight rather than as a snap.
	springSheet = ui.Animation{Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0.12}}
)

// motionScroll glides the transcript between anchor turns. It is a fixed
// ease-out curve rather than a spring: the exact alignment that follows needs
// a predictable settle point, and a click is a medium-frequency action.
var motionScroll = ui.Animation{Duration: 240 * time.Millisecond, Ease: ui.EaseOut}

// railSettle is how long the tracked scroll offset must hold still before the
// anchor jump restores the list's top padding: two frames at 60 fps.
const railSettle = 32 * time.Millisecond
