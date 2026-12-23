package app

import (
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	c := ui.Current()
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
				switch {
				case len(s.Payload.Messages) == 0:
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
								style.TextColor(deskColor(c, func(p palette) style.Color { return p.Accent })),
							)
							ui.Text("从这里开始写").Style(style.Font(a.uiFontFamily()), style.FontSize(TypeTitleSize), style.FontWeight(600))
							ui.Text("结合世界观与正文续写。").Style(
								style.FontSize(TypeSmallSize),
								style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
							)
							ui.Row().Style(
								style.Gap(Space2),
								style.Wrap(true),
								style.Justify(style.Center),
								style.Padding(Space1, 0, 0, 0),
							).Children(func() {
								for _, prompt := range []string{"接着正文往下写", "先梳理这一章的冲突", "细化当前场景的动作描写"} {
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
											style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
										)
									})
									chip.OnClick(func() {
										s.setDraft(prompt)
										s.Payload.ComposerDraft = prompt
										s.scheduleSave(a)
									})
								}
							})
						})
					})
				default:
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
				if s.StreamError != "" {
					ui.Row().Style(
						style.Width(style.Fill),
						style.Padding(Space2, Space5),
						style.Gap(Space6),
					).Children(func() {
						ui.Text(s.StreamError).Style(
							style.FontSize(TypeCaptionSize),
							style.Grow(1),
							style.TextColor(deskColor(c, func(p palette) style.Color { return p.Danger })),
						)
						textAction("关闭").OnClick(func() {
							s.StreamError = ""
							a.Invalidate()
						})
					})
				}
				a.withdrawUndoRow(s)
				a.agentTaskStrip(s)
			})
		})
		a.chatRail(s)
	})
}

// chatComposer is the fixed bottom bar. One well holds the text, the model and
// thinking pill, the tools, the run status and the send control, which is the
// shape ChatGPT, Codex and the other harnesses converged on: deterministic
// choices stay in the composer, rare ones move into its menus.
func (a *App) chatComposer(s *Session, narrow bool) {
	c := ui.Current()
	if a.chatSelection {
		a.chatSelectionBar(s)
		return
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.NoShrink(true),
		style.Justify(style.Center),
		style.Padding(Space2, 0, Space5, 0),
	).Children(func() {
		// Expand the composer shell by its horizontal padding (Space5 on each side)
		// and center it without a one-sided gutter so the input text aligns flush
		// with the transcript prose above.
		wellWidth := min(a.chatMeasureFor()+Space5*2, a.writerPaperWidth()-Space4*2)
		wellStyle := []style.Attr{
			style.Width(wellWidth),
			style.Radius(RadiusWindow),
			motionSurface,
			deskCardStyle(c),
		}
		if s.Streaming {
			wellStyle = append(wellStyle, deskStyle(c, func(p palette) style.Attr {
				return style.BorderColor(p.Focus)
			}))
		}
		well := ui.Column().Style(wellStyle...)
		well.Children(func() {
			ui.Column().Style(
				style.Width(style.Fill),
				style.Padding(Space3, Space5, Space3, Space5),
				style.Gap(Space2),
			).Children(func() {
				a.composerShortcutStrip(s)
				a.characterIngestRow()
				height := float32(48)
				if narrow {
					height = 44
				}
				placeholder := "告诉码字机你的创作想法…"
				if a.settings.ActiveProvider() == nil {
					placeholder = "先在设置里添加 AI 服务商"
				}
				// The composer well is borderless by design; kit.TextArea would
				// paint a field surface inside it.
				draftSig := s.DraftSig
				if draftSig == nil {
					draftSig = ui.NewSignal(s.Draft)
					s.DraftSig = draftSig
				}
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
					s.Draft = draftSig.Peek()
					s.Payload.ComposerDraft = s.Draft
					s.scheduleSave(a)
				})
				composer.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
					if !s.Streaming {
						s.Send(a)
					}
				})
				divider()
				ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
					a.composerModelPill()
					ui.Spacer().Style(style.Grow(1))
					a.composerStatus(s, narrow)
					if s.Streaming {
						quietButton("停止").Tooltip("停止当前生成").OnClick(func() {
							s.Stop(a)
							a.Invalidate()
						})
					} else {
						writerSendButton("发送", ControlHeight).Tooltip("发送指令（Ctrl+Enter）").OnClick(func() {
							s.Send(a)
						})
					}
				})
			})
		})
	})
}

