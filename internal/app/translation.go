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
	"frthink/internal/app/writerview"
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
	provider := a.settings.TranslationProvider()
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
	controller := &translationPageController{
		host:        a,
		fileDialog:  a.fileDialog,
		pcCore:      a.pcCoreCtrl,
		session:     s,
		translator:  t,
		glossaryErr: glossaryErr,
	}
	controller.seedSourceFromBody()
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
			SourceTheme:        a.manuscript.editorTheme(c.Theme()),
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
			RemoteConfigured:   remoteCfg.BaseURL != "",
			RemoteTasks:        manageTaskItems(a.pcCoreCtrl.remoteTasks),
			RemoteTaskStatus:   a.pcCoreCtrl.remoteStatus,
			RemoteTaskError:    a.pcCoreCtrl.remoteErr,
			RemoteTaskBusy:     a.pcCoreCtrl.remoteBusy,
			SegmentEdit:        &t.segmentEdit.state,
			SegmentDraft:       &t.segmentEdit.draft,
			SegmentActions:     controller,
			SourceOps:          controller,
			RunOps:             controller,
			GlossaryOps:        controller,
			ManageOps:          controller,
		})
	})
}

type translationPageController struct {
	host        translationPageHost
	fileDialog  *fileDialogController
	pcCore      *pcCoreController
	session     *Session
	translator  *sessionTranslator
	glossaryErr *ui.Signal[string]
}

func (c *translationPageController) Import() {
	c.fileDialog.showOpenFile("导入翻译原文", []string{"txt", "md", "markdown"}, func(path string) {
		c.applySource(path)
	})
}

