package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// styleDistillExemplars is how many passages one run keeps, the count iOS asks
// the selection for.
const styleDistillExemplars = 5

// startStyleDistill runs 提炼文风: the model writes an imitation guide from the
// book, which lands in the style template, and the passages selected on the way
// become 仿写样本 in the book's own corpus library. A book that already has a
// template keeps it unless refresh is set, which is the difference iOS draws
// between the first run and a later one.
func (a *App) startStyleDistill(s *Session, refresh bool) {
	if s == nil || a.styleDistilling {
		return
	}
	provider := a.settings.ActiveProvider()
	if provider == nil {
		a.Toast("先在设置里添加 AI 服务商")
		return
	}
	key := a.providerAPIKey(provider)
	if key == "" {
		a.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}
	manuscript, err := s.FullManuscript(a)
	if err != nil {
		a.Toast("正文读取失败：" + err.Error())
		return
	}
	trimmed := strings.TrimSpace(manuscript)
	if trimmed == "" {
		a.Toast("当前正文为空，无法提炼文风。")
		return
	}

	fingerprint := narrative.AnalyzeStyleFingerprint(trimmed)
	exemplars := narrative.SelectExemplarPassages(trimmed, styleDistillExemplars)
	existing := strings.TrimSpace(s.Payload.World.StyleTemplate)
	wantTemplate := existing == "" || refresh
	budget := styleDistillBudget(a.settings, provider.ResolvedModel())

	a.styleDistilling = true
	a.styleDistillBusy.Store(true)
	a.styleDistillRun++
	run := a.styleDistillRun
	a.styleDistill = "正在提炼文风…"
	a.Invalidate()

	client := a.newProviderClient(provider, key)
	ctx, stop := context.WithCancel(context.Background())
	a.styleDistillStop = stop
	libraryName := "本书节选 · " + s.Project.Title

	go func() {
		defer stop()
		distilled, failure := "", error(nil)
		if wantTemplate {
			distilled, failure = a.distillStyleTemplate(ctx, client, *provider, trimmed, fingerprint, existing, budget)
			if failure != nil {
				a.finishStyleDistill(s, run, nil, nil, "", failure, wantTemplate, existing)
				return
			}
		}
		// The labels are a convenience: iOS keeps the passages with a fallback
		// title when this second request fails, and so does this.
		labels := []string(nil)
		if len(exemplars) > 0 && ctx.Err() == nil {
			labels = a.distillExemplarLabels(ctx, client, *provider, exemplars, fingerprint)
		}
		if ctx.Err() != nil {
			a.Update(func() {
				if a.session != s || a.styleDistillRun != run {
					return
				}
				a.styleDistilling = false
				defer a.styleDistillBusy.Store(false)
				a.styleDistill = "已停止提炼文风"
				a.Invalidate()
			})
			return
		}
		entries := styleDistillEntries(exemplars, labels)
		a.finishStyleDistill(s, run, entries, &libraryName, distilled, nil, wantTemplate, existing)
	}()
}

// styleDistillRow starts 提炼文风 from the 文风 tab and reports how the last run
// went. A book that already has a guide keeps it until the author asks for a
// fusion, which is why the second action is separate.
func (a *App) styleDistillRow(c *ui.Context, s *Session, p palette) {
	hasTemplate := strings.TrimSpace(s.Payload.World.StyleTemplate) != ""
	ui.Row(c).FillWidth().Gap(Space2).AlignItems(ui.Center).Children(func() {
		if a.styleDistilling {
			if quietButton(c, "停止提炼").Clicked() {
				a.cancelStyleDistill()
			}
		} else {
			if quietButton(c, "提炼文风").Clicked() {
				a.startStyleDistill(s, false)
			}
			if quietButton(c, "重新提炼").Disabled(!hasTemplate).Clicked() {
				a.startStyleDistill(s, true)
			}
		}
		if a.styleDistill != "" {
			ui.Text(c, a.styleDistill).TextColor(p.InkTertiary).
				FontSize(TypeCaptionSize).LineHeight(TypeCaptionLine).MaxLines(2).Grow(1)
		}
	})
}

// styleDistillBudget is the room the request may use, from the model's window
// when that can be resolved and from the settings otherwise.
func styleDistillBudget(settings models.AppSettings, model string) int {
	if budget, err := llm.MakeBudget(settings, model, 0); err == nil && budget.EffectiveInputBudget > 0 {
		return budget.EffectiveInputBudget
	}
	return settings.InputBudgetTokens
}

// distillStyleTemplate asks for the imitation guide and returns it trimmed.
func (a *App) distillStyleTemplate(
	ctx context.Context,
	client llm.Client,
	provider models.ProviderSetting,
	sampleText string,
	fingerprint narrative.StyleFingerprint,
	existing string,
	budget int,
) (string, error) {
	messages := narrative.DistillMessages(sampleText, fingerprint, existing, budget)
	request := llm.NewRequest(provider.ResolvedModel(), messages)
	request.Stream = false
	request.Temperature = provider.Temperature
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens < 2048 {
		request.MaxTokens = 2048
	}
	callCtx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	raw, err := client.Complete(callCtx, request)
	if err != nil {
		if ctx.Err() != nil {
			return "", nil
		}
		return "", fmt.Errorf("提炼文风失败：%w", err)
	}
	return strings.TrimSpace(raw), nil
}

