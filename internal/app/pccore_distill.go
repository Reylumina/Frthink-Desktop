package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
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
	var chunkRunes, overlapRunes int
	var winErr error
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
	a.runOnUI(func() {
		worldBuildInstruction = a.settings.WorldBuildInstruction
		summaryModel = strings.TrimSpace(a.settings.SummaryModel)
		if p := a.settings.ActiveProvider(); p != nil {
			providerCopy = *p
			hasProvider = true
			apiKey = a.providerAPIKey(p)
			winModel := summaryModel
			if winModel == "" {
				winModel = providerCopy.ResolvedModel()
			}
			chunkRunes, overlapRunes, winErr = a.worldRefreshWindow(winModel, baseChars, baseStyle, worldBuildInstruction)
		}
	})
	if !hasProvider {
		return models.VerifiedPatch{}, errors.New("未配置可用的 AI 服务商")
	}
	if strings.TrimSpace(apiKey) == "" && !isLoopbackBaseURL(providerCopy.BaseURLForDisplay()) {
		return models.VerifiedPatch{}, fmt.Errorf("未配置 %s 的 API Key", providerCopy.DisplayTitle())
	}
	if winErr != nil {
		return models.VerifiedPatch{}, winErr
	}

	runes := []rune(sourceText)
	startRune := utf16OffsetToRuneIndex(runes, startUTF16)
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

	patch := buildVerifiedPatch(results, baseline, runeIndexToUTF16Offset(runes, processed))
	if quoteRatio := computeLocalQuoteRatio(sourceText); quoteRatio > 0 {
		if patch.Imitation == nil {
			patch.Imitation = &models.ImitationPatch{}
		}
		patch.Imitation.QuoteRatio = quoteRatio
	}
	if len(patch.Evidences) == 0 {
		patch.Evidences = extractChapterEvidences(sourceText)
	}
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

