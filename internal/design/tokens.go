// Package design holds the product's design tokens: the semantic palette, the
// spacing and radius scales, the elevation ladder and the type scale. It has no
// dependency on the application package, so the installer, the app and any
// future window (an update prompt, a crash reporter) draw from one source and
// cannot drift apart.
//
// The package exposes values only. It does not style widgets: each surface
// decides which token to use, and the rules for that live in docs/DESIGN.md.
package design

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// Spacing scale, on the 4 pt grid.
const (
	Space1  float32 = 4
	Space2  float32 = 8
	Space3  float32 = 12
	Space4  float32 = 16
	Space5  float32 = 20
	Space6  float32 = 24
	Space8  float32 = 32
	Space10 float32 = 40
	Space12 float32 = 48
)

// Corner radii. Controls, sheets and floating layers each own one step so every
// surface rounds consistently.
const (
	RadiusMark    float32 = 4   // tiny marks: 18 pt icons, inline chips, keycaps
	RadiusTight   float32 = 8   // 28-32 pt compact buttons, icon buttons, menu items
	RadiusControl float32 = 12  // 36-40 pt buttons, inputs, select triggers, rail items
	RadiusSheet   float32 = 16  // cards, panels, popovers, modals
	RadiusWindow  float32 = 20  // the app-drawn outer frame, outside every panel
	RadiusPill    float32 = 999 // switch tracks, segmented pills, avatars, circles
)

// Control metrics. Heights follow the 4 pt grid so a page cannot invent its own.
const (
	ControlHeightSmall   float32 = 28
	ControlHeight        float32 = 32
	ControlHeightLarge   float32 = 36
	ControlHeightComfort float32 = 40
	ControlHeightRow     float32 = 44
)

// Type scale. Every step has one line height, chosen inside 1.4 to 1.6 for
// running text; only display sizes above 20 pt tighten below 1.4. Six sizes
// cover the whole product: 12, 13, 14, 16, 20 and 28. Two names may share a
// size where a caption and a compact label are the same step.
const (
	TypeTitleSize float32 = 28
	TypeTitleLine float32 = 1.15
	// TypeFigureLine is for a single large figure, where extra leading only pushes the
	// number off its baseline.
	TypeFigureLine float32 = 1.0
	// TypeCompactLine is for a dense control label that must not grow its row.
	TypeCompactLine  float32 = 1.1
	TypeSubtitleSize float32 = 20
	TypeSubtitleLine float32 = 1.25
	TypeHeadingSize  float32 = 16
	TypeBodySize     float32 = 16
	TypeBodyLine     float32 = 1.55
	TypeUISize       float32 = 14
	TypeUILine       float32 = 1.45
	TypeSmallSize    float32 = 13
	TypeSmallLine    float32 = 1.45
	TypeCaptionSize  float32 = 12
	TypeCaptionLine  float32 = 1.4
	TypeMicroSize    float32 = 12
	TypeTightLine    float32 = 1.0
	// TextOpticalRise is how far a line of caption type sits below the center
	// of the box the text system gives it, measured in the running app at 12 pt.
	// A row that puts an icon beside a word lifts the word by this much, through
	// bottom padding of twice the rise, so both read on one line.
	TextOpticalRise float32 = 1
)

