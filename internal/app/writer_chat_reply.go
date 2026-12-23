package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// The reply half of the dock: how one answer is drawn, its reasoning section,
// its token line, and the per-message menu with the variant stepper. The
// transcript, the composer and the user turns stay in writer_chat.go.

func (a *App) replyMessageRow(s *Session, message *models.ChatMessage) ui.Element {
	streaming := s.Streaming && s.StreamingMessageID == message.ID
	replyOpen := ui.NewSignal(a.chatReplyOpen[message.ID] || streaming)
	thinkingOpen := ui.NewSignal(a.chatThinkingOpen[message.ID])
	row := ui.Column().Style(style.Padding(Space2, 0, Space2, 0))
	hovered := ui.NewSignal(false)
	row.OnHover(func(in bool) { hovered.Set(in) })
	streamSensitive := func(draw func()) {
		if !streaming {
			draw()
			return
		}
		ui.Dynamic(draw)
	}
	row.Children(func() {
		// Prose sits directly on the paper substrate: no box and no side rule, so
		// the only filled shape in the transcript is the author's own bubble.
		cardCol := ui.Column().Style(style.Width(style.Fill), style.Padding(Space1, 0), style.Gap(Space1), motionSurface)
		cardCol.Children(func() {
			// Identity line + optional thinking disclosure sit above the prose so the
			// reply has a clear visual anchor and reasoning leads into the answer.
			ui.Column().Style(style.Width(style.Fill), style.Gap(Space2)).Children(func() {
				a.replyHeaderRow(s, message, streaming, replyOpen, thinkingOpen, streamSensitive)
				a.replyBodySection(s, message, replyOpen, streamSensitive)
				streamSensitive(func() { a.reasoningPanel(s, message, thinkingOpen) })
			})
			a.replyFooterRow(s, message, row, hovered, streamSensitive)
		})
	})
	return row
}

func (a *App) replyHeaderRow(s *Session, message *models.ChatMessage, streaming bool, replyOpen, thinkingOpen *ui.Signal[bool], streamSensitive func(func())) {
	c := ui.Current()
	ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(Space2)).Children(func() {
		toggle := clickableBase().Label(func() string {
			if replyOpen.Get() {
				return "收起回复"
			}
			return "展开回复"
		}).Style(
			style.Height(ControlHeightSmall),
			style.Padding(0, Space1),
			style.Gap(Space2),
			style.Align(style.Center),
			style.Radius(RadiusTight),
			style.Background(style.Transparent),
			style.Pressed(style.Scale(0.97)),
			motionPress,
			deskStyle(c, func(p palette) style.Attr {
				return style.Hover(style.Background(p.Hover))
			}),
		)
		toggle.Children(func() {
			ui.Text("码字机").Style(
				style.FontSize(TypeCaptionSize),
				style.FontWeight(600),
				style.MaxLines(1),
				style.NoShrink(true),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
			ui.Icon(iconChevronRight).Style(
				style.Width(11),
				style.Height(11),
				style.Rotate(func() float32 {
					if replyOpen.Get() {
						return 90
					}
					return 0
				}),
				motionSwitch,
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			)
		})
		toggle.OnClick(func() {
			if streaming {
				return
			}
			if a.chatReplyOpen == nil {
				a.chatReplyOpen = map[string]bool{}
			}
			next := !replyOpen.Peek()
			a.chatReplyOpen[message.ID] = next
			replyOpen.Set(next)
		})
		streamSensitive(func() { a.reasoningTrigger(s, message, thinkingOpen) })
	})
}

func (a *App) replyBodySection(s *Session, message *models.ChatMessage, replyOpen *ui.Signal[bool], streamSensitive func(func())) {
	c := ui.Current()
	ui.Show(replyOpen, func() {
		ui.Column().Key("reply-body:"+message.ID).Style(style.Width(style.Fill), style.NoShrink(true), motionCollapse).Children(func() {
			ui.Column().Key(fmt.Sprintf("reply-var:%s:%d", message.ID, message.SelectedVariant)).Style(
				style.Width(style.Fill),
				style.NoShrink(true),
				motionTabSwap,
			).Children(func() {
				streamSensitive(func() { a.chatBody(s, message) })
			})
		})
	}, func() {
		snippet := strings.TrimSpace(message.Content())
		if snippet == "" {
			snippet = "（空回复）"
		} else {
			snippet = preview(snippet, 48)
		}
		ui.Text(snippet).Key("reply-snippet:"+message.ID).Style(
			style.Font(a.uiFontFamily()),
			style.FontSize(a.writerBodyFontSize()),
			style.LineHeight(a.writerProseLineHeight()),
			style.Width(style.Fill),
			style.MaxLines(1),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
		)
	})
}

