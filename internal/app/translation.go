package app

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/translationview"
	"frthink/internal/core/models"
	"frthink/internal/engine/runtime"
	"frthink/internal/kit"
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
		translationview.Render(translationview.Props{
			ProviderLabel:     providerLabel,
			PageWidth:         width,
			Narrow:            isNarrow() || width < 860,
			Source:            t.Source.Document(),
			SourceScroll:      t.SourceScroll,
			SourceTheme:       a.bodyEditorTheme(c.Theme()),
			OnSourceEdited:    func() { s.Sync(a) },
			Plan:              t.TranslationPlan,
			TranslationCache:  t.TranslationCache,
			Running:           t.TranslationRunning,
			Done:              t.TranslationDone,
			Total:             t.TranslationTotal,
			Stale:             stale,
			SourceLoadFailed:  t.SourceLoadFailed,
			TranslationFailed: t.TranslationFailed,
			TranslationError:  t.TranslationError,
			ReaderFont:        a.readerFontFamily(),
			ReaderFontSize:    float32(a.settings.EffectiveReaderFontSize()),
			ReaderLineHeight:  float32(a.settings.EffectiveReaderLineHeight()),
			MenuKey:           a.overflowMenuKey,
			Glossary:          s.Payload.TranslationGlossary,
			GlossaryOpen:      glossaryOpen,
			GlossarySource:    glossarySource,
			GlossaryTarget:    glossaryTarget,
			GlossaryError:     errText,
			ActiveTab:         activeTab,
			SourceCharCount:   utf8.RuneCountInString(t.Source.String()),
			OnExportText:      func() { exportTranslatedText(a, s) },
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
			ID:        tk.ID,
			Model:     tk.Model,
			Status:    tk.Status,
			Completed: tk.Completed,
			Total:     tk.Total,
			Error:     tk.Error,
		}
	}
	return out
}

func exportTranslatedText(a *App, s *Session) {
	t := s.translator
	parts := make([]string, 0, len(t.TranslationPlan))
	for _, item := range t.TranslationPlan {
		if text, ok := t.translationText(item.Hash); ok {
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
					t.applyTranslation(t.TranslationPlan[i], chunks[i], a.settings.OwnerID)
				}
				t.saveTranslationsNow(a)
				t.bumpRev(a)
				a.Toast(fmt.Sprintf("已导入 %d 段译文", count))
			})
		}()
	})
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
		model = p.ResolvedModel()
	}
	req := runtime.BuildRemoteTranslationRequest(
		s.Project.ID,
		models.DefaultTranslationTarget,
		t.Source.String(),
		model,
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
			a.pcCoreCtrl.remoteTasks = append(a.pcCoreCtrl.remoteTasks, task)
			a.Toast("已提交托管翻译任务")
			a.pcCoreCtrl.bumpRev()
		})
	}()
}
