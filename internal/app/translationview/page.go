// Package translationview renders the bilingual translation workbench.
package translationview

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// Props describes everything the translation workbench needs from its owner.
type Props struct {
	ProviderLabel        string
	PageWidth            float32
	Narrow               bool
	Source               *editor.State
	Plan                 []models.PlannedTranslation
	TranslationCache     map[string]string
	Running              bool
	Done                 int
	Total                int
	Stale                bool
	SourceLoadFailed     bool
	TranslationFailed    bool
	TranslationError     string
	ReaderFont           string
	ReaderFontSize       float32
	ReaderLineHeight     float32
	MenuKey              *ui.Signal[string]
	OnRead               func()
	OnBack               func()
	OnImport             func()
	OnTranslateAll       func()
	OnSegment            func()
	OnStop               func()
	OnRetranslateAll     func()
	OnRetranslateSegment func(index int)
	OnCopyTranslation    func(text string)
}

// Render draws the desktop bilingual translation workbench: on wide screens
// it splits into a full-height source and controls pane on the left and a
// carded segment stream on the right; narrow windows stack cleanly.
func Render(p Props) {
	c := ui.Current()
	if p.MenuKey == nil {
		p.MenuKey = ui.NewSignal("")
	}

	ui.Column().Style(kit.FillAreaStyle).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			kit.DeskStyle(c, func(pal design.Palette) style.Attr {
				return style.Background(pal.Sheet)
			}),
		).Children(func() {
			kit.WorkbenchTopBar(func() {
				ui.Text("翻译工作台").Style(
					style.FontSize(design.TypeHeadingSize),
					style.FontWeight(600),
					style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Ink })),
				)
				if !p.Narrow {
					keepOneLine(ui.Text(p.ProviderLabel).Style(
						style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkTertiary })),
						style.FontSize(design.TypeCaptionSize),
						style.Grow(1),
					), p.ProviderLabel)
				} else {
					ui.Spacer().Style(style.Grow(1))
				}
				read := kit.QuietButton("阅读")
				if p.OnRead != nil {
					read.OnClick(p.OnRead)
				}
				back := kit.QuietButton("返回创作")
				if p.OnBack != nil {
					back.OnClick(p.OnBack)
				}
			})
		})

		if p.Narrow {
			ui.Column().Style(
				style.Grow(1),
				style.Width(style.Fill),
				style.Padding(design.Space3, design.Space4),
				style.Gap(design.Space3),
			).Children(func() {
				sourceCard(p, true)
				controlCard(p)
				segmentPane(p)
			})
			return
		}

		band := p.PageWidth - design.Space8
		if band > 1240 {
			band = 1240
		}
		ui.Row().Style(
			style.Grow(1),
			style.Width(band),
			style.AlignSelf(style.Center),
			style.Padding(design.Space4, 0, design.Space5, 0),
			style.Gap(design.Space4),
			style.Align(style.Stretch),
		).Children(func() {
			ui.Column().Style(style.Width(380), style.Height(style.Fill), style.Gap(design.Space4)).Children(func() {
				sourceCard(p, false)
				controlCard(p)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
				segmentPane(p)
			})
		})
	})
}

func sourceCard(p Props, compact bool) {
	c := ui.Current()
	box := kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3))
	if compact {
		box.Style(style.Height(200))
	} else {
		box.Style(style.Grow(1), style.MinHeight(220))
	}
	box.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
			ui.Text("原文").Style(
				style.FontSize(design.TypeHeadingSize),
				style.FontWeight(600),
				style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Ink })),
				style.Grow(1),
			)
			importButton := kit.TextAction("导入文件").Disabled(p.Running)
			if p.OnImport != nil {
				importButton.OnClick(p.OnImport)
			}
		})
		ui.Column().Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.Padding(design.Space2, design.Space3),
			style.Radius(design.RadiusControl),
			kit.DeskStyle(c, func(pal design.Palette) style.Attr {
				return style.Of(
					style.Background(pal.Field),
					style.BorderWidth(1),
					style.BorderColor(pal.Rule),
				)
			}),
		).Children(func() {
			if p.Source != nil {
				editor.View(p.Source).Style(style.Grow(1), style.Width(style.Fill))
			}
		})
	})
}

