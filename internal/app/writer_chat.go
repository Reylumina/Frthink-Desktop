package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/writerview"
	"frthink/internal/core/enhance"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/engine/runtime"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// The 码字机 dock is the co-writer side of the writing desk. It sits under the
// manuscript so the paper keeps one width; the transcript scrolls above the
// composer, and the composer carries the provider, the model, the thinking
// level and the live generation status.
// chatTranscript is the conversation, which is the page itself. One centered
// column keeps the prose at a readable measure; the list follows the end while
// a turn streams.
func (c *writerController) chatTranscript(s *Session) {
	a := c.app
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
				style.Width(func() float32 { return c.chatMeasureFor() }),
				style.Height(style.Fill),
				style.MinHeight(0),
			).Children(func() {
				ui.Dynamic(func() {
					s.chatRev.Get()
					if len(s.Payload.Messages) == 0 {
						c.chatEmptyState()
					} else {
						c.chatMessageList(s)
					}
					if s.StreamRetryNotice != "" {
						writerview.RenderRecoveryBanner(s.StreamRetryNotice)
					}
					if s.StreamError != "" || s.StreamFaultSummary != "" {
						c.chatStreamErrorBanner(s)
					}
					c.withdrawUndoRow(s)
				})
				a.settingsCtrl.agentTaskStrip(s)
			})
		})
		ui.Dynamic(func() {
			s.chatRev.Get()
			c.writerRailRev.Get()
			c.chatRail(s)
		})
	})
}

func (c *writerController) chatEmptyState() {
	a := c.app
	ui.Column().Style(
		style.Grow(1),
		style.Padding(Space6, Space3),
		style.Align(style.Center),
		style.Justify(style.Center),
	).Children(func() {
		kit.CardMaterial().Style(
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
					writerview.StarterPromptChip(prompt, c)
				})
			})
		})
	})
}

func (c *writerController) UseStarterPrompt(prompt string) {
	c.session.setDraft(prompt)
	c.session.Payload.ComposerDraft = prompt
	c.session.scheduleSave(c.app)
}

func (c *writerController) chatMessageList(s *Session) {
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
		c.messageRow(s, i)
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

func (c *writerController) chatStreamErrorBanner(s *Session) {
	writerview.RenderFaultBanner(writerview.FaultBannerProps{
		Category:   s.StreamFaultCategory,
		Summary:    s.StreamFaultSummary,
		Detail:     s.StreamError,
		CauseChain: s.StreamFaultCauseChain,
		CanRetry:   !s.Streaming && lastAssistantMessageID(s) != "",
		Actions:    c,
	})
}

func (c *writerController) RetryStream() {
	s := c.session
	if s.Streaming {
		return
	}
	if id := lastAssistantMessageID(s); id != "" {
		s.Regenerate(c.app, id)
	}
}

func (c *writerController) CopyError(detail string) {
	c.app.copyMessageText(detail)
}

func (c *writerController) DismissStreamFault() {
	clearStreamFault(c.session)
	bumpRevSignal(c.app, &c.session.chatRev)
}

func lastAssistantMessageID(s *Session) string {
	for _, msg := range slices.Backward(s.Payload.Messages) {
		if msg.Role == models.RoleAssistant {
			return msg.ID
		}
	}
	return ""
}

func (c *writerController) continueFromBubble(s *Session, message *models.ChatMessage) {
	a := c.app
	if s == nil || message == nil || s.Streaming || c.enhancedRunning {
		return
	}
	tail := textutil.TailRunes(strings.TrimSpace(message.Content()), 120)
	if tail == "" {
		return
	}
	prompt := fmt.Sprintf("请紧接上文末尾继续往下写，保持文风与情节连贯：\n「%s」", tail)
	s.setDraft(prompt)
	s.Payload.ComposerDraft = prompt
	s.scheduleSave(a)
	c.sendComposer(s)
}

// chatComposer is the fixed bottom bar. One well holds the text, the model and
// thinking pill, the tools, the run status and the send control, which is the
// shape ChatGPT, Codex and the other harnesses converged on: deterministic
// choices stay in the composer, rare ones move into its menus.
func (c *writerController) chatComposer(s *Session, narrow bool) {
	ui.DynamicOn(func() bool {
		s.chatRev.Get()
		return s.chatSelection
	}, func(selecting bool) {
		if selecting {
			c.chatSelectionBar(s)
			return
		}
		ui.Row().Style(
			style.Width(style.Fill),
			style.NoShrink(true),
			style.Justify(style.Center),
			style.Padding(Space2, 0, Space5, 0),
		).Children(func() {
			c.composerWell(s, narrow)
		})
	})
}

// composerWell renders the input surface: shortcut strip, ingest row, text
// area and its action bar inside one raised capsule.
func (c *writerController) composerWell(s *Session, narrow bool) {
	a := c.app
	ctx := ui.Current()
	// Expand the composer shell by its horizontal padding (Space5 on each side)
	// and center it without a one-sided gutter so the input text aligns flush
	// with the transcript prose above.
	well := ui.Column().Style(
		style.Width(func() float32 {
			return min(c.chatMeasureFor()+Space5*2, c.writerPaperWidth()-Space4*2)
		}),
		style.Radius(RadiusWindow),
		motionSurface,
		kit.DeskCardStyle(ctx),
		kit.DeskStyle(ctx, func(p palette) style.Attr {
			s.chatRev.Get()
			return style.When(s.Streaming, style.BorderColor(p.Focus))
		}),
	)
	well.Children(func() {
		ui.Column().Style(
			style.Width(style.Fill),
			style.Padding(Space3, Space5, Space3, Space5),
			style.Gap(Space2),
		).Children(func() {
			c.writingPlanStrip(s)
			ui.Dynamic(func() {
				s.chatRev.Get()
				c.writerControlsRev.Get()
				c.renderWriterStatusStrips()
			})
			c.composerShortcutStrip(s)
			a.world.characterIngestRow()
			c.composerInput(s, narrow)
			kit.HairlineRule()
			c.composerActions(s, narrow)
		})
	})
}

func (c *writerController) composerInput(s *Session, narrow bool) {
	a := c.app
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
		if s.Streaming || c.enhancedRunning {
			return
		}
		c.sendComposer(s)
	})
}

