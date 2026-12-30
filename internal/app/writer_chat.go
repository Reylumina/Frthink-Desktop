package app

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/writerview"
	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// The 码字机 dock is the co-writer side of the writing desk. It sits under the
// manuscript so the paper keeps one width; the transcript scrolls above the
// composer, and the composer carries the provider, the model, the thinking
// level and the live generation status.
// chatTranscript is the conversation, which is the page itself. One centered
// column keeps the prose at a readable measure; the list follows the end while
// a turn streams.
func (a *App) chatTranscript(s *Session) {
	ui.Box().Style(
		style.Grow(1),
		style.Shrink(1),
		style.MinHeight(0),
		style.Width(style.Fill),
	).Children(func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Height(style.Fill),
			style.Justify(style.Center),
		).Children(func() {
			ui.Column().Style(
				style.Width(func() float32 { return a.chatMeasureFor() }),
				style.Height(style.Fill),
				style.MinHeight(0),
			).Children(func() {
				ui.Dynamic(func() {
					a.writerChatRev.Get()
					if len(s.Payload.Messages) == 0 {
						a.chatEmptyState(s)
					} else {
						a.chatMessageList(s)
					}
					if s.StreamError != "" {
						a.chatStreamErrorBanner(s)
					}
					a.withdrawUndoRow(s)
				})
				a.agentTaskStrip(s)
			})
		})
		ui.Dynamic(func() {
			a.writerChatRev.Get()
			a.writerRailRev.Get()
			a.chatRail(s)
		})
	})
}

func (a *App) chatEmptyState(s *Session) {
	ui.Column().Style(
		style.Grow(1),
		style.Padding(Space6, Space3),
		style.Align(style.Center),
		style.Justify(style.Center),
	).Children(func() {
		cardMaterial().Style(
			style.MaxWidth(460),
			style.Padding(Space6),
			style.Gap(Space3),
			style.Align(style.Center),
		).Children(func() {
			ui.Icon(iconSpark).Style(
				style.Width(20),
				style.Height(20),
				kit.TextAccent(),
			)
			ui.Text("从这里开始写").Style(style.Font(a.uiFontFamily()), style.FontSize(TypeTitleSize), style.FontWeight(600))
			ui.Text("结合世界观与正文续写。").Style(
				style.FontSize(TypeSmallSize),
				kit.TextMuted(),
			)
			ui.Row().Style(
				style.Gap(Space2),
				style.Wrap(true),
				style.Justify(style.Center),
				style.Padding(Space1, 0, 0, 0),
			).Children(func() {
				ui.For([]string{"接着正文往下写", "先梳理这一章的冲突", "细化当前场景的动作描写"}, func(prompt string) string { return prompt }, func(prompt string) {
					a.starterPromptChip(s, prompt)
				})
			})
		})
	})
}

func (a *App) starterPromptChip(s *Session, prompt string) {
	c := ui.Current()
	chip := clickableBase().Label(prompt).Style(
		style.Padding(Space1, Space3),
		style.Radius(RadiusPill),
		motionPress,
		deskStyle(c, func(p palette) style.Attr {
			return style.Of(
				style.Background(p.Sheet),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
				style.Hover(style.Background(p.Hover), style.BorderColor(p.Edge)),
				style.Pressed(style.Background(p.Pressed), style.Scale(0.97)),
			)
		}),
	)
	chip.Children(func() {
		ui.Text(prompt).Style(
			style.FontSize(TypeCaptionSize),
			kit.TextMuted(),
		)
	})
	chip.OnClick(func() {
		s.setDraft(prompt)
		s.Payload.ComposerDraft = prompt
		s.scheduleSave(a)
	})
}

