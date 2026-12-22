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

	s "github.com/egoist/mygo/style"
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
	Shell s.Color
	// Rail is the navigation column, one step off the shell.
	Rail s.Color
	// Paper is the work surface: manuscript, reader, list background.
	Paper s.Color
	// Sheet is a raised group on paper: a card, a settings block.
	Sheet s.Color
	// Field is the well of an input or a stepper, a step darker than the page.
	Field s.Color
	// Hover and Pressed are the neutral state fills for any interactive row.
	Hover    s.Color
	Pressed  s.Color
	Selected s.Color
	// Rule is a hairline; RuleStrong separates the chrome from the page.
	Rule       s.Color
	RuleStrong s.Color
	// RuleFaint, RuleSubtle and RuleMid derive the quiet divider weights from
	// Rule so surfaces never hand-pick alpha values.
	RuleFaint  s.Color
	RuleSubtle s.Color
	RuleMid    s.Color
	// Edge is the 1 px rim of a raised surface: a step darker than the shadow
	// and a step lighter than RuleStrong, so a card keeps a crisp outline under a
	// soft shadow instead of dissolving into a blurry halo.
	Edge s.Color

	// Ink is primary text, InkMuted secondary text, InkTertiary timestamps and
	// placeholders. Three ink levels is the whole hierarchy.
	Ink         s.Color
	InkMuted    s.Color
	InkTertiary s.Color
	// FieldBorder and FieldHover color resting and hovered form fields;
	// ControlHoverBorder is the slightly stronger hover edge of tonal buttons.
	FieldBorder        s.Color
	FieldHover         s.Color
	ControlHoverBorder s.Color
	FocusHalo          s.Color
	Tick               s.Color
	DangerSurface      s.Color
	DangerBorder       s.Color
	DangerHover        s.Color

	// Accent is the single signal color: selection, focus, the primary action
	// and the one rule that marks the margin.
	Accent        s.Color
	AccentHover   s.Color
	AccentPressed s.Color
	OnAccent      s.Color

	// Status colors, used at most one per view.
	Danger  s.Color
	Warning s.Color
	Success s.Color

	// ChartInput, ChartOutput and ChartContext color the usage figures, the one
	// place the product shows more than one series at once. They carry the
	// series, not a verdict, so they stay outside the status triple.
	ChartInput   s.Color
	ChartOutput  s.Color
	ChartContext s.Color

	Selection s.Color
	Focus     s.Color
	Scrollbar s.Color
	Inverse   s.Color
	OnInverse s.Color

	// Elevation ladder. Faint is a resting sheet, Raised a hovered card or a
	// sticky header, Overlay a popover, toast or modal scrim.
	ShadowFaint   s.Color
	ShadowRaised  s.Color
	ShadowOverlay s.Color
	// ShadowControl lifts a small control off its track, which reads as a shadow of its
	// own rather than as a raised sheet.
	ShadowControl s.Color
	Scrim         s.Color
}

// Light is the daylight desk: neutral gray surfaces, near-black ink, and one near-black
// signal color used only for the primary action and the active destination. Measured
// contrast: Ink on Paper 19.0:1, InkMuted on Paper 4.5:1, InkTertiary on Paper 3.2:1,
// OnAccent on Accent 17.2:1. `TestPaletteContrastPairs` holds those floors.
func Light() Palette {
	return Palette{
		Shell:      s.Hex("#F5F5F5"),
		Rail:       s.Hex("#F5F5F5"),
		Paper:      s.Hex("#FAFAFA"),
		Sheet:      s.Hex("#FFFFFF"),
		Field:      s.Hex("#F5F5F5"),
		Hover:      s.Hex("#F0F0F0"),
		Pressed:    s.Hex("#E8E8E8"),
		Selected:   s.Hex("#EDEDED"),
		Rule:       s.Hex("#E5E5E5"),
		RuleStrong: s.Hex("#D4D4D4"),
		Edge:       s.Hex("#C9C9C9"),
		RuleFaint:  s.Hex("#E5E5E5").Alpha(0.55),
		RuleSubtle: s.Hex("#E5E5E5").Alpha(0.65),
		RuleMid:    s.Hex("#E5E5E5").Alpha(0.75),

		Ink:                s.Hex("#0A0A0A"),
		InkMuted:           s.Hex("#737373"),
		InkTertiary:        s.Hex("#8C8C8C"),
		FieldBorder:        s.Hex("#0A0A0A").Alpha(0.10),
		FieldHover:         s.Hex("#0A0A0A").Alpha(0.18),
		ControlHoverBorder: s.Hex("#0A0A0A").Alpha(0.16),
		FocusHalo:          s.Hex("#171717").Alpha(0.10),
		Tick:               s.Hex("#737373").Alpha(0.45),
		DangerSurface:      s.Hex("#D00009").Alpha(0.06),
		DangerBorder:       s.Hex("#D00009").Alpha(0.32),
		DangerHover:        s.Hex("#D00009").Alpha(0.10),

		Accent:        s.Hex("#171717"),
		AccentHover:   s.Hex("#262626"),
		AccentPressed: s.Hex("#0A0A0A"),
		OnAccent:      s.Hex("#FAFAFA"),

		Danger:       s.Hex("#D00009"),
		Warning:      s.Hex("#A16207"),
		Success:      s.Hex("#0F7A3D"),
		ChartInput:   s.Hex("#2A78D6"),
		ChartOutput:  s.Hex("#D45B2A"),
		ChartContext: s.Hex("#138F63"),

		Selection: s.RGBA(23, 23, 23, 0.10),
		Focus:     s.RGBA(23, 23, 23, 0.45),
		Scrollbar: s.RGBA(10, 10, 10, 0.18),
		Inverse:   s.Hex("#171717"),
		OnInverse: s.Hex("#FAFAFA"),

		ShadowFaint:   s.RGBA(0, 0, 0, 0.04),
		ShadowControl: s.RGBA(0, 0, 0, 0.12),
		ShadowRaised:  s.RGBA(0, 0, 0, 0.08),
		ShadowOverlay: s.RGBA(0, 0, 0, 0.16),
		Scrim:         s.RGBA(0, 0, 0, 0.35),
	}
}

