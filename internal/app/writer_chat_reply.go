package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"frthink/internal/app/writerview"
	"frthink/internal/core/enhance"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/core/revision"
	"frthink/internal/core/taskrun"
	"frthink/internal/engine/runtime"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// The reply half of the dock: how one answer is drawn, its reasoning section,
// its token line, and the per-message menu with the variant stepper. The
// transcript, the composer and the user turns stay in writer_chat.go.

func (c *writerController) replyMessageRow(s *Session, message *models.ChatMessage) ui.Element {
	streaming := s.Streaming && s.StreamingMessageID == message.ID
	replyOpen := ui.NewSignal(c.chatReplyOpen[message.ID] || streaming)
	thinkingOpen := ui.NewSignal(c.chatThinkingOpen[message.ID])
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
				c.replyHeaderRow(s, message, streaming, replyOpen, thinkingOpen, streamSensitive)
				c.replyBodySection(s, message, replyOpen, streamSensitive)
				if len(message.NPCNotes) > 0 {
					notesOpen := ui.NewSignal(c.enhancedNPCNotesOpen[message.ID])
					writerview.RenderNPCNotesCard(message.NPCNotes, notesOpen, func() {
						if c.enhancedNPCNotesOpen == nil {
							c.enhancedNPCNotesOpen = map[string]bool{}
						}
						next := !notesOpen.Peek()
						c.enhancedNPCNotesOpen[message.ID] = next
						notesOpen.Set(next)
					})
				}
				streamSensitive(func() { c.reasoningPanel(s, message, thinkingOpen) })
			})
			c.replyFooterRow(s, message, row, hovered, streamSensitive)
		})
	})
	return row
}

func (c *writerController) replyHeaderRow(s *Session, message *models.ChatMessage, streaming bool, replyOpen, thinkingOpen *ui.Signal[bool], streamSensitive func(func())) {
	writerview.ReplyHeaderRow(writerview.ReplyHeaderProps{
		Open: replyOpen,
		OnToggle: func() {
			if streaming {
				return
			}
			if c.chatReplyOpen == nil {
				c.chatReplyOpen = map[string]bool{}
			}
			next := !replyOpen.Peek()
			c.chatReplyOpen[message.ID] = next
			replyOpen.Set(next)
		},
		RenderReasoning: func() {
			streamSensitive(func() { c.reasoningTrigger(s, message, thinkingOpen) })
		},
	})
}

func (c *writerController) replyBodySection(s *Session, message *models.ChatMessage, replyOpen *ui.Signal[bool], streamSensitive func(func())) {
	a := c.app
	ui.Show(replyOpen, func() {
		ui.Column().Key("reply-body:"+message.ID).Style(style.Width(style.Fill), style.NoShrink(true), motionCollapse).Children(func() {
			ui.Column().Key(fmt.Sprintf("reply-var:%s:%d", message.ID, message.SelectedVariant)).Style(
				style.Width(style.Fill),
				style.NoShrink(true),
				motionTabSwap,
			).Children(func() {
				streamSensitive(func() { c.chatBody(s, message) })
			})
		})
	}, func() {
		snippet := strings.TrimSpace(message.Content())
		if snippet == "" {
			snippet = "（空回复）"
		} else {
			snippet = textutil.Preview(snippet, 48)
		}
		typography := a.bodyTypography()
		writerview.ReplySnippet(
			"reply-snippet:"+message.ID,
			snippet,
			typography.FontFamily,
			float32(typography.FontSize),
			float32(typography.LineHeight),
		)
	})
}

