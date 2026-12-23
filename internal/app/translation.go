package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// translationPage is the desktop bilingual translation workbench: on wide
// screens it splits into a full-height source & controls pane on the left and
// a carded segment stream on the right; narrow windows stack cleanly.
func (a *App) translationPage(id string) {
	c := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("正在打开书项目…").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	s.Sync(a)
	ui.Watch(c.Theme, func(theme, _ *ui.Theme) {
		s.SourceState.Theme = a.editorTheme(theme)
	})
	provider := a.translationProvider()
	providerLabel := "尚未选择 AI 服务商"
	if provider != nil {
		providerLabel = provider.DisplayTitle() + " · " + provider.ResolvedModel()
	}
	stale := s.TranslationVersion != s.SourceEditor.Version() && sourceNonEmpty(s)
	narrow := isNarrow() || a.pageWidth() < 860

	ui.Column().Style(fillAreaStyle).Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Background(deskColor(c, func(p palette) style.Color { return p.Sheet })),
		).Children(func() {
			workbenchTopBar(func() {
				ui.Text("翻译工作台").Style(
					style.FontSize(TypeHeadingSize),
					style.FontWeight(600),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				)
				if !narrow {
					keepOneLine(ui.Text(providerLabel).Style(
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
						style.FontSize(TypeCaptionSize),
						style.Grow(1),
					), providerLabel)
				} else {
					ui.Spacer().Style(style.Grow(1))
				}
				quietButton("阅读").OnClick(func() {
					a.switchPage("/read/" + s.Project.ID)
				})
				quietButton("返回创作").OnClick(func() {
					a.goBack("/write/" + s.Project.ID)
				})
			})
		})

		if narrow {
			ui.Column().Style(
				style.Grow(1),
				style.Width(style.Fill),
				style.Padding(Space3, Space4),
				style.Gap(Space3),
			).Children(func() {
				a.translationSourceCard(s, true)
				a.translationControlCard(s, stale)
				a.translationSegmentPane(s)
			})
			return
		}

		band := a.pageWidth() - Space8
		if band > 1240 {
			band = 1240
		}
		ui.Row().Style(
			style.Grow(1),
			style.Width(band),
			style.AlignSelf(style.Center),
			style.Padding(Space4, 0, Space5, 0),
			style.Gap(Space4),
			style.Align(style.Stretch),
		).Children(func() {
			ui.Column().Style(style.Width(380), style.Height(style.Fill), style.Gap(Space4)).Children(func() {
				a.translationSourceCard(s, false)
				a.translationControlCard(s, stale)
			})
			ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill)).Children(func() {
				a.translationSegmentPane(s)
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
			s.SourceLoadFailed = false
			s.SourceEditor.Set(text)
			s.RebuildTranslationPlan()
			s.SaveNow(a)
			if s.SourceEditor.Modified() {
				s.SourceLoadFailed = true
				a.Error("原文保存失败，已停止写回；修复 source.txt 后重新打开。")
				return
			}
			a.Toast(fmt.Sprintf("已导入原文，共 %d 段", len(s.TranslationPlan)))
		})
	}()
}

func readTranslationSource(path string) (string, error) {
	data, err := readFileWithin(path, maxTranslationBytes, "原文文件")
	if err != nil {
		return "", err
	}
	text, err := models.DecodeTextFile(data)
	if err != nil {
		return "", fmt.Errorf("读取文件失败：%w", err)
	}
	return text, nil
}

func (a *App) translationSourceCard(s *Session, compact bool) {
	c := ui.Current()
	box := cardMaterial().Style(style.Width(style.Fill), style.Padding(Space4), style.Gap(Space3))
	if compact {
		box.Style(style.Height(200))
	} else {
		box.Style(style.Grow(1), style.MinHeight(220))
	}
	box.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
			ui.Text("原文").Style(
				style.FontSize(TypeHeadingSize),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.Grow(1),
			)
			textAction("导入文件").Disabled(s.TranslationRunning).OnClick(func() {
				a.importTranslationSource(s)
			})
		})
		ui.Column().Style(
			style.Width(style.Fill),
			style.Grow(1),
			style.Padding(Space2, Space3),
			style.Background(deskColor(c, func(p palette) style.Color { return p.Field })),
			style.BorderWidth(1),
			style.BorderColor(deskColor(c, func(p palette) style.Color { return p.Rule })),
			style.Radius(RadiusControl),
		).Children(func() {
			editor.View(s.SourceState).Style(style.Grow(1), style.Width(style.Fill))
		})
	})
}

