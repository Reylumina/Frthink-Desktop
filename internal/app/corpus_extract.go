package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

const (
	corpusFragmentMaxRunes = 3000
	corpusMaxCategories    = 128
)

type corpusExtractResult struct {
	Entries []struct {
		Source   string   `json:"source"`
		Title    string   `json:"title"`
		Text     string   `json:"text"`
		Category string   `json:"category"`
		Tags     []string `json:"tags"`
	} `json:"entries"`
}

// startCorpusExtract extracts reusable sentences from pasted text into the selected
// corpus library using prompts.CorpusMessages (P56/P58).
func (a *App) startCorpusExtract(libraryID, rawDraft string) {
	if a.corpusExtracting {
		a.Toast("语料提取正在进行中…")
		return
	}
	fragments := splitCorpusFragments(rawDraft, corpusFragmentMaxRunes)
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
	if a.corpusExtracting {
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
	fragments, keys := collectSessionCorpusFragments(s.Payload.Messages, library.ProcessedKeys)
	if len(fragments) == 0 {
		a.Toast("当前书没有未提取的 AI 对话片段")
		return
	}
	a.runCorpusExtraction(libraryID, fragments, keys, s.Project.ID)
}

func (a *App) runCorpusExtraction(libraryID string, fragments, processedKeys []string, sourceLabel string) {
	provider := a.settings.ActiveProvider()
	if provider == nil {
		a.Toast("先在设置里添加 AI 服务商")
		return
	}
	if a.providerAPIKey(provider) == "" {
		a.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}
	library, ok := a.findCorpusLibrary(libraryID)
	if !ok {
		return
	}

	a.corpusExtracting = true
	a.Invalidate()

	client := a.newProviderClient(provider, a.providerAPIKey(provider))
	request := llm.NewRequest(provider.ResolvedModel(), prompts.CorpusMessages(
		library.Rules,
		fragments,
		corpusLibraryCategories(library),
	))
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = provider.MaxTokens
	if request.MaxTokens < 2048 {
		request.MaxTokens = 2048
	}

	go func() {
		started := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		raw, err := client.Complete(ctx, request)
		cancel()

		a.Update(func() {
			a.corpusExtracting = false
			if err != nil {
				a.recordDiagnostic(models.DiagnosticEvent{
					Operation: "corpus_extract",
					Stage:     "complete",
					Result:    "error",
					Failure:   err.Error(),
					ElapsedMs: time.Since(started).Milliseconds(),
				})
				a.Error("语料提取失败：" + err.Error())
				a.Invalidate()
				return
			}
			target := a.findCorpusLibraryPtr(libraryID)
			if target == nil {
				a.Invalidate()
				return
			}
			extracted, parseErr := parseCorpusExtractionResponse(raw, *target, sourceLabel)
			if parseErr != nil {
				a.recordDiagnostic(models.DiagnosticEvent{
					Operation: "corpus_extract",
					Stage:     "parse",
					Result:    "error",
					Failure:   parseErr.Error(),
					ElapsedMs: time.Since(started).Milliseconds(),
				})
				a.Error("解析语料结果失败：" + parseErr.Error())
				a.Invalidate()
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
				target.ProcessedKeys = appendUniqueStrings(target.ProcessedKeys, processedKeys...)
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
			a.Invalidate()
		})
	}()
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

func corpusLibraryCategories(library models.CorpusLibrary) []string {
	seen := map[string]bool{}
	out := make([]string, 0)
	for _, entry := range library.Entries {
		cat := strings.TrimSpace(entry.Category)
		if cat == "" || seen[cat] {
			continue
		}
		seen[cat] = true
		out = append(out, cat)
		if len(out) >= corpusMaxCategories {
			break
		}
	}
	return out
}

func splitCorpusFragments(text string, maxRunes int) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if maxRunes <= 0 {
		maxRunes = corpusFragmentMaxRunes
	}
	paragraphs := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n")
	var out []string
	var buf strings.Builder
	bufRunes := 0
	flush := func() {
		if part := strings.TrimSpace(buf.String()); part != "" {
			out = append(out, part)
		}
		buf.Reset()
		bufRunes = 0
	}
	for _, para := range paragraphs {
		para = strings.TrimSpace(para)
		if para == "" {
			continue
		}
		runes := []rune(para)
		if len(runes) > maxRunes {
			flush()
			for start := 0; start < len(runes); start += maxRunes {
				end := start + maxRunes
				if end > len(runes) {
					end = len(runes)
				}
				if part := strings.TrimSpace(string(runes[start:end])); part != "" {
					out = append(out, part)
				}
			}
			continue
		}
		if bufRunes > 0 && bufRunes+len(runes)+2 > maxRunes {
			flush()
		}
		if buf.Len() > 0 {
			buf.WriteString("\n\n")
			bufRunes += 2
		}
		buf.WriteString(para)
		bufRunes += len(runes)
	}
	flush()
	return out
}

func collectSessionCorpusFragments(messages []models.ChatMessage, processedKeys []string) ([]string, []string) {
	seen := make(map[string]bool, len(processedKeys))
	for _, key := range processedKeys {
		seen[key] = true
	}
	var fragments []string
	var keys []string
	for _, message := range messages {
		if message.Role != models.RoleAssistant {
			continue
		}
		key := "msg:" + message.ID
		if seen[key] {
			continue
		}
		content := strings.TrimSpace(message.Content())
		if content == "" {
			continue
		}
		for _, part := range splitCorpusFragments(content, corpusFragmentMaxRunes) {
			fragments = append(fragments, part)
		}
		keys = append(keys, key)
		seen[key] = true
		if len(fragments) >= corpusMaxCategories {
			break
		}
	}
	return fragments, keys
}

func parseCorpusExtractionResponse(raw string, library models.CorpusLibrary, sourceLabel string) ([]models.CorpusEntry, error) {
	cleaned := strings.TrimSpace(raw)
	if strings.HasPrefix(cleaned, "```") {
		if idx := strings.IndexByte(cleaned, '\n'); idx >= 0 {
			cleaned = cleaned[idx+1:]
		}
		cleaned = strings.TrimSuffix(strings.TrimSpace(cleaned), "```")
		cleaned = strings.TrimSpace(cleaned)
	}
	if start := strings.IndexByte(cleaned, '{'); start >= 0 {
		if end := strings.LastIndexByte(cleaned, '}'); end > start {
			cleaned = cleaned[start : end+1]
		}
	}
	var payload corpusExtractResult
	if err := json.Unmarshal([]byte(cleaned), &payload); err != nil {
		return nil, err
	}

	existing := make(map[string]bool, len(library.Entries)+len(library.DeletedTextKeys))
	for _, entry := range library.Entries {
		existing[corpusTextKey(entry.Text)] = true
	}
	for _, deleted := range library.DeletedTextKeys {
		existing[deleted] = true
	}

	now := models.Now()
	out := make([]models.CorpusEntry, 0, len(payload.Entries))
	for _, item := range payload.Entries {
		text := strings.TrimSpace(item.Text)
		if text == "" {
			continue
		}
		key := corpusTextKey(text)
		if existing[key] {
			continue
		}
		existing[key] = true
		title := strings.TrimSpace(item.Title)
		if title == "" {
			title = "摘录语料"
		}
		category := strings.TrimSpace(item.Category)
		if category == "" {
			category = "未分类"
		}
		tags := item.Tags
		if tags == nil {
			tags = []string{}
		}
		source := sourceLabel
		if source == "" {
			source = strings.TrimSpace(item.Source)
		}
		out = append(out, models.CorpusEntry{
			ID:        models.NewID(),
			Title:     title,
			Text:      text,
			Category:  category,
			Tags:      tags,
			Source:    source,
			CreatedAt: now,
		})
	}
	return out, nil
}

func corpusTextKey(text string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
}

func appendUniqueStrings(base []string, extra ...string) []string {
	seen := make(map[string]bool, len(base))
	out := append([]string(nil), base...)
	for _, item := range out {
		seen[item] = true
	}
	for _, item := range extra {
		if item == "" || seen[item] {
			continue
		}
		seen[item] = true
		out = append(out, item)
	}
	return out
}

func corpusEntryMatchesSearch(entry models.CorpusEntry, query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return true
	}
	if strings.Contains(strings.ToLower(entry.Title), query) ||
		strings.Contains(strings.ToLower(entry.Category), query) ||
		strings.Contains(strings.ToLower(entry.Text), query) {
		return true
	}
	for _, tag := range entry.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	return false
}
