package app

import (
	"fmt"
	"os"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
)

// translationPage is the desktop bilingual translation workbench: on wide
// screens it splits into a full-height source & controls pane on the left and
// a carded segment stream on the right; narrow windows stack cleanly.
func (a *App) translationPage(c *ui.Context, id string) {
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column(c).Fill().Center().Children(func() {
			ui.Text(c, "正在打开书项目…").TextColor(c.Theme().TextMuted)
		})
		return
	}
	s.Sync(a)
	p := deskPalette(c.Theme())
	provider := a.translationProvider()
	providerLabel := "尚未选择 AI 服务商"
	if provider != nil {
		providerLabel = provider.DisplayTitle() + " · " + provider.ResolvedModel()
	}
	stale := s.TranslationVersion != s.SourceEditor.Version() && strings.TrimSpace(s.SourceEditor.String()) != ""
	narrow := isNarrow(c) || a.pageWidth(c) < 860

	ui.Column(c).Fill().Background(p.Paper).Children(func() {
		ui.Column(c).FillWidth().Background(p.Sheet).Padding(Space3, Space5, 0, Space5).Gap(Space2).Children(func() {
			ui.Row(c).FillWidth().Gap(Space3).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "翻译工作台").FontSize(TypeSmallSize).FontWeight(600).TextColor(p.Ink)
				if !narrow {
					keepOneLine(ui.Text(c, providerLabel).TextColor(p.InkMuted).FontSize(TypeCaptionSize).Grow(1), providerLabel)
				} else {
					ui.Spacer(c).Grow(1)
				}
				if quietButton(c, "阅读").Clicked() {
					a.router.Push("/read/" + s.Project.ID)
				}
				if quietButton(c, "返回创作").Clicked() {
					a.router.Push("/write/" + s.Project.ID)
				}
			})
			divider(c)
		})

		if narrow {
			ui.Column(c).Grow(1).FillWidth().Padding(Space3, Space4).Gap(Space3).Children(func() {
				a.translationSourceCard(c, s, true)
				a.translationControlCard(c, s, stale)
				a.translationSegmentPane(c, s)
			})
			return
		}

		band := a.pageWidth(c) - Space8
		if band > 1240 {
			band = 1240
		}
		ui.Row(c).Grow(1).Width(band).AlignSelf(ui.Center).Padding(Space4, 0, Space5, 0).
			Gap(Space4).AlignItems(ui.Stretch).Children(func() {
			ui.Column(c).Width(380).FillHeight().Gap(Space4).Children(func() {
				a.translationSourceCard(c, s, false)
				a.translationControlCard(c, s, stale)
			})
			ui.Column(c).Grow(1).MinWidth(0).FillHeight().Children(func() {
				a.translationSegmentPane(c, s)
			})
		})
	})
}

func (a *App) importTranslationSource(s *Session) {
	a.showOpenFile("导入翻译原文", []string{"txt", "md", "markdown"}, func(path string) {
		a.applyTranslationSource(s, path)
	})
}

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

func (a *App) translationSourceCard(c *ui.Context, s *Session, compact bool) {
	p := deskPalette(c.Theme())
	box := cardMaterial(c).FillWidth().Padding(Space4).Gap(Space3)
	if compact {
		box.Height(200)
	} else {
		box.Grow(1).MinHeight(220)
	}
	box.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
			ui.Text(c, "原文").FontSize(TypeHeadingSize).FontWeight(600).TextColor(p.Ink).Grow(1)
			if textAction(c, "导入文件").Disabled(s.TranslationRunning).Clicked() {
				a.importTranslationSource(s)
			}
		})
		ui.Column(c).FillWidth().Grow(1).Padding(Space2, Space3).
			Background(p.Field).Border(1, p.Rule).Radius(RadiusControl).Children(func() {
			editor.View(c, s.SourceState).Grow(1).FillWidth()
		})
	})
}