func (c *writerController) composerActions(s *Session, narrow bool) {
	a := c.app
	ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Center)).Children(func() {
		c.composerModelPill()
		ui.Dynamic(func() {
			c.writerControlsRev.Get()
			writerview.RenderEnhancedToggle(c.enhancedMode, c)
		})
		ui.Spacer().Style(style.Grow(1))
		ui.Dynamic(func() {
			s.chatRev.Get()
			c.composerStatus(s, narrow)
			if s.Streaming || c.enhancedRunning {
				kit.QuietButton("停止").Tooltip("停止当前生成").OnClick(func() {
					if c.enhancedRunning && c.enhancedCancel != nil {
						c.enhancedCancel()
						c.enhancedCancel = nil
						c.enhancedRunning = false
						a.tasks.Cancel(taskrun.KindEnhancedWriting, c.enhancedRunSeq)
					} else {
						s.Stop(a)
					}
					bumpRevSignal(a, &s.chatRev)
				})
				return
			}
			kit.PrimaryButtonHeight("发送", ControlHeight).Tooltip("发送指令（Ctrl+Enter）").OnClick(func() {
				c.sendComposer(s)
			})
		})
	})
}

func (c *writerController) SelectEnhancedMode(mode string) {
	c.enhancedMode = mode
	bumpRevSignal(c.app, &c.writerControlsRev)
}

func (c *writerController) sendComposer(s *Session) {
	a := c.app
	if c.enhancedMode == "" {
		s.Send(a)
		return
	}
	c.sendEnhanced(s)
}