func (a *App) replyFooterRow(s *Session, message *models.ChatMessage, row ui.Element, hovered *ui.Signal[bool], streamSensitive func(func())) {
	c := ui.Current()
	footer := ui.Row().Style(style.Height(24), style.Align(style.Center), style.Gap(Space2))
	footer.Children(func() {
		if message.ContextModeValue() == models.MessageContextSummaryOnly {
			ui.Text("仅发摘要").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			)
		} else if message.ContextModeValue() == models.MessageContextExcluded {
			ui.Text("不发送").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
			)
		}
		if s.isInterrupted(message.ID) {
			ui.Text("已中断").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Warning })),
			)
		}
		streamSensitive(func() { a.messageTokenLine(s, message) })
		if message.HasBranches() && !s.Streaming {
			a.variantPicker(s, message)
		}
		ui.Spacer().Style(style.Grow(1))
		ui.Show(func() bool {
			return !s.Streaming && !a.chatSelection &&
				(hovered.Get() || row.FocusWithin() || a.overflowMenuKey.Get() == replyMenuKey(message.ID))
		}, func() {
			if strings.TrimSpace(message.Content()) != "" {
				a.messageIconButton(iconPlus, "插入到光标处", func() { s.Insert(a, *message) })
				a.messageIconButton(iconRefresh, "重新生成", func() { s.Regenerate(a, message.ID) })
				a.messageIconButton(iconCopy, "复制", func() { a.copyMessageText(message.Content()) })
			}
			a.replyMenuButton(s, message)
		})
	})
}

type cachedMessageTokens struct {
	variant         int
	contentLen      int
	reasoningLen    int
	tokens          int
	bodyTokens      int
	reasoningTokens int
	valid           bool
}

func estimateMessageTokens(variant int, content, reasoning string) cachedMessageTokens {
	body := llm.Estimate(content)
	reasoningTokens := 0
	if reasoning != "" {
		reasoningTokens = llm.Estimate(reasoning)
	}
	return cachedMessageTokens{
		variant:         variant,
		contentLen:      len(content),
		reasoningLen:    len(reasoning),
		tokens:          body + reasoningTokens,
		bodyTokens:      body,
		reasoningTokens: reasoningTokens,
		valid:           true,
	}
}

func bufferedMessageTokens(s *Session, message *models.ChatMessage, streaming bool) cachedMessageTokens {
	content := message.Content()
	reasoning := message.Reasoning()
	if streaming && s != nil && s.streamEstMsgID == message.ID && s.streamEstVar == message.SelectedVariant {
		body := s.streamEstBodyTokens
		reasoningTokens := s.streamEstReasonTokens
		return cachedMessageTokens{
			variant:         message.SelectedVariant,
			contentLen:      len(content),
			reasoningLen:    len(reasoning),
			tokens:          body + reasoningTokens,
			bodyTokens:      body,
			reasoningTokens: reasoningTokens,
			valid:           true,
		}
	}
	if s != nil && !streaming {
		if cached, ok := s.tokenCache[message.ID]; ok && cached.valid &&
			cached.variant == message.SelectedVariant &&
			cached.contentLen == len(content) &&
			cached.reasoningLen == len(reasoning) {
			return cached
		}
	}
	entry := estimateMessageTokens(message.SelectedVariant, content, reasoning)
	if s != nil && !streaming {
		if s.tokenCache == nil {
			s.tokenCache = make(map[string]cachedMessageTokens, 16)
		}
		s.tokenCache[message.ID] = entry
	}
	return entry
}

// messageTokenLine reports the turn's size in the footer, where the eye finds
// it after reading the reply: a plain count, not an approximation mark.
func (a *App) messageTokenLine(s *Session, message *models.ChatMessage) {
	c := ui.Current()
	streaming := s != nil && s.Streaming && s.StreamingMessageID == message.ID
	if streaming {
		s.streamSignal().Get()
		s.reasoningStreamSignal().Get()
		s.flushStreamBuffers()
	}
	tokens := bufferedMessageTokens(s, message, streaming).tokens
	if tokens <= 0 {
		return
	}
	ui.Box().Style(
		style.Height(24),
		style.Align(style.Center),
		style.Justify(style.Center),
	).Children(func() {
		ui.Textf("%d token", tokens).Style(
			style.FontSize(TypeCaptionSize),
			style.LineHeight(TypeTightLine),
			style.FontFeatures("tnum"),
			style.Padding(0, 0, 2*TextOpticalRise, 0),
			style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
		)
	})
}

