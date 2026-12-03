package app

import (
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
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
	ui.Row(c).Grow(1).Shrink(1).MinHeight(0).Justify(ui.Center).Children(func() {
		// The rail's gutter is mirrored on the left so the measure stays on
		// the pane's center line.
		ui.Spacer(c).Width(chatRailWidth + Space1)
		ui.Column(c).Width(a.chatMeasureFor(c)).FillHeight().MinHeight(0).Children(func() {
			switch {
			case len(s.Payload.Messages) == 0:
				p := deskPalette(theme)
				dy, blur, shadow := elevation(p, 1)
				rim := p.Sheet.Mix(ui.Hex("#FFFFFF"), 0.25)
				ui.Column(c).Grow(1).Padding(Space6, Space3).Center().Children(func() {
					ui.Column(c).MaxWidth(460).Padding(Space5).Gap(Space3).Radius(RadiusSheet).
						Background(p.Sheet).Border(1, p.Rule).
						InsetShadow(0, 1, 0, 0, rim).Shadow(0, dy, blur, 0, shadow).
						AlignItems(ui.Center).Children(func() {
						ui.Box(c).Size(40, 40).Radius(RadiusControl).
							Gradient(p.Accent.Alpha(0.18), p.Accent.Alpha(0.06), 135).
							Border(1, p.Accent.Alpha(0.24)).Center().Children(func() {
							ui.Icon(c, iconSpark).Size(18, 18).TextColor(p.Accent)
						})
						ui.Text(c, "从这里开始写").FontSize(TypeSubtitleSize).FontWeight(600)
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
						a.rail.glide = 3
					}
				}).Scrollbars(false).Grow(1).Padding(chatTranscriptTopInset, 0, Space2, 0).
					TrackScroll(&s.ChatScroll)
				scrollFade(list)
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
		})
		a.chatRail(c, s, deskPalette(theme))
		ui.Spacer(c).Width(Space1)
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
	dy, blur, shadow := elevation(p, 2)
	rim := p.Sheet.Mix(ui.Hex("#FFFFFF"), 0.25)
	ui.Row(c).FillWidth().Shrink(0).Justify(ui.Center).Padding(Space2, 0, Space4, 0).Children(func() {
		ui.Spacer(c).Width(chatRailWidth + Space1)
		well := ui.Column(c).Width(a.chatMeasureFor(c)).Background(p.Sheet).Border(1, p.Edge).
			Radius(RadiusSheet).InsetShadow(0, 1, 0, 0, rim).Shadow(0, dy, blur, 0, shadow).
			Transition(motionSurface)
		if s.Streaming {
			well.BorderColor(p.Accent.Alpha(0.48)).Shadow(0, 4, 18, 0, p.Accent.Alpha(0.14))
		}
		well.Children(func() {
			ui.Column(c).FillWidth().Padding(Space2, Space4, Space2, Space4).Gap(Space2).Children(func() {
				a.composerShortcutStrip(c, s, p)
				height := float32(48)
				if narrow {
					height = 44
				}
				placeholder := "告诉码字机你的创作想法…"
				if a.settings.ActiveProvider() == nil {
					placeholder = "先在设置里添加 AI 服务商"
				}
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
						if quietButton(c, "停止").Clicked() {
							s.Stop(a)
							a.Invalidate()
						}
					} else if writerSendButton(c, "发送", ControlHeight).Clicked() {
						s.Send(a)
					}
				})
			})
		})
		ui.Spacer(c).Width(chatRailHitWidth + Space1)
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
				Transition(motionHover)
			if chip.Hovered() {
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
	row := ui.Column(c).Padding(Space4, 0, 0, 0).Gap(Space1)
	row.Children(func() {
		// Direction identifies the author's turn; a quiet fill is enough to
		// distinguish it from the reply. No rim or shadow competes with the prose.
		bubble := ui.Column(c).MaxWidth(a.chatBubbleWidth(c)).AlignSelf(ui.End).
			Background(p.Field.Mix(p.Accent, 0.06)).Border(1, p.Accent.Alpha(0.18)).
			InsetShadow(0, 1, 0, 0, p.Sheet.Mix(ui.Hex("#FFFFFF"), 0.22)).
			Radius(RadiusSheet).Padding(Space3, Space4)
		bubble.Children(func() {
			ui.Column(c).FillWidth().Gap(Space2).Children(func() {
				for _, paragraph := range splitProseParagraphs(message.Content()) {
					ui.Text(c, paragraph).FontSize(TypeUISize).
						LineHeight(TypeUILine).TextColor(p.Ink)
				}
			})
		})
		// Reserve the diagnostics line at rest so hover never reflows the
		// conversation. Its actions appear on hover or keyboard focus.
		footer := ui.Row(c).Height(24).AlignItems(ui.Center).Gap(Space1).AlignSelf(ui.End)
		footer.Children(func() {
			a.messageTokenLine(c, message, p)
			if s.Streaming || a.chatSelection || (!row.Hovered() && !row.FocusWithin()) {
				return
			}
			a.messageIconButton(c, iconCopy, "复制", func() { a.copyMessageText(message.Content()) })
			a.userActionsMenu(c, s, message)
		})
	})
	return row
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
	for _, line := range strings.Split(text, "\n") {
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
