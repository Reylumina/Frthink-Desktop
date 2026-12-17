package app

import (
	"strings"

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
func (a *App) chatTranscript(c *ui.Context, s *Session) {
	theme := c.Theme()
	a.chatRailAdvance(c, s)
	ui.Box(c).Grow(1).Shrink(1).MinHeight(0).FillWidth().Children(func() {
		ui.Row(c).Fill().Justify(ui.Center).Children(func() {
			ui.Column(c).Width(a.chatMeasureFor(c)).FillHeight().MinHeight(0).Children(func() {
				switch {
				case len(s.Payload.Messages) == 0:
					p := deskPalette(theme)
					ui.Column(c).Grow(1).Padding(Space6, Space3).Center().Children(func() {
						cardMaterial(c).MaxWidth(460).Padding(Space6).Gap(Space3).
							AlignItems(ui.Center).Children(func() {
							ui.Icon(c, iconSpark).Size(20, 20).TextColor(p.Accent)
							ui.Text(c, "从这里开始写").Font(a.uiFontFamily()).FontSize(TypeTitleSize).FontWeight(600)
							ui.Text(c, "把想法发给码字机，它会结合世界观与正文接着往下写。").
								FontSize(TypeSmallSize).TextColor(p.InkMuted)
							ui.Row(c).Gap(Space2).Wrap().Justify(ui.Center).Padding(Space1, 0, 0, 0).Children(func() {
								for _, prompt := range []string{"接着正文往下写", "先梳理这一章的冲突", "细化当前场景的动作描写"} {
									chip := clickableBase(c).Label(prompt).Padding(Space1, Space3).
										Radius(RadiusPill).Background(p.Field).Border(1, p.Rule).
										Transition(motionPress)
									if chip.Hovered() {
										chip.Background(p.Hover).BorderColor(p.Accent.Alpha(0.4))
									}
									if chip.Pressed() {
										chip.Scale(0.97, 0.97)
									}
									chip.Children(func() {
										ui.Text(c, prompt).FontSize(TypeCaptionSize).TextColor(p.InkMuted)
									})
									if chip.Clicked() {
										s.Draft = prompt
									}
								}
							})
						})
					})
				default:
					list := ui.List(c, &s.ChatList, len(s.Payload.Messages), func(i int) {
						// A row action can remove messages while the list still walks the count it
						// read at the start of the frame, so a vanished index draws nothing.
						if i < 0 || i >= len(s.Payload.Messages) {
							return
						}
						row := a.messageRow(c, s, i)
						// Phase 2 of a rail click: the glide has reached the right
						// neighborhood, so ask MyGo to line this exact row up with
						// the top of the viewport. reveal() measures the row itself,
						// which is exact even when its prose grew after the estimate.
						if a.rail.glide == 2 && i == a.rail.target {
							row.ScrollIntoView(ui.ScrollIntoViewOptions{
								Block: ui.ScrollStart, Animation: &motionScroll,
							})
							a.rail.stillY = s.ChatScroll.Y
							a.rail.stillAt = c.Now()
							a.rail.glide = 3
						}
					}).Scrollbars(false).Grow(1).Padding(chatTranscriptTopInset, 0, Space2, 0).
						TrackScroll(&s.ChatScroll)
					kit.ApplyTopScrollFade(list, 0.03)
					// A short conversation sits in the middle of the pane. Pinning two
					// turns to the bottom edge left most of a desktop window blank above
					// them, and top-aligning left the same blank below; centered reads as
					// a page with a short thread rather than as a rendering fault.
					if transcriptFillsPane(s) {
						list.Justify(ui.End)
					} else {
						list.Justify(ui.Start)
					}
				}
				if s.StreamError != "" {
					ui.Row(c).FillWidth().Padding(Space2, Space5).Gap(Space6).Children(func() {
						ui.Text(c, s.StreamError).TextColor(theme.Danger).FontSize(TypeCaptionSize).Grow(1)
						if textAction(c, "关闭").Clicked() {
							s.StreamError = ""
						}
					})
				}
				a.withdrawUndoRow(c, s)
				a.agentTaskStrip(c, s)
			})
		})
		a.chatRail(c, s, deskPalette(theme))
	})
}

// chatComposer is the fixed bottom bar. One well holds the text, the model and
// thinking pill, the tools, the run status and the send control, which is the
// shape ChatGPT, Codex and the other harnesses converged on: deterministic
// choices stay in the composer, rare ones move into its menus.
func (a *App) chatComposer(c *ui.Context, s *Session, narrow bool) {
	if a.chatSelection {
		a.chatSelectionBar(c, s)
		return
	}
	p := deskPalette(c.Theme())
	_, _, shadow := elevation(p, 2)
	ui.Row(c).FillWidth().Shrink(0).Justify(ui.Center).Padding(Space2, 0, Space5, 0).Children(func() {
		// Expand the composer shell by its horizontal padding (Space5 on each side)
		// and center it without a one-sided gutter so the input text aligns flush
		// with the transcript prose above.
		wellWidth := min(a.chatMeasureFor(c)+Space5*2, a.writerPaperWidth(c)-Space4*2)
		well := ui.Column(c).Width(wellWidth).Background(p.Sheet).
			Radius(RadiusWindow).Shadow(0, 8, 28, 0, shadow.Alpha(0.65)).
			Transition(motionSurface)
		if s.Streaming {
			well.Border(1, p.Accent.Alpha(0.48)).Shadow(0, 8, 28, 0, p.Accent.Alpha(0.18))
		} else {
			kit.ApplySurfaceBevel(well, p, c.Theme().Dark)
		}
		well.Children(func() {
			ui.Column(c).FillWidth().Padding(Space3, Space5, Space3, Space5).Gap(Space2).Children(func() {
				a.composerShortcutStrip(c, s, p)
				a.characterIngestRow(c, p)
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
				composer := ui.TextArea(c, &s.Draft).Height(height).MinHeight(height).
					Radius(0).Background(ui.Transparent).Border(0, ui.Transparent).
					Placeholder(placeholder).FontSize(TypeUISize)
				composer.OnShortcut(ui.Cmd, ui.KeyEnter, func() {
					if !s.Streaming {
						s.Send(a)
					}
				})
				divider(c)
				ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
					a.composerModelPill(c)
					ui.Spacer(c).Grow(1)
					a.composerStatus(c, s, narrow)
					if s.Streaming {
						if quietButton(c, "停止").Tooltip("停止当前生成").Clicked() {
							s.Stop(a)
							a.Invalidate()
						}
					} else {
						if writerSendButton(c, "发送", ControlHeight).Tooltip("发送指令（Ctrl+Enter）").Clicked() {
							s.Send(a)
						}
					}
				})
			})
		})
	})
}

