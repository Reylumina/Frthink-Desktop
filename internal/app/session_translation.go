package app

import (
	"cmp"
	"context"
	"slices"
	"strconv"
	"strings"

	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/runtime"
)

const translationSaveBatch = 4

type pendingTranslationSave struct {
	projectID string
	segments  []models.TranslationSegment
	dirty     int
}

func (t *sessionTranslator) clearReaderTranslatedCache() {
	if t.session != nil && t.session.reader != nil {
		t.session.reader.translatedCache = nil
		t.session.reader.translatedCacheValid = false
	}
}

func plannedTranslationTargets(source string) []models.PlannedTranslation {
	chunks := models.ManagedTranslationChunks(source)
	plan := make([]models.PlannedTranslation, 0, len(chunks))
	for _, chunk := range chunks {
		if strings.TrimSpace(chunk) == "" {
			continue
		}
		plan = append(plan, models.PlannedTranslation{
			Index: len(plan),
			Text:  chunk,
			Hash:  models.ContentHash(chunk),
		})
	}
	return plan
}

// RebuildTranslationPlan re-segments the current source using 400-codepoint
// managed chunks (with smart sentence break in the trailing 200 code points)
// and rebuilds the hash cache. It is called on open and when the user presses 分段.
func (t *sessionTranslator) RebuildTranslationPlan() {
	s := t.session
	if migrateLegacyTranslationMeta(t) {
		t.translationDirty++
	}
	t.TranslationPlan = plannedTranslationTargets(t.Source.String())
	t.TranslationCache = models.TranslationCache(t.Translations, s.Project.ID)
	t.translationIndex = make(map[string]int, len(t.Translations))
	for i := range t.Translations {
		segment := &t.Translations[i]
		if segment.Project != s.Project.ID || segment.Target != models.DefaultTranslationTarget || segment.SourceHash == "" {
			continue
		}
		if _, exists := t.translationIndex[segment.SourceHash]; !exists {
			t.translationIndex[segment.SourceHash] = i
		}
	}
	t.translationPlanCount = make(map[string]int, len(t.TranslationPlan))
	t.translationCacheVersion++
	t.clearReaderTranslatedCache()
	t.TranslationVersion = t.Source.Version()
	t.TranslationError = ""
	t.TranslationDone = 0
	for _, item := range t.TranslationPlan {
		t.translationPlanCount[item.Hash]++
		if t.TranslationCache[item.Hash] != "" {
			t.TranslationDone++
		}
	}
	t.TranslationTotal = len(t.TranslationPlan)
	if t.TranslationTotal == 0 {
		t.TranslationError = ""
	}
	t.segmentEdit.Reconcile(t.TranslationPlan)
}

func (t *sessionTranslator) translationText(hash string) (string, bool) {
	text, ok := t.TranslationCache[hash]
	return text, ok && strings.TrimSpace(text) != ""
}

func (t *sessionTranslator) pendingTranslationIndexes() []int {
	pending := make([]int, 0, len(t.TranslationPlan))
	for _, item := range t.TranslationPlan {
		if _, ok := t.translationText(item.Hash); !ok {
			pending = append(pending, item.Index)
		}
	}
	return pending
}

func (t *sessionTranslator) allTranslationIndexes() []int {
	indexes := make([]int, len(t.TranslationPlan))
	for i := range t.TranslationPlan {
		indexes[i] = i
	}
	return indexes
}

