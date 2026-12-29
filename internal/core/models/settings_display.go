package models

// AppTheme is the window appearance.
type AppTheme string

// The appearance choices: follow the system, light, dark.
const (
	ThemeSystem AppTheme = "system"
	ThemeLight  AppTheme = "light"
	ThemeDark   AppTheme = "dark"
)

// ReaderFontChoice selects the prose font family across reading, editing and
// conversation surfaces, mirroring Android v0.8.227's ReaderFontChoice.
type ReaderFontChoice string

// The bundled reader typefaces beside the system default.
const (
	ReaderFontSystemDefault ReaderFontChoice = "systemDefault"
	ReaderFontWenkai        ReaderFontChoice = "wenkai"
	ReaderFontSerif         ReaderFontChoice = "serif"
	ReaderFontSans          ReaderFontChoice = "sans"
)

// AllReaderFontChoices lists all supported reader font choices in UI order.
func AllReaderFontChoices() []ReaderFontChoice {
	return []ReaderFontChoice{
		ReaderFontSystemDefault,
		ReaderFontWenkai,
		ReaderFontSerif,
		ReaderFontSans,
	}
}

// Title returns the Simplified Chinese display name for settings.
func (f ReaderFontChoice) Title() string {
	switch f {
	case ReaderFontWenkai:
		return "霞鹜文楷（WENKAI）"
	case ReaderFontSerif:
		return "衬线体（宋体）"
	case ReaderFontSans:
		return "无衬线体（黑体）"
	default:
		return "系统默认"
	}
}

// MotionFrameRate mirrors Android v0.8.227's MotionFrameRate enum.
type MotionFrameRate string

// The motion frame-rate values kept for archive parity.
const (
	MotionFPS60  MotionFrameRate = "FPS_60"
	MotionFPS120 MotionFrameRate = "FPS_120"
)

// Title returns the Simplified Chinese display name for settings.
func (m MotionFrameRate) Title() string {
	switch m {
	case MotionFPS120:
		return "120 FPS（高刷）"
	default:
		return "60 FPS（省电）"
	}
}

// EffectiveReaderFontSize returns the configured prose font size, preferring
// the reader display override when set.
func (s AppSettings) EffectiveReaderFontSize() float64 {
	if s.ReaderDisplayFontSize >= MinBodyFontSize {
		return s.ReaderDisplayFontSize
	}
	return s.BodyFontSize
}

// EffectiveReaderLineHeight returns the configured prose line height, preferring
// the reader display override when set.
func (s AppSettings) EffectiveReaderLineHeight() float64 {
	if s.ReaderDisplayLineHeight >= MinReaderLineHeight {
		return s.ReaderDisplayLineHeight
	}
	return s.ReaderLineHeight
}

// EffectiveReaderParagraphGap returns the configured prose paragraph gap,
// preferring the reader display override when set.
func (s AppSettings) EffectiveReaderParagraphGap() float64 {
	if s.ReaderDisplayParagraphGap > 0 {
		return s.ReaderDisplayParagraphGap
	}
	return s.ParagraphGap
}