func (a *App) chatMessageList(s *Session) {
	indexes := make([]int, len(s.Payload.Messages))
	for i := range indexes {
		indexes[i] = i
	}
	justify := style.Start
	if transcriptFillsPane(s) {
		justify = style.End
	}
	list := ui.List(indexes, func(i int) string {
		return s.Payload.Messages[i].ID
	}, func(i int, _ ui.ListRow) {
		// A row action can remove messages while the list still walks the count it
		// read at the start of the frame, so a vanished index draws nothing.
		if i < 0 || i >= len(s.Payload.Messages) {
			return
		}
		a.messageRow(s, i)
	})
	list.RowLabel(func(i int) string {
		if i < 0 || i >= len(s.Payload.Messages) {
			return ""
		}
		return models.SingleLine(s.Payload.Messages[i].Content())
	})
	list.Scrollbars(false)
	list.Style(
		style.Grow(1),
		style.Padding(chatTranscriptTopInset, 0, Space2, 0),
		style.Justify(justify),
	)
	s.ChatList = list
	list.TrackScroll(s.ChatScroll)
	kit.ApplyTopScrollFade(list.Element, 0.03)
}

func (a *App) chatStreamErrorBanner(s *Session) {
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(Space2, Space5),
		style.Gap(Space6),
	).Children(func() {
		ui.Text(s.StreamError).Style(
			style.FontSize(TypeCaptionSize),
			style.Grow(1),
			kit.TextDanger(),
		)
		textAction("关闭").OnClick(func() {
			s.StreamError = ""
			bumpRevSignal(a, &a.writerChatRev)
		})
	})
}

// chatComposer is the fixed bottom bar. One well holds the text, the model and
// thinking pill, the tools, the run status and the send control, which is the
// shape ChatGPT, Codex and the other harnesses converged on: deterministic
// choices stay in the composer, rare ones move into its menus.
func (a *App) chatComposer(s *Session, narrow bool) {
	ui.DynamicOn(func() bool {
		a.writerChatRev.Get()
		return a.chatSelection
	}, func(selecting bool) {
		if selecting {
			a.chatSelectionBar(s)
			return
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.NoShrink(true),
			style.Justify(style.Center),
			style.Padding(Space2, 0, Space5, 0),
		).Children(func() {
			a.composerWell(s, narrow)
		})
	})
}

// composerWell renders the input surface: shortcut strip, ingest row, text
// area and its action bar inside one raised capsule.
func (a *App) composerWell(s *Session, narrow bool) {
	c := ui.Current()
	// Expand the composer shell by its horizontal padding (Space5 on each side)
	// and center it without a one-sided gutter so the input text aligns flush
	// with the transcript prose above.
	well := ui.Column().Style(
		style.Width(func() float32 {
			return min(a.chatMeasureFor()+Space5*2, a.writerPaperWidth()-Space4*2)
		}),
		style.Radius(RadiusWindow),
		motionSurface,
		deskCardStyle(c),
		deskStyle(c, func(p palette) style.Attr {
			a.writerChatRev.Get()
			return style.When(s.Streaming, style.BorderColor(p.Focus))
		}),
	)
	well.Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(Space3, Space5, Space3, Space5),
			style.Gap(Space2),
		).Children(func() {
			a.composerShortcutStrip(s)
			a.world.characterIngestRow()
			a.composerInput(s, narrow)
			divider()
			a.composerActions(s, narrow)
		})
	})
}

func (a *App) composerInput(s *Session, narrow bool) {
	height := float32(48)
	if narrow {
		height = 44
	}
	placeholder := "告诉码字机你的创作想法…"
	if a.settings.ActiveProvider() == nil {
		placeholder = "先在设置里添加 AI 服务商"
	}
	// The composer well is borderless by design; kit.TextArea would paint a
	// field surface inside it.
	draftSig := s.draftSignal()
	composer := ui.TextArea(draftSig).Placeholder(placeholder).Style(
		style.Height(height),
		style.MinHeight(height),
		style.Radius(0),
		style.Background(style.Transparent),
		style.BorderWidth(0),
		style.BorderColor(style.Transparent),
		style.FontSize(TypeUISize),
	)
	composer.OnChange(func() {
		s.Payload.ComposerDraft = draftSig.Peek()
		s.scheduleSave(a)
	})
	composer.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
		if s.Streaming {
			return
		}
		s.Send(a)
	})
}