func (t *sessionTranslator) applyTranslation(item models.PlannedTranslation, text, owner string) {
	s := t.session
	target := models.DefaultTranslationTarget
	found := -1
	if index, ok := t.translationIndex[item.Hash]; ok && index >= 0 && index < len(t.Translations) {
		segment := &t.Translations[index]
		if segment.Owner == owner && segment.Project == s.Project.ID &&
			segment.Target == target && segment.SourceHash == item.Hash {
			found = index
		}
	}
	if found < 0 {
		found = slices.IndexFunc(t.Translations, func(segment models.TranslationSegment) bool {
			return segment.Owner == owner && segment.Project == s.Project.ID &&
				segment.Target == target && segment.SourceHash == item.Hash
		})
	}
	if t.translationIndex == nil {
		t.translationIndex = make(map[string]int, len(t.Translations)+1)
	}
	if found >= 0 {
		segment := &t.Translations[found]
		segment.Segment = item.Index
		segment.ChunkHash = models.ContentHash(text)
		segment.Payload = text
		segment.UpdatedAt = models.Now()
		t.translationIndex[item.Hash] = found
	} else {
		segment := models.NewTranslationSegment(owner, s.Project.ID, item.Hash, item.Index, text)
		t.Translations = append(t.Translations, segment)
		if _, exists := t.translationIndex[item.Hash]; !exists {
			t.translationIndex[item.Hash] = len(t.Translations) - 1
		}
	}
	if t.TranslationCache == nil {
		t.TranslationCache = map[string]string{}
	}
	wasDone := t.TranslationCache[item.Hash] != ""
	t.TranslationCache[item.Hash] = text
	nowDone := text != ""
	if wasDone != nowDone {
		count := t.translationPlanCount[item.Hash]
		if count == 0 && t.translationPlanCount == nil {
			for _, planned := range t.TranslationPlan {
				if planned.Hash == item.Hash {
					count++
				}
			}
		}
		if nowDone {
			t.TranslationDone += count
		} else {
			t.TranslationDone = max(t.TranslationDone-count, 0)
		}
	}
	t.translationCacheVersion++
	t.clearReaderTranslatedCache()
}

func (t *sessionTranslator) saveTranslations(a sessionTranslationSaveHost) {
	if a.Window() == nil {
		t.saveTranslationsNow(a)
		return
	}
	t.queueTranslationSave(a)
}

// saveTranslationsNow writes the translation file on the calling thread. It is
// the headless fallback and the final flush path for closing a book.
func (t *sessionTranslator) saveTranslationsNow(a sessionTranslationSaveHost) {
	s := t.session
	if t.TranslationFailed {
		a.Toast("译文读取失败，已停止写回，请先修复 translations.json")
		return
	}
	t.translationWriter.CancelPending()
	s.writeMu.Lock()
	err := a.Workspace().SaveTranslations(s.Project.ID, t.Translations)
	s.writeMu.Unlock()
	if err != nil {
		a.Error("保存译文失败：" + err.Error())
		return
	}
	t.translationDirty = 0
}

// queueTranslationSave coalesces translation writes onto one background goroutine
// that serializes through writeMu with the rest of the project saves.
func (t *sessionTranslator) queueTranslationSave(a sessionTranslationSaveHost) {
	s := t.session
	if t.TranslationFailed {
		a.Toast("译文读取失败，已停止写回，请先修复 translations.json")
		return
	}
	ws := a.Workspace()
	snapshot := pendingTranslationSave{
		projectID: s.Project.ID,
		segments:  slices.Clone(t.Translations),
		dirty:     t.translationDirty,
	}
	t.translationDirty = 0
	t.translationWriter.Enqueue(
		snapshot,
		func(prev, next pendingTranslationSave) pendingTranslationSave {
			next.dirty += prev.dirty
			return next
		},
		func(seq uint64, pending pendingTranslationSave) {
			s.writeMu.Lock()
			var err error
			if t.translationWriter.IsCurrent(seq) {
				err = ws.SaveTranslations(pending.projectID, pending.segments)
			}
			s.writeMu.Unlock()
			if err == nil {
				return
			}
			a.runOnUI(func() {
				if a.Session() == s {
					t.restoreTranslationDirty(seq, pending.dirty)
				}
				a.Error("保存译文失败：" + err.Error())
			})
		},
	)
}

// restoreTranslationDirty keeps a failed snapshot's pending-change count so a
// later batch or close still retries it, merging into a newer queued snapshot
// when one already superseded the failed write.
func (t *sessionTranslator) restoreTranslationDirty(seq uint64, dirty int) {
	if t.translationWriter.IsCurrent(seq) {
		t.translationDirty += dirty
		return
	}
	t.translationWriter.UpdatePending(func(pending *pendingTranslationSave) {
		pending.dirty += dirty
	})
}

// flushTranslations writes any queued translation updates synchronously. It is
// called before a save or close so no background write can outlive the session.
func (t *sessionTranslator) flushTranslations(a translationSaveHost) {
	s := t.session
	needWrite := t.translationDirty > 0 || !t.translationWriter.Idle()
	if !needWrite {
		return
	}
	t.translationWriter.CancelPending()
	if t.TranslationFailed {
		t.translationDirty = 0
		return
	}
	s.writeMu.Lock()
	err := a.Workspace().SaveTranslations(s.Project.ID, t.Translations)
	s.writeMu.Unlock()
	if err != nil {
		a.Error("保存译文失败：" + err.Error())
		return
	}
	t.translationDirty = 0
}

