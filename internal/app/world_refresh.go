package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

type worldRefreshCharacter struct {
	Name                   string       `json:"name"`
	Identity               worldProse   `json:"identity"`
	Personality            worldProse   `json:"personality"`
	Voice                  worldProse   `json:"voice"`
	Goals                  worldProse   `json:"goals"`
	Boundaries             worldProse   `json:"boundaries"`
	Aliases                worldAliases `json:"aliases"`
	PersonalMemory         worldProse   `json:"personal_memory"`
	PersonalMemory2        worldProse   `json:"personalMemory"`
	RelationshipAttitudes  worldProse   `json:"relationship_attitudes"`
	RelationshipAttitudes2 worldProse   `json:"relationshipAttitudes"`
}

type worldRefreshPayload struct {
	Characters  []worldRefreshCharacter `json:"characters"`
	Characters2 []worldRefreshCharacter `json:"characters_list"`
	StyleNotes  worldProse              `json:"style_notes"`
	StyleNotes2 worldProse              `json:"styleNotes"`
	PlotEvents  worldProse              `json:"plot_events"`
	PlotEvents2 worldProse              `json:"plotEvents"`
	// NoAdditions is kept for legacy whole-response callers. Field-level
	// markers are cleared below and never suppress sibling fields.
	NoAdditions bool `json:"-"`
}

// worldProse accepts either a JSON string or a string array. Some models
// wrap short prose fields in arrays even though the contract asks for a
// string.
type worldProse string

type worldAliases []string

func (a *worldAliases) UnmarshalJSON(data []byte) error {
	var list []string
	if err := json.Unmarshal(data, &list); err == nil {
		*a = list
		return nil
	}
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		if strings.TrimSpace(single) == "" {
			*a = nil
		} else {
			*a = []string{single}
		}
	}
	return nil
}

func (p *worldProse) UnmarshalJSON(data []byte) error {
	var text string
	if err := json.Unmarshal(data, &text); err == nil {
		*p = worldProse(text)
		return nil
	}
	var list []string
	if err := json.Unmarshal(data, &list); err == nil {
		*p = worldProse(strings.Join(list, "；"))
		return nil
	}
	return nil
}

type worldChunk struct {
	start, end         int
	byteStart, byteEnd int
}

// textFrom slices the source by byte offsets, so a planned chunk shares the
// manuscript's storage instead of copying every chunk up front.
func (c worldChunk) textFrom(source string) string {
	if c.byteStart < 0 || c.byteEnd > len(source) || c.byteStart > c.byteEnd {
		return ""
	}
	return source[c.byteStart:c.byteEnd]
}

