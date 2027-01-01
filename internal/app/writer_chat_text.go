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
	ui.Dynamic(func() {
		c.writerControlsRev.Get()
		s.chatRev.Get()
		writerview.RenderWritingPlanStrip(writerview.WritingPlanStripProps{
			Plan:            s.Payload.ActiveWritingPlan(),
			SavedPlans:      s.Payload.WritingPlans,
			BodyChars:       bodyCharacterCount(s),
			Generating:      c.planGenerating,
			GeneratingLabel: c.planGeneratingLabel,
			Actions:         c,
		})
	})
}

func (c *writerController) AdvanceWritingPlan() {
	s := c.session
	active := s.Payload.ActiveWritingPlan()
	if active == nil {
		return
	}
	if s.Streaming {
		planID := active.ID
		c.app.confirm.ask("回复尚未确认入稿，完成本阶段？", "推进后下一轮将切换到新阶段。", false, func() {
			c.advanceWritingPlanNow(s, planID)
		})
		return
	}
	c.advanceWritingPlanNow(s, active.ID)
}

func (c *writerController) advanceWritingPlanNow(s *Session, planID string) {
	c.mutateWritingPlans(s, true, func() bool {
		updated, ok := models.AdvancePlanInList(s.Payload.WritingPlans, planID, nil)
		if ok {
			s.Payload.WritingPlans = updated
		}
		return ok
	})
}

func (c *writerController) OpenWritingPlan() {
	a := c.app
	c.planErrorText = ""
	if p := c.selectedOrActivePlan(c.session); p != nil {
		c.planSelectedID = p.ID
	}
	writeSignal(a, c.planOpen, true)
	bumpRevSignal(a, &c.writerControlsRev)
}

func (c *writerController) SelectWritingPlan(planID string) {
	c.planSelectedID = planID
	bumpRevSignal(c.app, &c.writerControlsRev)
}

func (c *writerController) CloseWritingPlan() {
	writeSignal(c.app, c.planOpen, false)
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
	ui.Dialog(c.planOpen, func(panel ui.Element) {
		ui.Dynamic(func() {
			c.writerControlsRev.Get()
			writerview.RenderWritingPlanDialog(panel, writerview.WritingPlanDialogProps{
				Active: c.selectedOrActivePlan(s), SavedPlans: s.Payload.WritingPlans,
				GoalSig: c.planGoalSig, TargetWordsSig: c.planTargetWordsSig, RevisionNoteSig: c.planRevisionNoteSig,
				Generating: c.planGenerating, GeneratingLabel: c.planGeneratingLabel, ErrorText: c.planErrorText,
				Actions: c,
				Stages:  c,
			})
		})
	})
}

func (c *writerController) SetWritingPlanStage(planID string, idx int) {
	s := c.session
	c.mutateWritingPlans(s, true, func() bool {
		updated, ok := models.AdvancePlanInList(s.Payload.WritingPlans, planID, &idx)
		if ok {
			s.Payload.WritingPlans = updated
		}
		return ok
	})
}

func (c *writerController) AddWritingPlanStage(planID string) {
	c.mutatePlanByID(c.session, planID, true, func(p *models.WritingPlan) bool {
		if len(p.Stages) >= models.WritingPlanMaxStages {
			return false
		}
		p.Stages = append(p.Stages, models.WritingPlanStage{
			ID:               models.NewID(),
			Title:            fmt.Sprintf("阶段 %d", len(p.Stages)+1),
			WordSharePercent: 10,
			Status:           models.WritingPlanStagePending,
		})
		p.Normalize()
		return true
	})
}

func (c *writerController) DeleteWritingPlanStage(planID string, idx int) {
	c.mutatePlanByID(c.session, planID, true, func(p *models.WritingPlan) bool {
		if len(p.Stages) <= 2 || idx < 0 || idx >= len(p.Stages) {
			return false
		}
		p.Stages = slices.Delete(p.Stages, idx, idx+1)
		p.Normalize()
		return true
	})
}

func (c *writerController) UpdateWritingPlanStageTitle(planID string, idx int, title string) {
	c.mutatePlanByID(c.session, planID, false, func(p *models.WritingPlan) bool {
		if idx < 0 || idx >= len(p.Stages) {
			return false
		}
		p.Stages[idx].Title = title
		return true
	})
}