type translationEventKind uint8

const (
	translationEventItem translationEventKind = iota + 1
	translationEventItemError
	translationEventCompleted
)

// translationRunInput is the immutable snapshot owned by one batch run.
type translationRunInput struct {
	run           int
	owner         string
	sourceVersion uint64
	settings      models.AppSettings
	provider      models.ProviderSetting
	apiKey        string
	targets       []models.PlannedTranslation
	glossary      []models.TranslationGlossaryEntry
}

// translationEvent carries one worker result back to the UI run owner.
type translationEvent struct {
	run  int
	kind translationEventKind
	item models.PlannedTranslation
	text string
	err  error
}

// StartTranslation runs one batch. indexes refer to the current plan;
// force re-translates cached segments. It returns immediately and reports
// progress through App.Update.
func (t *sessionTranslator) StartTranslation(a *App, indexes []int, force bool) {
	if !t.translationGuards(a) {
		return
	}
	provider, key, ok := a.readyProvider(a.settings.TranslationProvider())
	if !ok {
		return
	}
	targets, reason := workflow.SelectTranslationTargets(slices.Clone(t.TranslationPlan), t.TranslationCache, indexes, force)
	if len(targets) == 0 {
		a.Toast(reason)
		return
	}
	t.segmentEdit.StartTranslation(targets)

	ctx, cancel := context.WithCancel(a.lifecycleContext())
	t.translationRun++
	run := t.translationRun
	done := make(chan struct{})
	t.translationStop = cancel
	t.translationDone = done
	t.TranslationRunning = true
	t.TranslationError = ""
	a.tasks.Start(taskrun.KindTranslation, uint64(run), "全文翻译")
	input := translationRunInput{
		run: run, owner: a.settings.OwnerID, sourceVersion: t.Source.Version(),
		settings: a.settings.Clone(), provider: provider.Clone(), apiKey: key,
		targets: targets, glossary: models.CloneGlossary(t.session.Payload.TranslationGlossary),
	}
	t.bumpRev(a)
	go runTranslationWorker(ctx, cancel, a.ai, input, done, t.translationSink(a, input))
}

// translationSink posts worker events to the UI run owner.
func (t *sessionTranslator) translationSink(a *App, input translationRunInput) func(translationEvent) {
	return func(ev translationEvent) {
		a.Update(func() { t.applyTranslationEvent(a, input, ev) })
	}
}

func runTranslationWorker(ctx context.Context, cancel context.CancelFunc, rt *runtime.ProviderRuntime, input translationRunInput, done chan struct{}, emit func(translationEvent)) {
	defer close(done)
	defer cancel()
	finished := rt.RunTranslationBatch(
		ctx, input.settings, input.provider, input.apiKey, input.targets, input.glossary,
		func(item models.PlannedTranslation, text string) bool {
			if ctx.Err() != nil {
				return false
			}
			emit(translationEvent{run: input.run, kind: translationEventItem, item: item, text: text})
			return ctx.Err() == nil
		},
		func(item models.PlannedTranslation, err error) {
			emit(translationEvent{run: input.run, kind: translationEventItemError, item: item, err: err})
		},
	)
	if finished {
		emit(translationEvent{run: input.run, kind: translationEventCompleted})
	}
}

// translationGuards reports whether a batch may start, telling the author what
// stands in the way. A failed read stops translation outright: writing back into
// a source that could not be parsed would damage the manuscript.
func (t *sessionTranslator) translationGuards(a sessionTranslationSaveHost) bool {
	if t.TranslationRunning {
		return false
	}
	if t.TranslationVersion != t.Source.Version() {
		a.Toast("原文已修改，请先重新分段")
		return false
	}
	if t.SourceLoadFailed || t.TranslationFailed {
		a.Toast("原文或译文读取失败，已停止翻译以保护原文件")
		return false
	}
	return true
}

// applyTranslationEvent is the UI-thread owner of a batch run. Stale runs,
// switched sessions, and a closed app are dropped before any state changes.
func (t *sessionTranslator) applyTranslationEvent(a *App, input translationRunInput, ev translationEvent) {
	if a.closed.Load() || a.session != t.session || ev.run != t.translationRun || !t.TranslationRunning {
		return
	}
	switch ev.kind {
	case translationEventItem:
		t.applyTranslatedItem(a, input, ev.item, ev.text)
	case translationEventItemError:
		if t.translationDirty > 0 {
			t.saveTranslations(a)
		}
		t.TranslationError = "第 " + strconv.Itoa(ev.item.Index+1) + " 段翻译失败：" + ev.err.Error()
		t.invalidateTranslationRun()
		a.tasks.Fail(taskrun.KindTranslation, uint64(ev.run), t.TranslationError)
		t.bumpRev(a)
	case translationEventCompleted:
		t.finishTranslationRun(a, input)
	}
}