// startWorldRefresh sends the manuscript to the active provider in overlapping
// chunks. The source hash and saved offset decide whether to resume; cards and
// prose merge append-only so a later chunk cannot overwrite earlier facts.
func (a *App) startWorldRefresh(s *Session) {
	if s == nil || a.worldTask.active() {
		return
	}
	provider, _, ok := a.readyProvider(a.settings.ActiveProvider())
	if !ok {
		return
	}
	world := s.Payload.World
	baseline := snapshotWorldRefreshBaseline(world)
	world.Characters = append([]models.CharacterCard(nil), world.Characters...)
	world.AnalysisSegments = append([]models.CharacterAnalysisSegment(nil), world.AnalysisSegments...)
	world.CompletedAnalysisSegments = append([]int(nil), world.CompletedAnalysisSegments...)
	for i := range world.Characters {
		world.Characters[i].Aliases = append([]string(nil), world.Characters[i].Aliases...)
	}
	model := strings.TrimSpace(a.settings.SummaryModel)
	if model == "" {
		model = provider.ResolvedModel()
	}
	worldBuildInstruction := a.settings.WorldBuildInstruction
	chunkRunes, overlapRunes, err := a.worldRefreshWindow(model, world.Characters, world.StyleTemplate, worldBuildInstruction)
	if err != nil {
		a.Toast("世界刷新无法开始：" + err.Error())
		return
	}
	editorSnapshot := s.Editor.Snapshot()
	var window *BodyWindow
	if s.BodyWindow != nil {
		copied := *s.BodyWindow
		window = &copied
	}
	st := a.store
	projectID := s.Project.ID

	refreshCtx, run, stop := a.worldTask.start(a.lifecycleContext())
	a.worldRefresh = "正在刷新世界…"
	a.worldTaskLabel = "刷新"
	a.Invalidate()

	client := a.newProviderClient(provider, a.providerAPIKey(provider))
	request := llm.NewRequest(model, nil)
	request.Stream = false
	request.Temperature = 0.2
	request.MaxTokens = max(provider.MaxTokens, minCompletionTokens)
	request.FailOnLength = true
	go func() {
		defer stop()
		started := time.Now()
		finishEarly := func(message string) {
			a.runOnUI(func() {
				if a.session != s || !a.worldTask.current(run) {
					return
				}
				a.worldTask.finish(run)
				a.worldRefresh = ""
				a.worldTaskLabel = ""
				a.Invalidate()
				if message != "" {
					a.Toast(message)
				}
			})
		}
		manuscript, err := manuscriptFromEditorSnapshot(st, projectID, editorSnapshot, window)
		if err != nil {
			finishEarly("正文读取失败：" + err.Error())
			return
		}
		if strings.TrimSpace(manuscript) == "" {
			finishEarly("当前正文为空，无法刷新人物卡。")
			return
		}
		totalRunes := utf8.RuneCountInString(manuscript)
		sourceHash := sha256Hex(manuscript)
		if world.AnalysisSourceHash != sourceHash {
			world.AnalysisSegments = []models.CharacterAnalysisSegment{}
			world.CompletedAnalysisSegments = []int{}
			world.AnalysisSegmentCount = 0
			world.AnalysisMergedCards = []models.CharacterCard{}
			world.AnalysisMergedDraft = nil
			world.AnalysisWorldRefreshComplete = false
			world.RefreshedUpTo = 0
		}
		start := 0
		if world.AnalysisSourceHash == sourceHash && world.RefreshedUpTo > 0 && world.RefreshedUpTo <= totalRunes {
			start = world.RefreshedUpTo
		}
		if start >= totalRunes {
			finishEarly("当前正文已完成世界刷新。")
			return
		}
		chunks := worldRefreshChunks(manuscript, start, chunkRunes, overlapRunes)
		if len(chunks) == 0 {
			finishEarly("当前正文已完成世界刷新。")
			return
		}
		added, updated := 0, 0
		processed := 0
		var failure error
		canceled := false
		for i, chunk := range chunks {
			if refreshCtx.Err() != nil {
				canceled = true
				break
			}
			a.Update(func() {
				if a.session != s || !a.worldTask.current(run) {
					return
				}
				a.worldRefresh = fmt.Sprintf("正在刷新世界 %d/%d…", i+1, len(chunks))
				a.Invalidate()
			})
			segment := &prompts.Segment{Index: i + 1, Total: len(chunks), Start: chunk.start + 1, End: chunk.end}
			request.Messages = prompts.WorldRefreshMessages(
				world.Characters, world.StyleTemplate, chunk.textFrom(manuscript),
				len(world.Characters) > 0, false, segment, "",
				worldBuildInstruction,
			)
			ctx, cancel := context.WithTimeout(refreshCtx, 180*time.Second)
			raw, err := client.Complete(ctx, request)
			cancel()
			if err != nil {
				if refreshCtx.Err() != nil {
					canceled = true
				} else {
					failure = fmt.Errorf("世界刷新请求失败：%w", err)
				}
				break
			}
			payload, parseErr := parseWorldRefresh(raw)
			if parseErr != nil {
				failure = fmt.Errorf("世界刷新解析失败：%w", parseErr)
				break
			}
			chunkAdded, chunkUpdated := mergeWorldRefresh(&world, payload)
			added += chunkAdded
			updated += chunkUpdated
			processed++
			segmentIndex := len(world.AnalysisSegments)
			world.AnalysisSegments = append(world.AnalysisSegments, models.CharacterAnalysisSegment{
				Index: segmentIndex, StartCodePoint: chunk.start, EndCodePoint: chunk.end,
			})
			world.CompletedAnalysisSegments = appendUnique(world.CompletedAnalysisSegments, segmentIndex)
			world.AnalysisSegmentCount = len(world.AnalysisSegments)
			world.AnalysisSourceCodePointCount = totalRunes
			world.AnalysisWorldRefreshComplete = chunk.end >= totalRunes
			world.RefreshedUpTo = chunk.end
			world.AnalysisSourceHash = sourceHash
			now := models.Now()
			world.LastRefreshedAt = &now
		}
		a.runOnUI(func() {
			if a.session != s || !a.worldTask.current(run) {
				return
			}
			if processed > 0 {
				nextWorld := world
				summary := fmt.Sprintf("将从正文提取的设定写入世界书（新增 %d 项、更新 %d 项），是否批准？", added, updated)
				a.requestAgentApproval("world", summary, func() {
					if a.session != s {
						return
					}
					mergeWorldRefreshSnapshot(&s.Payload.World, nextWorld, baseline)
					s.SaveNow(a)
				})
			}
			a.worldTask.finish(run)
			a.worldRefresh = ""
			a.worldTaskLabel = ""
			a.Invalidate()
			if canceled {
				a.Toast("已停止刷新")
				return
			}
			if failure != nil {
				a.recordDiagnostic(models.DiagnosticEvent{
					Operation: "world_refresh",
					Stage:     "extract",
					Result:    "error",
					Failure:   failure.Error(),
					Completed: processed,
					Total:     len(chunks),
					ElapsedMs: time.Since(started).Milliseconds(),
				})
				a.Toast(failure.Error())
				return
			}
			if processed == 0 {
				a.Toast("当前正文已完成世界刷新。")
				return
			}
			a.recordDiagnostic(models.DiagnosticEvent{
				Operation: "world_refresh",
				Stage:     "complete",
				Result:    "ok",
				Completed: processed,
				Total:     len(chunks),
				ElapsedMs: time.Since(started).Milliseconds(),
			})
			a.Toast(worldRefreshSummary(added, updated))
		})
	}()
}