func controlCard(p Props) {
	kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space4), style.Gap(design.Space3)).Children(func() {
		translationActionRow(p)
		translationProgressBar(p)
		translationStatusCallouts(p)
	})
}

func translationActionRow(p Props) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(design.Space2),
		style.Align(style.Center),
		style.Wrap(true),
	).Children(func() {
		canTranslate := !p.Running && p.Done < p.Total
		translateAll := kit.PrimaryButton("翻译全部").Disabled(!canTranslate)
		if canTranslate && p.OnTranslateAll != nil {
			translateAll.OnClick(p.OnTranslateAll)
		}
		segment := kit.SecondaryButton("分段").Disabled(p.Running)
		if p.OnSegment != nil {
			segment.OnClick(p.OnSegment)
		}
		if p.Running {
			stop := kit.SecondaryButton("停止")
			if p.OnStop != nil {
				stop.OnClick(p.OnStop)
			}
		} else {
			retranslateAll := kit.SecondaryButton("重译全部").Disabled(len(p.Plan) == 0)
			if p.OnRetranslateAll != nil {
				retranslateAll.OnClick(p.OnRetranslateAll)
			}
		}
	})
}

func translationProgressBar(p Props) {
	if len(p.Plan) == 0 {
		return
	}
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space1)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Textf("进度 %d/%d 段", p.Done, p.Total).Style(
				style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.FontSize(design.TypeCaptionSize),
				style.FontFeatures("tnum"),
				style.Grow(1),
			)
			if p.Total > 0 {
				pct := (p.Done * 100) / p.Total
				ui.Textf("%d%%", pct).Style(
					style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkTertiary })),
					style.FontSize(design.TypeCaptionSize),
					style.FontFeatures("tnum"),
				)
			}
		})
		ratio := float32(0)
		if p.Total > 0 {
			ratio = float32(p.Done) / float32(p.Total)
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(4),
			style.Radius(design.RadiusPill),
			style.Background(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Field })),
			style.Overflow(style.Clip),
		).Children(func() {
			if ratio > 0 {
				ui.Box().Style(
					style.Height(style.Fill),
					style.Grow(ratio),
					style.Background(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Accent })),
					style.Radius(design.RadiusPill),
				)
			}
			if ratio < 1 {
				ui.Spacer().Style(style.Grow(1 - ratio))
			}
		})
	})
}

func translationStatusCallouts(p Props) {
	c := ui.Current()
	if p.Stale {
		ui.Text("原文已修改，点击「分段」刷新列表。").Style(
			style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Warning })),
			style.FontSize(design.TypeCaptionSize),
		)
	}
	if p.SourceLoadFailed {
		kit.ErrorCallout("原文文件无法读取", "已停止写回，修复 source.txt 后重新打开。", "", nil)
	}
	if p.TranslationFailed {
		kit.ErrorCallout("译文读取失败", "已停止写回，修复 translations.json 后重新打开。", "", nil)
	}
	if p.TranslationError != "" {
		kit.ErrorCallout("翻译失败", p.TranslationError, "", nil)
	}
}