// reasoningTrigger opens a reply's thinking from the diagnostic line below the
// answer. The disclosure remains visible at rest; the secondary prose stays
// collapsed until the author asks for it.
func (a *App) reasoningTrigger(s *Session, message *models.ChatMessage, open *ui.Signal[bool]) {
	c := ui.Current()
	if s.Streaming && s.StreamingMessageID == message.ID {
		s.reasoningStreamSignal().Get()
		s.flushStreamBuffers()
	}
	reasoning := strings.TrimSpace(message.Reasoning())
	if reasoning == "" {
		return
	}
	triggerStyle := []style.Attr{
		style.Height(ControlHeightSmall),
		style.Padding(0, Space2),
		style.Radius(RadiusTight),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
		motionHover,
		deskStyle(c, func(p palette) style.Attr {
			if open.Get() {
				return style.Background(p.Hover)
			}
			return style.Of(
				style.Background(style.Transparent),
				style.Hover(style.Background(p.Hover)),
			)
		}),
	}
	co := ui.CollapsibleBase(open)
	trigger := co.Trigger.Label("思考过程").Group().Style(triggerStyle...)
	trigger.OnChange(func() {
		if a.chatThinkingOpen == nil {
			a.chatThinkingOpen = map[string]bool{}
		}
		a.chatThinkingOpen[message.ID] = open.Peek()
	})
	trigger.Children(func() {
		ui.Text("思考过程").Style(
			style.FontSize(TypeCaptionSize),
			style.LineHeight(TypeCaptionLine),
			deskStyle(c, func(p palette) style.Attr {
				if open.Get() {
					return style.TextColor(p.InkMuted)
				}
				return style.Of(
					style.TextColor(p.InkTertiary),
					style.GroupHover(style.TextColor(p.InkMuted)),
				)
			}),
		)
	})
}

// reasoningPanel is the opened thinking, drawn below the reply in a quiet
// left-accented card with a smooth spring enter/exit transition.
func (a *App) reasoningPanel(s *Session, message *models.ChatMessage, open *ui.Signal[bool]) {
	if s.Streaming && s.StreamingMessageID == message.ID {
		s.reasoningStreamSignal().Get()
		s.flushStreamBuffers()
	}
	reasoning := strings.TrimSpace(message.Reasoning())
	if reasoning == "" {
		return
	}
	ui.Show(open, func() {
		c := ui.Current()
		ui.Row().Key("reply-thinking:"+message.ID).Style(
			style.Width(style.Fill),
			style.Padding(Space3),
			style.Gap(Space3),
			style.Radius(RadiusControl),
			style.Align(style.Stretch),
			motionSurface,
			style.Background(deskColor(c, func(p palette) style.Color { return p.Field })),
		).Children(func() {
			ui.Box().Style(
				style.Width(2),
				style.Height(style.Fill),
				style.Radius(RadiusPill),
				style.Background(deskColor(c, func(p palette) style.Color { return p.Focus })),
			)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				a.reasoningParagraphs(reasoning)
			})
		})
	})
}

