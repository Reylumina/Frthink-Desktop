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
	row := ui.Column(c).Padding(Space2, 0, Space2, 0)
	row.Children(func() {
		// Editorial prose column directly on the paper substrate with a quiet
		// left accent rule instead of a heavy boxed card around every reply.
		ruleColor := p.Accent.Alpha(0.28)
		if streaming {
			ruleColor = p.Accent.Alpha(0.75)
		}
		cardCol := ui.Column(c).FillWidth().Padding(Space2, 0, Space2, Space4).Gap(Space2).
			BorderWidth(0, 0, 0, 2).BorderColor(ruleColor).Transition(motionSurface)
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
						ui.Icon(c, iconSpark).Size(14, 14).TextColor(p.Accent)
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
				a.reasoningPanel(c, cardCol, message, p)
				if open {
					ui.Column(c).Key("reply-body:" + message.ID).FillWidth().Shrink(0).
						Transition(motionCollapse).Children(func() {
						ui.Column(c).Key(fmt.Sprintf("reply-var:%s:%d", message.ID, message.SelectedVariant)).
							FillWidth().Shrink(0).Transition(motionTabSwap).Children(func() {
							a.chatBody(c, s, message, p)
						})
					})
				} else {
					snippet := strings.TrimSpace(message.Content())
					if snippet == "" {
						snippet = "（空回复）"
					} else {
						snippet = preview(snippet, 48)
					}
					ui.Text(c, snippet).Key("reply-snippet:" + message.ID).
						Font(a.uiFontFamily()).FontSize(a.writerBodyFontSize()).
						LineHeight(a.writerProseLineHeight()).TextColor(p.InkMuted).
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
				a.messageTokenLine(c, s, message, p)
				if message.HasBranches() && !s.Streaming {
					a.variantPicker(c, s, message, p)
				}
				ui.Spacer(c).Grow(1)
				if s.Streaming || a.chatSelection || (!row.Hovered() && !row.FocusWithin() && a.replyMenuID != message.ID) {
					return
				}
				if strings.TrimSpace(message.Content()) != "" {
					a.messageIconButton(c, iconPlus, "插入到光标处", func() { s.Insert(a, *message) })
					a.messageIconButton(c, iconRefresh, "重新生成", func() { s.Regenerate(a, message.ID) })
					a.messageIconButton(c, iconCopy, "复制", func() { a.copyMessageText(message.Content()) })
				}
				a.replyMenuButton(c, s, message, p)
			})
		})
	})
	return row
}

type cachedMessageTokens struct {
	variant      int
	contentLen   int
	reasoningLen int
	tokens       int
}