func (c *writerController) sendEnhanced(s *Session) {
	a := c.app
	if s.Streaming || c.enhancedRunning {
		return
	}
	text := strings.TrimSpace(s.draftText())
	if text == "" {
		return
	}
	provider, _, ok := a.readyProvider(a.settings.ActiveProvider())
	if !ok {
		return
	}
	c.exitChatSelection(s)
	s.withdrawn = nil
	assistantID, _ := runtime.PrepareSend(&s.Payload, text)
	s.setDraft("")
	s.Payload.ComposerDraft = ""

	c.enhancedRunSeq++
	runID := c.enhancedRunSeq
	c.enhancedRunning = true
	c.enhancedSteps = nil
	c.clearEnhancedResult()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	c.enhancedCancel = cancel
	a.tasks.Start(taskrun.KindEnhancedWriting, runID, "增强写作")
	a.tasks.SetCancel(taskrun.KindEnhancedWriting, runID, cancel)
	bumpRevSignal(a, &s.chatRev)

	mode := enhance.NormalizeMode(enhance.Mode(c.enhancedMode))
	settingsSnap := a.settings.Clone()
	providerSnap := provider.Clone()
	in := runtime.BuildEnhancedInput(settingsSnap, s.Project.ID, s.Payload, s.Body.String(), text, mode)
	apiKey := a.providerCtrl.providerAPIKey(provider)

	go func() {
		defer cancel()
		onStep := func(steps []enhance.Step) {
			done := 0
			for _, st := range steps {
				if st.Status == enhance.StepDone || st.Status == enhance.StepSkipped {
					done++
				}
			}
			a.tasks.Progress(taskrun.KindEnhancedWriting, runID, done, len(steps), fmt.Sprintf("阶段 %d/%d", done, len(steps)), "")
			a.Update(func() {
				if c.enhancedRunSeq != runID {
					return
				}
				c.enhancedSteps = steps
				bumpRevSignal(a, &s.chatRev)
			})
		}
		writingModel := runtime.ResolveRoleModel(settingsSnap, providerSnap, models.ModelRolePrimary)
		_, _, remoteEnabled := a.providerRuntime().RemoteCore()
		var (
			res enhance.Result
			err error
		)
		if strings.HasPrefix(writingModel, "core-local/") && remoteEnabled {
			reviewModel := runtime.ResolveRoleModel(settingsSnap, providerSnap, models.ModelRoleStyleEdit)
			res, err = a.providerRuntime().RunRemoteEnhancedWriting(ctx, s.Project.ID, in, writingModel, reviewModel, onStep)
		} else {
			res, err = a.providerRuntime().RunEnhancedWriting(ctx, settingsSnap, providerSnap, apiKey, in, onStep)
		}
		a.Update(func() {
			if c.enhancedRunSeq != runID {
				return
			}
			c.enhancedRunning = false
			c.enhancedCancel = nil
			if err != nil {
				if runtime.IsCancelled(err) {
					a.tasks.Cancel(taskrun.KindEnhancedWriting, runID)
					a.Toast("已取消增强创作")
				} else {
					a.tasks.Fail(taskrun.KindEnhancedWriting, runID, err.Error())
					a.Toast("增强模式失败：" + err.Error())
				}
				runtime.DropEmptyAssistantVariant(&s.Payload, assistantID)
				s.scheduleSave(a)
				bumpRevSignal(a, &s.chatRev)
				return
			}
			if strings.TrimSpace(res.FinalText) == "" {
				a.tasks.Fail(taskrun.KindEnhancedWriting, runID, "增强模式未生成有效正文")
				a.Toast("增强模式未生成有效正文")
				runtime.DropEmptyAssistantVariant(&s.Payload, assistantID)
				s.scheduleSave(a)
				bumpRevSignal(a, &s.chatRev)
				return
			}
			if idx := runtime.MessageIndex(&s.Payload, assistantID); idx >= 0 {
				msg := &s.Payload.Messages[idx]
				msg.SetContent(res.FinalText)
				msg.Enhanced = true
				msg.NPCNotes = slices.Clone(res.NPCNotes)
				if res.WritingModel != "" {
					m := res.WritingModel
					msg.Model = &m
				}
			}
			c.enhancedSteps = res.Steps
			c.recordEnhancedResult(res)
			a.tasks.Complete(taskrun.KindEnhancedWriting, runID, res.StatusNote)
			s.scheduleSave(a)
			bumpRevSignal(a, &s.chatRev)
		})
	}()
}