// Palette is one theme's semantic colors. Fields are named for the job they do
// rather than for their hue, so a surface asks for Paper or Rule and both themes
// follow.
type Palette struct {
	// Shell is the window material behind the rail and the chrome.
	Shell ui.Color
	// Rail is the navigation column, one step off the shell.
	Rail ui.Color
	// Paper is the work surface: manuscript, reader, list background.
	Paper ui.Color
	// Sheet is a raised group on paper: a card, a settings block.
	Sheet ui.Color
	// Field is the well of an input or a stepper, a step darker than the page.
	Field ui.Color
	// Hover and Pressed are the neutral state fills for any interactive row.
	Hover    ui.Color
	Pressed  ui.Color
	Selected ui.Color
	// Rule is a hairline; RuleStrong separates the chrome from the page.
	Rule       ui.Color
	RuleStrong ui.Color
	// RuleFaint, RuleSubtle and RuleMid derive the quiet divider weights from
	// Rule so surfaces never hand-pick alpha values.
	RuleFaint  ui.Color
	RuleSubtle ui.Color
	RuleMid    ui.Color
	// Edge is the 1 px rim of a raised surface: a step darker than the shadow
	// and a step lighter than RuleStrong, so a card keeps a crisp outline under a
	// soft shadow instead of dissolving into a blurry halo.
	Edge ui.Color

	// Ink is primary text, InkMuted secondary text, InkTertiary timestamps and
	// placeholders. Three ink levels is the whole hierarchy.
	Ink         ui.Color
	InkMuted    ui.Color
	InkTertiary ui.Color
	// FieldBorder and FieldHover color resting and hovered form fields;
	// ControlHoverBorder is the slightly stronger hover edge of tonal buttons.
	FieldBorder        ui.Color
	FieldHover         ui.Color
	ControlHoverBorder ui.Color
	FocusHalo          ui.Color
	Tick               ui.Color
	DangerSurface      ui.Color
	DangerBorder       ui.Color
	DangerHover        ui.Color

	// Accent is the single signal color: selection, focus, the primary action
	// and the one rule that marks the margin.
	Accent        ui.Color
	AccentHover   ui.Color
	AccentPressed ui.Color
	OnAccent      ui.Color

	// Status colors, used at most one per view.
	Danger  ui.Color
	Warning ui.Color
	Success ui.Color

	// ChartInput, ChartOutput and ChartContext color the usage figures, the one
	// place the product shows more than one series at once. They carry the
	// series, not a verdict, so they stay outside the status triple.
	ChartInput   ui.Color
	ChartOutput  ui.Color
	ChartContext ui.Color

	Selection ui.Color
	Focus     ui.Color
	Scrollbar ui.Color
	Inverse   ui.Color
	OnInverse ui.Color

	// Elevation ladder. Faint is a resting sheet, Raised a hovered card or a
	// sticky header, Overlay a popover, toast or modal scrim.
	ShadowFaint   ui.Color
	ShadowRaised  ui.Color
	ShadowOverlay ui.Color
	// ShadowControl lifts a small control off its track, which reads as a shadow of its
	// own rather than as a raised sheet.
	ShadowControl ui.Color
	Scrim         ui.Color
}

