package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

func (a *App) runPCCoreDistillation(
	ctx context.Context,
	sourceText string,
	baseline *models.DistillationBaseline,
	onProgress func(done, total int, stage string),
) (models.VerifiedPatch, error) {
	started := time.Now()
	var providerCopy models.ProviderSetting
	var hasProvider bool
	var apiKey string
	var worldBuildInstruction string
	var summaryModel string
	a.runOnUI(func() {
		if p := a.settings.ActiveProvider(); p != nil {
			providerCopy = *p
			hasProvider = true
			apiKey = a.providerAPIKey(p)
		}
		worldBuildInstruction = a.settings.WorldBuildInstruction
		summaryModel = strings.TrimSpace(a.settings.SummaryModel)
	})
	if !hasProvider {
		return models.VerifiedPatch{}, errors.New("未配置可用的 AI 服务商")
	}
	if strings.TrimSpace(apiKey) == "" {
		return models.VerifiedPatch{}, fmt.Errorf("未配置 %s 的 API Key", providerCopy.DisplayTitle())
	}

	var baseChars []models.CharacterCard
	var baseStyle string
	startUTF16 := 0
	if baseline != nil {
		baseChars = baseline.Characters
		baseStyle = baseline.ImitationTemplate
		if baseline.Cursor.ProcessedUTF16 > 0 {
			startUTF16 = baseline.Cursor.ProcessedUTF16
		}
	}
	runes := []rune(sourceText)
	startRune := utf16OffsetToRuneIndex(runes, startUTF16)
	chunkRunes, overlapRunes, err := a.worldRefreshWindow(providerCopy, baseChars, baseStyle, worldBuildInstruction)
	if err != nil {
		return models.VerifiedPatch{}, err
	}
	chunks := worldRefreshChunks(runes, startRune, chunkRunes, overlapRunes)
	if len(chunks) == 0 {
		return models.VerifiedPatch{
			SchemaVersion: models.DistillationPatchSchemaVersion,
			Cursor:        models.DistillationCursor{ProcessedUTF16: len(utf16.Encode(runes))},
		}, nil
	}

	model := summaryModel
	if model == "" {
		model = providerCopy.ResolvedModel()
	}
	client := a.newProviderClient(&providerCopy, apiKey)
	request := llm.NewRequest(model, nil)
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = providerCopy.MaxTokens
	if request.MaxTokens < 2048 {
		request.MaxTokens = 2048
	}
	request.FailOnLength = true

	var results []worldRefreshPayload
	processed := startRune
	for i, chunk := range chunks {
		if ctx.Err() != nil {
			return models.VerifiedPatch{}, ctx.Err()
		}
		if onProgress != nil {
			onProgress(i+1, len(chunks), "extracting")
		}
		segment := &prompts.Segment{Index: i + 1, Total: len(chunks), Start: chunk.start + 1, End: chunk.end}
		request.Messages = prompts.WorldRefreshMessages(
			baseChars, baseStyle, chunk.text,
			len(baseChars) > 0, false, segment, "",
			worldBuildInstruction,
		)
		resp, err := client.Complete(ctx, request)
		if err != nil {
			a.recordDiagnostic(models.DiagnosticEvent{
				Operation: "distillation",
				Stage:     "extract",
				Result:    "error",
				Failure:   err.Error(),
				Completed: i,
				Total:     len(chunks),
				ElapsedMs: time.Since(started).Milliseconds(),
			})
			return models.VerifiedPatch{}, err
		}
		parsed, err := parseWorldRefresh(resp)
		if err != nil {
			a.recordDiagnostic(models.DiagnosticEvent{
				Operation: "distillation",
				Stage:     "parse",
				Result:    "error",
				Failure:   err.Error(),
				Completed: i,
				Total:     len(chunks),
				ElapsedMs: time.Since(started).Milliseconds(),
			})
			return models.VerifiedPatch{}, err
		}
		results = append(results, parsed)
		if chunk.end > processed {
			processed = chunk.end
		}
	}

	patch := buildVerifiedPatchFromWorldRefresh(results, baseline, runeIndexToUTF16Offset(runes, processed))
	a.recordDiagnostic(models.DiagnosticEvent{
		Operation: "distillation",
		Stage:     "complete",
		Result:    "ok",
		Completed: len(chunks),
		Total:     len(chunks),
		ElapsedMs: time.Since(started).Milliseconds(),
	})
	return patch, nil
}

