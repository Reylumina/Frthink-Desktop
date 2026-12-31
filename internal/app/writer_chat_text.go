package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/writerview"
	"frthink/internal/core/enhance"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/runtime"
	"frthink/internal/textutil"
)

// Pure chat text, prose and token-estimate helpers shared by the writer UI.

type cachedMessageTokens struct {
	variant         int
	contentLen      int
	reasoningLen    int
	tokens          int
	bodyTokens      int
	reasoningTokens int
	valid           bool
}

func (c cachedMessageTokens) matchesMessage(variant, contentLen, reasoningLen int) bool {
	return c.valid &&
		c.variant == variant &&
		c.contentLen == contentLen &&
		c.reasoningLen == reasoningLen
}

func estimateMessageTokens(variant int, content, reasoning string) cachedMessageTokens {
	body := runtime.EstimateText(content)
	reasoningTokens := 0
	if reasoning != "" {
		reasoningTokens = runtime.EstimateText(reasoning)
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
	if s == nil {
		return estimateMessageTokens(message.SelectedVariant, content, reasoning)
	}
	if !streaming {
		if cached, ok := s.tokenCache[message.ID]; ok &&
			cached.matchesMessage(message.SelectedVariant, len(content), len(reasoning)) {
			return cached
		}
	}
	entry := estimateMessageTokens(message.SelectedVariant, content, reasoning)
	if !streaming {
		if s.tokenCache == nil {
			s.tokenCache = make(map[string]cachedMessageTokens, 16)
		}
		s.tokenCache[message.ID] = entry
	}
	return entry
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
	title, ok := strings.CutPrefix(first, "**")
	if !ok {
		return "", text
	}
	title, ok = strings.CutSuffix(title, "**")
	if !ok {
		return "", text
	}
	title = strings.TrimSpace(title)
	if title == "" || strings.Contains(title, "**") {
		return "", text
	}
	return title, after
}

// splitProseParagraphs cuts replies and user instructions at line boundaries
// and drops blank rows, so replies and user bubbles share the same rhythm.
func splitProseParagraphs(text string) []string {
	lines := strings.FieldsFunc(text, func(r rune) bool {
		return r == '\r' || r == '\n'
	})
	for i := range lines {
		lines[i] = strings.TrimSpace(lines[i])
	}
	return slices.DeleteFunc(lines, func(line string) bool { return line == "" })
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
		if textutil.IsMarkdownBlockLine(strings.TrimSpace(line)) {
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
	for i := range s.Payload.Messages {
		runes += utf8.RuneCountInString(s.Payload.Messages[i].Content())
		if runes >= fillsAt {
			return true
		}
	}
	return false
}

func (c *writerController) ensurePlanSignals() {
	if c.planOpen == nil {
		c.planOpen = ui.NewSignal(false)
	}
	if c.planGoalSig == nil {
		c.planGoalSig = ui.NewSignal("")
	}
	if c.planTargetWordsSig == nil {
		c.planTargetWordsSig = ui.NewSignal("6000")
	}
	if c.planRevisionNoteSig == nil {
		c.planRevisionNoteSig = ui.NewSignal("")
	}
}

func (c *writerController) selectedOrActivePlan(s *Session) *models.WritingPlan {
	if s == nil {
		return nil
	}
	if c.planSelectedID != "" {
		for i := range s.Payload.WritingPlans {
			if s.Payload.WritingPlans[i].ID == c.planSelectedID {
				return &s.Payload.WritingPlans[i]
			}
		}
	}
	if active := s.Payload.ActiveWritingPlan(); active != nil {
		return active
	}
	if len(s.Payload.WritingPlans) > 0 {
		return &s.Payload.WritingPlans[len(s.Payload.WritingPlans)-1]
	}
	return s.Payload.WritingPlan
}

func (c *writerController) mutateWritingPlans(s *Session, bumpRev bool, fn func() bool) bool {
	if s == nil || !fn() {
		return false
	}
	if len(s.Payload.WritingPlans) > 0 {
		s.Payload.WritingPlans = models.SingleEnabledPlan(s.Payload.WritingPlans, s.Payload.WritingPlan)
		s.Payload.WritingPlan = models.ClonePlan(s.Payload.ActiveWritingPlan())
	}
	s.scheduleSave(c.app)
	if bumpRev {
		bumpRevSignal(c.app, &c.writerControlsRev)
	}
	return true
}

func (c *writerController) writingPlanStrip(s *Session) {
	a := c.app
	c.ensurePlanSignals()
	ui.Dynamic(func() {
		c.writerControlsRev.Get()
		c.writerChatRev.Get()
		active := s.Payload.ActiveWritingPlan()
		writerview.RenderWritingPlanStrip(writerview.WritingPlanStripProps{
			Plan:            active,
			SavedPlans:      s.Payload.WritingPlans,
			BodyChars:       bodyCharacterCount(s),
			Generating:      c.planGenerating,
			GeneratingLabel: c.planGeneratingLabel,
			OnAdvance: func() {
				if active == nil {
					return
				}
				advance := func() {
					c.mutateWritingPlans(s, true, func() bool {
						updated, ok := models.AdvancePlanInList(s.Payload.WritingPlans, active.ID, nil)
						if ok {
							s.Payload.WritingPlans = updated
						}
						return ok
					})
				}
				if s.Streaming {
					a.confirm.ask("回复尚未确认入稿，完成本阶段？", "推进后下一轮将切换到新阶段。", false, advance)
					return
				}
				advance()
			},
			OnToggleEnabled: func() {
				if active == nil {
					return
				}
				c.togglePlanEnabled(s, active.ID)
			},
			OnOpenDialog: func() {
				c.planErrorText = ""
				if p := c.selectedOrActivePlan(s); p != nil {
					c.planSelectedID = p.ID
				}
				writeSignal(a, c.planOpen, true)
				bumpRevSignal(a, &c.writerControlsRev)
			},
			OnSelectPlan: func(planID string) {
				c.enablePlanByID(s, planID)
			},
		})
	})
}

func (c *writerController) mutatePlanByID(s *Session, planID string, bumpRev bool, fn func(*models.WritingPlan) bool) {
	c.mutateWritingPlans(s, bumpRev, func() bool {
		for i := range s.Payload.WritingPlans {
			if s.Payload.WritingPlans[i].ID == planID && fn(&s.Payload.WritingPlans[i]) {
				s.Payload.WritingPlans[i].UpdatedAt = models.Now()
				return true
			}
		}
		return false
	})
}

func (c *writerController) writingPlanDialog(s *Session) {
	a := c.app
	c.ensurePlanSignals()
	mutStage := func(planID string, idx int, bump bool, fn func(*models.WritingPlanStage)) {
		c.mutatePlanByID(s, planID, bump, func(p *models.WritingPlan) bool {
			if idx < 0 || idx >= len(p.Stages) {
				return false
			}
			fn(&p.Stages[idx])
			return true
		})
	}
	ui.Dialog(c.planOpen, func(panel ui.Element) {
		ui.Dynamic(func() {
			c.writerControlsRev.Get()
			writerview.RenderWritingPlanDialog(panel, writerview.WritingPlanDialogProps{
				Active: c.selectedOrActivePlan(s), SavedPlans: s.Payload.WritingPlans,
				GoalSig: c.planGoalSig, TargetWordsSig: c.planTargetWordsSig, RevisionNoteSig: c.planRevisionNoteSig,
				Generating: c.planGenerating, GeneratingLabel: c.planGeneratingLabel, ErrorText: c.planErrorText,
				OnClose:         func() { writeSignal(a, c.planOpen, false) },
				OnGenerate:      func(goal string, words int) { c.generateWritingPlan(s, goal, words) },
				OnPatch:         func(planID, note string) { c.patchWritingPlan(s, planID, note) },
				OnToggleEnabled: func(planID string) { c.togglePlanEnabled(s, planID) },
				OnSelectPlan:    func(planID string) { c.planSelectedID = planID; bumpRevSignal(a, &c.writerControlsRev) },
				OnSetStage: func(planID string, idx int) {
					c.mutateWritingPlans(s, true, func() bool {
						updated, ok := models.AdvancePlanInList(s.Payload.WritingPlans, planID, &idx)
						if ok {
							s.Payload.WritingPlans = updated
						}
						return ok
					})
				},
				OnAddStage: func(planID string) {
					c.mutatePlanByID(s, planID, true, func(p *models.WritingPlan) bool {
						p.Stages = append(p.Stages, models.WritingPlanStage{
							ID: models.NewID(), Title: fmt.Sprintf("阶段 %d", len(p.Stages)+1),
							WordSharePercent: 10, Status: models.WritingPlanStagePending,
						})
						return true
					})
				},
				OnDeleteStage: func(planID string, idx int) {
					c.mutatePlanByID(s, planID, true, func(p *models.WritingPlan) bool {
						if len(p.Stages) <= 2 || idx < 0 || idx >= len(p.Stages) {
							return false
						}
						p.Stages = slices.Delete(p.Stages, idx, idx+1)
						p.ActiveStageIndex = min(p.ActiveStageIndex, len(p.Stages)-1)
						return true
					})
				},
				OnUpdateStageTitle: func(id string, idx int, v string) {
					mutStage(id, idx, false, func(st *models.WritingPlanStage) { st.Title = v })
				},
				OnUpdateStageShare: func(id string, idx int, v int) {
					mutStage(id, idx, false, func(st *models.WritingPlanStage) { st.WordSharePercent = v })
				},
				OnUpdateStageOutline: func(id string, idx int, v string) {
					mutStage(id, idx, false, func(st *models.WritingPlanStage) { st.Outline = v })
				},
				OnDeletePlan: func(planID string) {
					c.mutateWritingPlans(s, true, func() bool {
						s.Payload.WritingPlans = slices.DeleteFunc(s.Payload.WritingPlans, func(p models.WritingPlan) bool { return p.ID == planID })
						if c.planSelectedID == planID {
							c.planSelectedID = ""
						}
						return true
					})
				},
			})
		})
	})
}

func (c *writerController) enablePlanByID(s *Session, planID string) {
	c.mutateWritingPlans(s, true, func() bool {
		for i := range s.Payload.WritingPlans {
			s.Payload.WritingPlans[i].Enabled = s.Payload.WritingPlans[i].ID == planID
			if s.Payload.WritingPlans[i].Enabled {
				s.Payload.WritingPlans[i].UpdatedAt = models.Now()
			}
		}
		c.planSelectedID = planID
		return true
	})
}

func (c *writerController) togglePlanEnabled(s *Session, planID string) {
	for i := range s.Payload.WritingPlans {
		if s.Payload.WritingPlans[i].ID != planID {
			continue
		}
		if !s.Payload.WritingPlans[i].Enabled {
			c.enablePlanByID(s, planID)
			return
		}
		c.mutateWritingPlans(s, true, func() bool {
			s.Payload.WritingPlans[i].Enabled = false
			s.Payload.WritingPlans[i].UpdatedAt = models.Now()
			return true
		})
		return
	}
}

func (c *writerController) runPlanTask(
	s *Session,
	label, title, doneToast string,
	work func(context.Context, models.AppSettings, models.ProviderSetting, string, workflow.WritingPlanInput) (models.WritingPlan, error),
	onSuccess func(models.WritingPlan),
	goal string,
	totalWords int,
) {
	a := c.app
	if c.planGenerating || s == nil {
		return
	}
	provider, _, ok := a.readyProvider(a.settings.ActiveProvider())
	if !ok {
		return
	}
	c.planGenerating = true
	c.planGeneratingLabel = label
	c.planErrorText = ""
	bumpRevSignal(a, &c.writerControlsRev)
	settings := a.snapshot()
	provCopy := *provider
	apiKey := a.providerCtrl.providerAPIKey(provider)
	in := workflow.WritingPlanInput{
		Goal: goal, TotalTargetWords: totalWords, Manuscript: s.Body.String(),
		Plans: models.ClonePlans(s.Payload.WritingPlans), Characters: models.CloneCharacterCards(s.Payload.World.Characters),
	}
	runSlotTask(a, &c.planTask, taskrun.KindWritingPlan, title, 0, func(ctx context.Context, _ uint64) (models.WritingPlan, error) {
		return work(ctx, settings, provCopy, apiKey, in)
	}, func(res slotTaskResult[models.WritingPlan]) {
		if !res.Current {
			return
		}
		c.planGenerating = false
		c.planGeneratingLabel = ""
		if res.Canceled {
			a.tasks.Cancel(taskrun.KindWritingPlan, res.Run)
			bumpRevSignal(a, &c.writerControlsRev)
			return
		}
		if res.Err != nil {
			c.planErrorText = res.Err.Error()
			a.tasks.Fail(taskrun.KindWritingPlan, res.Run, res.Err.Error())
			bumpRevSignal(a, &c.writerControlsRev)
			return
		}
		onSuccess(res.Value)
		a.tasks.Complete(taskrun.KindWritingPlan, res.Run, res.Value.DisplayTitle())
		a.Toast(doneToast)
	})
}

func (c *writerController) generateWritingPlan(s *Session, goal string, totalWords int) {
	c.runPlanTask(s, "生成写作计划中…", "生成写作计划", "已生成并启用写作计划",
		c.app.ai.GenerateWritingPlan,
		func(plan models.WritingPlan) {
			plan.Enabled = true
			c.mutateWritingPlans(s, true, func() bool {
				s.Payload.WritingPlans = append(s.Payload.WritingPlans, plan)
				c.planSelectedID = plan.ID
				return true
			})
		}, goal, totalWords)
}

func (c *writerController) patchWritingPlan(s *Session, planID, note string) {
	if s == nil {
		return
	}
	var target *models.WritingPlan
	for i := range s.Payload.WritingPlans {
		if s.Payload.WritingPlans[i].ID == planID {
			target = &s.Payload.WritingPlans[i]
			break
		}
	}
	if target == nil {
		return
	}
	existing := *models.ClonePlan(target)
	goal := cmp.Or(strings.TrimSpace(c.planGoalSig.Peek()), existing.Goal)
	c.runPlanTask(s, "修补细纲中…", "修补写作计划", "已修补写作计划细纲",
		func(ctx context.Context, st models.AppSettings, pr models.ProviderSetting, key string, in workflow.WritingPlanInput) (models.WritingPlan, error) {
			return c.app.ai.PatchWritingPlan(ctx, st, pr, key, in, existing, note)
		},
		func(patched models.WritingPlan) {
			c.mutatePlanByID(s, existing.ID, true, func(p *models.WritingPlan) bool {
				*p = patched
				return true
			})
			writeSignal(c.app, c.planRevisionNoteSig, "")
		}, goal, existing.TotalTargetWords)
}

func (c *writerController) recordEnhancedResult(res enhance.Result) {
	st := c.ensureRevision()
	st.lastEnhancedNote = strings.TrimSpace(res.StatusNote)
	st.lastEnhancedAdopted = res.AdoptedRevision
	st.lastEnhancedDraft = res.DraftText
	st.lastEnhancedRevised = res.RevisedText
	st.lastEnhancedHits = slices.Clone(res.ForbiddenHits)
	if st.enhancedDiffOpen != nil {
		writeSignal(c.app, st.enhancedDiffOpen, false)
	}
	st.hasEnhancedResult = st.lastEnhancedNote != "" || st.lastEnhancedDraft != "" || st.lastEnhancedRevised != "" || len(st.lastEnhancedHits) > 0
}

func (c *writerController) clearEnhancedResult() {
	if c.rev == nil {
		return
	}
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

func (c *writerController) renderWriterStatusStrips() {
	st := c.rev
	if st != nil && st.running && (st.open == nil || !st.open.Get()) {
		writerview.RenderRevisionBackgroundHint(st.done, st.total, st.label, func() {
			writeSignal(c.app, st.open, true)
			bumpRevSignal(c.app, &c.writerControlsRev)
		})
	}
	if len(c.enhancedSteps) > 0 {
		writerview.RenderEnhancedProgress(c.enhancedSteps)
	}
	if st != nil && !c.enhancedRunning && st.hasEnhancedResult {
		writerview.RenderEnhancedResult(writerview.EnhancedResultProps{
			Note:          st.lastEnhancedNote,
			Adopted:       st.lastEnhancedAdopted,
			Draft:         st.lastEnhancedDraft,
			Revised:       st.lastEnhancedRevised,
			ForbiddenHits: st.lastEnhancedHits,
			DiffOpen:      st.enhancedDiffOpen,
		})
	}
}

func (c *writerController) openBubbleEdit(s *Session, message *models.ChatMessage) {
	if s == nil || message == nil {
		return
	}
	st := c.ensureRevision()
	st.editMessageID = message.ID
	if message.Role == models.RoleUser {
		st.editTitle = "编辑消息"
	} else {
		st.editTitle = "编辑回复"
	}
	writeSignal(c.app, st.editTextSig, message.Content())
	writeSignal(c.app, st.editOpen, true)
	bumpRevSignal(c.app, &c.writerControlsRev)
}

func (c *writerController) saveBubbleEdit(s *Session) {
	a := c.app
	st := c.ensureRevision()
	if s == nil || st.editMessageID == "" {
		writeSignal(a, st.editOpen, false)
		return
	}
	msg := findMessageByID(s, st.editMessageID)
	if msg == nil {
		writeSignal(a, st.editOpen, false)
		a.Toast("原消息已不存在")
		return
	}
	next := st.editTextSig.Peek()
	msg.SetContent(next)
	s.scheduleSave(a)
	writeSignal(a, st.editOpen, false)
	bumpRevSignal(a, &c.writerChatRev)
	bumpRevSignal(a, &c.writerControlsRev)
	a.Toast("已保存修改")
}

func (c *writerController) bubbleEditDialog(s *Session) {
	a := c.app
	st := c.ensureRevision()
	ui.Dialog(st.editOpen, func(panel ui.Element) {
		ui.Dynamic(func() {
			c.writerControlsRev.Get()
			writerview.RenderBubbleEditDialog(panel, writerview.BubbleEditDialogProps{
				Title:   st.editTitle,
				TextSig: st.editTextSig,
				OnSave:  func() { c.saveBubbleEdit(s) },
				OnClose: func() { writeSignal(a, st.editOpen, false) },
			})
		})
	})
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

func (c *writerController) openBubbleTranslate(s *Session, message *models.ChatMessage) {
	a := c.app
	if s == nil || message == nil {
		return
	}
	source := strings.TrimSpace(message.Content())
	if source == "" {
		return
	}
	provider, _, ok := a.readyProvider(a.settings.ActiveProvider())
	if !ok {
		return
	}
	st := c.ensureRevision()
	st.translateLoading = true
	st.translateError = ""
	st.translateText = ""
	writeSignal(a, st.translateOpen, true)
	bumpRevSignal(a, &c.writerControlsRev)

	targets := models.TranslationPlan(source)
	glossary := slices.Clone(s.Payload.TranslationGlossary)
	settings := a.snapshot()
	provCopy := *provider
	apiKey := a.providerCtrl.providerAPIKey(provider)

	runSlotTask(a, &st.translateTask, taskrun.KindTranslation, "翻译气泡", 0, func(ctx context.Context, _ uint64) (string, error) {
		translated := make([]string, len(targets))
		var firstErr error
		okAll := a.ai.RunTranslationBatch(ctx, settings, provCopy, apiKey, targets, glossary, func(item models.PlannedTranslation, out string) bool {
			if item.Index >= 0 && item.Index < len(translated) {
				translated[item.Index] = strings.TrimSpace(out)
			}
			return true
		}, func(_ models.PlannedTranslation, err error) {
			if firstErr == nil {
				firstErr = err
			}
		})
		if firstErr != nil {
			return "", firstErr
		}
		if !okAll && ctx.Err() != nil {
			return "", ctx.Err()
		}
		parts := slices.DeleteFunc(translated, func(part string) bool { return part == "" })
		return strings.Join(parts, "\n\n"), nil
	}, func(outcome slotTaskResult[string]) {
		if !outcome.Current {
			return
		}
		st.translateLoading = false
		if outcome.Canceled {
			a.tasks.Cancel(taskrun.KindTranslation, outcome.Run)
			bumpRevSignal(a, &c.writerControlsRev)
			return
		}
		if outcome.Err != nil {
			st.translateError = outcome.Err.Error()
			a.tasks.Fail(taskrun.KindTranslation, outcome.Run, st.translateError)
			bumpRevSignal(a, &c.writerControlsRev)
			return
		}
		st.translateText = outcome.Value
		a.tasks.Complete(taskrun.KindTranslation, outcome.Run, "已完成气泡翻译")
		bumpRevSignal(a, &c.writerControlsRev)
	})
}

func (c *writerController) bubbleTranslateDialog() {
	a := c.app
	st := c.ensureRevision()
	ui.Dialog(st.translateOpen, func(panel ui.Element) {
		ui.Dynamic(func() {
			c.writerControlsRev.Get()
			writerview.RenderBubbleTranslateDialog(panel, writerview.BubbleTranslateDialogProps{
				Loading:   st.translateLoading,
				ErrorText: st.translateError,
				Text:      st.translateText,
				OnCopy:    func() { a.copyMessageText(st.translateText) },
				OnClose: func() {
					if st.translateLoading {
						st.translateTask.Stop()
						st.translateLoading = false
					}
					writeSignal(a, st.translateOpen, false)
				},
			})
		})
	})
}
