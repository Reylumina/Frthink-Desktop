package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// The reply half of the dock: how one answer is drawn, its reasoning section,
// its token line, and the per-message menu with the variant stepper. The
// transcript, the composer and the user turns stay in writer_chat.go.

func (a *App) replyMessageRow(c *ui.Context, s *Session, message *models.ChatMessage) ui.Element {
	p := deskPalette(c.Theme())
	if a.chatReplyOpen == nil {
		a.chatReplyOpen = map[string]bool{}
	}
	streaming := s.Streaming && s.StreamingMessageID == message.ID
	open := a.chatReplyOpen[message.ID] || streaming
	rim := p.Sheet.Mix(ui.Hex("#FFFFFF"), 0.25)
	row := ui.Column(c).Padding(Space2, 0, Space2, 0)
	row.Children(func() {
		cardCol := ui.Column(c).FillWidth().Padding(Space3, Space4).Gap(Space2).Radius(RadiusSheet).
			Background(p.Sheet).Border(1, p.Rule).InsetShadow(0, 1, 0, 0, rim).
			Transition(motionSurface)
		cardCol.Children(func() {
			// Identity line + optional thinking disclosure sit above the prose so the
			// reply has a clear visual anchor and reasoning leads into the answer.
			ui.Column(c).FillWidth().Gap(Space2).Children(func() {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(Space2).Children(func() {
					toggle := clickableBase(c).Label("展开回复").Height(ControlHeightSmall).
						Padding(0, Space1).Gap(Space2).AlignItems(ui.Center).Radius(RadiusTight).
						Background(ui.Transparent).Transition(motionPress)
					if open {
						toggle.Label("收起回复")
					}
					if toggle.Hovered() {
						toggle.Background(p.Hover)
					}
					if toggle.Pressed() {
						toggle.Scale(0.97, 0.97)
					}
					toggle.Children(func() {
						ui.Box(c).Size(22, 22).Radius(RadiusTight).Background(p.Accent.Alpha(0.12)).Center().Children(func() {
							ui.Icon(c, iconSpark).Size(13, 13).TextColor(p.Accent)
						})
						ui.Text(c, "码字机").FontSize(TypeCaptionSize).FontWeight(600).TextColor(p.InkMuted).MaxLines(1).Shrink(0)
						rotation := float32(0)
						if open {
							rotation = 90
						}
						ui.Icon(c, iconChevronRight).Size(11, 11).Rotate(rotation).Transition(motionSwitch).TextColor(p.InkTertiary)
					})
					if toggle.Clicked() && !streaming {
						a.chatReplyOpen[message.ID] = !open
						a.Invalidate()
					}
					a.reasoningTrigger(c, message, p)
				})
				a.reasoningPanel(c, message, p)
				expandProgress := animateExpand(cardCol, open)
				if open || expandProgress > 0 {
					clip := ui.Column(c).FillWidth().Shrink(0)
					var inner ui.Element
					clip.Children(func() {
						inner = ui.Column(c).FillWidth().Shrink(0).Opacity(expandProgress)
						inner.Children(func() {
							a.chatBody(c, s, message, p)
						})
					})
					if expandProgress < 1 {
						clip.ClipY().Height(expandProgress * inner.Bounds().H)
					}
				}
				if !open && expandProgress < 0.35 {
					snippet := strings.TrimSpace(message.Content())
					if snippet == "" {
						snippet = "（空回复）"
					} else {
						snippet = preview(snippet, 48)
					}
					ui.Text(c, snippet).FontSize(TypeSmallSize).TextColor(p.InkMuted).
						FillWidth().MaxLines(1)
				}
			})
			footer := ui.Row(c).Height(28).AlignItems(ui.Center).Gap(Space2)
			footer.Children(func() {
				if message.ContextModeValue() == models.MessageContextSummaryOnly {
					ui.Text(c, "仅发摘要").FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
				} else if message.ContextModeValue() == models.MessageContextExcluded {
					ui.Text(c, "不发送").FontSize(TypeCaptionSize).TextColor(p.InkTertiary)
				}
				if s.isInterrupted(message.ID) {
					ui.Text(c, "已中断").TextColor(p.Warning).FontSize(TypeCaptionSize)
				}
				a.messageTokenLine(c, message, p)
				if message.HasBranches() && !s.Streaming {
					a.variantPicker(c, s, message, p)
				}
				ui.Spacer(c).Grow(1)
				if s.Streaming || a.chatSelection || (!row.Hovered() && !row.FocusWithin()) {
					return
				}
				if strings.TrimSpace(message.Content()) != "" {
					a.messageIconButton(c, iconPlus, "插入到光标处", func() { s.Insert(a, *message) })
					a.messageIconButton(c, iconRefresh, "重新生成", func() { s.Regenerate(a, message.ID) })
					a.messageIconButton(c, iconCopy, "复制", func() { a.copyMessageText(message.Content()) })
				}
				a.replyMenuButton(c, s, message)
			})
		})
	})
	return row
}