func (c *writerController) replyFooterRow(s *Session, message *models.ChatMessage, row ui.Element, hovered *ui.Signal[bool], streamSensitive func(func())) {
	a := c.app
	ctx := ui.Current()
	footer := ui.Row().Style(style.Height(24), style.Align(style.Center), style.Gap(Space2))
	footer.Children(func() {
		status := ""
		switch message.ContextModeValue() {
		case models.MessageContextSummaryOnly:
			status = "仅发摘要"
		case models.MessageContextExcluded:
			status = "不发送"
		}
		if status != "" {
			ui.Text(status).Style(
				style.FontSize(TypeCaptionSize),
				kit.TextTertiary(),
			)
		}
		if runtime.IsMessageInterrupted(&s.Payload, message.ID) {
			ui.Text("已中断").Style(
				style.FontSize(TypeCaptionSize),
				style.TextColor(kit.DeskColor(ctx, func(p palette) style.Color { return p.Warning })),
			)
		}
		streamSensitive(func() { c.messageTokenLine(s, message) })
		if !s.Streaming && message.HasBranches() {
			writerview.VariantPicker(writerview.VariantPickerProps{
				Selected: message.SelectedVariant,
				Total:    len(message.Variants),
				OnPrev:   func() { s.SelectVariant(a, message.ID, -1) },
				OnNext:   func() { s.SelectVariant(a, message.ID, 1) },
			})
		}
		ui.Spacer().Style(style.Grow(1))
		if s.Streaming || c.chatSelection {
			return
		}
		ui.Show(func() bool {
			return hovered.Get() || row.FocusWithin() || a.overflowMenuKey.Get() == replyMenuKey(message.ID)
		}, func() {
			if strings.TrimSpace(message.Content()) != "" {
				c.messageIconButton(iconPlus, "插入到光标处", func() { s.Insert(a, *message) })
				c.messageIconButton(iconRefresh, "重新生成", func() { s.Regenerate(a, message.ID) })
				c.messageIconButton(iconCopy, "复制", func() { a.copyMessageText(message.Content()) })
			}
			c.replyMenuButton(s, message)
		})
	})
}

// messageTokenLine reports the turn's size in the footer, where the eye finds
// it after reading the reply: a plain count, not an approximation mark.
func (c *writerController) messageTokenLine(s *Session, message *models.ChatMessage) {
	streaming := s != nil && s.Streaming && s.StreamingMessageID == message.ID
	if streaming {
		s.streamSignal().Get()
		s.reasoningStreamSignal().Get()
		s.flushStreamBuffers()
	}
	writerview.MessageTokenLine(bufferedMessageTokens(s, message, streaming).tokens)
}

// reasoningTrigger opens a reply's thinking from the diagnostic line below the
// answer. The disclosure remains visible at rest; the secondary prose stays
// collapsed until the author asks for it.
func (c *writerController) reasoningTrigger(s *Session, message *models.ChatMessage, open *ui.Signal[bool]) {
	if s.Streaming && s.StreamingMessageID == message.ID {
		s.reasoningStreamSignal().Get()
		s.flushStreamBuffers()
	}
	if strings.TrimSpace(message.Reasoning()) == "" {
		return
	}
	writerview.ReasoningTrigger(writerview.ReasoningTriggerProps{
		Open: open,
		OnChange: func(isOpen bool) {
			if c.chatThinkingOpen == nil {
				c.chatThinkingOpen = map[string]bool{}
			}
			c.chatThinkingOpen[message.ID] = isOpen
		},
	})
}

// reasoningPanel is the opened thinking, drawn below the reply in a quiet
// left-accented card with a smooth spring enter/exit transition.
func (c *writerController) reasoningPanel(s *Session, message *models.ChatMessage, open *ui.Signal[bool]) {
	a := c.app
	if s.Streaming && s.StreamingMessageID == message.ID {
		s.reasoningStreamSignal().Get()
		s.flushStreamBuffers()
	}
	reasoning := strings.TrimSpace(message.Reasoning())
	if reasoning == "" {
		return
	}
	typography := a.bodyTypography()
	writerview.ReasoningPanel(
		"reply-thinking:"+message.ID,
		open,
		splitProseParagraphs(reasoning),
		float32(typography.ParagraphGap),
	)
}

// chatBody draws one reply. Plain prose takes the body's size and line height
// with natural left alignment; structured replies keep the Markdown renderer.
func (c *writerController) chatBody(s *Session, message *models.ChatMessage) {
	a := c.app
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
		writerview.ReplyChapterHeader(title, a.uiFontFamily())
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
	typography := a.bodyTypography()
	writerview.ProseParagraphs(
		splitProseParagraphs(text),
		typography.FontFamily,
		float32(typography.FontSize),
		float32(typography.LineHeight),
		float32(typography.ParagraphGap),
	)
}

func replyMenuKey(messageID string) string { return "reply:" + messageID }