func worldRefreshSummary(added, updated int) string {
	var parts []string
	if added > 0 {
		parts = append(parts, fmt.Sprintf("新增 %d 张人物卡", added))
	}
	if updated > 0 {
		parts = append(parts, fmt.Sprintf("补充 %d 张人物卡", updated))
	}
	if len(parts) == 0 {
		return "世界刷新完成：本轮没有新增。"
	}
	return "世界刷新完成：" + strings.Join(parts, "，") + "。"
}

func (a *App) cancelWorldRefresh() {
	if !a.worldTask.active() {
		return
	}
	label := a.worldTaskLabel
	if label == "" {
		label = "刷新"
	}
	a.worldTask.stop()
	a.worldRefresh = ""
	a.worldTaskLabel = ""
	a.Invalidate()
	a.Toast("已停止" + label)
}

// worldRefreshWindow derives the chunk size from the effective input budget,
// not from a fixed character count. The prompt overhead is measured with the
// current character baseline, so a large world book also shrinks the chunks.
func (a *App) worldRefreshWindow(model string, characters []models.CharacterCard, styleTemplate, instruction string) (int, int, error) {
	return worldRefreshWindowFor(a.settings, a.settings.ContextWindowTokens, model, characters, styleTemplate, instruction)
}

func worldRefreshWindowFor(
	budgetSettings models.AppSettings,
	contextWindow int,
	model string,
	characters []models.CharacterCard,
	styleTemplate, instruction string,
) (int, int, error) {
	budget, err := llm.MakeBudget(budgetSettings, model, contextWindow)
	if err != nil {
		return 0, 0, err
	}
	inputBudget := budget.EffectiveInputBudget
	if inputBudget <= 0 {
		inputBudget = 32768
	}
	target := int(float64(inputBudget) * 0.78)
	if target < 512 {
		return 0, 0, fmt.Errorf("可用输入预算不足")
	}
	overhead := llm.EstimateMessages(prompts.WorldRefreshMessages(
		characters, styleTemplate, "", len(characters) > 0, false, nil, "", instruction,
	))
	chunkTokens := target - overhead
	if chunkTokens < 512 {
		return 0, 0, fmt.Errorf("可用输入预算不足")
	}
	size := min(max(chunkTokens*5/6, 1000), 100000)
	overlap := min(max(size/16, 200), 2000)
	if overlap >= size/2 {
		overlap = size / 4
	}
	return size, overlap, nil
}

// worldRefreshChunks plans chunks by code point offset while slicing the
// source lazily by byte range. Cuts land on the last newline in the final
// quarter of a chunk when possible, and overlap keeps a name or sentence on a
// boundary intact for the next request.
func worldRefreshChunks(text string, start, size, overlap int) []worldChunk {
	if start < 0 {
		start = 0
	}
	if size < 1000 {
		size = 1000
	}
	if overlap < 0 {
		overlap = 0
	}
	if overlap >= size/2 {
		overlap = size / 4
	}
	totalRunes := utf8.RuneCountInString(text)
	if start >= totalRunes {
		return nil
	}
	posByte := byteOffsetForRuneIndex(text, start)
	var chunks []worldChunk
	for pos := start; pos < totalRunes; {
		limit := min(pos+size, totalRunes)
		scanByte := posByte
		cp := pos
		quarter := pos + size*3/4
		lastNewlineByte, lastNewlineCP := -1, -1
		for cp < limit {
			r, width := utf8.DecodeRuneInString(text[scanByte:])
			if r == '\n' && cp >= quarter {
				lastNewlineByte, lastNewlineCP = scanByte, cp
			}
			scanByte += width
			cp++
		}
		end, endByte := cp, scanByte
		if limit < totalRunes && lastNewlineByte >= 0 {
			end = lastNewlineCP + 1
			endByte = lastNewlineByte + 1
		}
		chunks = append(chunks, worldChunk{
			start: pos, end: end, byteStart: posByte, byteEnd: endByte,
		})
		if end >= totalRunes {
			break
		}
		next := end - overlap
		if next <= pos {
			next = end
		}
		posByte = byteOffsetBeforeRune(text, endByte, end-next)
		pos = next
	}
	return chunks
}

