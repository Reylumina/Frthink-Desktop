package app

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/core/store"
)

const translationSaveBatch = 4

type pendingTranslationSave struct {
	seq       uint64
	projectID string
	segments  []models.TranslationSegment
	dirty     int
}

// RebuildTranslationPlan re-segments the current source and rebuilds the
// hash cache. It is called on open and when the user presses 分段.
func (s *Session) RebuildTranslationPlan() {
	source := s.SourceEditor.String()
	s.TranslationPlan = models.TranslationPlan(source)
	s.TranslationCache = models.TranslationCache(s.Translations, s.Project.ID)
	s.translationIndex = make(map[string]int, len(s.Translations))
	for i := range s.Translations {
		segment := &s.Translations[i]
		if segment.Project != s.Project.ID || segment.Target != models.DefaultTranslationTarget || segment.SourceHash == "" {
			continue
		}
		if _, exists := s.translationIndex[segment.SourceHash]; !exists {
			s.translationIndex[segment.SourceHash] = i
		}
	}
	s.translationPlanCount = make(map[string]int, len(s.TranslationPlan))
	s.translationCacheVersion++
	s.translatedCache = nil
	s.translatedCacheValid = false
	s.TranslationVersion = s.SourceEditor.Version()
	s.TranslationError = ""
	s.TranslationDone = 0
	for _, item := range s.TranslationPlan {
		s.translationPlanCount[item.Hash]++
		if s.TranslationCache[item.Hash] != "" {
			s.TranslationDone++
		}
	}
	s.TranslationTotal = len(s.TranslationPlan)
	if s.TranslationTotal == 0 {
		s.TranslationError = ""
	}
}

func (s *Session) translationText(hash string) (string, bool) {
	text, ok := s.TranslationCache[hash]
	return text, ok && strings.TrimSpace(text) != ""
}

func (s *Session) pendingTranslationIndexes() []int {
	pending := make([]int, 0, len(s.TranslationPlan))
	for _, item := range s.TranslationPlan {
		if _, ok := s.translationText(item.Hash); !ok {
			pending = append(pending, item.Index)
		}
	}
	return pending
}

func (s *Session) allTranslationIndexes() []int {
	indexes := make([]int, len(s.TranslationPlan))
	for i := range s.TranslationPlan {
		indexes[i] = i
	}
	return indexes
}

func (s *Session) applyTranslation(item models.PlannedTranslation, text, owner string) {
	target := models.DefaultTranslationTarget
	found := -1
	if index, ok := s.translationIndex[item.Hash]; ok && index >= 0 && index < len(s.Translations) {
		segment := &s.Translations[index]
		if segment.Owner == owner && segment.Project == s.Project.ID &&
			segment.Target == target && segment.SourceHash == item.Hash {
			found = index
		}
	}
	if found < 0 {
		for i := range s.Translations {
			segment := &s.Translations[i]
			if segment.Owner == owner && segment.Project == s.Project.ID &&
				segment.Target == target && segment.SourceHash == item.Hash {
				found = i
				break
			}
		}
	}
	if s.translationIndex == nil {
		s.translationIndex = make(map[string]int, len(s.Translations)+1)
	}
	if found >= 0 {
		segment := &s.Translations[found]
		segment.Segment = item.Index
		segment.Payload = text
		segment.UpdatedAt = models.Now()
		s.translationIndex[item.Hash] = found
	} else {
		segment := models.NewTranslationSegment(owner, s.Project.ID, item.Hash, item.Index, text)
		s.Translations = append(s.Translations, segment)
		if _, exists := s.translationIndex[item.Hash]; !exists {
			s.translationIndex[item.Hash] = len(s.Translations) - 1
		}
	}
	if s.TranslationCache == nil {
		s.TranslationCache = map[string]string{}
	}
	wasDone := s.TranslationCache[item.Hash] != ""
	s.TranslationCache[item.Hash] = text
	nowDone := text != ""
	if wasDone != nowDone {
		count := s.translationPlanCount[item.Hash]
		if count == 0 && s.translationPlanCount == nil {
			for _, planned := range s.TranslationPlan {
				if planned.Hash == item.Hash {
					count++
				}
			}
		}
		if nowDone {
			s.TranslationDone += count
		} else {
			s.TranslationDone = max(s.TranslationDone-count, 0)
		}
	}
	s.translationCacheVersion++
	s.translatedCache = nil
	s.translatedCacheValid = false
}