// applyTranslatedItem stores one finished segment. A source edit stops and
// fails the run; an empty translation keeps the run going with an error.
func (t *sessionTranslator) applyTranslatedItem(a *App, input translationRunInput, item models.PlannedTranslation, text string) {
	if t.Source.Version() != input.sourceVersion {
		if t.translationDirty > 0 {
			t.saveTranslations(a)
		}
		t.TranslationError = "原文已修改，请重新分段后再翻译。"
		t.invalidateTranslationRun()
		a.tasks.Fail(taskrun.KindTranslation, uint64(input.run), t.TranslationError)
		t.bumpRev(a)
		return
	}
	if text == "" {
		t.TranslationError = "第 " + strconv.Itoa(item.Index+1) + " 段返回了空译文。"
		t.bumpRev(a)
		return
	}
	t.applyTranslation(item, text, input.owner)
	a.tasks.Progress(taskrun.KindTranslation, uint64(input.run), t.TranslationDone, t.TranslationTotal, "translate", "正在翻译")
	t.translationDirty++
	if t.translationDirty >= translationSaveBatch {
		t.saveTranslations(a)
	}
	t.bumpRev(a)
}

// finishTranslationRun clears the running state for whichever path ended the
// batch, and only announces completion when every segment landed.
func (t *sessionTranslator) finishTranslationRun(a *App, input translationRunInput) {
	if t.translationDirty > 0 {
		t.saveTranslations(a)
	}
	t.TranslationRunning = false
	t.translationStop = nil
	t.translationDone = nil
	msg := ""
	if t.TranslationDone >= t.TranslationTotal && t.TranslationTotal > 0 {
		msg = "翻译完成"
		a.recordDiagnostic(models.DiagnosticEvent{
			Operation: "translation",
			Stage:     "complete",
			Result:    "ok",
			Completed: t.TranslationDone,
			Total:     t.TranslationTotal,
		})
		a.Toast("翻译完成")
	}
	a.tasks.Complete(taskrun.KindTranslation, uint64(input.run), msg)
	t.bumpRev(a)
}

// invalidateTranslationRun ends the active run without waiting for its worker,
// so a UI event handler can call it from inside the worker's delivery path.
func (t *sessionTranslator) invalidateTranslationRun() {
	t.translationRun++
	cancel := t.translationStop
	t.translationStop = nil
	t.translationDone = nil
	t.TranslationRunning = false
	if cancel != nil {
		cancel()
	}
}

// cancelTranslation stops a running batch without announcing it, for the paths that
// leave the page: switching books, or closing the app. It waits for the worker
// to exit so no translation goroutine can outlive the session.
func (t *sessionTranslator) cancelTranslation(a *App) {
	if t == nil || !t.TranslationRunning {
		return
	}
	if t.translationDirty > 0 {
		t.saveTranslations(a)
	}
	done := t.translationDone
	t.invalidateTranslationRun()
	if done != nil {
		<-done
	}
	a.tasks.Cancel(taskrun.KindTranslation, 0)
	t.bumpRev(a)
}

// StopTranslation stops a running batch and keeps completed segments.
func (t *sessionTranslator) StopTranslation(a *App) {
	if !t.TranslationRunning {
		return
	}
	t.cancelTranslation(a)
	a.Toast("已停止翻译")
}

// AddGlossaryEntry validates and appends a translation glossary entry to the
// open project payload, scheduling a save and refreshing the translation view.
// It returns a validation error message when the entry cannot be added.
func (t *sessionTranslator) AddGlossaryEntry(a *App, rawSource, rawTarget string) string {
	s := t.session
	if s == nil {
		return "当前未打开书项目"
	}
	source, errMsg := models.ValidateGlossaryTerm(rawSource, "请填写原文", "原文最多 64 个字符")
	if errMsg != "" {
		return errMsg
	}
	target, errMsg := models.ValidateGlossaryTerm(rawTarget, "请填写译名", "译名最多 64 个字符")
	if errMsg != "" {
		return errMsg
	}
	if slices.ContainsFunc(s.Payload.TranslationGlossary, func(e models.TranslationGlossaryEntry) bool {
		return strings.TrimSpace(e.Source) == source
	}) {
		return "该原文已存在"
	}
	s.Payload.TranslationGlossary = append(s.Payload.TranslationGlossary, models.NewTranslationGlossaryEntry(source, target))
	s.scheduleSave(a)
	t.bumpRev(a)
	return ""
}

