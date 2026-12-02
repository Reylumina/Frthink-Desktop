package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
)

// translationPage follows TranslationPane: a fixed source editor at the top,
// the translation actions under it, then one scrolling list of segments. A
// segment shows its source and, under a hairline, its translation; the
// per-segment menu holds the occasional actions. The desktop adds only the
// reader tabs and the way back to the writer around that pane.

func (a *App) translationPage(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开书项目…").TextColor(c.Theme().TextMuted)
		})
		return
	}
	s.Sync(a)
	theme := c.Theme()
	provider := a.translationProvider()
	providerLabel := "尚未选择 AI 服务商"
	if provider != nil {
		providerLabel = provider.DisplayTitle() + " · " + provider.ResolvedModel()
	}
	stale := s.TranslationVersion != s.SourceEditor.Version() && strings.TrimSpace(s.SourceEditor.String()) != ""
	narrow := isNarrow(c) || a.pageWidth(c) < 760

	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Padding(Space5, Space5).Gap(Space3).AlignItems(ui.Center).
			Background(theme.Background).Children(func() {
			a.readerModeTabs(c, s, 1)
			if !narrow {
				keepOneLine(ui.Text(c, providerLabel).TextColor(theme.TextMuted).FontSize(TypeCaptionSize).Grow(1), providerLabel)
			} else {
				ui.Spacer(c).Grow(1)
			}
			if quietButton(c, "返回创作").Clicked() {
				a.router.Push("/write/" + s.Project.ID)
			}
		})
		ui.Divider(c)
		ui.Column(c).Grow(1).FillWidth().Padding(0, a.translationGutter(c)).Children(func() {
			a.translationSourceSection(c, s)
			ui.Divider(c)
			a.translationActionSection(c, s, stale)
			ui.Divider(c)
			if len(s.TranslationPlan) == 0 {
				return
			}
			a.translationSegmentList(c, s)
		})
	})
}

func (a *App) importTranslationSource(s *Session) {
	a.showOpenFile("导入翻译原文", []string{"txt", "md", "markdown"}, func(path string) {
		a.applyTranslationSource(s, path)
	})
}

// applyTranslationSource reads the chosen source off the UI thread. The limit is 50 MiB
// and the plan rebuild segments the whole text, so doing it here froze the window for
// as long as the disk and the segmenter needed.
func (a *App) applyTranslationSource(s *Session, path string) {
	go func() {
		text, err := readTranslationSource(path)
		a.runOnUI(func() {
			if a.session != s {
				return
			}
			if err != nil {
				a.Error(err.Error())
				return
			}
			s.SourceEditor.Set(text)
			s.RebuildTranslationPlan()
			a.Toast(fmt.Sprintf("已导入原文，共 %d 段", len(s.TranslationPlan)))
		})
	}()
}

// readTranslationSource is the blocking half: stat, size guard, read and decode.
func readTranslationSource(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("读取文件信息失败：%w", err)
	}
	const maxBytes = 50 * 1024 * 1024
	if info.Size() > maxBytes {
		return "", fmt.Errorf("原文文件过大（超过 50 MiB）")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("读取文件失败：%w", err)
	}
	text, err := models.DecodeTextFile(data)
	if err != nil {
		return "", fmt.Errorf("读取文件失败：%w", err)
	}
	return text, nil
}

// translationSourceSection is the iOS source block: a headline row with the
// import action, then a fixed-height editor with its own scroll.
func (a *App) translationSourceSection(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	ui.Column(c).FillWidth().Padding(Space5, Space5).Gap(Space3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, "原文").FontSize(TypeUISize).FontWeight(600).Grow(1)
			if textAction(c, "导入文件").Disabled(s.TranslationRunning).Clicked() {
				a.importTranslationSource(s)
			}
		})
		ui.Column(c).FillWidth().Height(160).Padding(Space2, Space3).
			Background(p.Sheet).Border(1, p.Rule).Radius(RadiusControl).Children(func() {
			editor.View(c, s.SourceState).Grow(1).FillWidth()
		})
	})
}

