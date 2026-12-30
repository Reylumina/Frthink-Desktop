package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/translationview"
	"frthink/internal/core/models"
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
	ui.Dynamic(func() {
		t.revSignal().Get()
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