// byteOffsetForRuneIndex converts a code point offset into a byte offset.
func byteOffsetForRuneIndex(text string, index int) int {
	if index <= 0 {
		return 0
	}
	offset := 0
	for range index {
		if offset >= len(text) {
			break
		}
		_, width := utf8.DecodeRuneInString(text[offset:])
		offset += width
	}
	return offset
}

// byteOffsetBeforeRune walks back count code points from offset.
func byteOffsetBeforeRune(text string, offset, count int) int {
	for range count {
		if offset <= 0 {
			break
		}
		_, width := utf8.DecodeLastRuneInString(text[:offset])
		offset -= width
	}
	return offset
}

// parseWorldRefresh accepts the compact object, the characters_list alias and
// a top-level card array. Empty character arrays are valid and mean that this
// chunk added nobody.
func parseWorldRefresh(raw string) (worldRefreshPayload, error) {
	raw = strings.TrimSpace(raw)
	if strings.EqualFold(raw, prompts.NoAdditionsMarker) {
		return worldRefreshPayload{NoAdditions: true}, nil
	}
	stripped := stripJSONFence(raw)
	if strings.HasPrefix(stripped, "[") {
		var cards []worldRefreshCharacter
		if err := json.Unmarshal([]byte(stripped), &cards); err != nil {
			return worldRefreshPayload{}, err
		}
		return worldRefreshPayload{Characters: cards}, nil
	}
	object, ok := extractFirstJSONObject(raw)
	if !ok {
		return worldRefreshPayload{}, fmt.Errorf("响应里没有 JSON 对象")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(object), &fields); err != nil {
		return worldRefreshPayload{}, err
	}
	known := false
	for _, key := range []string{"characters", "characters_list", "style_notes", "styleNotes", "plot_events", "plotEvents"} {
		if _, ok := fields[key]; ok {
			known = true
			break
		}
	}
	if !known {
		return worldRefreshPayload{}, fmt.Errorf("响应里没有 characters / style_notes / plot_events")
	}
	var payload worldRefreshPayload
	if err := json.Unmarshal([]byte(object), &payload); err != nil {
		return worldRefreshPayload{}, err
	}
	if len(payload.Characters) == 0 {
		payload.Characters = payload.Characters2
	}
	if payload.StyleNotes == "" {
		payload.StyleNotes = payload.StyleNotes2
	}
	if payload.PlotEvents == "" {
		payload.PlotEvents = payload.PlotEvents2
	}
	if isNoAdditions(string(payload.StyleNotes)) {
		payload.StyleNotes = ""
	}
	if isNoAdditions(string(payload.PlotEvents)) {
		payload.PlotEvents = ""
	}
	return payload, nil
}