func (a *App) composerActions(s *Session, narrow bool) {
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		a.composerModelPill()
		ui.Spacer().Style(style.Grow(1))
		ui.Dynamic(func() {
			a.writerChatRev.Get()
			a.composerStatus(s, narrow)
			if s.Streaming {
				quietButton("停止").Tooltip("停止当前生成").OnClick(func() {
					s.Stop(a)
					bumpRevSignal(a, &a.writerChatRev)
				})
				return
			}
			writerview.SendButton("发送", ControlHeight).Tooltip("发送指令（Ctrl+Enter）").OnClick(func() {
				s.Send(a)
			})
		})
	})
}

func (a *App) composerShortcutStrip(s *Session) {
	c := ui.Current()
	hasEnabled := a.chatShortcuts.Select(func(list *[]models.ChatShortcut) bool {
		return slices.ContainsFunc(*list, func(sc models.ChatShortcut) bool {
			return sc.Enabled && strings.TrimSpace(sc.Text) != ""
		})
	})
	ui.Show(hasEnabled, func() {
		ui.Row().Style(
			style.Width(style.Fill),
			style.Gap(Space1),
			style.Wrap(true),
			style.Align(style.Center),
		).Children(func() {
			ui.ForStore(a.chatShortcuts, func(sc models.ChatShortcut) string { return sc.ID }, func(sc *ui.Store[models.ChatShortcut]) {
				current := sc.Peek()
				if !current.Enabled || strings.TrimSpace(current.Text) == "" {
					return
				}
				chip := clickableBase().Label(current.Name).Style(
					style.Padding(2, Space2),
					style.Radius(RadiusPill),
					motionPress,
					deskStyle(c, func(p palette) style.Attr {
						return style.Of(
							style.Background(p.Sheet),
							style.BorderWidth(1),
							style.BorderColor(p.Rule),
							style.Hover(style.Background(p.Hover), style.BorderColor(p.Edge)),
							style.Pressed(style.Background(p.Pressed), style.Scale(0.95)),
						)
					}),
				)
				chip.Children(func() {
					ui.Text(sc.Select(func(s *models.ChatShortcut) string { return s.Name })).Style(
						style.FontSize(TypeCaptionSize),
						style.MaxLines(1),
						kit.TextMuted(),
					)
				})
				chip.OnClick(func() {
					text := sc.Peek().Text
					draft := s.draftText()
					next := text
					if strings.TrimSpace(draft) != "" {
						next = strings.TrimRight(draft, "\n") + "\n" + text
					}
					s.setDraft(next)
					s.Payload.ComposerDraft = next
					s.scheduleSave(a)
				})
			})
		})
	})
}

func (a *App) messageRow(s *Session, i int) ui.Element {
	message := &s.Payload.Messages[i]
	if a.chatSelection {
		// Selection mode puts a check box at the row's leading edge and keeps the
		// turn itself unchanged, so nothing reflows when the mode opens.
		row := ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Start))
		row.Children(func() {
			a.chatSelectionBox(message.ID)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				a.messageBody(s, message)
			})
		})
		return row
	}
	return a.messageBody(s, message)
}

// messageBody draws the turn itself: the shared half of both display modes.
// It returns the row's root so the anchor rail can align that exact element.
func (a *App) messageBody(s *Session, message *models.ChatMessage) ui.Element {
	if message.Role == models.RoleUser {
		return a.userMessageRow(s, message)
	}
	return a.replyMessageRow(s, message)
}

// chatBubbleWidth caps the author's bubble. Replies take the full measure;
// the instruction stays narrower and to the right, which is the direction cue
// a chat reader uses to find their own turn.
func (a *App) chatBubbleWidth() float32 {
	return min(max(a.chatMeasureFor()-Space4*2, 240), chatBubbleMax)
}

