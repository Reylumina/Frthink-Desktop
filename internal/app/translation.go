package app

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/translationview"
	"frthink/internal/core/models"
)

// translationPage wires the open session into the translation workbench.
func (a *App) translationPage(id string) {
	c := ui.Current()
	s := a.session
	if s == nil || s.Project.ID != id {
		ui.Column().Style(centerFillStyle).Children(func() {
			ui.Text("正在打开书项目…").Style(
				style.TextColor(deskColor(c, func(p palette) style.Color { return p.InkMuted })),
			)
		})
		return
	}
	s.Sync(a)
	if s.SourceState != nil {
		ui.Watch(c.Theme, func(theme, _ *ui.Theme) {
			s.SourceState.Theme = a.editorTheme(theme)
		})
	}
	provider := a.translationProvider()
	providerLabel := "尚未选择 AI 服务商"
	if provider != nil {
		providerLabel = provider.DisplayTitle() + "（" + provider.ResolvedModel() + "）"
	}
	width := a.pageWidth()
	stale := s.TranslationVersion != s.SourceEditor.Version() && sourceNonEmpty(s)
	translationview.Render(translationview.Props{
		ProviderLabel:     providerLabel,
		PageWidth:         width,
		Narrow:            isNarrow() || width < 860,
		Source:            s.SourceState,
		Plan:              s.TranslationPlan,
		TranslationCache:  s.TranslationCache,
		Running:           s.TranslationRunning,
		Done:              s.TranslationDone,
		Total:             s.TranslationTotal,
		Stale:             stale,
		SourceLoadFailed:  s.SourceLoadFailed,
		TranslationFailed: s.TranslationFailed,
		TranslationError:  s.TranslationError,
		ReaderFont:        a.readerFontFamily(),
		ReaderFontSize:    float32(a.settings.EffectiveReaderFontSize()),
		ReaderLineHeight:  float32(a.settings.EffectiveReaderLineHeight()),
		MenuKey:           a.overflowMenuKey,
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
			s.StartTranslation(a, s.pendingTranslationIndexes(), false)
		},
		OnSegment: func() {
			s.RebuildTranslationPlan()
			a.Invalidate()
		},
		OnStop: func() {
			s.StopTranslation(a)
		},
		OnRetranslateAll: func() {
			s.StartTranslation(a, s.allTranslationIndexes(), true)
		},
		OnRetranslateSegment: func(index int) {
			s.StartTranslation(a, []int{index}, true)
		},
		OnCopyTranslation: func(text string) {
			a.copyMessageText(text)
		},
	})
}

func (a *App) importTranslationSource(s *Session) {
	a.showOpenFile("导入翻译原文", []string{"txt", "md", "markdown"}, func(path string) {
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
			s.SourceLoadFailed = false
			s.SourceEditor.Set(text)
			s.RebuildTranslationPlan()
			s.SaveNow(a)
			if s.SourceEditor.Modified() {
				s.SourceLoadFailed = true
				a.Error("原文保存失败，已停止写回；修复 source.txt 后重新打开。")
				return
			}
			a.Toast(fmt.Sprintf("已导入原文，共 %d 段", len(s.TranslationPlan)))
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