// mergeWorldRefreshSnapshot applies extracted world-refresh outputs onto the
// live WorldBook without clobbering concurrent edits to rules, outline, events,
// or newly added characters. Text fields receive only the lines the refresh
// added since baseline, so a card edited while the refresh ran keeps both edits.
func mergeWorldRefreshSnapshot(dst *models.WorldBook, src models.WorldBook, baseline worldRefreshBaseline) {
	if dst == nil {
		return
	}
	indexCards := func(cards []models.CharacterCard) (map[string]int, map[string]int) {
		byID := make(map[string]int, len(cards))
		byName := make(map[string]int, len(cards))
		for i, ch := range cards {
			if ch.ID != "" {
				byID[ch.ID] = i
			}
			if key := strings.ToLower(strings.TrimSpace(ch.Name)); key != "" {
				byName[key] = i
			}
		}
		return byID, byName
	}
	findCard := func(byID, byName map[string]int, card models.CharacterCard) int {
		if card.ID != "" {
			if found, ok := byID[card.ID]; ok {
				return found
			}
		}
		if key := strings.ToLower(strings.TrimSpace(card.Name)); key != "" {
			if found, ok := byName[key]; ok {
				return found
			}
		}
		return -1
	}
	liveByID, liveByName := indexCards(dst.Characters)
	baseByID, baseByName := indexCards(baseline.characters)
	for _, card := range src.Characters {
		dstIdx := findCard(liveByID, liveByName, card)
		if dstIdx < 0 {
			// A card the author deleted while the refresh ran stays deleted.
			if findCard(baseByID, baseByName, card) >= 0 {
				continue
			}
			dst.Characters = append(dst.Characters, card)
			if card.ID != "" {
				liveByID[card.ID] = len(dst.Characters) - 1
			}
			if key := strings.ToLower(strings.TrimSpace(card.Name)); key != "" {
				liveByName[key] = len(dst.Characters) - 1
			}
			continue
		}
		baseIdx := findCard(baseByID, baseByName, card)
		live := &dst.Characters[dstIdx]
		changed := false
		if baseIdx < 0 {
			// A card created by an earlier refresh chunk; merge every line so
			// a same-named card added by the author keeps both sets of facts.
			changed = appendWorldTextField(&live.Identity, card.Identity) || changed
			changed = appendWorldTextField(&live.Personality, card.Personality) || changed
			changed = appendWorldTextField(&live.Voice, card.Voice) || changed
			changed = appendWorldTextField(&live.Goals, card.Goals) || changed
			changed = appendWorldTextField(&live.Boundaries, card.Boundaries) || changed
			changed = appendWorldTextField(&live.PersonalMemory, card.PersonalMemory) || changed
			changed = appendWorldTextField(&live.RelationshipAttitudes, card.RelationshipAttitudes) || changed
			live.Aliases = mergeAliases(live.Aliases, aliasesExceptName(cleanAliases(card.Aliases), live.Name))
		} else {
			base := baseline.characters[baseIdx]
			changed = mergeRefreshProse(&live.Identity, base.Identity, card.Identity) || changed
			changed = mergeRefreshProse(&live.Personality, base.Personality, card.Personality) || changed
			changed = mergeRefreshProse(&live.Voice, base.Voice, card.Voice) || changed
			changed = mergeRefreshProse(&live.Goals, base.Goals, card.Goals) || changed
			changed = mergeRefreshProse(&live.Boundaries, base.Boundaries, card.Boundaries) || changed
			changed = mergeRefreshProse(&live.PersonalMemory, base.PersonalMemory, card.PersonalMemory) || changed
			changed = mergeRefreshProse(&live.RelationshipAttitudes, base.RelationshipAttitudes, card.RelationshipAttitudes) || changed
			if extra := aliasDelta(base.Aliases, card.Aliases); len(extra) > 0 {
				live.Aliases = mergeAliases(live.Aliases, aliasesExceptName(extra, live.Name))
			}
		}
		if changed {
			live.UpdatedAt = card.UpdatedAt
		}
	}
	mergeRefreshProse(&dst.StyleNotes, baseline.styleNotes, src.StyleNotes)
	mergeRefreshProse(&dst.PlotOutline, baseline.plotOutline, src.PlotOutline)
	if strings.TrimSpace(src.StyleTemplate) != "" && dst.StyleTemplate != src.StyleTemplate &&
		dst.StyleTemplate == baseline.styleTemplate &&
		strings.HasPrefix(src.StyleTemplate, baseline.styleTemplate) {
		dst.StyleTemplate = src.StyleTemplate
	}
	dst.AnalysisSegments = src.AnalysisSegments
	dst.CompletedAnalysisSegments = src.CompletedAnalysisSegments
	dst.AnalysisSegmentCount = src.AnalysisSegmentCount
	dst.AnalysisSourceCodePointCount = src.AnalysisSourceCodePointCount
	dst.AnalysisWorldRefreshComplete = src.AnalysisWorldRefreshComplete
	dst.RefreshedUpTo = src.RefreshedUpTo
	dst.AnalysisSourceHash = src.AnalysisSourceHash
	dst.LastRefreshedAt = src.LastRefreshedAt
}

func appendWorldTextField(dst *string, incoming string) bool {
	next := appendWorldText(*dst, incoming)
	if next == *dst {
		return false
	}
	*dst = next
	return true
}

func isNoAdditions(text string) bool {
	return strings.Contains(strings.ToUpper(text), prompts.NoAdditionsMarker)
}