// messageTokenLine reports the turn's size in the footer, where the eye finds
// it after reading the reply: a plain count, not an approximation mark.
func (a *App) messageTokenLine(c *ui.Context, s *Session, message *models.ChatMessage, p palette) {
	content := message.Content()
	reasoning := message.Reasoning()
	streaming := s != nil && s.Streaming && s.StreamingMessageID == message.ID
	var tokens int
	if !streaming && s != nil {
		if s.tokenCache == nil {
			s.tokenCache = make(map[string]cachedMessageTokens, 16)
		} else if cached, ok := s.tokenCache[message.ID]; ok &&
			cached.variant == message.SelectedVariant &&
			cached.contentLen == len(content) &&
			cached.reasoningLen == len(reasoning) {
			tokens = cached.tokens
		}
	}
	if tokens == 0 {
		tokens = llm.Estimate(content)
		if reasoning != "" {
			tokens += llm.Estimate(reasoning)
		}
		if !streaming && s != nil {
			s.tokenCache[message.ID] = cachedMessageTokens{
				variant:      message.SelectedVariant,
				contentLen:   len(content),
				reasoningLen: len(reasoning),
				tokens:       tokens,
			}
		}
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
// left-accented card with a smooth spring enter/exit transition.
func (a *App) reasoningPanel(c *ui.Context, _ ui.Element, message *models.ChatMessage, p palette) {
	reasoning := strings.TrimSpace(message.Reasoning())
	if reasoning == "" || !a.chatThinkingOpen[message.ID] {
		return
	}
	ui.Row(c).Key("reply-thinking:"+message.ID).FillWidth().Padding(Space3).Gap(Space3).
		Radius(RadiusControl).Background(p.Field).Border(1, p.Rule).
		AlignItems(ui.Stretch).Transition(motionSurface).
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

// writerBodyFontSize returns the active prose size (clamped to 12..20 pt)
// shared by expanded replies, collapsed previews, and user bubbles on the
// writing page so nothing shifts when toggling or comparing turns.
func (a *App) writerBodyFontSize() float32 {
	size := float32(a.settings.BodyFontSize)
	if size < float32(models.MinBodyFontSize) {
		return float32(models.MinBodyFontSize)
	}
	if size > float32(models.MaxBodyFontSize) {
		return float32(models.MaxBodyFontSize)
	}
	return size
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
			ui.Text(c, title).Font(a.uiFontFamily()).FontSize(TypeSubtitleSize).FontWeight(600).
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
	bodySize := a.writerBodyFontSize()
	bodyLine := a.writerProseLineHeight()
	ui.Column(c).FillWidth().Gap(gap).Children(func() {
		for _, paragraph := range splitProseParagraphs(text) {
			ui.Text(c, paragraph).Font(a.uiFontFamily()).FontSize(bodySize).
				LineHeight(bodyLine).TextColor(p.Ink)
		}
	})
}

// splitChatChapterTitle pulls a leading bold-only line out of a reply. A bold
// line in the middle is emphasis and stays in the body; only the first line
// earns the chapter head.
func splitChatChapterTitle(text string) (string, string) {
	nl := strings.IndexByte(text, '\n')
	if nl < 0 {
		return "", text
	}
	first := strings.TrimSpace(strings.TrimSuffix(text[:nl], "\r"))
	if len(first) < 4 || !strings.HasPrefix(first, "**") || !strings.HasSuffix(first, "**") {
		return "", text
	}
	title := strings.TrimSpace(first[2 : len(first)-2])
	if title == "" || strings.Contains(title, "**") {
		return "", text
	}
	return title, text[nl+1:]
}

// replyMenuButton renders a compact 132 DIP overflow menu for assistant turns.
func (a *App) replyMenuButton(c *ui.Context, s *Session, message *models.ChatMessage, p palette) {
	open := a.replyMenuID == message.ID
	m := ui.MenuBase(c, &open)
	m.Trigger.Cursor(ui.CursorPointer).Label("回复操作").Tooltip("回复操作").
		Size(24, 24).Center().Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).Transition(motionPress)
	color := p.InkTertiary
	if open || m.Trigger.Hovered() {
		m.Trigger.Background(p.Hover)
		color = p.Ink
	}
	if m.Trigger.Pressed() {
		m.Trigger.Scale(0.92, 0.92)
	}
	m.Trigger.Children(func() {
		ui.Icon(c, iconMore).Size(14, 14).TextColor(color)
	})
	m.Popup(func(panel ui.Element) {
		stylePopover(c, panel, 132, Space2).Gap(1)
		item := func(label string, danger bool) bool {
			it := m.Item().Cursor(ui.CursorPointer).FillWidth().Height(28).
				Padding(0, Space2).Radius(RadiusTight).Justify(ui.Start).
				AlignItems(ui.Center).Transition(motionPress)
			textColor := p.Ink
			if danger {
				textColor = p.Danger
			}
			if it.Highlighted() || it.Hovered() {
				if danger {
					it.Background(p.Danger.Alpha(0.10))
				} else {
					it.Background(p.Hover)
				}
			}
			it.Children(func() {
				ui.Text(c, label).FontSize(TypeSmallSize).TextColor(textColor).MaxLines(1)
			})
			return it.Clicked()
		}
		if strings.TrimSpace(message.Content()) != "" {
			if item("复制", false) {
				a.copyMessageText(message.Content())
			}
			if item("追加到末尾", false) {
				s.AppendToManuscript(a, *message)
			}
			if message.Role == models.RoleAssistant {
				if item("提取人物卡", false) {
					a.ingestCharacterCard(s, *message)
				}
			}
		}
		if item("回退到此", false) {
			a.rollbackTo(s, message.ID)
		}
		if message.HasBranches() {
			divider(c)
			if item("清理历史版本", false) {
				s.KeepOnlySelectedVariant(message.ID)
				s.scheduleSave(a)
				a.Toast("已清理历史版本")
			}
		}
		divider(c)
		if item("多选消息", false) {
			a.beginChatSelection(s, message.ID)
		}
		label := "删除气泡"
		if message.HasBranches() {
			label = "删除当前版本"
		}
		if item(label, true) {
			if message.HasBranches() {
				s.DeleteSelectedVariant(a, message.ID)
				a.Toast("已删除当前版本")
				return
			}
			s.DeleteMessage(a, message.ID)
			a.Toast("已删除消息")
		}
	})
	// MyGo closes the menu inside Popup for Escape, Tab, an outside press and
	// a chosen item, after writing the closed state into open. Copy it back
	// only now, or the next build reads a stale id and reopens the menu.
	if open {
		a.replyMenuID = message.ID
	} else if a.replyMenuID == message.ID {
		a.replyMenuID = ""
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
	button := clickableBase(c).Label(label).Tooltip(label).Size(20, 20).Center().Radius(RadiusTight).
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