// replyMenuButton renders the assistant turn overflow menu through the shared
// moreMenuButton so only one overflow menu can be open across the writer.
func (c *writerController) replyMenuButton(s *Session, message *models.ChatMessage) {
	a := c.app
	a.moreMenuButton(replyMenuKey(message.ID), "回复操作", func(m *popMenu) {
		if strings.TrimSpace(message.Content()) != "" {
			m.Item("复制", func() {
				a.copyMessageText(message.Content())
			})
			m.Item("编辑", func() {
				c.openBubbleEdit(s, message)
			})
			m.Item("追加到末尾", func() {
				s.AppendToManuscript(a, *message)
			})
			if message.Role == models.RoleAssistant {
				m.Item("续写", func() {
					c.continueFromBubble(s, message)
				})
				m.Item("翻译", func() {
					c.openBubbleTranslate(s, message)
				})
				m.Item("自修改", func() {
					c.openRevision(s, message)
				})
				m.Item("提取人物卡", func() {
					a.world.ingestCharacterCard(s, *message)
				})
			}
		}
		m.Item("回退到此", func() {
			c.rollbackTo(s, message.ID)
		})
		m.Separator()
		c.addContextModeMenuItems(m, s, message)
		if message.HasBranches() {
			m.Separator()
			m.Item("清理历史版本", func() {
				s.KeepOnlySelectedVariant(message.ID)
				s.scheduleSave(a)
				bumpRevSignal(a, &c.writerChatRev)
				a.Toast("已清理历史版本")
			})
		}
		m.Separator()
		m.Item("多选消息", func() {
			c.beginChatSelection(s, message.ID)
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

type revisionState struct {
	open                *ui.Signal[bool]
	instructionSig      *ui.Signal[string]
	messageID           string
	versionIndex        int
	contentHash         string
	mode                revision.Mode
	running             bool
	task                taskrun.Slot
	done                int
	total               int
	label               string
	result              *revision.Result
	selectedOps         map[string]bool
	errorText           string
	editOpen            *ui.Signal[bool]
	editTextSig         *ui.Signal[string]
	editMessageID       string
	editTitle           string
	translateOpen       *ui.Signal[bool]
	translateLoading    bool
	translateError      string
	translateText       string
	translateTask       taskrun.Slot
	bubbleRetranslate   func()
	lastEnhancedNote    string
	lastEnhancedAdopted bool
	lastEnhancedDraft   string
	lastEnhancedRevised string
	lastEnhancedHits    []enhance.ForbiddenHit
	enhancedDiffOpen    *ui.Signal[bool]
	hasEnhancedResult   bool
}

func (c *writerController) ensureRevision() *revisionState {
	if c.rev == nil {
		c.rev = &revisionState{
			open:             ui.NewSignal(false),
			instructionSig:   ui.NewSignal(""),
			mode:             revision.ModeStyle,
			editOpen:         ui.NewSignal(false),
			editTextSig:      ui.NewSignal(""),
			translateOpen:    ui.NewSignal(false),
			enhancedDiffOpen: ui.NewSignal(false),
		}
	}
	if c.rev.enhancedDiffOpen == nil {
		c.rev.enhancedDiffOpen = ui.NewSignal(false)
	}
	if c.rev.editOpen == nil {
		c.rev.editOpen = ui.NewSignal(false)
	}
	if c.rev.editTextSig == nil {
		c.rev.editTextSig = ui.NewSignal("")
	}
	if c.rev.translateOpen == nil {
		c.rev.translateOpen = ui.NewSignal(false)
	}
	return c.rev
}

func (c *writerController) resetRevision() {
	if c.rev == nil {
		return
	}
	c.rev.task.Stop()
	c.rev.translateTask.Stop()
	writeSignal(c.app, c.rev.open, false)
	writeSignal(c.app, c.rev.editOpen, false)
	writeSignal(c.app, c.rev.translateOpen, false)
	c.rev.running = false
	c.rev.result = nil
	c.rev.selectedOps = nil
	c.rev.errorText = ""
	c.rev.done = 0
	c.rev.total = 0
	c.rev.label = ""
	c.rev.editMessageID = ""
	c.rev.editTitle = ""
	c.rev.translateLoading = false
	c.rev.translateError = ""
	c.rev.translateText = ""
	c.rev.bubbleRetranslate = nil
	c.rev.lastEnhancedNote = ""
	c.rev.lastEnhancedAdopted = false
	c.rev.lastEnhancedDraft = ""
	c.rev.lastEnhancedRevised = ""
	c.rev.lastEnhancedHits = nil
	if c.rev.enhancedDiffOpen != nil {
		writeSignal(c.app, c.rev.enhancedDiffOpen, false)
	}
	c.rev.hasEnhancedResult = false
}

func (c *writerController) openRevision(s *Session, message *models.ChatMessage) {
	if s == nil || message == nil {
		return
	}
	st := c.ensureRevision()
	if st.running {
		writeSignal(c.app, st.open, true)
		return
	}
	st.messageID = message.ID
	st.versionIndex = message.SelectedVariant
	st.contentHash = revision.ContentFingerprint(message.Content())
	st.result = nil
	st.selectedOps = nil
	st.errorText = ""
	st.done = 0
	st.total = 0
	st.label = ""
	writeSignal(c.app, st.open, true)
	bumpRevSignal(c.app, &c.writerControlsRev)
}

func (c *writerController) revisionDialog(s *Session) {
	a := c.app
	st := c.ensureRevision()
	ui.Dialog(st.open, func(panel ui.Element) {
		ui.Dynamic(func() {
			c.writerControlsRev.Get()
			id := revision.TaskIdentity{
				ProjectID:          s.Project.ID,
				MessageID:          st.messageID,
				VersionIndex:       st.versionIndex,
				Mode:               st.mode,
				ContentFingerprint: st.contentHash,
			}
			canResume := !st.running && st.contentHash != "" && runtime.HasRevisionCheckpoint(a.Workspace(), id.Key())
			writerview.RenderRevisionDialog(panel, writerview.RevisionDialogProps{
				Mode:           st.mode,
				InstructionSig: st.instructionSig,
				Running:        st.running,
				CanResume:      canResume,
				ProgressDone:   st.done,
				ProgressTotal:  st.total,
				ProgressLabel:  st.label,
				Result:         st.result,
				SelectedOps:    st.selectedOps,
				ErrorText:      st.errorText,
				OnSelectMode: func(mode revision.Mode) {
					st.mode = revision.NormalizeMode(mode)
					bumpRevSignal(a, &c.writerControlsRev)
				},
				OnStart: func() { c.startRevision(s) },
				OnCancel: func() {
					st.task.Stop()
					st.running = false
					st.label = "已取消"
					a.tasks.Cancel(taskrun.KindBubbleRevision, 0)
					bumpRevSignal(a, &c.writerControlsRev)
				},
				OnToggleOp: func(sentenceID string) {
					if st.selectedOps == nil {
						st.selectedOps = make(map[string]bool)
					}
					cur := true
					if v, ok := st.selectedOps[sentenceID]; ok {
						cur = v
					}
					st.selectedOps[sentenceID] = !cur
					bumpRevSignal(a, &c.writerControlsRev)
				},
				OnApply: func() { c.applyRevision(s) },
				OnClose: func() {
					writeSignal(a, st.open, false)
					bumpRevSignal(a, &c.writerControlsRev)
				},
			})
		})
	})
	c.bubbleEditDialog(s)
	c.bubbleTranslateDialog()
}

func (c *writerController) startRevision(s *Session) {
	a := c.app
	st := c.ensureRevision()
	if st.running || s == nil {
		return
	}
	msg := findMessageByID(s, st.messageID)
	if msg == nil {
		st.errorText = "原气泡已不存在，未应用自修改"
		bumpRevSignal(a, &c.writerControlsRev)
		return
	}
	provider, _, ok := a.readyProvider(a.settings.ActiveProvider())
	if !ok {
		st.errorText = "请先配置可用于自修改的模型"
		bumpRevSignal(a, &c.writerControlsRev)
		return
	}

	content := msg.Content()
	st.versionIndex = msg.SelectedVariant
	st.contentHash = revision.ContentFingerprint(content)
	st.running = true
	st.errorText = ""
	st.result = nil
	st.selectedOps = nil
	st.done = 0
	st.total = 0
	st.label = "正在分句并准备只读参考…"
	bumpRevSignal(a, &c.writerControlsRev)

	settings := a.snapshot()
	provCopy := *provider
	apiKey := a.providerCtrl.providerAPIKey(provider)
	instruction := strings.TrimSpace(st.instructionSig.Peek())
	var enabledRules []string
	for line := range strings.Lines(settings.EffectiveAIFlavorRules()) {
		if t := strings.TrimSpace(line); t != "" {
			enabledRules = append(enabledRules, t)
		}
	}
	activeChars := prompts.ActiveCharacters(s.Payload.World)
	voices := make([]revision.CharacterVoice, 0, len(activeChars))
	for _, ch := range activeChars {
		if v := strings.TrimSpace(ch.Voice); v != "" {
			voices = append(voices, revision.CharacterVoice{Name: ch.Name, Voice: v})
		}
	}
	revCtx := revision.Context{
		EnabledRules:     enabledRules,
		ImitationExcerpt: textutil.HeadRunes(strings.TrimSpace(s.Payload.World.StyleTemplate), 1200),
		CharacterVoices:  voices,
		PrecedingContext: textutil.TailRunes(strings.TrimSpace(s.Body.String()), 1200),
		POVNote:          prompts.WritingPOVBlock(prompts.ResolveNarrativePOV(prompts.ParseNarrativePOV(instruction), activeChars)).Body,
		Instruction:      instruction,
	}
	req := runtime.BubbleRevisionRequest{
		ProjectID:       s.Project.ID,
		MessageID:       msg.ID,
		VersionIndex:    msg.SelectedVariant,
		VersionID:       fmt.Sprintf("%s#%d", msg.ID, msg.SelectedVariant),
		Content:         content,
		Mode:            st.mode,
		Context:         revCtx,
		MaxOutputTokens: max(provCopy.MaxTokens, 4096),
		Store:           runtime.RevisionCheckpointStore(a.Workspace()),
	}
	runSlotTask(a, &st.task, taskrun.KindBubbleRevision, "气泡自修改", 0, func(ctx context.Context, run uint64) (revision.Result, error) {
		return a.ai.RunBubbleRevision(ctx, settings, provCopy, apiKey, req, func(p runtime.BubbleRevisionProgress) {
			a.Update(func() {
				if !st.task.Current(run) {
					return
				}
				st.done = p.Done
				st.total = p.Total
				st.label = p.Label
				a.tasks.Progress(taskrun.KindBubbleRevision, run, p.Done, p.Total, p.Label, "")
				bumpRevSignal(a, &c.writerControlsRev)
			})
		})
	}, func(outcome slotTaskResult[revision.Result]) {
		if !outcome.Current {
			return
		}
		st.running = false
		if outcome.Canceled {
			a.tasks.Cancel(taskrun.KindBubbleRevision, outcome.Run)
			bumpRevSignal(a, &c.writerControlsRev)
			return
		}
		res := outcome.Value
		if outcome.Err != nil {
			st.errorText = res.Error
			if st.errorText == "" {
				st.errorText = outcome.Err.Error()
			}
			a.tasks.Fail(taskrun.KindBubbleRevision, outcome.Run, st.errorText)
			bumpRevSignal(a, &c.writerControlsRev)
			return
		}
		st.result = &res
		st.selectedOps = make(map[string]bool, len(res.Diff))
		for _, d := range res.Diff {
			st.selectedOps[d.SentenceID] = true
		}
		a.tasks.Complete(taskrun.KindBubbleRevision, outcome.Run, fmt.Sprintf("发现 %d 处建议", len(res.Diff)))
		bumpRevSignal(a, &c.writerControlsRev)
	})
}

func (c *writerController) applyRevision(s *Session) {
	a := c.app
	st := c.ensureRevision()
	if s == nil || st.result == nil {
		return
	}
	msg := findMessageByID(s, st.messageID)
	if msg == nil {
		st.errorText = "原气泡已不存在，未应用自修改"
		bumpRevSignal(a, &c.writerControlsRev)
		return
	}
	if msg.SelectedVariant != st.result.Identity.VersionIndex {
		st.errorText = "原气泡版本已变化，未应用自修改"
		bumpRevSignal(a, &c.writerControlsRev)
		return
	}
	if revision.ContentFingerprint(msg.Content()) != st.result.Identity.ContentFingerprint {
		st.errorText = "原气泡正文已变化，未应用自修改"
		bumpRevSignal(a, &c.writerControlsRev)
		return
	}

	var chosen []revision.Op
	for _, op := range st.result.Ops {
		if st.selectedOps == nil || st.selectedOps[op.SentenceID] {
			chosen = append(chosen, op)
		}
	}
	if len(chosen) == 0 {
		st.errorText = "未选择任何修改建议"
		bumpRevSignal(a, &c.writerControlsRev)
		return
	}

	revised, _ := revision.Apply(st.result.Sentences, chosen)
	if strings.TrimSpace(revised) == "" {
		st.errorText = "不能删除全部正文，至少保留一句"
		bumpRevSignal(a, &c.writerControlsRev)
		return
	}

	msg.AddVariant(revised)
	s.scheduleSave(a)
	writeSignal(a, st.open, false)
	st.result = nil
	st.selectedOps = nil
	bumpRevSignal(a, &c.writerChatRev)
	bumpRevSignal(a, &c.writerControlsRev)
	a.Toast(fmt.Sprintf("已应用 %d 处自修改，生成新版本", len(chosen)))
}

func findMessageByID(s *Session, id string) *models.ChatMessage {
	for i := range s.Payload.Messages {
		if s.Payload.Messages[i].ID == id {
			return &s.Payload.Messages[i]
		}
	}
	return nil
}