// Dark is the desk at night. Ink and accent lift so the same hierarchy survives; measured
// contrast: Ink on Paper 16.3:1, InkMuted on Paper 6.6:1, InkTertiary on Paper 3.6:1,
// OnAccent on Accent 14.2:1. Both themes use the same neutral scale, so they read as one
// product rather than two skins.
func Dark() Palette {
	return Palette{
		Shell:      s.Hex("#181818"),
		Rail:       s.Hex("#181818"),
		Paper:      s.Hex("#1C1C1C"),
		Sheet:      s.Hex("#262626"),
		Field:      s.Hex("#262626"),
		Hover:      s.Hex("#262626"),
		Pressed:    s.Hex("#303030"),
		Selected:   s.Hex("#2A2A2A"),
		Rule:       s.Hex("#2E2E2E"),
		RuleStrong: s.Hex("#3D3D3D"),
		Edge:       s.Hex("#4A4A4A"),
		RuleFaint:  s.Hex("#2E2E2E").Alpha(0.55),
		RuleSubtle: s.Hex("#2E2E2E").Alpha(0.65),
		RuleMid:    s.Hex("#2E2E2E").Alpha(0.75),

		Ink:                s.Hex("#FAFAFA"),
		InkMuted:           s.Hex("#A1A1A1"),
		InkTertiary:        s.Hex("#737373"),
		FieldBorder:        s.Hex("#FAFAFA").Alpha(0.10),
		FieldHover:         s.Hex("#FAFAFA").Alpha(0.18),
		ControlHoverBorder: s.Hex("#FAFAFA").Alpha(0.16),
		FocusHalo:          s.Hex("#E5E5E5").Alpha(0.10),
		Tick:               s.Hex("#A1A1A1").Alpha(0.45),
		DangerSurface:      s.Hex("#FF6467").Alpha(0.06),
		DangerBorder:       s.Hex("#FF6467").Alpha(0.32),
		DangerHover:        s.Hex("#FF6467").Alpha(0.10),

		Accent:        s.Hex("#E5E5E5"),
		AccentHover:   s.Hex("#F5F5F5"),
		AccentPressed: s.Hex("#D4D4D4"),
		OnAccent:      s.Hex("#171717"),

		Danger:  s.Hex("#FF6467"),
		Warning: s.Hex("#E0A458"),
		Success: s.Hex("#6FC29B"),

		ChartInput:   s.Hex("#3987E5"),
		ChartOutput:  s.Hex("#D95926"),
		ChartContext: s.Hex("#199E70"),
		Selection:    s.RGBA(229, 229, 229, 0.16),
		Focus:        s.RGBA(229, 229, 229, 0.55),
		Scrollbar:    s.RGBA(250, 250, 250, 0.20),
		Inverse:      s.Hex("#FAFAFA"),
		OnInverse:    s.Hex("#171717"),

		ShadowFaint:   s.RGBA(0, 0, 0, 0.24),
		ShadowControl: s.RGBA(0, 0, 0, 0.30),
		ShadowRaised:  s.RGBA(0, 0, 0, 0.36),
		ShadowOverlay: s.RGBA(0, 0, 0, 0.50),
		Scrim:         s.RGBA(0, 0, 0, 0.52),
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
func Elevation(p Palette, level int) (dy, blur float32, color s.Color) {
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