func (c *translationPageController) applySource(path string) {
	host := c.host
	s := c.session
	go func() {
		text, err := readTranslationSource(path)
		host.runOnUI(func() {
			if host.Session() != s {
				return
			}
			if err != nil {
				host.Error(err.Error())
				return
			}
			t := s.translator
			t.SourceLoadFailed = false
			t.Source.Set(text)
			t.RebuildTranslationPlan()
			s.SaveNow(host)
			if t.Source.Modified() {
				t.SourceLoadFailed = true
				host.Error("原文保存失败，已停止写回；修复 source.txt 后重新打开。")
				return
			}
			t.bumpRev(host)
			host.Toast(fmt.Sprintf("已导入原文，共 %d 段", len(t.TranslationPlan)))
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

func manageTaskItems(tasks []models.ManagedTranslationTask) []translationview.ManageTaskItem {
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

func remoteTaskKey(tk models.ManagedTranslationTask) string {
	return cmp.Or(strings.TrimSpace(tk.ID), strings.TrimSpace(tk.ClientID))
}

func (c *pcCoreController) upsertRemoteTask(task models.ManagedTranslationTask) {
	key := remoteTaskKey(task)
	for i := range c.remoteTasks {
		if remoteTaskKey(c.remoteTasks[i]) == key {
			c.remoteTasks[i] = task
			return
		}
	}
	c.remoteTasks = append(c.remoteTasks, task)
}

func (c *pcCoreController) stopRemoteTaskPoll(taskID string) {
	if cancel, ok := c.remotePollCancels[taskID]; ok {
		cancel()
		delete(c.remotePollCancels, taskID)
	}
}

func (c *pcCoreController) deleteRemoteTask(taskID string) {
	c.stopRemoteTaskPoll(taskID)
	c.remoteTasks = slices.DeleteFunc(c.remoteTasks, func(tk models.ManagedTranslationTask) bool {
		return remoteTaskKey(tk) == taskID
	})
	c.bumpRev()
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

func (c *pcCoreController) startRemoteTaskPoll(s *Session, task models.ManagedTranslationTask) {
	a := c.app
	taskID := remoteTaskKey(task)
	if taskID == "" || isTerminalRemoteTaskStatus(task.Status) {
		return
	}
	c.stopRemoteTaskPoll(taskID)
	ctx, cancel := context.WithCancel(context.Background())
	c.remotePollCancels[taskID] = cancel
	cfg := c.remoteConfig()
	cursor := 0
	owner := a.settings.OwnerID
	go func() {
		defer a.runOnUI(func() {
			if ctx.Err() == nil {
				delete(c.remotePollCancels, taskID)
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
			updated, err := a.providerRuntime().GetRemoteTranslationTask(reqCtx, cfg, taskID, cursor, 16)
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
				c.upsertRemoteTask(updated)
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
				c.bumpRev()
			})
			cursor = nextCursor
			if done && (nextCursor >= updated.Completed || len(updated.Segments) == 0) {
				return
			}
		}
	}()
}

func (c *translationPageController) SourceEdited() {
	c.session.Sync(c.host)
}

func (c *translationPageController) Read() {
	c.host.switchPage(routeRead(c.session.Project.ID))
}

func (c *translationPageController) Back() {
	c.host.goBack(routeWrite(c.session.Project.ID))
}

func (c *translationPageController) seedSourceFromBody() {
	t := c.translator
	if t.SourceLoadFailed || strings.TrimSpace(t.Source.String()) != "" {
		return
	}
	body := c.session.Body.String()
	if strings.TrimSpace(body) == "" {
		return
	}
	t.Source.Set(body)
	t.RebuildTranslationPlan()
	c.session.SaveNow(c.host)
	if t.Source.Modified() {
		t.SourceLoadFailed = true
		return
	}
	t.bumpRev(c.host)
}

func (c *translationPageController) SyncFromBody() {
	body := c.session.Body.String()
	if strings.TrimSpace(body) == "" {
		c.host.Toast("当前正文为空，未覆盖原文")
		return
	}
	t := c.translator
	t.SourceLoadFailed = false
	t.Source.Set(body)
	t.RebuildTranslationPlan()
	c.session.SaveNow(c.host)
	if t.Source.Modified() {
		t.SourceLoadFailed = true
		c.host.Error("原文保存失败，已停止写回；修复 source.txt 后重新打开。")
		return
	}
	t.bumpRev(c.host)
	c.host.Toast(fmt.Sprintf("已从正文同步原文，共 %d 段", len(t.TranslationPlan)))
}

func (c *translationPageController) TranslateAll() {
	c.translator.StartTranslation(c.host, c.translator.pendingTranslationIndexes(), false)
}

func (c *translationPageController) Segment() {
	c.translator.RebuildTranslationPlan()
	c.translator.bumpRev(c.host)
}

func (c *translationPageController) Stop() {
	c.translator.StopTranslation(c.host)
}

func (c *translationPageController) RetranslateAll() {
	c.translator.StartTranslation(c.host, c.translator.allTranslationIndexes(), true)
}

func (c *translationPageController) RetranslateSegment(index int) {
	c.translator.StartTranslation(c.host, []int{index}, true)
}

func (c *translationPageController) CopyTranslation(text string) {
	c.host.copyMessageText(text)
}

func (c *translationPageController) AddGlossary(source, target string) bool {
	message := c.translator.AddGlossaryEntry(c.host, source, target)
	c.glossaryErr.Set(message)
	return message == ""
}

func (c *translationPageController) ToggleGlossary(id string, enabled bool) {
	c.translator.ToggleGlossaryEntry(c.host, id, enabled)
}

func (c *translationPageController) RemoveGlossary(id string) {
	c.translator.RemoveGlossaryEntry(c.host, id)
}

func (c *writerController) openBubbleTranslate(s *Session, message *models.ChatMessage) {
	if s == nil || message == nil {
		return
	}
	c.startBubbleTranslate(s, message, false)
}

func (c *writerController) bubbleTranslateDialog() {
	st := c.rev
	ui.Dialog(st.translateOpen, func(panel ui.Element) {
		ui.Dynamic(func() {
			c.writerControlsRev.Get()
			writerview.RenderBubbleTranslateDialog(panel, writerview.BubbleTranslateDialogProps{
				Loading:        st.translateLoading,
				ErrorText:      st.translateError,
				Text:           st.translateText,
				CanRetranslate: st.bubbleRetranslate != nil,
				Actions:        c,
			})
		})
	})
}

func (c *writerController) RetranslateBubble() {
	if c.rev.bubbleRetranslate != nil {
		c.rev.bubbleRetranslate()
	}
}

func (c *writerController) CopyTranslation() {
	c.app.copyMessageText(c.rev.translateText)
}

func (c *writerController) CloseBubbleTranslate() {
	st := c.rev
	if st.translateLoading {
		st.translateTask.Stop()
		st.translateLoading = false
	}
	st.bubbleRetranslate = nil
	writeSignal(c.app, st.translateOpen, false)
}

func (c *translationPageController) ExportText() {
	t := c.translator
	parts := make([]string, 0, len(t.TranslationPlan))
	for _, item := range t.TranslationPlan {
		if text, ok := activeTranslationText(t, item.Hash); ok {
			parts = append(parts, strings.TrimSpace(text))
		}
	}
	if len(parts) == 0 {
		c.host.Toast("暂无可导出的译文")
		return
	}
	joined := strings.Join(parts, "\n\n") + "\n"
	name := exportName(c.session.Project.Title, "译文", "txt")
	c.fileDialog.openFileSaveDialog("导出纯文本译文", name, func(path string) {
		if err := c.host.Workspace().WriteBytesAtomic(path, []byte(joined)); err != nil {
			c.host.Error("导出译文失败：" + err.Error())
			return
		}
		c.host.Toast("已导出纯文本译文")
	})
}

func (c *translationPageController) ImportTranslation() {
	host := c.host
	s := c.session
	c.fileDialog.showOpenFile("手动导入译文", []string{"txt", "md", "markdown"}, func(path string) {
		go func() {
			text, err := readTranslationSource(path)
			host.runOnUI(func() {
				if host.Session() != s {
					return
				}
				if err != nil {
					host.Error(err.Error())
					return
				}
				t := s.translator
				if len(t.TranslationPlan) == 0 {
					t.RebuildTranslationPlan()
				}
				if len(t.TranslationPlan) == 0 {
					host.Toast("请先导入或粘贴原文并分段")
					return
				}
				chunks := splitImportedTranslation(text)
				count := min(len(chunks), len(t.TranslationPlan))
				for i := range count {
					applyManualTranslation(t, t.TranslationPlan[i], chunks[i], host.currentSettings().OwnerID)
				}
				if !s.Payload.TranslationManualMode {
					s.Payload.TranslationManualMode = true
					s.scheduleSave(host)
				}
				t.translationCacheVersion++
				t.clearReaderTranslatedCache()
				t.saveTranslationsNow(host)
				t.bumpRev(host)
				host.Toast(fmt.Sprintf("已手动导入 %d 段译文（已保留 AI 译文）", count))
			})
		}()
	})
}

func (c *translationPageController) SetManualMode(manual bool) {
	if c.session.Payload.TranslationManualMode == manual {
		return
	}
	c.session.Payload.TranslationManualMode = manual
	c.session.scheduleSave(c.host)
	c.translator.translationCacheVersion++
	c.translator.clearReaderTranslatedCache()
	c.translator.bumpRev(c.host)
}

func isManualTranslationMode(t *sessionTranslator) bool {
	return t.session.Payload.TranslationManualMode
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

func (c *translationPageController) DeleteBubbleTranslation(id string) {
	t := c.translator
	projectID := c.session.Project.ID
	idx := slices.IndexFunc(t.Translations, func(seg models.TranslationSegment) bool {
		return seg.ID == id && seg.Project == projectID && strings.HasPrefix(seg.Target, "bubble:")
	})
	if idx < 0 {
		return
	}
	t.Translations = slices.Delete(t.Translations, idx, idx+1)
	t.translationCacheVersion++
	t.clearReaderTranslatedCache()
	t.saveTranslationsNow(c.host)
	t.bumpRev(c.host)
	c.host.Toast("已删除气泡译文")
}

func (c *translationPageController) BeginEdit(ref translationview.SegmentRef, initial string) {
	c.translator.segmentEdit.BeginEdit(ref, initial)
}

func (c *translationPageController) SaveEdit(text string) {
	c.translator.segmentEdit.Save(c.host, c.host.currentSettings().OwnerID, text)
}

func (c *translationPageController) CancelEdit() {
	c.translator.segmentEdit.Cancel()
}

func (c *translationPageController) SubmitRemoteTask() {
	host := c.host
	s := c.session
	t := c.translator
	if len(t.TranslationPlan) == 0 {
		host.Toast("请先分段原文")
		return
	}
	chunks := make([]string, len(t.TranslationPlan))
	for i, item := range t.TranslationPlan {
		chunks[i] = item.Text
	}
	model := ""
	settings := host.currentSettings()
	if p := settings.TranslationProvider(); p != nil {
		model = runtime.ResolveRoleModel(settings, *p, models.ModelRoleTranslation)
	}
	req := runtime.BuildRemoteTranslationRequest(
		settings.OwnerID,
		s.Project.ID,
		models.DefaultTranslationTarget,
		t.Source.String(),
		model,
		0,
		chunks,
		models.CloneGlossary(s.Payload.TranslationGlossary),
	)
	c.pcCore.remoteBusy = true
	c.pcCore.remoteErr = ""
	c.pcCore.bumpRev()
	cfg := c.pcCore.remoteConfig()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		task, err := host.providerRuntime().CreateRemoteTranslationTask(ctx, cfg, req)
		host.runOnUI(func() {
			c.pcCore.remoteBusy = false
			if err != nil {
				c.pcCore.remoteErr = err.Error()
				c.pcCore.bumpRev()
				return
			}
			c.pcCore.upsertRemoteTask(task)
			c.pcCore.startRemoteTaskPoll(s, task)
			host.Toast("已提交托管翻译任务")
			c.pcCore.bumpRev()
		})
	}()
}

func (c *translationPageController) RefreshRemoteTasks() {
	c.pcCore.refreshRemoteTasks()
}

func (c *translationPageController) PauseRemoteTask(id string) {
	c.pcCore.controlRemoteTask(id, true)
}

func (c *translationPageController) ResumeRemoteTask(id string) {
	c.pcCore.controlRemoteTask(id, false)
}

func (c *translationPageController) DeleteRemoteTask(id string) {
	c.pcCore.deleteRemoteTask(id)
}

func (c *translationPageController) OpenPCCoreSettings() {
	c.host.switchPage(settingsRoute(settingsTabProviders))
}