func segmentPane(p Props) {
	c := ui.Current()
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(design.Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("分段对照").Style(
				style.FontSize(design.TypeHeadingSize),
				style.FontWeight(600),
				style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Ink })),
				style.Grow(1),
			)
			ui.Textf("%d 段", len(p.Plan)).Style(
				style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.FontSize(design.TypeCaptionSize),
				style.FontFeatures("tnum"),
			)
		})
		if len(p.Plan) == 0 {
			kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space6)).Children(func() {
				kit.EmptyState(kit.IconTranslate, "还没有分段", "在左侧粘贴或导入原文，点击「分段」开始翻译。", "", nil)
			})
			return
		}
		ui.List(p.Plan, func(item models.PlannedTranslation) string {
			return fmt.Sprintf("%d-%s", item.Index, item.Hash)
		}, func(item models.PlannedTranslation, _ ui.ListRow) {
			translationSegmentCard(p, item)
		}).RowLabel(func(item models.PlannedTranslation) string { return models.SingleLine(item.Text) }).Scrollbars(false).Style(style.Grow(1))
	})
}

func translationSegmentCard(p Props, item models.PlannedTranslation) {
	c := ui.Current()
	translated, hasTranslation := translationText(p.TranslationCache, item.Hash)
	ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, design.Space3, 0)).Children(func() {
		seg := kit.CardMaterial().Style(style.Width(style.Fill), style.Padding(design.Space5), style.Gap(design.Space3))
		seg.Children(func() {
			segmentCardHeader(p, item, translated, hasTranslation)
			ui.Text(item.Text).Style(
				style.FontSize(design.TypeSmallSize),
				style.LineHeight(design.TypeBodyLine),
				style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkMuted })),
				style.Width(style.Fill),
			)
			if hasTranslation {
				kit.HairlineRule()
				ui.Text(indentTranslation(translated)).Style(
					style.Font(p.ReaderFont),
					style.FontSize(p.ReaderFontSize),
					style.LineHeight(p.ReaderLineHeight),
					style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Ink })),
					style.Width(style.Fill),
				)
			}
		})
	})
}

func segmentCardHeader(p Props, item models.PlannedTranslation, translated string, hasTranslation bool) {
	c := ui.Current()
	retranslate := func() {
		if p.OnRetranslateSegment != nil {
			p.OnRetranslateSegment(item.Index)
		}
	}
	copyTranslation := func() {
		if p.OnCopyTranslation != nil {
			p.OnCopyTranslation(translated)
		}
	}
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(design.Space2)).Children(func() {
		ui.Textf("第 %d 段", item.Index+1).Style(
			style.FontSize(design.TypeCaptionSize),
			style.TextColor(kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkTertiary })),
			style.FontFeatures("tnum"),
		)
		if hasTranslation {
			kit.StatusPill("已翻译", kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.Success }))
		} else {
			kit.StatusPill("待翻译", kit.DeskColor(c, func(pal design.Palette) style.Color { return pal.InkTertiary }))
		}
		ui.Spacer().Style(style.Grow(1))
		menu := kit.MoreMenuButton(p.MenuKey, fmt.Sprintf("seg:%d", item.Index), "更多操作", func(m *kit.PopMenu) {
			m.DisabledItem("重译这一段", p.Running, retranslate)
			if hasTranslation {
				m.Item("复制译文", copyTranslation)
			}
		})
		kit.QuietUntilHover(menu)
	})
}

func keepOneLine(label ui.Element, text string) {
	label.Style(style.SingleLine(true))
	if text != "" {
		label.Tooltip(text)
	}
	label.TooltipTruncated()
}

func translationText(cache map[string]string, hash string) (string, bool) {
	text, ok := cache[hash]
	return text, ok && strings.TrimSpace(text) != ""
}

// indentTranslation adds classic Chinese two-em first-line indentation
// ("\u3000\u3000") to every body paragraph line, normalizing existing leading
// spaces/tabs and skipping empty lines and Markdown structural lines.
func indentTranslation(text string) string {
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
		if trimmed != "" && !isMarkdownBlockLine(trimmed) {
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
	// Ordered list item, e.g. "1. foo" or "12) bar"
	i := 0
	for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
		i++
	}
	if i > 0 && i+1 < len(trimmed) && (trimmed[i] == '.' || trimmed[i] == ')') && trimmed[i+1] == ' ' {
		return true
	}
	return false
}