// distillExemplarLabels asks for one register label per passage. A failure or a
// mismatched count leaves the passages with their fallback titles.
func (a *App) distillExemplarLabels(
	ctx context.Context,
	client llm.Client,
	provider models.ProviderSetting,
	passages []string,
	fingerprint narrative.StyleFingerprint,
) []string {
	messages := narrative.ExemplarPromptsMessages(passages, &fingerprint)
	request := llm.NewRequest(provider.ResolvedModel(), messages)
	request.Stream = false
	request.Temperature = provider.Temperature
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens < 1024 {
		request.MaxTokens = 1024
	}
	callCtx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	raw, err := client.Complete(callCtx, request)
	if err != nil {
		return nil
	}
	return narrative.ParseExemplarPrompts(raw, len(passages))
}

// styleDistillEntries turns the selected passages into corpus samples, titled
// with the label the model inferred and falling back to their position.
func styleDistillEntries(passages, labels []string) []models.CorpusEntry {
	entries := make([]models.CorpusEntry, 0, len(passages))
	for index, text := range passages {
		cleaned := strings.TrimSpace(text)
		if cleaned == "" {
			continue
		}
		title := fmt.Sprintf("原著节选 %d", index+1)
		if index < len(labels) && strings.TrimSpace(labels[index]) != "" {
			title = strings.TrimSpace(labels[index])
		}
		entries = append(entries, models.CorpusEntry{
			ID:        models.NewID(),
			Source:    fmt.Sprintf("distill-%d", index+1),
			Title:     title,
			Text:      cleaned,
			Category:  "仿写样本",
			CreatedAt: models.Now(),
		})
	}
	return entries
}

// finishStyleDistill writes the result on the UI thread: the template into the
// book, the samples into the book's own library, and both into the preserved
// style the writer reads.
func (a *App) finishStyleDistill(
	s *Session,
	run int,
	entries []models.CorpusEntry,
	libraryName *string,
	distilled string,
	failure error,
	wantTemplate bool,
	existing string,
) {
	a.Update(func() {
		if a.session != s || a.styleDistillRun != run {
			return
		}
		a.styleDistilling = false
		// The store is released last, so a reader that sees the run finished also
		// sees the status and the template it produced.
		defer a.styleDistillBusy.Store(false)
		if failure != nil {
			a.styleDistill = failure.Error()
			a.Toast(failure.Error())
			a.Invalidate()
			return
		}
		updated := false
		if wantTemplate && distilled != "" {
			s.Payload.World.StyleTemplate = distilled
			s.scheduleSave(a)
			updated = true
		}
		if len(entries) > 0 && libraryName != nil {
			a.upsertStyleLibrary(*libraryName, entries, s)
		}
		message := styleDistillSummary(len(entries), updated, existing)
		a.syncPreservedStyle(s, entries)
		a.styleDistill = message
		a.Toast(message)
		a.Invalidate()
	})
}

// styleDistillSummary is the sentence reported afterwards, worded as iOS words
// it so a reader of either client sees the same outcome.
func styleDistillSummary(samples int, updated bool, existing string) string {
	switch {
	case samples > 0 && updated && existing == "":
		return fmt.Sprintf("已提炼仿写模板，并写入 %d 段示例片段", samples)
	case samples > 0 && updated:
		return fmt.Sprintf("已更新仿写模板与 %d 段示例片段", samples)
	case samples > 0:
		return fmt.Sprintf("已更新 %d 段示例片段（已有仿写模板保持不变）", samples)
	case updated:
		return "已提炼仿写模板（当前正文不足以抽取示例片段）"
	}
	return "已有仿写模板保持不变（当前正文不足以抽取示例片段）"
}

// upsertStyleLibrary replaces the book's sample library in place so a second run
// refreshes the same library instead of stacking another one beside it.
func (a *App) upsertStyleLibrary(name string, entries []models.CorpusEntry, s *Session) {
	projectID := s.Project.ID
	for index := range a.settings.CorpusLibraries {
		library := &a.settings.CorpusLibraries[index]
		belongsToBook := library.ProjectID != nil && *library.ProjectID == projectID
		if !belongsToBook && library.Name != name {
			continue
		}
		library.Name = name
		library.Entries = entries
		library.Enabled = true
		library.ProjectID = &projectID
		a.settings.CorpusEnabled = true
		a.saveCorpusSettings()
		return
	}
	a.settings.CorpusLibraries = append(a.settings.CorpusLibraries, models.CorpusLibrary{
		ID:              models.NewID(),
		Name:            name,
		Entries:         entries,
		Enabled:         true,
		CreatedAt:       models.Now(),
		ProcessedKeys:   []string{},
		DeletedTextKeys: []string{},
		ClassifiedKeys:  []string{},
		ProjectID:       &projectID,
	})
	a.settings.CorpusEnabled = true
	a.saveCorpusSettings()
}

// syncPreservedStyle keeps the writer's preserved style in step with the world
// book and the library, as ProjectSession.syncWorldChangesIntoNarrativeWorkspace
// does on iOS.
func (a *App) syncPreservedStyle(s *Session, entries []models.CorpusEntry) {
	style := s.NarrativeState.PreservedStyle
	style.StyleTemplate = s.Payload.World.StyleTemplate
	style.StyleNotes = s.Payload.World.StyleNotes
	if len(entries) > 0 {
		style.Exemplars = entries
		style.CentroidExemplar = &entries[0]
	}
	s.NarrativeState.PreservedStyle = style
	s.NarrativeDirty = true
	s.SaveNarrativeNow(a)
}

// cancelStyleDistill stops a run and leaves the style template untouched.
func (a *App) cancelStyleDistill() {
	if a.styleDistillStop != nil {
		a.styleDistillStop()
		a.styleDistillStop = nil
	}
	a.styleDistilling = false
	a.styleDistillBusy.Store(false)
	a.styleDistill = ""
}