func buildVerifiedPatchFromWorldRefresh(
	results []worldRefreshPayload,
	baseline *models.DistillationBaseline,
	processedRunes int,
) models.VerifiedPatch {
	patch := models.VerifiedPatch{
		SchemaVersion: models.DistillationPatchSchemaVersion,
		Cursor: models.DistillationCursor{
			ProcessedUTF16: processedRunes,
		},
	}
	if baseline != nil {
		patch.SourceID = baseline.SourceID
		patch.BaselineRevision = baseline.BaselineRevision
		patch.BaselineSHA256 = baseline.SourceSHA256
	}

	existingByName := make(map[string]models.CharacterCard)
	if baseline != nil {
		for _, c := range baseline.Characters {
			existingByName[strings.TrimSpace(c.Name)] = c
		}
	}

	charIdx := make(map[string]int)
	var styleParts []string
	for _, res := range results {
		if res.NoAdditions {
			continue
		}
		chars := res.Characters
		if len(chars) == 0 {
			chars = res.Characters2
		}
		for _, ch := range chars {
			name := strings.TrimSpace(ch.Name)
			if name == "" {
				continue
			}
			if idx, ok := charIdx[name]; ok {
				cp := &patch.Characters[idx]
				cp.Aliases = mergeStringSlices(cp.Aliases, ch.Aliases)
				cp.Identity = appendUniqueLine(cp.Identity, string(ch.Identity))
				cp.Personality = appendUniqueLine(cp.Personality, string(ch.Personality))
				cp.Voice = appendUniqueLine(cp.Voice, string(ch.Voice))
				cp.Goals = appendUniqueLine(cp.Goals, string(ch.Goals))
				cp.Boundaries = appendUniqueLine(cp.Boundaries, string(ch.Boundaries))
				cp.PersonalMemory = appendUniqueLine(cp.PersonalMemory, string(ch.PersonalMemory)+string(ch.PersonalMemory2))
				cp.RelationshipAttitudes = appendUniqueLine(cp.RelationshipAttitudes, string(ch.RelationshipAttitudes)+string(ch.RelationshipAttitudes2))
				continue
			}
			cp := models.CharacterPatch{
				ID:                    models.NewID(),
				Name:                  name,
				Aliases:               append([]string(nil), ch.Aliases...),
				Identity:              strings.TrimSpace(string(ch.Identity)),
				Personality:           strings.TrimSpace(string(ch.Personality)),
				Voice:                 strings.TrimSpace(string(ch.Voice)),
				Goals:                 strings.TrimSpace(string(ch.Goals)),
				Boundaries:            strings.TrimSpace(string(ch.Boundaries)),
				PersonalMemory:        strings.TrimSpace(string(ch.PersonalMemory) + string(ch.PersonalMemory2)),
				RelationshipAttitudes: strings.TrimSpace(string(ch.RelationshipAttitudes) + string(ch.RelationshipAttitudes2)),
				AppendOnly:            true,
			}
			if baseCard, exists := existingByName[name]; exists {
				cp.ID = baseCard.ID
				if cp.Identity != "" && baseCard.Identity != "" && cp.Identity != baseCard.Identity {
					patch.Conflicts = append(patch.Conflicts, models.ConflictCase{
						ConflictID: models.NewID(),
						Kind:       "character_identity",
						Priority:   "high",
						Subject:    name,
						Detail:     fmt.Sprintf("已有设定「%s」与新提炼「%s」存在差异", baseCard.Identity, cp.Identity),
					})
				}
			}
			charIdx[name] = len(patch.Characters)
			patch.Characters = append(patch.Characters, cp)
		}

		style := strings.TrimSpace(string(res.StyleNotes) + string(res.StyleNotes2))
		if style != "" {
			styleParts = append(styleParts, style)
		}

		ev := strings.TrimSpace(string(res.PlotEvents) + string(res.PlotEvents2))
		if ev != "" {
			title := ev
			if utf8.RuneCountInString(title) > 24 {
				title = string([]rune(title)[:24])
			}
			patch.PlotEvents = append(patch.PlotEvents, models.PlotEventPatch{
				ID:          models.NewID(),
				Title:       title,
				Development: ev,
				AppendOnly:  true,
			})
		}
	}

	if len(styleParts) > 0 {
		patch.Imitation = &models.ImitationPatch{
			TemplateAppend: strings.Join(styleParts, "\n"),
		}
	}
	patch.Stats = models.PatchStats{
		CharactersAdded: len(patch.Characters),
		EventsAdded:     len(patch.PlotEvents),
		ConflictsCount:  len(patch.Conflicts),
	}
	return patch
}

func mergeStringSlices(dst, src []string) []string {
	seen := make(map[string]bool, len(dst))
	for _, s := range dst {
		seen[s] = true
	}
	for _, s := range src {
		s = strings.TrimSpace(s)
		if s != "" && !seen[s] {
			seen[s] = true
			dst = append(dst, s)
		}
	}
	return dst
}

func appendUniqueLine(dst, add string) string {
	add = strings.TrimSpace(add)
	if add == "" {
		return dst
	}
	if strings.TrimSpace(dst) == "" {
		return add
	}
	if strings.Contains(dst, add) {
		return dst
	}
	return dst + "\n" + add
}

func utf16OffsetToRuneIndex(runes []rune, utf16Offset int) int {
	if utf16Offset <= 0 {
		return 0
	}
	units := 0
	for i, r := range runes {
		if units >= utf16Offset {
			return i
		}
		units += utf16.RuneLen(r)
	}
	return len(runes)
}

func runeIndexToUTF16Offset(runes []rune, runeIdx int) int {
	if runeIdx <= 0 {
		return 0
	}
	if runeIdx > len(runes) {
		runeIdx = len(runes)
	}
	return len(utf16.Encode(runes[:runeIdx]))
}