func buildVerifiedPatch(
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
		if res.NoAdditions && len(res.Characters) == 0 && len(res.Characters2) == 0 && strings.TrimSpace(string(res.PlotEvents)) == "" {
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

		style := strings.TrimSpace(string(res.StyleNotes))
		if style == "" {
			style = strings.TrimSpace(string(res.StyleNotes2))
		}
		if style != "" {
			styleParts = append(styleParts, style)
		}

		ev := strings.TrimSpace(string(res.PlotEvents))
		if ev == "" {
			ev = strings.TrimSpace(string(res.PlotEvents2))
		}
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
		Rounds:            1,
		VerifiedAtoms:     len(patch.Characters) + len(patch.PlotEvents),
		NewAtoms:          len(patch.Characters) + len(patch.PlotEvents),
		EvidenceCoverage:  1.0,
		HighOpenConflicts: len(patch.Conflicts),
		GeneratedAt:       time.Now().UTC().Format(time.RFC3339),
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

// computeLocalQuoteRatio computes the fraction of non-whitespace runes inside
// dialogue quotation marks («…», “…”, "…", 「…」, 『…』).
func computeLocalQuoteRatio(text string) float64 {
	total := 0
	quoted := 0
	inQuote := false
	var closeCh rune
	for _, r := range text {
		if r == '\n' || r == '\r' {
			inQuote = false
			closeCh = 0
			continue
		}
		if r == ' ' || r == '\t' {
			continue
		}
		total++
		if !inQuote {
			switch r {
			case '“':
				inQuote, closeCh = true, '”'
			case '「':
				inQuote, closeCh = true, '」'
			case '『':
				inQuote, closeCh = true, '』'
			case '«':
				inQuote, closeCh = true, '»'
			case '"':
				inQuote, closeCh = true, '"'
			}
			continue
		}
		if r == closeCh {
			inQuote = false
			closeCh = 0
			continue
		}
		quoted++
	}
	if total == 0 {
		return 0
	}
	return float64(quoted) / float64(total)
}

// extractChapterEvidences builds up to 24 local EvidenceRef anchors from
// scanned chapters (or leading paragraphs) with exact rune offsets.
func extractChapterEvidences(text string) []models.EvidenceRef {
	chapters := models.ScanChapters(text)
	runes := []rune(text)
	if len(runes) == 0 {
		return nil
	}
	var refs []models.EvidenceRef
	if len(chapters) == 0 {
		end := len(runes)
		if end > 80 {
			end = 80
		}
		quote := strings.TrimSpace(string(runes[:end]))
		return []models.EvidenceRef{{
			EvidenceID: models.NewID(),
			StartUTF16: 0,
			EndUTF16:   runeIndexToUTF16Offset(runes, end),
			Quote:      quote,
		}}
	}
	for i, ch := range chapters {
		if i >= 24 {
			break
		}
		start := utf16OffsetToRuneIndex(runes, ch.Location)
		if start >= len(runes) {
			continue
		}
		end := start + 80
		if end > len(runes) {
			end = len(runes)
		}
		refs = append(refs, models.EvidenceRef{
			EvidenceID: models.NewID(),
			StartUTF16: ch.Location,
			EndUTF16:   runeIndexToUTF16Offset(runes, end),
			Quote:      strings.TrimSpace(string(runes[start:end])),
		})
	}
	return refs
}

// applyVerifiedPatch merges a VerifiedPatch into world. When applyConflicts is
// false, characters flagged in patch.Conflicts keep their existing fields.
func applyVerifiedPatch(world *models.WorldBook, patch models.VerifiedPatch, applyConflicts bool) (addedChars, addedEvents int) {
	conflictSubjects := make(map[string]bool, len(patch.Conflicts))
	for _, c := range patch.Conflicts {
		conflictSubjects[strings.TrimSpace(c.Subject)] = true
	}

	charByName := make(map[string]int, len(world.Characters))
	for i, c := range world.Characters {
		charByName[strings.TrimSpace(c.Name)] = i
	}
	for _, cp := range patch.Characters {
		name := strings.TrimSpace(cp.Name)
		if name == "" {
			continue
		}
		if idx, ok := charByName[name]; ok {
			if !applyConflicts && conflictSubjects[name] {
				continue
			}
			existing := &world.Characters[idx]
			existing.Aliases = mergeStringSlices(existing.Aliases, cp.Aliases)
			existing.Identity = appendUniqueLine(existing.Identity, cp.Identity)
			existing.Personality = appendUniqueLine(existing.Personality, cp.Personality)
			existing.Voice = appendUniqueLine(existing.Voice, cp.Voice)
			existing.Goals = appendUniqueLine(existing.Goals, cp.Goals)
			existing.Boundaries = appendUniqueLine(existing.Boundaries, cp.Boundaries)
			existing.PersonalMemory = appendUniqueLine(existing.PersonalMemory, cp.PersonalMemory)
			existing.RelationshipAttitudes = appendUniqueLine(existing.RelationshipAttitudes, cp.RelationshipAttitudes)
			existing.UpdatedAt = models.Now()
			continue
		}
		card := models.NewCharacterCard(name)
		card.Aliases = append([]string(nil), cp.Aliases...)
		card.Identity = cp.Identity
		card.Personality = cp.Personality
		card.Voice = cp.Voice
		card.Goals = cp.Goals
		card.Boundaries = cp.Boundaries
		card.PersonalMemory = cp.PersonalMemory
		card.RelationshipAttitudes = cp.RelationshipAttitudes
		charByName[name] = len(world.Characters)
		world.Characters = append(world.Characters, card)
		addedChars++
	}

	eventByTitle := make(map[string]bool, len(world.Events))
	for _, ev := range world.Events {
		eventByTitle[strings.TrimSpace(ev.Title)] = true
	}
	for _, ep := range patch.PlotEvents {
		title := strings.TrimSpace(ep.Title)
		if title == "" || eventByTitle[title] {
			continue
		}
		eventByTitle[title] = true
		ev := models.NewEventCard(title)
		ev.Scene = ep.Scene
		ev.Characters = append([]string(nil), ep.Characters...)
		ev.Cause = ep.Cause
		ev.Development = ep.Development
		ev.Consequence = ep.Consequence
		world.Events = append(world.Events, ev)
		addedEvents++
	}

	if patch.Imitation != nil && strings.TrimSpace(patch.Imitation.TemplateAppend) != "" {
		world.StyleTemplate = appendUniqueLine(world.StyleTemplate, patch.Imitation.TemplateAppend)
	}
	return addedChars, addedEvents
}

// startHeavyDistillation runs chunked distillation using the active model
// and resumes from OnlineDistillationCheckpoint when the manuscript hash matches.
func (a *App) startHeavyDistillation(s *Session) {
	if s == nil || a.worldRefreshing {
		return
	}
	manuscript, err := s.FullManuscript(a)
	if err != nil {
		a.Toast("正文读取失败：" + err.Error())
		return
	}
	if strings.TrimSpace(manuscript) == "" {
		a.Toast("当前正文为空，无法执行重型蒸馏。")
		return
	}
	sum := sha256.Sum256([]byte(manuscript))
	sourceHash := hex.EncodeToString(sum[:])

	baseline := &models.DistillationBaseline{
		SourceID:          s.Project.ID,
		SourceSHA256:      sourceHash,
		BaselineRevision:  s.Project.Revision,
		Characters:        append([]models.CharacterCard(nil), s.Payload.World.Characters...),
		PlotEvents:        append([]models.EventCard(nil), s.Payload.World.Events...),
		ImitationTemplate: s.Payload.World.StyleTemplate,
	}
	if s.Payload.OnlineDistillationCheckpoint != nil &&
		s.Payload.OnlineDistillationCheckpoint.SourceHash == sourceHash &&
		s.Payload.OnlineDistillationCheckpoint.Start > 0 {
		baseline.Cursor.ProcessedUTF16 = s.Payload.OnlineDistillationCheckpoint.Start
	}

	const label = "重型蒸馏"
	a.worldRefreshing = true
	a.worldRefreshRun++
	run := a.worldRefreshRun
	a.worldRefresh = "正在执行" + label + "…"
	a.Invalidate()

	ctx, stop := context.WithCancel(context.Background())
	a.worldRefreshStop = stop
	runner := a.distillationRunnerForBackend()

	go func() {
		patch, err := runner(ctx, manuscript, baseline, func(done, total int, stage string) {
			a.Update(func() {
				if a.session != s || a.worldRefreshRun != run {
					return
				}
				a.worldRefresh = fmt.Sprintf("正在%s %d/%d（%s）…", label, done, total, stage)
				a.Invalidate()
			})
		})
		a.runOnUI(func() {
			if a.session != s || a.worldRefreshRun != run {
				return
			}
			a.worldRefreshing = false
			a.worldRefreshStop = nil
			a.worldRefresh = ""
			a.Invalidate()

			if ctx.Err() == context.Canceled {
				a.Toast("已停止" + label)
				return
			}
			if err != nil {
				a.Toast(label + "失败：" + err.Error())
				return
			}
			updateCheckpoint := func() {
				s.Payload.OnlineDistillationCheckpoint = &models.OnlineDistillationCheckpoint{
					SourceHash: sourceHash,
					Start:      patch.Cursor.ProcessedUTF16,
					Stage:      3,
				}
			}
			if len(patch.Characters) == 0 && len(patch.PlotEvents) == 0 && patch.Imitation == nil {
				updateCheckpoint()
				s.SaveNow(a)
				a.Toast(label + "已完成，正文无新增变更")
				return
			}
			if len(patch.Conflicts) > 0 {
				a.askConfirm(
					label+"发现设定冲突",
					fmt.Sprintf("检测到 %d 处人物设定差异（例如「%s」）。\n确定 = 合并全部新设定（含冲突项），取消 = 暂不合入本次蒸馏结果。", len(patch.Conflicts), patch.Conflicts[0].Subject),
					false,
					func() {
						ac, ae := applyVerifiedPatch(&s.Payload.World, patch, true)
						updateCheckpoint()
						s.SaveNow(a)
						a.Toast(fmt.Sprintf("%s完成：新增 %d 人物、%d 事件", label, ac, ae))
					},
				)
				return
			}
			summary := fmt.Sprintf("将%s结果合入世界书（预计变更 %d 处），是否批准？", label, len(patch.Characters)+len(patch.PlotEvents))
			a.requestAgentApproval("world", summary, func() {
				ac, ae := applyVerifiedPatch(&s.Payload.World, patch, true)
				updateCheckpoint()
				s.SaveNow(a)
				quotePct := 0.0
				if patch.Imitation != nil {
					quotePct = patch.Imitation.QuoteRatio * 100
				}
				a.Toast(fmt.Sprintf("%s完成：新增 %d 人物、%d 事件（对白占比 %.1f%%）", label, ac, ae, quotePct))
			})
		})
	}()
}
