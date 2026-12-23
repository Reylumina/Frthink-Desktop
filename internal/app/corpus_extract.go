package app

import (
	"context"
	"fmt"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// startCorpusExtract extracts reusable sentences from pasted text into the selected
// corpus library using prompts.CorpusMessages (P56/P58).
func (a *App) startCorpusExtract(libraryID, rawDraft string) {
	if a.corpusTask.active() {
		a.Toast("语料提取正在进行中…")
		return
	}
	fragments := models.SplitCorpusFragments(rawDraft, models.CorpusFragmentMaxRunes)
	if len(fragments) == 0 {
		a.Toast("先粘贴要提取的文本片段")
		return
	}
	a.runCorpusExtraction(libraryID, fragments, nil, "manual-extract")
}

// startCorpusSessionExtract mirrors Android's task:corpus flow: it scans unprocessed
// assistant bubbles in the active book, extracts reusable lines, and records
// processedKeys so the same bubble is not re-sent.
func (a *App) startCorpusSessionExtract(libraryID string) {
	if a.corpusTask.active() {
		a.Toast("语料提取正在进行中…")
		return
	}
	s := a.session
	if s == nil {
		a.Toast("先打开一本书项目")
		return
	}
	library, ok := a.findCorpusLibrary(libraryID)
	if !ok {
		return
	}
	fragments, keys := models.CollectSessionCorpusFragments(s.Payload.Messages, library.ProcessedKeys)
	if len(fragments) == 0 {
		a.Toast("当前书没有未提取的 AI 对话片段")
		return
	}
	a.runCorpusExtraction(libraryID, fragments, keys, s.Project.ID)
}

func (a *App) runCorpusExtraction(libraryID string, fragments, processedKeys []string, sourceLabel string) {
	provider, key, ok := a.readyProvider(a.settings.ActiveProvider())
	if !ok {
		return
	}
	library, ok := a.findCorpusLibrary(libraryID)
	if !ok {
		return
	}

	ctx, cancel := context.WithTimeout(a.lifecycleContext(), 120*time.Second)
	run := a.corpusTask.begin(cancel)
	a.invalidateCorpus()

	client := a.newProviderClient(provider, key)
	request := llm.NewRequest(provider.ResolvedModel(), prompts.CorpusMessages(
		library.Rules,
		fragments,
		models.CorpusLibraryCategories(library),
	))
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = max(provider.MaxTokens, minCompletionTokens)

	go func() {
		defer cancel()
		started := time.Now()
		raw, err := client.Complete(ctx, request)

		a.Update(func() {
			current := a.corpusTask.current(run)
			if current {
				a.corpusTask.finish(run)
			}
			if !current || (err != nil && ctx.Err() == context.Canceled) {
				a.invalidateCorpus()
				return
			}
			if err != nil {
				a.recordDiagnostic(models.DiagnosticEvent{
					Operation: "corpus_extract",
					Stage:     "complete",
					Result:    "error",
					Failure:   err.Error(),
					ElapsedMs: time.Since(started).Milliseconds(),
				})
				a.Error("语料提取失败：" + err.Error())
				a.invalidateCorpus()
				return
			}
			target := a.findCorpusLibraryPtr(libraryID)
			if target == nil {
				a.invalidateCorpus()
				return
			}
			extracted, parseErr := models.ParseCorpusExtractionResponse(raw, *target, sourceLabel)
			if parseErr != nil {
				a.recordDiagnostic(models.DiagnosticEvent{
					Operation: "corpus_extract",
					Stage:     "parse",
					Result:    "error",
					Failure:   parseErr.Error(),
					ElapsedMs: time.Since(started).Milliseconds(),
				})
				a.Error("解析语料结果失败：" + parseErr.Error())
				a.invalidateCorpus()
				return
			}
			a.recordDiagnostic(models.DiagnosticEvent{
				Operation: "corpus_extract",
				Stage:     "complete",
				Result:    "ok",
				Completed: len(extracted),
				ElapsedMs: time.Since(started).Milliseconds(),
			})
			if len(extracted) > 0 {
				target.Entries = append(target.Entries, extracted...)
			}
			if len(processedKeys) > 0 {
				target.ProcessedKeys = appendUnique(target.ProcessedKeys, processedKeys...)
			}
			if len(extracted) > 0 || len(processedKeys) > 0 {
				a.saveCorpusSettings()
			}
			if len(extracted) == 0 {
				a.Toast("未发现符合规则的新语料")
			} else {
				a.corpusExtractDraft = ""
				a.Toast(fmt.Sprintf("已提取 %d 条语料", len(extracted)))
			}
			a.invalidateCorpus()
		})
	}()
}

// stopCorpusExtraction cancels an in-flight extraction without reporting its
// cancelled request as a failure.
func (a *App) stopCorpusExtraction() {
	if !a.corpusTask.active() {
		return
	}
	a.corpusTask.stop()
	a.Toast("已停止语料提取")
	a.invalidateCorpus()
}

func (a *App) findCorpusLibrary(id string) (models.CorpusLibrary, bool) {
	for _, library := range a.settings.CorpusLibraries {
		if library.ID == id {
			return library, true
		}
	}
	return models.CorpusLibrary{}, false
}

func (a *App) findCorpusLibraryPtr(id string) *models.CorpusLibrary {
	for i := range a.settings.CorpusLibraries {
		if a.settings.CorpusLibraries[i].ID == id {
			return &a.settings.CorpusLibraries[i]
		}
	}
	return nil
}

// Thin forwarding helpers keep the existing app tests that exercise the pure
// corpus extraction helpers on the models implementation.
func collectSessionCorpusFragments(messages []models.ChatMessage, processedKeys []string) ([]string, []string) {
	return models.CollectSessionCorpusFragments(messages, processedKeys)
}

func parseCorpusExtractionResponse(raw string, library models.CorpusLibrary, sourceLabel string) ([]models.CorpusEntry, error) {
	return models.ParseCorpusExtractionResponse(raw, library, sourceLabel)
}

func corpusTextKey(text string) string {
	return models.CorpusTextKey(text)
}