func (a *App) reasoningParagraphs(reasoning string) {
	c := ui.Current()
	gap := float32(a.settings.ParagraphGap)
	if gap < 0 {
		gap = 0
	}
	ui.Column().Style(style.Width(style.Fill), style.Gap(gap)).Children(func() {
		for _, paragraph := range splitProseParagraphs(reasoning) {
			ui.Text(paragraph).Style(
				style.FontSize(TypeSmallSize),
				style.LineHeight(TypeSmallLine),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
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
func (a *App) chatBody(s *Session, message *models.ChatMessage) {
	c := ui.Current()
	streaming := message.ID == s.StreamingMessageID
	if streaming {
		s.streamSignal().Get()
		s.flushStreamBuffers()
	}
	text := message.Content()
	// A reply that opens with a bold-only line is a chapter, not a paragraph.
	// Set it as a head with its own rule so the prose below reads as a book.
	title, rest := splitChatChapterTitle(text)
	if title != "" {
		ui.Column().Style(style.Width(style.Fill), style.Gap(Space3)).Children(func() {
			ui.Text(title).Style(
				style.Font(a.uiFontFamily()),
				style.FontSize(ChapterTitleSize),
				style.FontWeight(600),
				style.LineHeight(ChapterTitleLine),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			)
			writerSheetRule()
		})
		text = rest
	}
	if !isPlainProse(text) {
		if streaming {
			markdown.Stream(text, !streaming, &a.md)
		} else {
			markdown.View(text, &a.md)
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
	ui.Column().Style(style.Width(style.Fill), style.Gap(gap)).Children(func() {
		for _, paragraph := range splitProseParagraphs(text) {
			ui.Text(paragraph).Style(
				style.Font(a.uiFontFamily()),
				style.FontSize(bodySize),
				style.LineHeight(bodyLine),
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
			)
		}
	})
}

// splitChatChapterTitle pulls a leading bold-only line out of a reply. A bold
// line in the middle is emphasis and stays in the body; only the first line
// earns the chapter head.
func splitChatChapterTitle(text string) (string, string) {
	before, after, ok := strings.Cut(text, "\n")
	if !ok {
		return "", text
	}
	first := strings.TrimSpace(strings.TrimSuffix(before, "\r"))
	if len(first) < 4 || !strings.HasPrefix(first, "**") || !strings.HasSuffix(first, "**") {
		return "", text
	}
	title := strings.TrimSpace(first[2 : len(first)-2])
	if title == "" || strings.Contains(title, "**") {
		return "", text
	}
	return title, after
}

func replyMenuKey(messageID string) string { return "reply:" + messageID }

// replyMenuButton renders the assistant turn overflow menu through the shared
// moreMenuButton so only one overflow menu can be open across the writer.
func (a *App) replyMenuButton(s *Session, message *models.ChatMessage) {
	a.moreMenuButton(replyMenuKey(message.ID), "回复操作", func(m *popMenu) {
		if strings.TrimSpace(message.Content()) != "" {
			m.Item("复制", func() {
				a.copyMessageText(message.Content())
			})
			m.Item("追加到末尾", func() {
				s.AppendToManuscript(a, *message)
			})
			if message.Role == models.RoleAssistant {
				m.Item("提取人物卡", func() {
					a.ingestCharacterCard(s, *message)
				})
			}
		}
		m.Item("回退到此", func() {
			a.rollbackTo(s, message.ID)
		})
		if message.HasBranches() {
			m.Separator()
			m.Item("清理历史版本", func() {
				s.KeepOnlySelectedVariant(message.ID)
				s.scheduleSave(a)
				a.Invalidate()
				a.Toast("已清理历史版本")
			})
		}
		m.Separator()
		m.Item("多选消息", func() {
			a.beginChatSelection(s, message.ID)
		})
		label := "删除气泡"
		if message.HasBranches() {
			label = "删除当前版本"
		}
		m.DangerItem(label, func() {
			if message.HasBranches() {
				s.DeleteSelectedVariant(a, message.ID)
				a.Toast("已删除当前版本")
				return
			}
			s.DeleteMessage(a, message.ID)
			a.Toast("已删除消息")
		})
	})
}

func (a *App) variantPicker(s *Session, message *models.ChatMessage) {
	c := ui.Current()
	a.variantStep(iconChevronRight, 180, "上一版本", func() { s.SelectVariant(a, message.ID, -1) })
	ui.Textf("%d/%d", message.SelectedVariant+1, len(message.Variants)).Style(
		style.FontSize(TypeCaptionSize),
		style.FontFeatures("tnum"),
		style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkTertiary })),
	)
	a.variantStep(iconChevronRight, 0, "下一版本", func() { s.SelectVariant(a, message.ID, 1) })
}

// variantStep is one chevron of the version switcher. The arrows are drawn, not
// typed: a ‹ and a › come from the text system and sit on a different optical
// center from the icons beside them.
func (a *App) variantStep(glyph *ui.SVG, rotation float32, label string, onClick func()) {
	c := ui.Current()
	button := clickableBase().Label(label).Tooltip(label).Group().Style(
		style.Width(20),
		style.Height(20),
		style.Align(style.Center),
		style.Justify(style.Center),
		style.Radius(RadiusTight),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
		motionHover,
		deskStyle(c, func(p palette) style.Attr {
			return style.Hover(style.Background(p.Hover))
		}),
	)
	button.Children(func() {
		ui.Icon(glyph).Style(
			style.Width(12),
			style.Height(12),
			style.Rotate(rotation),
			deskStyle(c, func(p palette) style.Attr {
				return style.Of(
					style.TextColor(p.InkTertiary),
					style.GroupHover(style.TextColor(p.Ink)),
				)
			}),
		)
	})
	button.OnClick(func() {
		onClick()
	})
}