func (a *App) userMessageRow(s *Session, message *models.ChatMessage) ui.Element {
	row := ui.Column().Style(style.Padding(Space5, 0, Space1, 0), style.Gap(Space1))
	hovered := ui.NewSignal(false)
	row.OnHover(func(in bool) { hovered.Set(in) })
	row.Children(func() {
		a.userMessageBubble(message)
		a.userMessageFooter(s, message, row, hovered)
	})
	return row
}

// userMessageBubble draws the author's turn as a neutral stone slab: Paper
// mixed slightly toward Ink with no border, legible without accent tint cast.
func (a *App) userMessageBubble(message *models.ChatMessage) {
	c := ui.Current()
	typography := a.bodyTypography()
	bodySize := float32(typography.FontSize)
	bodyLine := float32(typography.LineHeight)
	gap := float32(typography.ParagraphGap)
	ui.Column().Style(
		style.MaxWidth(func() float32 { return a.chatBubbleWidth() }),
		style.AlignSelf(style.End),
		style.Background(deskColor(c, func(p palette) style.Color {
			return p.Paper.Mix(p.Ink, 0.065)
		})),
		style.Radius(RadiusSheet),
		style.Padding(Space2, Space3),
	).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Gap(gap)).Children(func() {
			ui.For(indexTexts(splitProseParagraphs(message.Content())), func(item indexedText) int { return item.index }, func(item indexedText) {
				ui.Text(item.text).Style(
					style.Font(typography.FontFamily),
					style.FontSize(bodySize),
					style.LineHeight(bodyLine),
					kit.TextInk(),
				)
			})
		})
	})
}

// userMessageFooter reserves the diagnostics line at rest so hover never
// reflows the conversation. Its actions appear on hover or keyboard focus.
func (a *App) userMessageFooter(s *Session, message *models.ChatMessage, row ui.Element, hovered *ui.Signal[bool]) {
	footer := ui.Row().Style(
		style.Height(24),
		style.Align(style.Center),
		style.Gap(Space1),
		style.AlignSelf(style.End),
	)
	footer.Children(func() {
		a.messageTokenLine(s, message)
		if s.Streaming || a.chatSelection {
			return
		}
		ui.Show(func() bool {
			return hovered.Get() || row.FocusWithin() || a.overflowMenuKey.Get() == userMenuKey(message.ID)
		}, func() {
			a.messageIconButton(iconCopy, "复制", func() { a.copyMessageText(message.Content()) })
		})
		// Keep the compact overflow trigger mounted so keyboard Tab navigation
		// can reach user message actions without cluttering the resting layout.
		a.userActionsMenu(s, message)
	})
}

// messageIconButton is one icon in a turn's footer: a quiet 24 pt target that
// only takes the row's ink when the pointer reaches it.
func (a *App) messageIconButton(ic *ui.SVG, label string, onClick func()) {
	button := kit.GhostIconButton(ic, label, 24, RadiusTight, 14)
	button.OnClick(func() {
		onClick()
	})
}

func userMenuKey(messageID string) string { return "msg:" + messageID }

// userActionsMenu is the message menu under a user turn: the ⋯ that carries the
// actions an author reaches for occasionally, drawn like the icons beside it.
func (a *App) userActionsMenu(s *Session, message *models.ChatMessage) {
	a.moreMenuButton(userMenuKey(message.ID), "消息操作", func(m *popMenu) {
		m.Item("撤回", func() {
			a.withdrawMessage(s, message.ID)
		})
		m.Separator()
		m.Item("多选消息", func() {
			a.beginChatSelection(s, message.ID)
		})
		m.DangerItem("删除消息", func() {
			s.DeleteMessage(a, message.ID)
			a.Toast("已删除消息")
		})
	})
}