// ToggleGlossaryEntry flips the enabled flag on a glossary entry by ID.
func (t *sessionTranslator) ToggleGlossaryEntry(a *App, id string, enabled bool) {
	s := t.session
	if s == nil || id == "" {
		return
	}
	idx := slices.IndexFunc(s.Payload.TranslationGlossary, func(e models.TranslationGlossaryEntry) bool {
		return e.ID == id
	})
	if idx < 0 {
		return
	}
	s.Payload.TranslationGlossary[idx].Enabled = new(enabled)
	s.scheduleSave(a)
	t.bumpRev(a)
}

// RemoveGlossaryEntry deletes a glossary entry by ID.
func (t *sessionTranslator) RemoveGlossaryEntry(a *App, id string) {
	s := t.session
	if s == nil || id == "" {
		return
	}
	idx := slices.IndexFunc(s.Payload.TranslationGlossary, func(e models.TranslationGlossaryEntry) bool {
		return e.ID == id
	})
	if idx < 0 {
		return
	}
	s.Payload.TranslationGlossary = slices.Delete(s.Payload.TranslationGlossary, idx, idx+1)
	s.scheduleSave(a)
	t.bumpRev(a)
}

func (t *sessionTranslator) cachedBubbleTranslation(projectID, targetKey, sourceHash string) (string, bool) {
	idx := slices.IndexFunc(t.Translations, func(seg models.TranslationSegment) bool {
		return seg.Project == projectID &&
			seg.Target == targetKey &&
			seg.SourceHash == sourceHash &&
			strings.TrimSpace(seg.Payload) != ""
	})
	if idx < 0 {
		return "", false
	}
	return t.Translations[idx].Payload, true
}

func (t *sessionTranslator) saveBubbleTranslation(host sessionTranslationSaveHost, ownerID, projectID, targetKey, sourceHash, text string) {
	if idx := slices.IndexFunc(t.Translations, func(seg models.TranslationSegment) bool {
		return seg.Project == projectID && seg.Target == targetKey
	}); idx >= 0 {
		t.Translations[idx].SourceHash = sourceHash
		t.Translations[idx].ChunkHash = models.ContentHash(text)
		t.Translations[idx].Payload = text
		t.Translations[idx].UpdatedAt = models.Now()
	} else {
		t.Translations = append(t.Translations, models.TranslationSegment{
			ID:         models.NewID(),
			Owner:      ownerID,
			Project:    projectID,
			Target:     targetKey,
			SourceHash: sourceHash,
			ChunkHash:  models.ContentHash(text),
			Payload:    text,
			UpdatedAt:  models.Now(),
		})
	}
	t.saveTranslationsNow(host)
}

func translateBubbleText(ctx context.Context, rt *runtime.ProviderRuntime, settings models.AppSettings,
	provider models.ProviderSetting, apiKey, source string, glossary []models.TranslationGlossaryEntry,
) (string, error) {
	targets := plannedTranslationTargets(source)
	translated := make([]string, len(targets))
	var firstErr error
	rt.RunTranslationBatch(ctx, settings, provider, apiKey, targets, glossary, func(item models.PlannedTranslation, out string) bool {
		translated[item.Index] = strings.TrimSpace(out)
		return true
	}, func(_ models.PlannedTranslation, err error) {
		if firstErr == nil {
			firstErr = err
		}
	})
	if firstErr != nil {
		return "", firstErr
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	parts := slices.DeleteFunc(translated, func(part string) bool { return part == "" })
	return strings.Join(parts, "\n\n"), nil
}

func (t *sessionTranslator) startBubbleTranslate(
	a *App,
	c *writerController,
	st *revisionState,
	s *Session,
	message *models.ChatMessage,
	force bool,
) {
	source := strings.TrimSpace(message.Content())
	if source == "" {
		return
	}
	targetKey, srcHash := "bubble:"+message.ID, models.ContentHash(source)
	st.bubbleRetranslate = func() {
		t.startBubbleTranslate(a, c, st, s, message, true)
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
	runner := a.ai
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