func (a *App) translationControlCard(s *Session, stale bool) {
	c := ui.Current()
	cardMaterial().Style(style.Width(style.Fill), style.Padding(Space4), style.Gap(Space3)).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Gap(Space2),
			style.Align(style.Center),
			style.Wrap(true),
		).Children(func() {
			canTranslate := !s.TranslationRunning && s.TranslationDone < s.TranslationTotal
			primaryButton("翻译全部").Disabled(!canTranslate).OnClick(func() {
				if canTranslate {
					s.StartTranslation(a, s.pendingTranslationIndexes(), false)
				}
			})
			secondaryButton("分段").Disabled(s.TranslationRunning).OnClick(func() {
				s.RebuildTranslationPlan()
				a.Invalidate()
			})
			if s.TranslationRunning {
				secondaryButton("停止").OnClick(func() {
					s.StopTranslation(a)
				})
			} else {
				secondaryButton("重译全部").Disabled(len(s.TranslationPlan) == 0).OnClick(func() {
					s.StartTranslation(a, s.allTranslationIndexes(), true)
				})
			}
		})
		if len(s.TranslationPlan) > 0 {
			ui.Column().Style(style.Width(style.Fill), style.Gap(Space1)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
					ui.Textf("进度 %d/%d 段", s.TranslationDone, s.TranslationTotal).Style(
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						style.FontSize(TypeCaptionSize),
						style.FontFeatures("tnum"),
						style.Grow(1),
					)
					if s.TranslationTotal > 0 {
						pct := (s.TranslationDone * 100) / s.TranslationTotal
						ui.Textf("%d%%", pct).Style(
							style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
							style.FontSize(TypeCaptionSize),
							style.FontFeatures("tnum"),
						)
					}
				})
				ratio := float32(0)
				if s.TranslationTotal > 0 {
					ratio = float32(s.TranslationDone) / float32(s.TranslationTotal)
				}
				ui.Row().Style(
					style.Width(style.Fill),
					style.Height(4),
					style.Radius(RadiusPill),
					style.Background(deskColor(c, func(p palette) style.Color { return p.Field })),
					style.Overflow(style.Clip),
				).Children(func() {
					if ratio > 0 {
						ui.Box().Style(
							style.Height(style.Fill),
							style.Grow(ratio),
							style.Background(deskColor(c, func(p palette) style.Color { return p.Accent })),
							style.Radius(RadiusPill),
						)
					}
					if ratio < 1 {
						ui.Spacer().Style(style.Grow(1 - ratio))
					}
				})
			})
		}
		if stale {
			ui.Text("原文已修改，点击「分段」刷新列表。").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Warning })),
				style.FontSize(TypeCaptionSize),
			)
		}
		if s.SourceLoadFailed {
			kit.ErrorCallout("原文文件无法读取", "已停止写回，修复 source.txt 后重新打开。", "", nil)
		}
		if s.TranslationFailed {
			kit.ErrorCallout("译文读取失败", "已停止写回，修复 translations.json 后重新打开。", "", nil)
		}
		if s.TranslationError != "" {
			kit.ErrorCallout("翻译失败", s.TranslationError, "", nil)
		}
	})
}

func (a *App) translationSegmentPane(s *Session) {
	c := ui.Current()
	items := s.TranslationPlan

	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(Space3)).Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text("分段对照").Style(
				style.FontSize(TypeHeadingSize),
				style.FontWeight(600),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
				style.Grow(1),
			)
			ui.Textf("%d 段", len(s.TranslationPlan)).Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				style.FontSize(TypeCaptionSize),
				style.FontFeatures("tnum"),
			)
		})
		if len(s.TranslationPlan) == 0 {
			cardMaterial().Style(style.Width(style.Fill), style.Padding(Space6)).Children(func() {
				emptyState(iconTranslate, "还没有分段", "在左侧粘贴或导入原文，点击「分段」开始翻译。", "", nil)
			})
			return
		}
		ui.List(items, func(item models.PlannedTranslation) string {
			return fmt.Sprintf("%d-%s", item.Index, item.Hash)
		}, func(item models.PlannedTranslation, _ ui.ListRow) {
			translated, hasTranslation := s.translationText(item.Hash)
			ui.Column().Style(style.Width(style.Fill), style.Padding(0, 0, Space3, 0)).Children(func() {
				seg := cardMaterial().Style(style.Width(style.Fill), style.Padding(Space5), style.Gap(Space3))
				seg.Children(func() {
					head := ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2))
					head.Children(func() {
						ui.Textf("第 %d 段", item.Index+1).Style(
							style.FontSize(TypeCaptionSize),
							style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
							style.FontFeatures("tnum"),
						)
						if hasTranslation {
							statusPillIn("已翻译", deskColor(c, func(p palette) style.Color { return p.Success }))
						} else {
							statusPillIn("待翻译", deskColor(c, func(p palette) style.Color { return p.InkTertiary }))
						}
						ui.Spacer().Style(style.Grow(1))
						menu := a.moreMenuButton(fmt.Sprintf("seg:%d", item.Index), "更多操作", func(m *popMenu) {
							m.DisabledItem("重译这一段", s.TranslationRunning, func() {
								s.StartTranslation(a, []int{item.Index}, true)
							})
							if hasTranslation {
								m.Item("复制译文", func() {
									a.copyMessageText(translated)
								})
							}
						})
						quietUntilHover(menu)
					})
					ui.Text(item.Text).Style(
						style.FontSize(TypeSmallSize),
						style.LineHeight(TypeBodyLine),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
						style.Width(style.Fill),
					)
					if hasTranslation {
						divider()
						ui.Text(readerIndent(translated)).Style(
							style.Font(a.readerFontFamily()),
							style.FontSize(float32(a.settings.EffectiveReaderFontSize())),
							style.LineHeight(float32(a.settings.EffectiveReaderLineHeight())),
							style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
							style.Width(style.Fill),
						)
					}
				})
			})
		}).RowLabel(func(item models.PlannedTranslation) string { return models.SingleLine(item.Text) }).Scrollbars(false).Style(style.Grow(1))
	})
}