// Light is the daylight desk: neutral gray surfaces, near-black ink, and one near-black
// signal color used only for the primary action and the active destination. Measured
// contrast: Ink on Paper 19.0:1, InkMuted on Paper 4.5:1, InkTertiary on Paper 3.2:1,
// OnAccent on Accent 17.2:1. `TestPaletteContrastPairs` holds those floors.
func Light() Palette {
	return Palette{
		Shell:      ui.Hex("#F5F5F5"),
		Rail:       ui.Hex("#F5F5F5"),
		Paper:      ui.Hex("#FAFAFA"),
		Sheet:      ui.Hex("#FFFFFF"),
		Field:      ui.Hex("#F5F5F5"),
		Hover:      ui.Hex("#F0F0F0"),
		Pressed:    ui.Hex("#E8E8E8"),
		Selected:   ui.Hex("#EDEDED"),
		Rule:       ui.Hex("#E5E5E5"),
		RuleStrong: ui.Hex("#D4D4D4"),
		Edge:       ui.Hex("#C9C9C9"),
		RuleFaint:  ui.Hex("#E5E5E5").Alpha(0.55),
		RuleSubtle: ui.Hex("#E5E5E5").Alpha(0.65),
		RuleMid:    ui.Hex("#E5E5E5").Alpha(0.75),

		Ink:                ui.Hex("#0A0A0A"),
		InkMuted:           ui.Hex("#737373"),
		InkTertiary:        ui.Hex("#8C8C8C"),
		FieldBorder:        ui.Hex("#0A0A0A").Alpha(0.10),
		FieldHover:         ui.Hex("#0A0A0A").Alpha(0.18),
		ControlHoverBorder: ui.Hex("#0A0A0A").Alpha(0.16),
		FocusHalo:          ui.Hex("#171717").Alpha(0.10),
		Tick:               ui.Hex("#737373").Alpha(0.45),
		DangerSurface:      ui.Hex("#D00009").Alpha(0.06),
		DangerBorder:       ui.Hex("#D00009").Alpha(0.32),
		DangerHover:        ui.Hex("#D00009").Alpha(0.10),

		Accent:        ui.Hex("#171717"),
		AccentHover:   ui.Hex("#262626"),
		AccentPressed: ui.Hex("#0A0A0A"),
		OnAccent:      ui.Hex("#FAFAFA"),

		Danger:       ui.Hex("#D00009"),
		Warning:      ui.Hex("#A16207"),
		Success:      ui.Hex("#0F7A3D"),
		ChartInput:   ui.Hex("#2A78D6"),
		ChartOutput:  ui.Hex("#D45B2A"),
		ChartContext: ui.Hex("#138F63"),

		Selection: ui.RGBA(23, 23, 23, 0.10),
		Focus:     ui.RGBA(23, 23, 23, 0.45),
		Scrollbar: ui.RGBA(10, 10, 10, 0.18),
		Inverse:   ui.Hex("#171717"),
		OnInverse: ui.Hex("#FAFAFA"),

		ShadowFaint:   ui.RGBA(0, 0, 0, 0.04),
		ShadowControl: ui.RGBA(0, 0, 0, 0.12),
		ShadowRaised:  ui.RGBA(0, 0, 0, 0.08),
		ShadowOverlay: ui.RGBA(0, 0, 0, 0.16),
		Scrim:         ui.RGBA(0, 0, 0, 0.35),
	}
}

// Dark is the desk at night. Ink and accent lift so the same hierarchy survives; measured
// contrast: Ink on Paper 16.3:1, InkMuted on Paper 6.6:1, InkTertiary on Paper 3.6:1,
// OnAccent on Accent 14.2:1. Both themes use the same neutral scale, so they read as one
// product rather than two skins.
func Dark() Palette {
	return Palette{
		Shell:      ui.Hex("#181818"),
		Rail:       ui.Hex("#181818"),
		Paper:      ui.Hex("#1C1C1C"),
		Sheet:      ui.Hex("#262626"),
		Field:      ui.Hex("#262626"),
		Hover:      ui.Hex("#262626"),
		Pressed:    ui.Hex("#303030"),
		Selected:   ui.Hex("#2A2A2A"),
		Rule:       ui.Hex("#2E2E2E"),
		RuleStrong: ui.Hex("#3D3D3D"),
		Edge:       ui.Hex("#4A4A4A"),
		RuleFaint:  ui.Hex("#2E2E2E").Alpha(0.55),
		RuleSubtle: ui.Hex("#2E2E2E").Alpha(0.65),
		RuleMid:    ui.Hex("#2E2E2E").Alpha(0.75),

		Ink:                ui.Hex("#FAFAFA"),
		InkMuted:           ui.Hex("#A1A1A1"),
		InkTertiary:        ui.Hex("#737373"),
		FieldBorder:        ui.Hex("#FAFAFA").Alpha(0.10),
		FieldHover:         ui.Hex("#FAFAFA").Alpha(0.18),
		ControlHoverBorder: ui.Hex("#FAFAFA").Alpha(0.16),
		FocusHalo:          ui.Hex("#E5E5E5").Alpha(0.10),
		Tick:               ui.Hex("#A1A1A1").Alpha(0.45),
		DangerSurface:      ui.Hex("#FF6467").Alpha(0.06),
		DangerBorder:       ui.Hex("#FF6467").Alpha(0.32),
		DangerHover:        ui.Hex("#FF6467").Alpha(0.10),

		Accent:        ui.Hex("#E5E5E5"),
		AccentHover:   ui.Hex("#F5F5F5"),
		AccentPressed: ui.Hex("#D4D4D4"),
		OnAccent:      ui.Hex("#171717"),

		Danger:  ui.Hex("#FF6467"),
		Warning: ui.Hex("#E0A458"),
		Success: ui.Hex("#6FC29B"),

		ChartInput:   ui.Hex("#3987E5"),
		ChartOutput:  ui.Hex("#D95926"),
		ChartContext: ui.Hex("#199E70"),
		Selection:    ui.RGBA(229, 229, 229, 0.16),
		Focus:        ui.RGBA(229, 229, 229, 0.55),
		Scrollbar:    ui.RGBA(250, 250, 250, 0.20),
		Inverse:      ui.Hex("#FAFAFA"),
		OnInverse:    ui.Hex("#171717"),

		ShadowFaint:   ui.RGBA(0, 0, 0, 0.24),
		ShadowControl: ui.RGBA(0, 0, 0, 0.30),
		ShadowRaised:  ui.RGBA(0, 0, 0, 0.36),
		ShadowOverlay: ui.RGBA(0, 0, 0, 0.50),
		Scrim:         ui.RGBA(0, 0, 0, 0.52),
	}
}