// replyMenuButton is the ⋯ that carries a reply's occasional actions, drawn
// like the icons beside it.
func (a *App) replyMenuButton(c *ui.Context, s *Session, message *models.ChatMessage) {
	a.messageMenuButton(c, "回复操作", func(m *ui.Menu) { a.replyMenu(c, s, message, m) })
}

// messageTokenLine reports the turn's size in the footer, where the eye finds
// it after reading the reply: a plain count, not an approximation mark.
func (a *App) messageTokenLine(c *ui.Context, message *models.ChatMessage, p palette) {
	tokens := llm.Estimate(message.Content())
	if reasoning := message.Reasoning(); reasoning != "" {
		tokens += llm.Estimate(reasoning)
	}
	if tokens <= 0 {
		return
	}
	ui.Box(c).Height(24).Center().Children(func() {
		ui.Text(c, fmt.Sprintf("%d token", tokens)).
			FontSize(TypeCaptionSize).LineHeight(TypeTightLine).TextColor(p.InkTertiary).
			FontFeatures("tnum").Padding(0, 0, 2*TextOpticalRise, 0)
	})
}

// reasoningTrigger opens a reply's thinking from the diagnostic line below the
// answer. The disclosure remains visible at rest; the secondary prose stays
// collapsed until the author asks for it.
func (a *App) reasoningTrigger(c *ui.Context, message *models.ChatMessage, p palette) {
	reasoning := strings.TrimSpace(message.Reasoning())
	if reasoning == "" {
		return
	}
	if a.chatThinkingOpen == nil {
		a.chatThinkingOpen = map[string]bool{}
	}
	open := a.chatThinkingOpen[message.ID]
	trigger := clickableBase(c).Label("思考过程").Height(ControlHeightSmall).Padding(0, Space1).
		Radius(RadiusTight).Background(ui.Transparent).Border(0, ui.Transparent).Transition(motionHover)
	if trigger.Hovered() {
		trigger.Background(p.Hover)
	}
	trigger.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(Space1).Children(func() {
			rotation := float32(0)
			if open {
				rotation = 90
			}
			ui.Icon(c, iconChevronRight).Size(10, 10).Rotate(rotation).TextColor(p.InkTertiary)
			ui.Text(c, "思考过程").FontSize(TypeCaptionSize).LineHeight(TypeCaptionLine).
				TextColor(p.InkMuted)
		})
	})
	if trigger.Clicked() {
		a.chatThinkingOpen[message.ID] = !open
		a.Invalidate()
	}
}

// reasoningPanel is the opened thinking, drawn above the reply in a quiet
// left-accented card so it stays visually distinct from the answer below.
func (a *App) reasoningPanel(c *ui.Context, message *models.ChatMessage, p palette) {
	reasoning := strings.TrimSpace(message.Reasoning())
	if reasoning == "" || !a.chatThinkingOpen[message.ID] {
		return
	}
	ui.Row(c).FillWidth().Padding(Space3).Gap(Space3).Radius(RadiusControl).
		Background(p.Field).Border(1, p.Rule).AlignItems(ui.Stretch).
		Children(func() {
			ui.Box(c).Width(2).FillHeight().Radius(RadiusPill).Background(p.Accent.Alpha(0.55))
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				a.reasoningParagraphs(c, reasoning, p)
			})
		})
}

func (a *App) reasoningParagraphs(c *ui.Context, reasoning string, p palette) {
	gap := float32(a.settings.ParagraphGap)
	if gap < 0 {
		gap = 0
	}
	ui.Column(c).FillWidth().Gap(gap).Children(func() {
		for _, paragraph := range splitProseParagraphs(reasoning) {
			ui.Text(c, paragraph).FontSize(TypeSmallSize).LineHeight(TypeSmallLine).
				TextColor(p.InkMuted)
		}
	})
}

// chatBody draws one reply. Plain prose takes the body's size and line height
// with natural left alignment; structured replies keep the Markdown renderer.
func (a *App) chatBody(c *ui.Context, s *Session, message *models.ChatMessage, p palette) {
	text := message.Content()
	streaming := message.ID == s.StreamingMessageID
	// A reply that opens with a bold-only line is a chapter, not a paragraph.
	// Set it as a head with its own rule so the prose below reads as a book.
	title, rest := splitChatChapterTitle(text)
	if title != "" {
		ui.Column(c).FillWidth().Gap(Space3).Children(func() {
			ui.Text(c, title).FontSize(TypeSubtitleSize).FontWeight(600).
				LineHeight(TypeSubtitleLine).LetterSpacing(-0.3).TextColor(p.Ink)
			writerSheetRule(c)
		})
		text = rest
	}
	if !isPlainProse(text) {
		if streaming {
			markdown.Stream(c, text, &a.md)
		} else {
			markdown.View(c, text, &a.md)
		}
		return
	}
	if text == "" {
		return
	}
	gap := float32(a.settings.ParagraphGap)
	if gap < 0 {
		gap = 0
	}
	ui.Column(c).FillWidth().Gap(gap).Children(func() {
		for _, paragraph := range splitProseParagraphs(text) {
			ui.Text(c, paragraph).FontSize(float32(a.settings.BodyFontSize)).
				LineHeight(a.writerProseLineHeight()).TextColor(p.Ink)
		}
	})
}

