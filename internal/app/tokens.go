package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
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
	TypeBodySize     float32 = design.TypeBodySize
	TypeBodyLine     float32 = design.TypeBodyLine
	TypeUISize       float32 = design.TypeUISize
	TypeUILine       float32 = design.TypeUILine
	TypeSmallSize    float32 = design.TypeSmallSize
	TypeSmallLine    float32 = design.TypeSmallLine
	TypeCaptionSize  float32 = design.TypeCaptionSize
	TypeCaptionLine  float32 = design.TypeCaptionLine
	TypeMicroSize    float32 = design.TypeMicroSize
	TypeTightLine    float32 = design.TypeTightLine
	TextOpticalRise  float32 = design.TextOpticalRise

	// Chapter headings share one scale in the manuscript editor, reader and
	// conversation replies; the surface still chooses the UI or reader family.
	ChapterTitleSize float32 = TypeSubtitleSize
	ChapterTitleLine float32 = TypeSubtitleLine
)

// Layout metrics specific to the desk shell.
const (
	SidebarWidthWide   float32 = 216
	SidebarWidthNarrow float32 = 64

	// PreviewWidth is the manuscript column beside the conversation on a wide
	// window. It is wider than the inspector because it holds prose at the
	// body's own measure rather than a list of rows.
	PreviewWidth    float32 = 460
	PreviewMinWidth float32 = 320
	PreviewMaxWidth float32 = 720

	PanelGutter float32 = 24

	// readerSearchDebounce is the quiet period before a reader search scans the
	// book off the UI thread after typing.
	readerSearchDebounce = 140 * time.Millisecond
)

// bodyMeasure is the reading measure of the manuscript: 36 characters at the body size.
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

// Motion tokens. Following iOS spring physics: fast initial attack, smooth
// critically-damped deceleration, zero layout-box trailing on ordinary
// buttons/cards, and no overlapping ghost exits or blur smearing.
var (
	motionHover    = kit.MotionHover
	motionPress    = kit.MotionPress
	motionSurface  = kit.MotionSurface
	motionSwitch   = kit.MotionSwitch
	motionOverlay  = kit.MotionOverlay
	motionTabSwap  = kit.MotionTabSwap
	motionCollapse = kit.MotionCollapse
)

var (
	// springSheet drives the chat rail's active capsule (matched geometry);
	// dialogs fade in through kit.Dialog's own SpringSheet.
	springSheet = kit.SpringSheet
	// springPage is the iOS navigation push and pop: 350 ms, critically
	// damped, so the page arrives at once without overshoot.
	springPage = ui.Animation{Spring: ui.SpringOptions{Duration: 350 * time.Millisecond, Bounce: 0}}
)

// pageEnterFor bounds how long a page keeps its entrance transition. It must
// stay while the spring runs, and end after it: a remount once the slide is
// over, such as a window resize across the shell breakpoint, must not replay
// the entrance.
var pageEnterFor = springPage.Spring.SettleTime() + 16*time.Millisecond

// pageSlide is how far a pushed or popped page travels. iOS moves the whole
// width on a phone; a desktop keeps the direction readable with a short slide.
const pageSlide float32 = 40

// motionScroll glides the transcript between anchor turns with zero overshoot.
var motionScroll = kit.MotionScroll

// railSettle is how long the tracked scroll offset must hold still before the
// anchor jump restores the list's top padding: two frames at 60 fps.
const railSettle = 32 * time.Millisecond

// readerCacheDelay keeps parsed reader paragraphs alive for the page slide
// back to the reader. It follows the same settle time, so the cache is
// released exactly when the entrance has finished.
var readerCacheDelay = springPage.Spring.SettleTime()

// pcCorePollInterval paces job polling while heavy distillation runs on the
// local PC Core server.
var pcCorePollInterval = 500 * time.Millisecond