func (s *Session) saveTranslations(a *App) {
	if a.window == nil {
		s.saveTranslationsNow(a)
		return
	}
	s.queueTranslationSave(a)
}

// saveTranslationsNow writes the translation file on the calling thread. It is
// the headless fallback and the final flush path for closing a book.
func (s *Session) saveTranslationsNow(a *App) {
	if s.TranslationFailed {
		a.Toast("译文读取失败，已停止写回，请先修复 translations.json")
		return
	}
	if a.store == nil {
		return
	}
	s.translationSaveSeq.Add(1)
	s.translationSaveMu.Lock()
	s.translationSavePending = nil
	s.translationSaveMu.Unlock()
	s.writeMu.Lock()
	err := a.store.SaveTranslations(s.Project.ID, s.Translations)
	s.writeMu.Unlock()
	if err != nil {
		a.Error("保存译文失败：" + err.Error())
		return
	}
	s.translationDirty = 0
}

// queueTranslationSave coalesces translation writes onto one background goroutine
// that serializes through writeMu with the rest of the project saves.
func (s *Session) queueTranslationSave(a *App) {
	if s.TranslationFailed {
		a.Toast("译文读取失败，已停止写回，请先修复 translations.json")
		return
	}
	st := a.store
	if st == nil {
		return
	}
	seq := s.translationSaveSeq.Add(1)
	snapshot := pendingTranslationSave{
		seq:       seq,
		projectID: s.Project.ID,
		segments:  slices.Clone(s.Translations),
		dirty:     s.translationDirty,
	}
	s.translationDirty = 0
	s.translationSaveMu.Lock()
	if s.translationSavePending != nil {
		snapshot.dirty += s.translationSavePending.dirty
	}
	s.translationSavePending = &snapshot
	start := !s.translationSaveWriting
	if start {
		s.translationSaveWriting = true
	}
	s.translationSaveMu.Unlock()
	if start {
		go s.drainTranslationSaves(a, st)
	}
}

func (s *Session) drainTranslationSaves(a *App, st *store.Store) {
	for {
		s.translationSaveMu.Lock()
		pending := s.translationSavePending
		s.translationSavePending = nil
		if pending == nil {
			s.translationSaveWriting = false
			s.translationSaveMu.Unlock()
			return
		}
		s.translationSaveMu.Unlock()
		s.writeMu.Lock()
		var err error
		if pending.seq == s.translationSaveSeq.Load() {
			err = st.SaveTranslations(pending.projectID, pending.segments)
		}
		s.writeMu.Unlock()
		if err == nil {
			continue
		}
		seq, dirty := pending.seq, pending.dirty
		a.runOnUI(func() {
			if a.session == s && s.translationSaveSeq.Load() == seq {
				s.translationDirty += dirty
			} else if a.session == s {
				s.translationSaveMu.Lock()
				if s.translationSavePending != nil {
					s.translationSavePending.dirty += dirty
				}
				s.translationSaveMu.Unlock()
			}
			a.Error("保存译文失败：" + err.Error())
		})
	}
}

// flushTranslations writes any queued translation updates synchronously. It is
// called before a save or close so no background write can outlive the session.
func (s *Session) flushTranslations(a *App) {
	if s == nil || a == nil || a.store == nil {
		return
	}
	s.translationSaveMu.Lock()
	needWrite := s.translationDirty > 0 || s.translationSavePending != nil || s.translationSaveWriting
	s.translationSavePending = nil
	s.translationSaveMu.Unlock()
	if !needWrite {
		return
	}
	s.translationSaveSeq.Add(1)
	if s.TranslationFailed {
		s.translationDirty = 0
		return
	}
	s.writeMu.Lock()
	err := a.store.SaveTranslations(s.Project.ID, s.Translations)
	s.writeMu.Unlock()
	if err != nil {
		a.Error("保存译文失败：" + err.Error())
		return
	}
	s.translationDirty = 0
}

