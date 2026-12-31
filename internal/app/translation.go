package app

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/translationview"
	"frthink/internal/core/models"
	"frthink/internal/engine/runtime"
	"frthink/internal/kit"
	"frthink/internal/textutil"
)

// translationPage wires the open session into the translation workbench.
func (a *App) translationPage(id string) {
	c := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(kit.CenterFillStyle).Children(func() {
			ui.Text("正在打开书项目…").Style(
				style.TextColor(kit.DeskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	s.Sync(a)
	t := s.translator
	seedTranslationSourceFromBody(a, s)
	provider := a.translationProvider()
	providerLabel := "尚未选择 AI 服务商"
	if provider != nil {
		providerLabel = provider.DisplayTitle() + "（" + provider.ResolvedModel() + "）"
	}
	width := a.pageWidth()
	glossaryOpen := ui.NewSignal(false)
	glossarySource := ui.NewSignal("")
	glossaryTarget := ui.NewSignal("")
	glossaryErr := ui.NewSignal("")
	activeTab := ui.NewSignal(translationview.TabSegment)
	ui.Dynamic(func() {
		t.revSignal().Get()
		a.pcCoreCtrl.rev.Get()
		a.pcCoreCtrl.ensureRemoteLoaded()
		remoteCfg := a.pcCoreCtrl.remoteConfig()
		errText := glossaryErr.Get()
		stale := t.TranslationVersion != t.Source.Version() && t.Source.NonEmpty()
		manualMode := isManualTranslationMode(t)
		manualCache := manualTranslationCache(t)
		displayCache := t.TranslationCache
		activeDone := t.TranslationDone
		if manualMode {
			displayCache = manualCache
			activeDone = countPlanHits(t.TranslationPlan, manualCache)
		}
		bubbleItems := bubbleTranslationItems(t)
		translationview.Render(translationview.Props{
			ProviderLabel:      providerLabel,
			PageWidth:          width,
			Narrow:             isNarrow() || width < 860,
			Source:             t.Source.Document(),
			SourceScroll:       t.SourceScroll,
			SourceTheme:        a.bodyEditorTheme(c.Theme()),
			OnSourceEdited:     func() { s.Sync(a) },
			Plan:               t.TranslationPlan,
			TranslationCache:   displayCache,
			Running:            t.TranslationRunning,
			Done:               activeDone,
			Total:              t.TranslationTotal,
			Stale:              stale,
			SourceLoadFailed:   t.SourceLoadFailed,
			TranslationFailed:  t.TranslationFailed,
			TranslationError:   t.TranslationError,
			ReaderFont:         a.readerFontFamily(),
			ReaderFontSize:     float32(a.settings.EffectiveReaderFontSize()),
			ReaderLineHeight:   float32(a.settings.EffectiveReaderLineHeight()),
			MenuKey:            a.overflowMenuKey,
			Glossary:           s.Payload.TranslationGlossary,
			GlossaryOpen:       glossaryOpen,
			GlossarySource:     glossarySource,
			GlossaryTarget:     glossaryTarget,
			GlossaryError:      errText,
			ActiveTab:          activeTab,
			SourceCharCount:    utf8.RuneCountInString(t.Source.String()),
			ManualMode:         manualMode,
			AICount:            countPlanHits(t.TranslationPlan, t.TranslationCache),
			ManualCount:        countPlanHits(t.TranslationPlan, manualCache),
			BubbleCount:        len(bubbleItems),
			BubbleTranslations: bubbleItems,
			OnDeleteBubbleTranslation: func(id string) {
				deleteBubbleTranslation(a, s, id)
			},
			OnSetManualMode: func(manual bool) { setTranslationMode(a, s, manual) },
			OnExportText:    func() { exportTranslatedText(a, s) },
			OnImportTranslation: func() {
				importTranslatedText(a, s)
			},
			RemoteConfigured: remoteCfg.BaseURL != "",
			RemoteTasks:      manageTaskItems(a.pcCoreCtrl.remoteTasks),
			RemoteTaskStatus: a.pcCoreCtrl.remoteStatus,
			RemoteTaskError:  a.pcCoreCtrl.remoteErr,
			RemoteTaskBusy:   a.pcCoreCtrl.remoteBusy,
			OnSubmitRemoteTask: func() {
				submitRemoteTranslationTask(a, s)
			},
			OnRefreshRemoteTasks: a.pcCoreCtrl.refreshRemoteTasks,
			OnPauseRemoteTask:    func(taskID string) { a.pcCoreCtrl.controlRemoteTask(taskID, true) },
			OnResumeRemoteTask:   func(taskID string) { a.pcCoreCtrl.controlRemoteTask(taskID, false) },
			OnDeleteRemoteTask:   func(taskID string) { deleteLocalRemoteTask(a, taskID) },
			OnOpenPCCoreSettings: func() { a.switchPage(settingsRoute(settingsTabProviders)) },
			OnAddGlossary: func(source, target string) bool {
				msg := t.AddGlossaryEntry(a, source, target)
				glossaryErr.Set(msg)
				return msg == ""
			},
			OnToggleGlossary: func(entryID string, enabled bool) {
				t.ToggleGlossaryEntry(a, entryID, enabled)
			},
			OnRemoveGlossary: func(entryID string) {
				t.RemoveGlossaryEntry(a, entryID)
			},
			OnRead: func() {
				a.switchPage(routeRead(s.Project.ID))
			},
			OnBack: func() {
				a.goBack(routeWrite(s.Project.ID))
			},
			OnImport: func() {
				a.importTranslationSource(s)
			},
			OnSyncFromBody: func() {
				syncTranslationFromBody(a, s)
			},
			OnTranslateAll: func() {
				t.StartTranslation(a, t.pendingTranslationIndexes(), false)
			},
			OnSegment: func() {
				t.RebuildTranslationPlan()
				t.bumpRev(a)
			},
			OnStop: func() {
				t.StopTranslation(a)
			},
			OnRetranslateAll: func() {
				t.StartTranslation(a, t.allTranslationIndexes(), true)
			},
			OnRetranslateSegment: func(index int) {
				t.StartTranslation(a, []int{index}, true)
			},
			OnEditSegment: func(index int, newText string) {
				saveEditedTranslationSegment(a, s, index, newText)
			},
			OnCopyTranslation: func(text string) {
				a.copyMessageText(text)
			},
		})
	})
}

func (a *App) importTranslationSource(s *Session) {
	a.fileDialog.showOpenFile("导入翻译原文", []string{"txt", "md", "markdown"}, func(path string) {
		a.applyTranslationSource(s, path)
	})
}

func (a *App) applyTranslationSource(s *Session, path string) {
	go func() {
		text, err := readTranslationSource(path)
		a.runOnUI(func() {
			if a.session != s {
				return
			}
			if err != nil {
				a.Error(err.Error())
				return
			}
			t := s.translator
			t.SourceLoadFailed = false
			t.Source.Set(text)
			t.RebuildTranslationPlan()
			s.SaveNow(a)
			if t.Source.Modified() {
				t.SourceLoadFailed = true
				a.Error("原文保存失败，已停止写回；修复 source.txt 后重新打开。")
				return
			}
			t.bumpRev(a)
			a.Toast(fmt.Sprintf("已导入原文，共 %d 段", len(t.TranslationPlan)))
		})
	}()
}

func readTranslationSource(path string) (string, error) {
	data, err := readFileWithin(path, maxTranslationBytes, "原文文件")
	if err != nil {
		return "", err
	}
	text, err := models.DecodeTextFile(data)
	if err != nil {
		return "", fmt.Errorf("读取文件失败：%w", err)
	}
	return text, nil
}

func manageTaskItems(tasks []runtime.TranslationTask) []translationview.ManageTaskItem {
	out := make([]translationview.ManageTaskItem, len(tasks))
	for i, tk := range tasks {
		out[i] = translationview.ManageTaskItem{
			ID:        remoteTaskKey(tk),
			Model:     tk.Model,
			Status:    tk.Status,
			Completed: tk.Completed,
			Total:     tk.Total,
			Error:     tk.Error,
		}
	}
	return out
}

func remoteTaskKey(tk runtime.TranslationTask) string {
	return cmp.Or(strings.TrimSpace(tk.ID), strings.TrimSpace(tk.ClientID))
}

func upsertRemoteTask(c *pcCoreController, task runtime.TranslationTask) {
	key := remoteTaskKey(task)
	for i := range c.remoteTasks {
		if remoteTaskKey(c.remoteTasks[i]) == key {
			c.remoteTasks[i] = task
			return
		}
	}
	c.remoteTasks = append(c.remoteTasks, task)
}

func stopRemoteTaskPoll(c *pcCoreController, taskID string) {
	if c == nil || c.remotePollCancels == nil {
		return
	}
	if cancel, ok := c.remotePollCancels[taskID]; ok {
		cancel()
		delete(c.remotePollCancels, taskID)
	}
}

func deleteLocalRemoteTask(a *App, taskID string) {
	if a == nil {
		return
	}
	stopRemoteTaskPoll(a.pcCoreCtrl, taskID)
	a.pcCoreCtrl.remoteTasks = slices.DeleteFunc(a.pcCoreCtrl.remoteTasks, func(tk runtime.TranslationTask) bool {
		return remoteTaskKey(tk) == taskID
	})
	a.pcCoreCtrl.bumpRev()
}

const remoteTaskPollInterval = runtime.RemoteTranslationPollInterval

func isTerminalRemoteTaskStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "paused", "failed":
		return true
	default:
		return false
	}
}

func startRemoteTaskPoll(a *App, s *Session, task runtime.TranslationTask) {
	if a == nil {
		return
	}
	taskID := remoteTaskKey(task)
	if taskID == "" || isTerminalRemoteTaskStatus(task.Status) {
		return
	}
	stopRemoteTaskPoll(a.pcCoreCtrl, taskID)
	if a.pcCoreCtrl.remotePollCancels == nil {
		a.pcCoreCtrl.remotePollCancels = map[string]context.CancelFunc{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.pcCoreCtrl.remotePollCancels[taskID] = cancel
	cfg := a.pcCoreCtrl.remoteConfig()
	cursor := 0
	owner := a.settings.OwnerID
	go func() {
		defer a.runOnUI(func() {
			if ctx.Err() == nil {
				delete(a.pcCoreCtrl.remotePollCancels, taskID)
			}
		})
		ticker := time.NewTicker(remoteTaskPollInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
			if a.closed.Load() {
				return
			}
			reqCtx, reqCancel := context.WithTimeout(ctx, 15*time.Second)
			updated, err := a.ai.GetRemoteTranslationTask(reqCtx, cfg, taskID, cursor, 16)
			reqCancel()
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue
			}
			nextCursor := cursor
			for _, seg := range updated.Segments {
				if seg.Index+1 > nextCursor {
					nextCursor = seg.Index + 1
				}
			}
			done := isTerminalRemoteTaskStatus(updated.Status)
			a.runOnUI(func() {
				if ctx.Err() != nil {
					return
				}
				upsertRemoteTask(a.pcCoreCtrl, updated)
				if s != nil && a.session == s && len(updated.Segments) > 0 {
					merged := false
					for _, seg := range updated.Segments {
						if seg.Index >= 0 && seg.Index < len(s.translator.TranslationPlan) && strings.TrimSpace(seg.Text) != "" {
							s.translator.applyTranslation(s.translator.TranslationPlan[seg.Index], seg.Text, owner)
							merged = true
						}
					}
					if merged {
						s.translator.saveTranslationsNow(a)
						s.translator.bumpRev(a)
					}
				}
				a.pcCoreCtrl.bumpRev()
			})
			cursor = nextCursor
			if done && (nextCursor >= updated.Completed || len(updated.Segments) == 0) {
				return
			}
		}
	}()
}

func exportTranslatedText(a *App, s *Session) {
	t := s.translator
	parts := make([]string, 0, len(t.TranslationPlan))
	for _, item := range t.TranslationPlan {
		if text, ok := activeTranslationText(t, item.Hash); ok {
			parts = append(parts, strings.TrimSpace(text))
		}
	}
	if len(parts) == 0 {
		a.Toast("暂无可导出的译文")
		return
	}
	joined := strings.Join(parts, "\n\n") + "\n"
	name := exportName(s.Project.Title, "译文", "txt")
	a.fileDialog.openFileSaveDialog("导出纯文本译文", name, func(path string) {
		if err := a.ws.WriteBytesAtomic(path, []byte(joined)); err != nil {
			a.Error("导出译文失败：" + err.Error())
			return
		}
		a.Toast("已导出纯文本译文")
	})
}

func importTranslatedText(a *App, s *Session) {
	a.fileDialog.showOpenFile("手动导入译文", []string{"txt", "md", "markdown"}, func(path string) {
		go func() {
			text, err := readTranslationSource(path)
			a.runOnUI(func() {
				if a.session != s {
					return
				}
				if err != nil {
					a.Error(err.Error())
					return
				}
				t := s.translator
				if len(t.TranslationPlan) == 0 {
					t.RebuildTranslationPlan()
				}
				if len(t.TranslationPlan) == 0 {
					a.Toast("请先导入或粘贴原文并分段")
					return
				}
				chunks := splitImportedTranslation(text)
				count := min(len(chunks), len(t.TranslationPlan))
				for i := range count {
					applyManualTranslation(t, t.TranslationPlan[i], chunks[i], a.settings.OwnerID)
				}
				setManualTranslationMode(a, s, true)
				t.translationCacheVersion++
				t.clearReaderTranslatedCache()
				t.saveTranslationsNow(a)
				t.bumpRev(a)
				a.Toast(fmt.Sprintf("已手动导入 %d 段译文（已保留 AI 译文）", count))
			})
		}()
	})
}

func seedTranslationSourceFromBody(a *App, s *Session) {
	if s == nil || s.translator == nil {
		return
	}
	t := s.translator
	if t.SourceLoadFailed || strings.TrimSpace(t.Source.String()) != "" {
		return
	}
	body := s.Body.String()
	if strings.TrimSpace(body) == "" {
		return
	}
	t.Source.Set(body)
	t.RebuildTranslationPlan()
	s.SaveNow(a)
	if t.Source.Modified() {
		t.SourceLoadFailed = true
		return
	}
	t.bumpRev(a)
}

func syncTranslationFromBody(a *App, s *Session) {
	if s == nil || s.translator == nil {
		return
	}
	body := s.Body.String()
	if strings.TrimSpace(body) == "" {
		a.Toast("当前正文为空，未覆盖原文")
		return
	}
	t := s.translator
	t.SourceLoadFailed = false
	t.Source.Set(body)
	t.RebuildTranslationPlan()
	s.SaveNow(a)
	if t.Source.Modified() {
		t.SourceLoadFailed = true
		a.Error("原文保存失败，已停止写回；修复 source.txt 后重新打开。")
		return
	}
	t.bumpRev(a)
	a.Toast(fmt.Sprintf("已从正文同步原文，共 %d 段", len(t.TranslationPlan)))
}

func isManualTranslationMode(t *sessionTranslator) bool {
	if t == nil || t.session == nil {
		return false
	}
	return t.session.Payload.TranslationManualMode
}

func setManualTranslationMode(a *App, s *Session, manual bool) {
	if s == nil || s.translator == nil {
		return
	}
	if s.Payload.TranslationManualMode == manual {
		return
	}
	s.Payload.TranslationManualMode = manual
	s.scheduleSave(a)
}

func setTranslationMode(a *App, s *Session, manual bool) {
	if s == nil || s.translator == nil {
		return
	}
	t := s.translator
	setManualTranslationMode(a, s, manual)
	t.translationCacheVersion++
	t.clearReaderTranslatedCache()
	t.bumpRev(a)
}

func applyManualTranslation(t *sessionTranslator, item models.PlannedTranslation, text, owner string) {
	projectID := t.session.Project.ID
	idx := slices.IndexFunc(t.Translations, func(seg models.TranslationSegment) bool {
		return seg.Owner == owner && seg.Project == projectID &&
			seg.Target == models.ManualTranslationTarget && seg.SourceHash == item.Hash
	})
	if idx >= 0 {
		t.Translations[idx].Segment = item.Index
		t.Translations[idx].ChunkHash = models.ContentHash(text)
		t.Translations[idx].Payload = text
		t.Translations[idx].UpdatedAt = models.Now()
		return
	}
	t.Translations = append(t.Translations, models.TranslationSegment{
		ID:         models.NewID(),
		Owner:      owner,
		Project:    projectID,
		Target:     models.ManualTranslationTarget,
		SourceHash: item.Hash,
		ChunkHash:  models.ContentHash(text),
		Segment:    item.Index,
		Payload:    text,
		UpdatedAt:  models.Now(),
	})
}

func manualTranslationCache(t *sessionTranslator) map[string]string {
	if t == nil || t.session == nil {
		return nil
	}
	return models.TranslationCacheForTarget(t.Translations, t.session.Project.ID, models.ManualTranslationTarget)
}

func activeTranslationText(t *sessionTranslator, hash string) (string, bool) {
	if isManualTranslationMode(t) {
		cache := manualTranslationCache(t)
		text, ok := cache[hash]
		return text, ok && strings.TrimSpace(text) != ""
	}
	return t.translationText(hash)
}

func countPlanHits(plan []models.PlannedTranslation, cache map[string]string) int {
	if len(plan) == 0 || len(cache) == 0 {
		return 0
	}
	count := 0
	for _, item := range plan {
		if strings.TrimSpace(cache[item.Hash]) != "" {
			count++
		}
	}
	return count
}

func bubbleTranslationItems(t *sessionTranslator) []translationview.BubbleTranslationItem {
	if t == nil || t.session == nil {
		return nil
	}
	projectID := t.session.Project.ID
	items := make([]translationview.BubbleTranslationItem, 0)
	for _, seg := range t.Translations {
		if seg.Project != projectID || !strings.HasPrefix(seg.Target, "bubble:") || strings.TrimSpace(seg.Payload) == "" {
			continue
		}
		messageID := strings.TrimPrefix(seg.Target, "bubble:")
		label := textutil.Preview("消息 "+messageID, 18)
		if msg := findMessageByID(t.session, messageID); msg != nil {
			if snippet := textutil.Preview(strings.TrimSpace(msg.Content()), 24); snippet != "" {
				label = snippet
			}
		}
		items = append(items, translationview.BubbleTranslationItem{
			ID:    seg.ID,
			Label: label,
			Text:  seg.Payload,
		})
	}
	return items
}

func deleteBubbleTranslation(a *App, s *Session, id string) {
	if s == nil || s.translator == nil || id == "" {
		return
	}
	t := s.translator
	projectID := s.Project.ID
	idx := slices.IndexFunc(t.Translations, func(seg models.TranslationSegment) bool {
		return seg.ID == id && seg.Project == projectID && strings.HasPrefix(seg.Target, "bubble:")
	})
	if idx < 0 {
		return
	}
	t.Translations = slices.Delete(t.Translations, idx, idx+1)
	t.translationCacheVersion++
	t.clearReaderTranslatedCache()
	t.saveTranslationsNow(a)
	t.bumpRev(a)
	a.Toast("已删除气泡译文")
}

func splitImportedTranslation(text string) []string {
	norm := strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	raw := strings.Split(norm, "\n\n")
	out := make([]string, 0, len(raw))
	for _, part := range raw {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func saveEditedTranslationSegment(a *App, s *Session, index int, newText string) {
	if s == nil || s.translator == nil {
		return
	}
	t := s.translator
	if index < 0 || index >= len(t.TranslationPlan) {
		return
	}
	item := t.TranslationPlan[index]
	if isManualTranslationMode(t) {
		applyManualTranslation(t, item, newText, a.settings.OwnerID)
		t.translationCacheVersion++
		t.clearReaderTranslatedCache()
	} else {
		t.applyTranslation(item, newText, a.settings.OwnerID)
	}
	t.saveTranslationsNow(a)
	t.bumpRev(a)
	if s.reader != nil {
		s.reader.bumpReaderBody()
	}
	a.Toast("已保存译文修改")
}

func submitRemoteTranslationTask(a *App, s *Session) {
	t := s.translator
	if len(t.TranslationPlan) == 0 {
		a.Toast("请先分段原文")
		return
	}
	chunks := make([]string, len(t.TranslationPlan))
	for i, item := range t.TranslationPlan {
		chunks[i] = item.Text
	}
	model := ""
	if p := a.translationProvider(); p != nil {
		model = runtime.ResolveRoleModel(a.settings, *p, models.ModelRoleTranslation)
	}
	req := runtime.BuildRemoteTranslationRequest(
		a.settings.OwnerID,
		s.Project.ID,
		models.DefaultTranslationTarget,
		t.Source.String(),
		model,
		0,
		chunks,
		models.CloneGlossary(s.Payload.TranslationGlossary),
	)
	a.pcCoreCtrl.remoteBusy = true
	a.pcCoreCtrl.remoteErr = ""
	a.pcCoreCtrl.bumpRev()
	cfg := a.pcCoreCtrl.remoteConfig()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		task, err := a.ai.CreateRemoteTranslationTask(ctx, cfg, req)
		a.runOnUI(func() {
			a.pcCoreCtrl.remoteBusy = false
			if err != nil {
				a.pcCoreCtrl.remoteErr = err.Error()
				a.pcCoreCtrl.bumpRev()
				return
			}
			upsertRemoteTask(a.pcCoreCtrl, task)
			startRemoteTaskPoll(a, s, task)
			a.Toast("已提交托管翻译任务")
			a.pcCoreCtrl.bumpRev()
		})
	}()
}