// splitChatChapterTitle pulls a leading bold-only line out of a reply. A bold
// line in the middle is emphasis and stays in the body; only the first line
// earns the chapter head.
func splitChatChapterTitle(text string) (string, string) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) < 2 {
		return "", text
	}
	first := strings.TrimSpace(lines[0])
	if len(first) < 4 || !strings.HasPrefix(first, "**") || !strings.HasSuffix(first, "**") {
		return "", text
	}
	title := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(first, "**"), "**"))
	if title == "" || strings.Contains(title, "**") {
		return "", text
	}
	return title, strings.Join(lines[1:], "\n")
}

// rowMenuButton is the ⋯ that opens a row's menu. It draws the same three dots
// the message footers draw, so a menu control looks the same wherever it sits.
func rowMenuButton(c *ui.Context, build func(*ui.Menu)) ui.Element {
	p := deskPalette(c.Theme())
	button := clickableBase(c).Label("更多操作").Size(24, 24).Center().Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).Transition(motionHover)
	color := p.InkTertiary
	if button.Hovered() {
		button.Background(p.Hover)
		color = p.Ink
	}
	button.Children(func() {
		ui.Icon(c, iconMore).Size(14, 14).TextColor(color)
	})
	button.Menu(build)
	return button
}

// replyMenu carries the actions that are occasional: the clipboard, the append,
// the rollback, the context mode and the way out of the turn.
func (a *App) replyMenu(c *ui.Context, s *Session, message *models.ChatMessage, m *ui.Menu) {
	_ = c
	if strings.TrimSpace(message.Content()) != "" {
		if m.Item("复制").Chosen() {
			a.copyMessageText(message.Content())
		}
		if m.Item("追加到末尾").Chosen() {
			s.AppendToManuscript(a, *message)
		}
	}
	if m.Item("回退到此").Chosen() {
		a.rollbackTo(s, message.ID)
	}
	m.Separator()
	label := "折叠为摘要…"
	if message.ContextModeValue() == models.MessageContextSummaryOnly {
		label = "编辑摘要…"
	} else if message.ContextModeValue() == models.MessageContextExcluded {
		label = "折叠为摘要…"
	}
	if m.Item(label).Chosen() {
		a.beginPrune(s, message.ID)
	}
	if message.ContextModeValue() == models.MessageContextNormal {
		if m.Item("不发给模型").Chosen() {
			s.setMessageContextMode(a, message.ID, models.MessageContextExcluded)
			a.Toast("已设为此条不发给模型")
		}
	} else if m.Item("恢复发送原文").Chosen() {
		s.setMessageContextMode(a, message.ID, models.MessageContextNormal)
		a.Toast("已恢复发送原文")
	}
	if message.HasBranches() {
		if m.Item("清理历史版本").Chosen() {
			s.KeepOnlySelectedVariant(message.ID)
			s.scheduleSave(a)
			a.Toast("已清理历史版本")
		}
	}
	m.Separator()
	if m.Item("多选消息").Chosen() {
		a.beginChatSelection(s, message.ID)
	}
	label = "删除气泡"
	if message.HasBranches() {
		label = "删除当前版本"
	}
	if m.Item(label).Danger().Chosen() {
		if message.HasBranches() {
			s.DeleteSelectedVariant(a, message.ID)
			a.Toast("已删除当前版本")
			return
		}
		s.DeleteMessage(a, message.ID)
		a.Toast("已删除消息")
	}
}

func (a *App) variantPicker(c *ui.Context, s *Session, message *models.ChatMessage, p palette) {
	a.variantStep(c, iconChevronRight, 180, "上一版本", func() { s.SelectVariant(a, message.ID, -1) })
	ui.Text(c, fmt.Sprintf("%d/%d", message.SelectedVariant+1, len(message.Variants))).
		TextColor(p.InkTertiary).FontSize(TypeCaptionSize).FontFeatures("tnum")
	a.variantStep(c, iconChevronRight, 0, "下一版本", func() { s.SelectVariant(a, message.ID, 1) })
}

// variantStep is one chevron of the version switcher. The arrows are drawn, not
// typed: a ‹ and a › come from the text system and sit on a different optical
// center from the icons beside them.
func (a *App) variantStep(c *ui.Context, glyph *ui.SVG, rotation float32, label string, onClick func()) {
	p := deskPalette(c.Theme())
	button := clickableBase(c).Label(label).Size(20, 20).Center().Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).Transition(motionHover)
	color := p.InkTertiary
	if button.Hovered() {
		button.Background(p.Hover)
		color = p.Ink
	}
	button.Children(func() {
		ui.Icon(c, glyph).Size(12, 12).Rotate(rotation).TextColor(color)
	})
	if button.Clicked() {
		onClick()
	}
}