// StartTranslation runs one batch. indexes refer to the current plan;
// force re-translates cached segments. It returns immediately and reports
// progress through App.Update.
func (s *Session) StartTranslation(a *App, indexes []int, force bool) {
	if !s.translationGuards(a) {
		return
	}
	client, requestBase, ok := s.translationClient(a)
	if !ok {
		return
	}
	targets, reason := s.translationTargets(indexes, force)
	if len(targets) == 0 {
		a.Toast(reason)
		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	s.translationRun++
	run := s.translationRun
	s.translationStop = cancel
	s.TranslationRunning = true
	s.TranslationError = ""
	sourceVersion := s.SourceEditor.Version()
	owner := a.settings.OwnerID
	a.Invalidate()

	go func() {
		defer cancel()
		if s.runTranslationBatch(ctx, a, run, targets, client, requestBase, owner, sourceVersion) {
			s.finishTranslationRun(a, run)
		}
	}()
}

// translationGuards reports whether a batch may start, telling the author what
// stands in the way. A failed read stops translation outright: writing back into
// a source that could not be parsed would damage the manuscript.
func (s *Session) translationGuards(a *App) bool {
	if s.TranslationRunning {
		return false
	}
	if s.TranslationVersion != s.SourceEditor.Version() {
		a.Toast("原文已修改，请先重新分段")
		return false
	}
	if s.SourceLoadFailed || s.TranslationFailed {
		a.Toast("原文或译文读取失败，已停止翻译以保护原文件")
		return false
	}
	return true
}

// translationClient builds the client for the active provider, and refuses when
// no provider or no key is configured.
func (s *Session) translationClient(a *App) (llm.Client, llm.Request, bool) {
	provider, key, ok := a.readyProvider(a.translationProvider())
	if !ok {
		return nil, llm.Request{}, false
	}
	client := a.newProviderClient(provider, key)
	request := llm.NewRequest(provider.ResolvedModel(), nil)
	request.Stream = false
	request.Temperature = provider.Temperature
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens <= 0 {
		request.MaxTokens = 4096
	}
	request.FailOnLength = true
	return client, request, true
}

// translationTargets resolves the requested indexes against the plan and, unless
// the batch is forced, drops the segments that already have a translation. The
// reason it returns explains an empty result at the point it becomes empty, since
// "nothing selected" and "everything cached" call for different advice.
func (s *Session) translationTargets(indexes []int, force bool) ([]models.PlannedTranslation, string) {
	plan := append([]models.PlannedTranslation(nil), s.TranslationPlan...)
	targets := make([]models.PlannedTranslation, 0, len(indexes))
	for _, index := range indexes {
		if index >= 0 && index < len(plan) {
			targets = append(targets, plan[index])
		}
	}
	if len(targets) == 0 {
		return nil, "没有需要翻译的段落"
	}
	if force {
		return targets, ""
	}
	pending := targets[:0]
	for _, item := range targets {
		if strings.TrimSpace(s.TranslationCache[item.Hash]) == "" {
			pending = append(pending, item)
		}
	}
	if len(pending) == 0 {
		return nil, "没有新的段落需要翻译"
	}
	return pending, ""
}

// runTranslationBatch translates one segment at a time on a goroutine and applies
// each result on the UI thread. It reports whether the run reached its end, which
// includes a cancel, because the caller still has to clear the running state for
// those; a failure or a displaced session has already been reported.
func (s *Session) runTranslationBatch(ctx context.Context, a *App, run int, targets []models.PlannedTranslation, client llm.Client, requestBase llm.Request, owner string, sourceVersion uint64) bool {
	for _, item := range targets {
		if ctx.Err() != nil {
			return true
		}
		request := requestBase
		request.Messages = prompts.TranslationMessages(item.Text)
		text, err := client.Complete(ctx, request)
		if err != nil {
			if llm.IsCancelled(err) {
				return true
			}
			a.runOnUI(func() {
				if run != s.translationRun || a.session != s {
					return
				}
				if s.translationDirty > 0 {
					s.saveTranslations(a)
				}
				s.TranslationError = "第 " + strconv.Itoa(item.Index+1) + " 段翻译失败：" + err.Error()
				s.TranslationRunning = false
				s.translationStop = nil
				a.Invalidate()
			})
			return false
		}
		if !s.applyTranslatedItem(a, run, item, strings.TrimSpace(text), owner, sourceVersion) {
			return false
		}
	}
	return true
}

// applyTranslatedItem stores one finished segment. It reports false when the run
// must stop: either the source changed under the batch, or this session replaced
// the one being translated.
func (s *Session) applyTranslatedItem(a *App, run int, item models.PlannedTranslation, text, owner string, sourceVersion uint64) bool {
	stopped := true
	a.runOnUI(func() {
		if run != s.translationRun || a.session != s {
			return
		}
		if s.SourceEditor.Version() != sourceVersion {
			if s.translationDirty > 0 {
				s.saveTranslations(a)
			}
			s.TranslationError = "原文已修改，请重新分段后再翻译。"
			s.TranslationRunning = false
			s.translationStop = nil
			a.Invalidate()
			return
		}
		if text == "" {
			s.TranslationError = "第 " + strconv.Itoa(item.Index+1) + " 段返回了空译文。"
			stopped = false
			a.Invalidate()
			return
		}
		stopped = false
		s.applyTranslation(item, text, owner)
		s.translationDirty++
		if s.translationDirty >= translationSaveBatch {
			s.saveTranslations(a)
		}
		a.Invalidate()
	})
	return !stopped
}

// finishTranslationRun clears the running state for whichever path ended the
// batch, and only announces completion when every segment landed.
func (s *Session) finishTranslationRun(a *App, run int) {
	a.runOnUI(func() {
		if run != s.translationRun || a.session != s {
			return
		}
		if s.translationDirty > 0 {
			s.saveTranslations(a)
		}
		s.TranslationRunning = false
		s.translationStop = nil
		if s.TranslationDone >= s.TranslationTotal && s.TranslationTotal > 0 {
			a.recordDiagnostic(models.DiagnosticEvent{
				Operation: "translation",
				Stage:     "complete",
				Result:    "ok",
				Completed: s.TranslationDone,
				Total:     s.TranslationTotal,
			})
			a.Toast("翻译完成")
		}
		a.Invalidate()
	})
}

// cancelTranslation stops a running batch without announcing it, for the paths that
// leave the page: switching books, or closing the app.
func (s *Session) cancelTranslation(a *App) {
	if !s.TranslationRunning {
		return
	}
	if s.translationDirty > 0 {
		s.saveTranslations(a)
	}
	s.translationRun++
	if s.translationStop != nil {
		s.translationStop()
		s.translationStop = nil
	}
	s.TranslationRunning = false
	a.Invalidate()
}

// StopTranslation stops a running batch and keeps completed segments.
func (s *Session) StopTranslation(a *App) {
	if !s.TranslationRunning {
		return
	}
	s.cancelTranslation(a)
	a.Toast("已停止翻译")
}

func (a *App) translationProvider() *models.ProviderSetting {
	return translationProviderFor(a.settings)
}

func translationProviderFor(settings models.AppSettings) *models.ProviderSetting {
	if settings.TranslationProviderID != "" {
		for i := range settings.Providers {
			if settings.Providers[i].ID == settings.TranslationProviderID {
				return &settings.Providers[i]
			}
		}
	}
	return settings.ActiveProvider()
}