func (c *writerController) composerShortcutStrip(s *Session) {
	a := c.app
	ctx := ui.Current()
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
				chip := kit.Clickable().Label(current.Name).Style(
					style.Padding(2, Space2),
					style.Radius(RadiusPill),
					motionPress,
					kit.DeskStyle(ctx, func(p palette) style.Attr {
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

func (c *writerController) messageRow(s *Session, i int) ui.Element {
	message := &s.Payload.Messages[i]
	if s.chatSelection {
		// Selection mode puts a check box at the row's leading edge and keeps the
		// turn itself unchanged, so nothing reflows when the mode opens.
		row := ui.Row().Style(style.Width(style.Fill), style.Gap(Space2), style.Align(style.Start))
		row.Children(func() {
			c.chatSelectionBox(s, message.ID)
			ui.Column().Style(style.Grow(1), style.MinWidth(0)).Children(func() {
				c.messageBody(s, message)
			})
		})
		return row
	}
	return c.messageBody(s, message)
}

// messageBody draws the turn itself: the shared half of both display modes.
// It returns the row's root so the anchor rail can align that exact element.
func (c *writerController) messageBody(s *Session, message *models.ChatMessage) ui.Element {
	if message.Role == models.RoleUser {
		return c.userMessageRow(s, message)
	}
	return c.replyMessageRow(s, message)
}

// chatBubbleWidth caps the author's bubble. Replies take the full measure;
// the instruction stays narrower and to the right, which is the direction cue
// a chat reader uses to find their own turn.
func (c *writerController) chatBubbleWidth() float32 {
	return min(max(c.chatMeasureFor()-Space4*2, 240), chatBubbleMax)
}

func (c *writerController) userMessageRow(s *Session, message *models.ChatMessage) ui.Element {
	row := ui.Column().Style(style.Padding(Space5, 0, Space1, 0), style.Gap(Space1))
	hovered := ui.NewSignal(false)
	row.OnHover(func(in bool) { hovered.Set(in) })
	row.Children(func() {
		c.userMessageBubble(message)
		c.userMessageFooter(s, message, row, hovered)
	})
	return row
}

// userMessageBubble draws the author's turn as a neutral stone slab: Paper
// mixed slightly toward Ink with no border, legible without accent tint cast.
func (c *writerController) userMessageBubble(message *models.ChatMessage) {
	a := c.app
	ctx := ui.Current()
	typography := a.BodyTypography()
	bodySize := float32(typography.FontSize)
	bodyLine := float32(typography.LineHeight)
	gap := float32(typography.ParagraphGap)
	ui.Column().Style(
		style.MaxWidth(func() float32 { return c.chatBubbleWidth() }),
		style.AlignSelf(style.End),
		style.Background(kit.DeskColor(ctx, func(p palette) style.Color {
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
func (c *writerController) userMessageFooter(s *Session, message *models.ChatMessage, row ui.Element, hovered *ui.Signal[bool]) {
	a := c.app
	footer := ui.Row().Style(
		style.Height(24),
		style.Align(style.Center),
		style.Gap(Space1),
		style.AlignSelf(style.End),
	)
	footer.Children(func() {
		c.messageTokenLine(s, message)
		if s.Streaming || s.chatSelection {
			return
		}
		ui.Show(func() bool {
			return hovered.Get() || row.FocusWithin() || a.overflowMenuKey.Get() == userMenuKey(message.ID)
		}, func() {
			c.messageIconButton(iconCopy, "复制", func() { a.copyMessageText(message.Content()) })
		})
		// Keep the compact overflow trigger mounted so keyboard Tab navigation
		// can reach user message actions without cluttering the resting layout.
		c.userActionsMenu(s, message)
	})
}

// messageIconButton is one icon in a turn's footer: a quiet 24 pt target that
// only takes the row's ink when the pointer reaches it.
func (c *writerController) messageIconButton(ic *ui.SVG, label string, onClick func()) {
	button := kit.GhostIconButton(ic, label, 24, RadiusTight, 14)
	button.OnClick(func() {
		onClick()
	})
}

func userMenuKey(messageID string) string {
	return "msg:" + messageID
}

// userActionsMenu is the message menu under a user turn: the ⋯ that carries the
// actions an author reaches for occasionally, drawn like the icons beside it.
func (c *writerController) userActionsMenu(s *Session, message *models.ChatMessage) {
	a := c.app
	c.moreMenuButton(userMenuKey(message.ID), "消息操作", func(m *popMenu) {
		m.Item("编辑", func() {
			c.openBubbleEdit(s, message)
		})
		m.Item("撤回", func() {
			c.withdrawMessage(s, message.ID)
		})
		kit.HairlineRule()
		c.addContextModeMenuItems(m, s, message)
		kit.HairlineRule()
		m.Item("多选消息", func() {
			c.beginChatSelection(s, message.ID)
		})
		m.DangerItem("删除消息", func() {
			s.DeleteMessage(a, message.ID)
			a.Toast("已删除消息")
		})
	})
}

func (c *writerController) addContextModeMenuItems(m *popMenu, s *Session, message *models.ChatMessage) {
	a := c.app
	cur := message.ContextModeValue()
	choices := []struct {
		mode  models.MessageContextMode
		label string
	}{
		{models.MessageContextNormal, "正常发送"},
		{models.MessageContextSummaryOnly, "仅发摘要"},
		{models.MessageContextExcluded, "不发送"},
	}
	for _, ch := range choices {
		label := ch.label
		if cur == ch.mode {
			label = "● " + label
		}
		target := ch.mode
		m.Item(label, func() {
			message.ContextMode = target
			s.scheduleSave(a)
			bumpRevSignal(a, &s.chatRev)
		})
	}
}
