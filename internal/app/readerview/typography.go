package readerview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

func currentTypography(props Props) Typography {
	typography := Typography{
		FontFamily:   design.FontFamily,
		FontSize:     models.DefaultBodyFontSize,
		LineHeight:   models.DefaultReaderLineHeight,
		ParagraphGap: models.DefaultParagraphGap,
	}
	if props.Typography != nil {
		typography = props.Typography()
	}
	if typography.FontFamily == "" {
		typography.FontFamily = fontFamilyFor(typography.Font)
	}
	if typography.FontFamily == "" {
		typography.FontFamily = design.FontFamily
	}
	return typography
}

func fontFamilyFor(choice models.ReaderFontChoice) string {
	switch choice {
	case models.ReaderFontWenkai:
		return "LXGW WenKai, LXGW WenKai Screen, LXGW WenKai GB, 霞鹜文楷, KaiTi, STKaiti, Kaiti SC, BiauKai, " + design.FontFamily
	case models.ReaderFontSerif:
		return "Noto Serif SC, Source Han Serif SC, 思源宋体, Songti SC, STSong, SimSun, NSimSun, Georgia, serif"
	case models.ReaderFontSans:
		return "PingFang SC, Microsoft YaHei UI, Noto Sans SC, Segoe UI, system-ui, sans-serif"
	default:
		return design.FontFamily
	}
}

func underlineTab(label string, active bool) ui.Element {
	c := ui.Current()
	tab := kit.Clickable().Label(label).Role(ui.RoleTab).AccessSelected(active).FocusRing(false).Style(
		style.Height(design.ControlHeightSmall),
		style.Padding(0, design.Space1),
		style.Radius(0),
		style.Background(style.Transparent),
		style.Pressed(style.Scale(0.97)),
		kit.MotionPress,
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			attrs := style.Of(
				style.Hover(style.Background(p.Hover)),
				style.Focused(style.Background(p.Hover)),
			)
			if active {
				return style.Of(
					attrs,
					style.BorderWidth(0, 0, 2, 0),
					style.BorderColor(p.Accent),
				)
			}
			return style.Of(
				attrs,
				style.BorderWidth(0),
				style.BorderColor(style.Transparent),
			)
		}),
	)
	tab.Children(func() {
		ui.Text(label).Style(
			style.FontSize(design.TypeSmallSize),
			style.MaxLines(1),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				weight := 400
				color := p.InkMuted
				if active {
					weight = 600
					color = p.Ink
				}
				return style.Of(
					style.FontWeight(style.Weight(weight)),
					style.TextColor(color),
					style.GroupHover(style.TextColor(p.Ink)),
				)
			}),
		)
	})
	return tab
}

// TextWidth returns the reader's prose measure for a page width and font size.
func TextWidth(pageWidth float32, narrow bool, fontSize float64) float32 {
	width := pageWidth - 56
	if !narrow {
		width = pageWidth - 120
	}
	if fontSize <= 0 {
		fontSize = 17
	}
	measure := float32(fontSize * 36)
	if limit := measure * 46 / 36; width > limit {
		width = limit
	}
	if width < 260 {
		width = 260
	}
	return width
}

// BandWidth returns the footer band width, including its horizontal inset.
func BandWidth(pageWidth float32, narrow bool, fontSize float64) float32 {
	return TextWidth(pageWidth, narrow, fontSize) + design.Space6*2
}

// DarkTheme swaps the frame to the active family's dark palette while the
// reader's night paper is open.
func DarkTheme(theme *ui.Theme) *ui.Theme {
	if theme == nil {
		return nil
	}
	dark := *theme
	dark.Dark = true
	design.ApplyTheme(&dark, design.For(&dark))
	dark.Background = design.ReaderDarkPaper
	dark.Text = design.ReaderDarkInk
	return &dark
}

// Ink returns the current theme ink, falling back to the desk palette.
func Ink(theme *ui.Theme) style.Color {
	if theme != nil {
		return theme.Text
	}
	return design.For(nil).Ink
}