func (a *App) translationControlCard(c *ui.Context, s *Session, stale bool) {
	p := deskPalette(c.Theme())
	cardMaterial(c).FillWidth().Padding(Space4).Gap(Space3).Children(func() {
		ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Wrap().Children(func() {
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
		})
		if len(s.TranslationPlan) > 0 {
			ui.Column(c).FillWidth().Gap(Space1).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("进度 %d/%d 段", s.TranslationDone, s.TranslationTotal)).
						TextColor(p.InkMuted).FontSize(TypeCaptionSize).FontFeatures("tnum").Grow(1)
					if s.TranslationTotal > 0 {
						pct := (s.TranslationDone * 100) / s.TranslationTotal
						ui.Text(c, fmt.Sprintf("%d%%", pct)).
							TextColor(p.InkTertiary).FontSize(TypeCaptionSize).FontFeatures("tnum")
					}
				})
				ratio := float32(0)
				if s.TranslationTotal > 0 {
					ratio = float32(s.TranslationDone) / float32(s.TranslationTotal)
				}
				ui.Row(c).FillWidth().Height(4).Radius(RadiusPill).Background(p.Field).Clip().Children(func() {
					if ratio > 0 {
						ui.Box(c).FillHeight().Grow(ratio).Background(p.Accent).Radius(RadiusPill)
					}
					if ratio < 1 {
						ui.Spacer(c).Grow(1 - ratio)
					}
				})
			})
		}
		if stale {
			ui.Text(c, "原文已修改，点击「分段」刷新列表。").TextColor(p.Warning).FontSize(TypeCaptionSize)
		}
		if s.SourceLoadFailed {
			ui.Text(c, "原文文件无法读取，已停止写回，修复 source.txt 后重新打开。").
				TextColor(p.Danger).FontSize(TypeCaptionSize)
		}
		if s.TranslationFailed {
			ui.Text(c, "译文读取失败，已停止写回，修复 translations.json 后重新打开。").
				TextColor(p.Danger).FontSize(TypeCaptionSize)
		}
		if s.TranslationError != "" {
			ui.Text(c, s.TranslationError).TextColor(p.Danger).FontSize(TypeCaptionSize)
		}
	})
}

func (a *App) translationSegmentPane(c *ui.Context, s *Session) {
	p := deskPalette(c.Theme())
	a.translationList.Key = func(i int) any {
		item := s.TranslationPlan[i]
		return fmt.Sprintf("%d-%s", item.Index, item.Hash)
	}
	a.translationList.Label = func(i int) string { return models.SingleLine(s.TranslationPlan[i].Text) }

	ui.Column(c).Fill().Gap(Space3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, "分段对照").FontSize(TypeHeadingSize).FontWeight(600).TextColor(p.Ink).Grow(1)
			ui.Text(c, fmt.Sprintf("%d 段", len(s.TranslationPlan))).TextColor(p.InkMuted).
				FontSize(TypeCaptionSize).FontFeatures("tnum")
		})
		if len(s.TranslationPlan) == 0 {
			cardMaterial(c).FillWidth().Padding(Space6).Center().Gap(Space2).Children(func() {
				ui.Text(c, "还没有分段").FontSize(TypeBodySize).FontWeight(600).TextColor(p.Ink)
				ui.Text(c, "在左侧粘贴或导入原文，点击「分段」即可开始逐段对照翻译。").
					FontSize(TypeSmallSize).TextColor(p.InkMuted)
			})
			return
		}
		scrollFade(ui.List(c, &a.translationList, len(s.TranslationPlan), func(i int) {
			item := s.TranslationPlan[i]
			translated, hasTranslation := s.translationText(item.Hash)
			ui.Column(c).FillWidth().Padding(0, 0, Space3, 0).Children(func() {
				seg := cardMaterial(c).FillWidth().Padding(Space4).Gap(Space2)
				seg.Children(func() {
					head := ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2)
					revealed := head.Hovered()
					head.Children(func() {
						ui.Text(c, fmt.Sprintf("第 %d 段", item.Index+1)).FontSize(TypeCaptionSize).
							TextColor(p.InkTertiary).FontFeatures("tnum")
						if hasTranslation {
							statusPill(c, "已缓存")
						} else {
							statusPillIn(c, "未翻译", p.InkTertiary)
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
						LineHeight(float32(a.settings.ReaderLineHeight)).TextColor(p.Ink).
						FillWidth()
					if hasTranslation {
						divider(c)
						ui.Text(c, translated).FontSize(TypeSmallSize).LineHeight(TypeBodyLine).
							TextColor(p.InkMuted).FillWidth()
					}
				})
			})
		}).Scrollbars(false).Grow(1))
	})
}
