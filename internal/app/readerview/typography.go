package readerview

import (
	"fmt"
	"strings"
	"unicode/utf8"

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

func previewText(text string, limit int) string {
	if limit < 0 {
		limit = 0
	}
	if !strings.ContainsAny(text, "\r\n") {
		count := 0
		for offset := 0; offset < len(text); {
			if count == limit {
				return text[:offset] + "…"
			}
			_, size := utf8.DecodeRuneInString(text[offset:])
			if size == 0 {
				break
			}
			offset += size
			count++
		}
		return text
	}
	var builder strings.Builder
	builder.Grow(min(len(text), limit*3+3))
	runes := 0
	truncated := false
	writePart := func(part string) bool {
		for offset := 0; offset < len(part); {
			if runes >= limit {
				truncated = true
				return false
			}
			r, size := utf8.DecodeRuneInString(part[offset:])
			if size == 0 {
				break
			}
			builder.WriteRune(r)
			offset += size
			runes++
		}
		return true
	}
	first := true
	start := 0
	for i := 0; i <= len(text); i++ {
		if i < len(text) && text[i] != '\r' && text[i] != '\n' {
			continue
		}
		part := strings.TrimSpace(text[start:i])
		start = i + 1
		if part == "" {
			continue
		}
		if !first && !writePart("；") {
			break
		}
		first = false
		if !writePart(part) {
			break
		}
	}
	if truncated {
		builder.WriteString("…")
	}
	return builder.String()
}

func formatCount(count int) string {
	if count >= 10000 {
		return fmt.Sprintf("%.1f 万", float64(count)/10000)
	}
	return fmt.Sprintf("%d", count)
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

// ShouldIndent reports whether a line takes the reader's body indentation.
func ShouldIndent(text string) bool {
	trimmed := strings.TrimSpace(text)
	return trimmed != "" && !isMarkdownBlockLine(trimmed)
}

// Indent adds classic Chinese two-em first-line indentation ("\u3000\u3000")
// to every body paragraph line, normalizing existing leading spaces/tabs and
// skipping empty lines and Markdown structural lines.
func Indent(text string) string {
	if text == "" {
		return text
	}
	unchanged := true
	for start := 0; ; {
		end := strings.IndexByte(text[start:], '\n')
		line := text[start:]
		if end >= 0 {
			line = text[start : start+end]
		}
		trimmed := strings.TrimSpace(line)
		if ShouldIndent(line) {
			if len(line) != len(trimmed)+6 || !strings.HasPrefix(line, "\u3000\u3000") || line[6:] != trimmed {
				unchanged = false
				break
			}
		} else if line != trimmed {
			unchanged = false
			break
		}
		if end < 0 {
			break
		}
		start += end + 1
	}
	if unchanged {
		return text
	}
	var builder strings.Builder
	builder.Grow(len(text) + 6)
	start := 0
	first := true
	for {
		if !first {
			builder.WriteByte('\n')
		}
		first = false
		end := strings.IndexByte(text[start:], '\n')
		line := text[start:]
		if end >= 0 {
			line = text[start : start+end]
		}
		trimmed := strings.TrimSpace(line)
		if trimmed != "" && !isMarkdownBlockLine(trimmed) {
			builder.WriteString("\u3000\u3000")
		}
		builder.WriteString(trimmed)
		if end < 0 {
			break
		}
		start += end + 1
	}
	return builder.String()
}

func isMarkdownBlockLine(trimmed string) bool {
	if strings.HasPrefix(trimmed, "#") ||
		strings.HasPrefix(trimmed, ">") ||
		strings.HasPrefix(trimmed, "```") ||
		strings.HasPrefix(trimmed, "- ") ||
		strings.HasPrefix(trimmed, "* ") ||
		strings.HasPrefix(trimmed, "+ ") ||
		strings.HasPrefix(trimmed, "---") ||
		strings.HasPrefix(trimmed, "***") ||
		strings.HasPrefix(trimmed, "___") {
		return true
	}
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	return i > 0 && i+1 < len(trimmed) && (trimmed[i] == '.' || trimmed[i] == ')') && trimmed[i+1] == ' '
}