// For returns the precomputed palette of a MyGo theme with zero allocations.
func For(t *ui.Theme) Palette {
	if t != nil && t.Dark {
		return activePalettes[1]
	}
	return activePalettes[0]
}

// Elevation returns the shadow arguments for one level of the ladder, so a
// surface passes a level instead of four numbers: 0 is a resting sheet, 1 a
// hovered card or sticky header, 2 a popover, toast or modal, and 3 a centered
// dialog above the scrim.
func Elevation(p Palette, level int) (dy, blur float32, color ui.Color) {
	switch {
	case level >= 3:
		return Space3, Space10, p.ShadowOverlay
	case level == 2:
		return Space2, Space6, p.ShadowOverlay
	case level == 1:
		return 2, Space2, p.ShadowRaised
	default:
		return 1, 2, p.ShadowFaint
	}
}

// FontFamily is the platform UI stack, the only family the product uses. MyGo
// resolves it through the operating system; the explicit CJK fallbacks keep the
// result off a random installed face.
const FontFamily = "system-ui, Segoe UI Variable Text, Segoe UI, Microsoft YaHei UI, PingFang SC, Noto Sans SC"

// TooltipDelay is how long the pointer rests on a control before its tip
// shows. MyGo treats two thirds of it as a warm window in which a tip on the
// next control shows at once, so moving along the prompt anchor rail switches
// previews without a second wait.
const TooltipDelay = 300 * time.Millisecond

// ApplyTheme writes the palette into a MyGo theme, so stock controls and drawn
// surfaces share one look.
func ApplyTheme(base *ui.Theme, p Palette) {
	base.Background = p.Shell
	base.Surface = p.Paper
	base.SurfaceHover = p.Hover
	base.SurfacePressed = p.Pressed
	base.Border = p.Rule
	base.Text = p.Ink
	base.TextMuted = p.InkMuted
	base.Accent = p.Accent
	base.AccentHover = p.AccentHover
	base.AccentPressed = p.AccentPressed
	base.AccentText = p.OnAccent
	base.Danger = p.Danger
	base.Warning = p.Warning
	base.Success = p.Success
	base.Selection = p.Selection
	base.Focus = p.Focus
	base.Scrollbar = p.Scrollbar
	base.Inverse = p.Inverse
	base.InverseText = p.OnInverse
	base.Radius = RadiusControl
	base.Spacing = Space1
	base.Font = FontFamily
	base.FontSize = TypeUISize
	base.FocusRingWidth = 2
	base.FocusRingOffset = 2
	base.TooltipDelay = TooltipDelay
}