func (c *writerController) UpdateWritingPlanStageShare(planID string, idx int, percent int) {
	c.mutatePlanByID(c.session, planID, true, func(p *models.WritingPlan) bool {
		if idx < 0 || idx >= len(p.Stages) {
			return false
		}
		p.Stages[idx].WordSharePercent = max(models.WritingPlanMinShare, min(models.WritingPlanMaxShare, percent))
		p.Normalize()
		return true
	})
}

func (c *writerController) UpdateWritingPlanStageOutline(planID string, idx int, outline string) {
	c.mutatePlanByID(c.session, planID, false, func(p *models.WritingPlan) bool {
		if idx < 0 || idx >= len(p.Stages) {
			return false
		}
		p.Stages[idx].Outline = outline
		return true
	})
}

func (c *writerController) DeleteWritingPlan(planID string) {
	s := c.session
	c.mutateWritingPlans(s, true, func() bool {
		s.Payload.WritingPlans = slices.DeleteFunc(s.Payload.WritingPlans, func(p models.WritingPlan) bool { return p.ID == planID })
		if c.planSelectedID == planID {
			c.planSelectedID = ""
		}
		return true
	})
}

func (c *writerController) EnableWritingPlan(planID string) {
	s := c.session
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

func (c *writerController) ToggleWritingPlanEnabled(planID string) {
	s := c.session
	for i := range s.Payload.WritingPlans {
		if s.Payload.WritingPlans[i].ID != planID {
			continue
		}
		if !s.Payload.WritingPlans[i].Enabled {
			c.EnableWritingPlan(planID)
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

func summarizePlanWorldContext(world models.WorldBook) string {
	var parts []string
	if t := strings.TrimSpace(world.Setting); t != "" {
		parts = append(parts, t)
	}
	if t := strings.TrimSpace(world.CurrentState); t != "" {
		parts = append(parts, "当前状态："+t)
	}
	if t := strings.TrimSpace(world.PlotOutline); t != "" {
		parts = append(parts, "剧情梗概："+t)
	}
	if len(world.Relationships) > 0 {
		parts = append(parts, "人物关系："+strings.Join(world.Relationships, "；"))
	}
	return strings.Join(parts, "\n")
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
	provCopy := provider.Clone()
	apiKey := a.providerCtrl.providerAPIKey(provider)
	in := workflow.WritingPlanInput{
		SystemPrefix:     settings.EffectiveGlobalPreset(),
		WorldContext:     summarizePlanWorldContext(s.Payload.World),
		Goal:             goal,
		TotalTargetWords: totalWords,
		Manuscript:       s.Body.String(),
		Plans:            models.ClonePlans(s.Payload.WritingPlans),
		Characters:       models.CloneCharacterCards(s.Payload.World.Characters),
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

func (c *writerController) GenerateWritingPlan(goal string, totalWords int) {
	s := c.session
	c.runPlanTask(s, "生成写作计划中…", "生成写作计划", "已生成并启用写作计划",
		c.app.providerRuntime().GenerateWritingPlan,
		func(plan models.WritingPlan) {
			plan.Enabled = true
			c.mutateWritingPlans(s, true, func() bool {
				s.Payload.WritingPlans = append(s.Payload.WritingPlans, plan)
				c.planSelectedID = plan.ID
				return true
			})
		}, goal, totalWords)
}

func (c *writerController) PatchWritingPlan(planID, note string) {
	s := c.session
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
			return c.app.providerRuntime().PatchWritingPlan(ctx, st, pr, key, in, existing, note)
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
	st := c.rev
	st.lastEnhancedNote = strings.TrimSpace(res.StatusNote)
	st.lastEnhancedAdopted = res.AdoptedRevision
	st.lastEnhancedDraft = res.DraftText
	st.lastEnhancedRevised = res.RevisedText
	st.lastEnhancedHits = slices.Clone(res.ForbiddenHits)
	writeSignal(c.app, st.enhancedDiffOpen, false)
	st.hasEnhancedResult = st.lastEnhancedNote != "" || st.lastEnhancedDraft != "" || st.lastEnhancedRevised != "" || len(st.lastEnhancedHits) > 0
}

func (c *writerController) clearEnhancedResult() {
	c.rev.lastEnhancedNote = ""
	c.rev.lastEnhancedAdopted = false
	c.rev.lastEnhancedDraft = ""
	c.rev.lastEnhancedRevised = ""
	c.rev.lastEnhancedHits = nil
	writeSignal(c.app, c.rev.enhancedDiffOpen, false)
	c.rev.hasEnhancedResult = false
}

func (c *writerController) renderWriterStatusStrips() {
	st := c.rev
	if st.running && !st.open.Get() {
		writerview.RenderRevisionBackgroundHint(writerview.RevisionHintProps{
			Done:    st.done,
			Total:   st.total,
			Label:   st.label,
			Actions: c,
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
			Actions:       c,
		})
	}
}

func (c *writerController) ShowRevision() {
	writeSignal(c.app, c.rev.open, true)
	bumpRevSignal(c.app, &c.writerControlsRev)
}

func (c *writerController) ToggleEnhancedDiff() {
	writeSignal(c.app, c.rev.enhancedDiffOpen, !c.rev.enhancedDiffOpen.Peek())
}

func (c *writerController) ToggleNPCNotes(messageID string, open *ui.Signal[bool]) {
	next := !open.Peek()
	c.enhancedNPCNotesOpen[messageID] = next
	open.Set(next)
}

func (c *writerController) openBubbleEdit(s *Session, message *models.ChatMessage) {
	if s == nil || message == nil {
		return
	}
	st := c.rev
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

func (c *writerController) SaveBubbleEdit() {
	a := c.app
	s := c.session
	st := c.rev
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
	bumpRevSignal(a, &s.chatRev)
	bumpRevSignal(a, &c.writerControlsRev)
	a.Toast("已保存修改")
}

func (c *writerController) CloseBubbleEdit() {
	writeSignal(c.app, c.rev.editOpen, false)
}

func (c *writerController) bubbleEditDialog() {
	st := c.rev
	ui.Dialog(st.editOpen, func(panel ui.Element) {
		ui.Dynamic(func() {
			c.writerControlsRev.Get()
			writerview.RenderBubbleEditDialog(panel, writerview.BubbleEditDialogProps{
				Title:   st.editTitle,
				TextSig: st.editTextSig,
				Actions: c,
			})
		})
	})
}

func (c *writerController) startBubbleTranslate(s *Session, message *models.ChatMessage, force bool) {
	a := c.app
	t := s.translator
	st := c.rev
	source := strings.TrimSpace(message.Content())
	if source == "" {
		return
	}
	targetKey, srcHash := "bubble:"+message.ID, models.ContentHash(source)
	st.bubbleRetranslate = func() {
		c.startBubbleTranslate(s, message, true)
	}
	if !force {
		if cached, ok := t.cachedBubbleTranslation(s.Project.ID, targetKey, srcHash); ok {
			st.translateLoading, st.translateError, st.translateText = false, "", cached
			writeSignal(a, st.translateOpen, true)
			bumpRevSignal(a, &c.writerControlsRev)
			return
		}
	}
	provider, _, ok := a.readyProvider(cmp.Or(a.settings.TranslationProvider(), a.settings.ActiveProvider()))
	if !ok {
		return
	}
	st.translateLoading, st.translateError, st.translateText = true, "", ""
	writeSignal(a, st.translateOpen, true)
	bumpRevSignal(a, &c.writerControlsRev)

	glossary := models.CloneGlossary(s.Payload.TranslationGlossary)
	settings := a.snapshot()
	provCopy := provider.Clone()
	apiKey := a.providerCtrl.providerAPIKey(provider)
	runner := a.providerRuntime()
	runSlotTask(a, &st.translateTask, taskrun.KindTranslation, "翻译气泡", 0, func(ctx context.Context, _ uint64) (string, error) {
		return translateBubbleText(ctx, runner, settings, provCopy, apiKey, source, glossary)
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
		t.saveBubbleTranslation(a, a.settings.OwnerID, s.Project.ID, targetKey, srcHash, outcome.Value)
		a.tasks.Complete(taskrun.KindTranslation, outcome.Run, "已完成气泡翻译")
		bumpRevSignal(a, &c.writerControlsRev)
	})
}