func (a *App) composerShortcutStrip(s *Session) {
	c := ui.Current()
	hasEnabled := false
	for _, sc := range a.settings.ChatShortcuts {
		if sc.Enabled && strings.TrimSpace(sc.Text) != "" {
			hasEnabled = true
			break
		}
	}
	if !hasEnabled {
		return
	}
	ui.Row().Style(
		style.Width(style.Fill),
		style.Gap(Space1),
		style.Wrap(true),
		style.Align(style.Center),
	).Children(func() {
		for _, sc := range a.settings.ChatShortcuts {
			if !sc.Enabled || strings.TrimSpace(sc.Text) == "" {
				continue
			}
			chip := clickableBase().Label(sc.Name).Style(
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
				ui.Text(sc.Name).Style(
					style.FontSize(TypeCaptionSize),
					style.MaxLines(1),
					style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
				)
			})
			chip.OnClick(func() {
				next := ""
				if strings.TrimSpace(s.Draft) == "" {
					next = sc.Text
				} else {
					next = strings.TrimRight(s.Draft, "\n") + "\n" + sc.Text
				}
				s.setDraft(next)
				s.Payload.ComposerDraft = next
				s.scheduleSave(a)
			})
		}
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
	width := a.chatMeasureFor() - Space4*2
	if width > chatBubbleMax {
		width = chatBubbleMax
	}
	if width < 240 {
		width = 240
	}
	return width
}

func (a *App) userMessageRow(s *Session, message *models.ChatMessage) ui.Element {
	c := ui.Current()
	row := ui.Column().Style(style.Padding(Space5, 0, Space1, 0), style.Gap(Space1))
	hovered := ui.NewSignal(false)
	row.OnHover(func(in bool) { hovered.Set(in) })
	row.Children(func() {
		// Neutral stone slab (Option C): Paper mixed slightly toward Ink with no
		// border, so user turns stay clearly legible with zero accent tint cast
		// across all light and dark desks.
		bubble := ui.Column().Style(
			style.MaxWidth(a.chatBubbleWidth()),
			style.AlignSelf(style.End),
			style.Background(deskColor(c, func(p palette) style.Color {
				return p.Paper.Mix(p.Ink, 0.065)
			})),
			style.Radius(RadiusSheet),
			style.Padding(Space2, Space3),
		)
		bubble.Children(func() {
			bodySize := a.writerBodyFontSize()
			bodyLine := a.writerProseLineHeight()
			gap := max(float32(Space1), float32(a.settings.ParagraphGap))
			ui.Column().Style(style.Width(style.Fill), style.Gap(gap)).Children(func() {
				for _, paragraph := range splitUserBubbleParagraphs(message.Content()) {
					ui.Text(paragraph).Style(
						style.Font(a.uiFontFamily()),
						style.FontSize(bodySize),
						style.LineHeight(bodyLine),
						style.TextColor(deskColor(c, func(p palette) style.Color { return p.Ink })),
					)
				}
			})
		})
		// Reserve the diagnostics line at rest so hover never reflows the
		// conversation. Its actions appear on hover or keyboard focus.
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
				return hovered.Get() || row.FocusWithin() || a.overflowMenuKey.Get() == "msg:"+message.ID
			}, func() {
				a.messageIconButton(iconCopy, "复制", func() { a.copyMessageText(message.Content()) })
			})
			// Keep the compact overflow trigger mounted so keyboard Tab navigation
			// can reach user message actions without cluttering the resting layout.
			a.userActionsMenu(s, message)
		})
	})
	return row
}

// splitUserBubbleParagraphs splits user instructions on newlines so single-Return
// paragraphs still receive paragraph spacing inside the bubble.
func splitUserBubbleParagraphs(text string) []string {
	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(raw))
	for _, line := range raw {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 && strings.TrimSpace(text) != "" {
		out = append(out, strings.TrimSpace(text))
	}
	return out
}

// splitProseParagraphs cuts prose at blank lines and drops the edges, so the
// column gap is the paragraph gap rather than a run of empty text rows.
func splitProseParagraphs(text string) []string {
	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n")
	out := make([]string, 0, len(raw))
	for _, paragraph := range raw {
		if trimmed := strings.TrimSpace(paragraph); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 && strings.TrimSpace(text) != "" {
		out = append(out, strings.TrimSpace(text))
	}
	return out
}

// isPlainProse reports whether a reply is prose the body renderer can draw
// itself. A heading, list, quote, table, fence or inline emphasis would lose
// its meaning as plain text, so those keep the Markdown renderer.
func isPlainProse(text string) bool {
	if strings.Contains(text, "**") || strings.Contains(text, "`") ||
		strings.Contains(text, "](") || strings.Contains(text, "~~") {
		return false
	}
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "#"),
			strings.HasPrefix(trimmed, ">"),
			strings.HasPrefix(trimmed, "```"),
			strings.HasPrefix(trimmed, "|"),
			strings.HasPrefix(trimmed, "- "),
			strings.HasPrefix(trimmed, "* "),
			strings.HasPrefix(trimmed, "+ "),
			strings.HasPrefix(trimmed, "---"):
			return false
		}
		if len(trimmed) > 2 && trimmed[0] >= '0' && trimmed[0] <= '9' &&
			strings.Contains(trimmed[:3], ".") {
			return false
		}
	}
	return true
}

// transcriptFillsPane estimates whether the conversation is long enough to fill
// the pane. A list that is shorter than the viewport starts at the top; one that
// overflows keeps the end anchored, which is what a reader expects while a reply
// streams. The estimate is deliberately coarse: it only has to tell "a couple of
// turns" from "a session".
func transcriptFillsPane(s *Session) bool {
	const fillsAt = 900
	runes := 0
	for _, message := range s.Payload.Messages {
		runes += utf8.RuneCountInString(message.Content())
		if runes >= fillsAt {
			return true
		}
	}
	return false
}

// messageIconButton is one icon in a turn's footer: a quiet 24 pt target that
// only takes the row's ink when the pointer reaches it.
func (a *App) messageIconButton(ic *ui.SVG, label string, onClick func()) {
	button := kit.GhostIconButton(ic, label, 24, RadiusTight, 14)
	button.OnClick(func() {
		onClick()
	})
}

// userActionsMenu is the message menu under a user turn: the ⋯ that carries the
// actions an author reaches for occasionally, drawn like the icons beside it.
func (a *App) userActionsMenu(s *Session, message *models.ChatMessage) {
	a.moreMenuButton("msg:"+message.ID, "消息操作", func(m *popMenu) {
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