// translationActionSection is the primary and secondary actions with the
// progress line, the stale notice and the errors directly under them.
func (a *App) translationActionSection(c *ui.Context, s *Session, stale bool) {
	theme := c.Theme()
	ui.Column(c).FillWidth().Padding(Space3, Space5).Gap(Space2).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
			canTranslate := !s.TranslationRunning && len(s.pendingTranslationIndexes()) > 0
			translate := primaryButton(c, "翻译全部").Disabled(!canTranslate)
			if translate.Clicked() && canTranslate {
				s.StartTranslation(a, s.pendingTranslationIndexes(), false)
			}
			if secondaryButton(c, "分段").Disabled(s.TranslationRunning).Clicked() {
				s.RebuildTranslationPlan()
			}
			if s.TranslationRunning {
				if secondaryButton(c, "停止").Clicked() {
					s.StopTranslation(a)
				}
			} else if secondaryButton(c, "重译全部").Disabled(len(s.TranslationPlan) == 0).Clicked() {
				s.StartTranslation(a, s.allTranslationIndexes(), true)
			}
			ui.Spacer(c).Grow(1)
		})
		if len(s.TranslationPlan) > 0 {
			ui.Text(c, fmt.Sprintf("进度 %d/%d 段", s.TranslationDone, s.TranslationTotal)).
				TextColor(theme.TextMuted).FontSize(TypeCaptionSize).FontFeatures("tnum")
		}
		if stale {
			ui.Text(c, "原文已修改").TextColor(theme.Warning).FontSize(TypeCaptionSize)
		}
		if s.SourceLoadFailed {
			ui.Text(c, "原文文件无法读取，已停止写回，修复 source.txt 后重新打开。").
				TextColor(theme.Danger).FontSize(TypeCaptionSize)
		}
		if s.TranslationFailed {
			ui.Text(c, "译文读取失败，已停止写回，修复 translations.json 后重新打开。").
				TextColor(theme.Danger).FontSize(TypeCaptionSize)
		}
		if s.TranslationError != "" {
			ui.Text(c, s.TranslationError).TextColor(theme.Danger).FontSize(TypeCaptionSize)
		}
	})
}

// translationSegmentList is the iOS 分段 list: every segment carries its
// number, a cached mark, and the per-segment menu; its source and translation
// read one under the other at the body's measure.
func (a *App) translationSegmentList(c *ui.Context, s *Session) {
	theme := c.Theme()
	p := deskPalette(theme)
	a.translationList.Key = func(i int) any {
		item := s.TranslationPlan[i]
		return fmt.Sprintf("%d-%s", item.Index, item.Hash)
	}
	a.translationList.Label = func(i int) string { return models.SingleLine(s.TranslationPlan[i].Text) }
	ui.Row(c).FillWidth().Padding(Space3, Space5).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "分段").FontSize(TypeUISize).FontWeight(600).Grow(1)
		ui.Text(c, fmt.Sprintf("%d 段", len(s.TranslationPlan))).TextColor(theme.TextMuted).
			FontSize(TypeCaptionSize).FontFeatures("tnum")
	})
	ui.List(c, &a.translationList, len(s.TranslationPlan), func(i int) {
		item := s.TranslationPlan[i]
		translated, hasTranslation := s.translationText(item.Hash)
		ui.Column(c).FillWidth().Padding(Space3, Space5).Gap(Space2).Children(func() {
			head := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2)
			revealed := head.Hovered()
			head.Children(func() {
				ui.Text(c, fmt.Sprintf("第 %d 段", item.Index+1)).FontSize(TypeCaptionSize).
					TextColor(theme.TextMuted).FontFeatures("tnum")
				if hasTranslation {
					ui.Text(c, "已缓存").FontSize(TypeCaptionSize).TextColor(theme.Success)
				}
				ui.Spacer(c).Grow(1)
				menu := rowMenuButton(c, func(m *ui.Menu) {
					if m.Item("重译这一段").Disabled(s.TranslationRunning).Chosen() {
						s.StartTranslation(a, []int{item.Index}, true)
					}
					if hasTranslation {
						if m.Item("复制译文").Chosen() {
							a.copyMessageText(translated)
						}
					}
				})
				quietUntilHover(menu, revealed)
			})
			ui.Text(c, item.Text).FontSize(float32(a.settings.BodyFontSize)).
				LineHeight(float32(a.settings.ReaderLineHeight)).TextColor(theme.Text).
				FillWidth().JustifyText()
			if hasTranslation {
				ui.Box(c).FillWidth().Height(1).Background(p.Rule)
				ui.Text(c, translated).FontSize(TypeSmallSize).LineHeight(TypeBodyLine).
					TextColor(theme.TextMuted).FillWidth().JustifyText()
			} else {
				ui.Text(c, "未翻译").FontSize(TypeCaptionSize).TextColor(theme.TextMuted)
			}
		})
	}).Scrollbars(false).Grow(1)
}

// translationGutter keeps the pane at a reading measure on a wide window, as
// the phone's list is already inset by its own margins. The sections keep their
// own padding inside it.
func (a *App) translationGutter(c *ui.Context) float32 {
	width := a.pageWidth(c)
	if width <= 760 {
		return 0
	}
	gutter := (width - 760) / 2
	if gutter < Space5 {
		gutter = Space5
	}
	return gutter
}