func (a *App) composerShortcutStrip(c *ui.Context, s *Session, p palette) {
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
	ui.Row(c).FillWidth().Gap(Space1).Wrap().AlignItems(ui.Center).Children(func() {
		for _, sc := range a.settings.ChatShortcuts {
			if !sc.Enabled || strings.TrimSpace(sc.Text) == "" {
				continue
			}
			chip := clickableBase(c).Label(sc.Name).Padding(2, Space2).
				Radius(RadiusPill).Background(p.Field).Border(1, p.Rule).
				Transition(motionPress)
			if chip.Pressed() {
				chip.Scale(0.95, 0.95)
			} else if chip.Hovered() {
				chip.Background(p.Hover).BorderColor(p.Accent.Alpha(0.4))
			}
			chip.Children(func() {
				ui.Text(c, sc.Name).FontSize(TypeCaptionSize).TextColor(p.InkMuted).MaxLines(1)
			})
			if chip.Clicked() {
				if strings.TrimSpace(s.Draft) == "" {
					s.Draft = sc.Text
				} else {
					s.Draft = strings.TrimRight(s.Draft, "\n") + "\n" + sc.Text
				}
			}
		}
	})
}

func (a *App) messageRow(c *ui.Context, s *Session, i int) ui.Element {
	message := &s.Payload.Messages[i]
	if a.chatSelection {
		// Selection mode puts a check box at the row's leading edge and keeps the
		// turn itself unchanged, so nothing reflows when the mode opens.
		row := ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Start)
		row.Children(func() {
			a.chatSelectionBox(c, message.ID)
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				a.messageBody(c, s, message)
			})
		})
		return row
	}
	return a.messageBody(c, s, message)
}

// messageBody draws the turn itself: the shared half of both display modes.
// It returns the row's root so the anchor rail can align that exact element.
func (a *App) messageBody(c *ui.Context, s *Session, message *models.ChatMessage) ui.Element {
	if message.Role == models.RoleUser {
		return a.userMessageRow(c, s, message)
	}
	return a.replyMessageRow(c, s, message)
}

// chatBubbleWidth caps the author's bubble. Replies take the full measure;
// the instruction stays narrower and to the right, which is the direction cue
// a chat reader uses to find their own turn.
func (a *App) chatBubbleWidth(c *ui.Context) float32 {
	width := a.chatMeasureFor(c) - Space4*2
	if width > chatBubbleMax {
		width = chatBubbleMax
	}
	if width < 240 {
		width = 240
	}
	return width
}

func (a *App) userMessageRow(c *ui.Context, s *Session, message *models.ChatMessage) ui.Element {
	p := deskPalette(c.Theme())
	row := ui.Column(c).Padding(Space5, 0, Space1, 0).Gap(Space1)
	row.Children(func() {
		// Borderless soft-tinted matte slab, 18 pt radius, and unified body
		// typography so multi-paragraph prompts breathe cleanly. The padding is
		// 8/12: the prose line height already supplies the vertical air.
		bubble := ui.Column(c).MaxWidth(a.chatBubbleWidth(c)).AlignSelf(ui.End).
			Background(p.Sheet.Mix(p.Accent, 0.08)).
			Radius(RadiusSheet).Padding(Space2, Space3)
		bubble.Children(func() {
			bodySize := max(float32(TypeCaptionSize), a.writerBodyFontSize()-1)
			bodyLine := a.writerProseLineHeight()
			gap := max(float32(Space1), float32(a.settings.ParagraphGap))
			ui.Column(c).FillWidth().Gap(gap).Children(func() {
				for _, paragraph := range splitUserBubbleParagraphs(message.Content()) {
					ui.Text(c, paragraph).Font(a.uiFontFamily()).FontSize(bodySize).
						LineHeight(bodyLine).TextColor(p.Ink)
				}
			})
		})
		// Reserve the diagnostics line at rest so hover never reflows the
		// conversation. Its actions appear on hover or keyboard focus.
		footer := ui.Row(c).Height(24).AlignItems(ui.Center).Gap(Space1).AlignSelf(ui.End)
		footer.Children(func() {
			a.messageTokenLine(c, s, message, p)
			if s.Streaming || a.chatSelection {
				return
			}
			active := row.Hovered() || row.FocusWithin() || a.overflowMenuKey == "msg:"+message.ID
			if active {
				a.messageIconButton(c, iconCopy, "复制", func() { a.copyMessageText(message.Content()) })
			}
			// Keep the compact overflow trigger mounted so keyboard Tab navigation
			// can reach user message actions without cluttering the resting layout.
			a.userActionsMenu(c, s, message)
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
		runes += len([]rune(message.Content()))
		if runes >= fillsAt {
			return true
		}
	}
	return false
}

// messageIconButton is one icon in a turn's footer: a quiet 24 pt target that
// only takes the row's ink when the pointer reaches it.
func (a *App) messageIconButton(c *ui.Context, ic *ui.SVG, label string, onClick func()) {
	p := deskPalette(c.Theme())
	button := clickableBase(c).Label(label).Tooltip(label).Size(24, 24).Center().Radius(RadiusTight).
		Background(ui.Transparent).Border(0, ui.Transparent).Transition(motionPress)
	color := p.InkTertiary
	if button.Hovered() {
		button.Background(p.Hover)
		color = p.Ink
	}
	if button.Pressed() {
		button.Scale(0.92, 0.92)
	}
	button.Children(func() {
		ui.Icon(c, ic).Size(14, 14).TextColor(color)
	})
	if button.Clicked() {
		onClick()
	}
}

// userActionsMenu is the message menu under a user turn: the ⋯ that carries the
// actions an author reaches for occasionally, drawn like the icons beside it.
func (a *App) userActionsMenu(c *ui.Context, s *Session, message *models.ChatMessage) {
	a.moreMenuButton(c, "msg:"+message.ID, "消息操作", func(m *popMenu) {
		if m.Item("撤回") {
			a.withdrawMessage(s, message.ID)
		}
		m.Separator()
		if m.Item("多选消息") {
			a.beginChatSelection(s, message.ID)
		}
		if m.DangerItem("删除消息") {
			s.DeleteMessage(a, message.ID)
			a.Toast("已删除消息")
		}
	})
}
