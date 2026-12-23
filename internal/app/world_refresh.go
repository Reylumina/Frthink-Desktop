package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// Compatibility aliases keep existing app call sites on the models payload
// types; the merge engine lives in internal/core/models.
type (
	worldRefreshPayload   = models.WorldRefreshPayload
	worldRefreshCharacter = models.WorldRefreshCharacter
)

// mergeWorldRefresh keeps existing app tests on the models merge engine.
func mergeWorldRefresh(world *models.WorldBook, payload models.WorldRefreshPayload) (added, updated int) {
	return models.MergeWorldRefresh(world, payload)
}

type worldChunk struct {
	start, end         int
	byteStart, byteEnd int
}

type worldRefreshResult struct {
	added, updated, processed int
	failure                   error
	canceled                  bool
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
	baseline := models.SnapshotWorldRefreshBaseline(world)
	world = cloneWorldForRefresh(world)
	model := cmp.Or(strings.TrimSpace(a.settings.SummaryModel), provider.ResolvedModel())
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
		manuscript, err := snapshotManuscript(st, projectID, editorSnapshot, window)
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
			resetWorldAnalysisState(&world)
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
		result := runWorldRefreshChunks(worldRefreshJob{
			ctx:                   refreshCtx,
			client:                client,
			request:               &request,
			world:                 &world,
			manuscript:            manuscript,
			chunks:                chunks,
			totalRunes:            totalRunes,
			sourceHash:            sourceHash,
			worldBuildInstruction: worldBuildInstruction,
			onProgress: func(done, total int) {
				a.Update(func() {
					if a.session != s || !a.worldTask.current(run) {
						return
					}
					a.worldRefresh = fmt.Sprintf("正在刷新世界 %d/%d…", done, total)
					a.Invalidate()
				})
			},
		})
		a.finishWorldRefresh(s, run, baseline, world, result, len(chunks), started)
	}()
}

func cloneWorldForRefresh(world models.WorldBook) models.WorldBook {
	world.Characters = slices.Clone(world.Characters)
	world.AnalysisSegments = slices.Clone(world.AnalysisSegments)
	world.CompletedAnalysisSegments = slices.Clone(world.CompletedAnalysisSegments)
	for i := range world.Characters {
		world.Characters[i].Aliases = slices.Clone(world.Characters[i].Aliases)
	}
	return world
}

func resetWorldAnalysisState(world *models.WorldBook) {
	world.AnalysisSegments = []models.CharacterAnalysisSegment{}
	world.CompletedAnalysisSegments = []int{}
	world.AnalysisSegmentCount = 0
	world.AnalysisMergedCards = []models.CharacterCard{}
	world.AnalysisMergedDraft = nil
	world.AnalysisWorldRefreshComplete = false
	world.RefreshedUpTo = 0
}

func (a *App) finishWorldRefresh(
	s *Session,
	run uint64,
	baseline models.WorldRefreshBaseline,
	nextWorld models.WorldBook,
	result worldRefreshResult,
	chunkCount int,
	started time.Time,
) {
	a.runOnUI(func() {
		if a.session != s || !a.worldTask.current(run) {
			return
		}
		if result.processed > 0 {
			summary := fmt.Sprintf("将从正文提取的设定写入世界书（新增 %d 项、更新 %d 项），是否批准？", result.added, result.updated)
			a.requestAgentApproval(agentApprovalWorld, summary, func() {
				if a.session != s {
					return
				}
				models.MergeWorldRefreshSnapshot(&s.Payload.World, nextWorld, baseline)
				s.SaveNow(a)
			})
		}
		a.worldTask.finish(run)
		a.worldRefresh = ""
		a.worldTaskLabel = ""
		a.Invalidate()
		if result.canceled {
			a.Toast("已停止刷新")
			return
		}
		if result.failure != nil {
			a.recordDiagnostic(models.DiagnosticEvent{
				Operation: "world_refresh",
				Stage:     "extract",
				Result:    "error",
				Failure:   result.failure.Error(),
				Completed: result.processed,
				Total:     chunkCount,
				ElapsedMs: time.Since(started).Milliseconds(),
			})
			a.Toast(result.failure.Error())
			return
		}
		if result.processed == 0 {
			a.Toast("当前正文已完成世界刷新。")
			return
		}
		a.recordDiagnostic(models.DiagnosticEvent{
			Operation: "world_refresh",
			Stage:     "complete",
			Result:    "ok",
			Completed: result.processed,
			Total:     chunkCount,
			ElapsedMs: time.Since(started).Milliseconds(),
		})
		a.Toast(worldRefreshSummary(result.added, result.updated))
	})
}

type worldRefreshJob struct {
	ctx                   context.Context
	client                llm.Client
	request               *llm.Request
	world                 *models.WorldBook
	manuscript            string
	chunks                []worldChunk
	totalRunes            int
	sourceHash            string
	worldBuildInstruction string
	onProgress            func(done, total int)
}

// runWorldRefreshChunks runs the planned chunks against the provider without
// touching UI state; progress is reported through onProgress so the caller
// owns every update and approval step.
func runWorldRefreshChunks(job worldRefreshJob) worldRefreshResult {
	var result worldRefreshResult
	for i, chunk := range job.chunks {
		if job.ctx.Err() != nil {
			result.canceled = true
			break
		}
		if job.onProgress != nil {
			job.onProgress(i+1, len(job.chunks))
		}
		segment := &prompts.Segment{Index: i + 1, Total: len(job.chunks), Start: chunk.start + 1, End: chunk.end}
		job.request.Messages = prompts.WorldRefreshMessages(
			job.world.Characters, job.world.StyleTemplate, chunk.textFrom(job.manuscript),
			len(job.world.Characters) > 0, false, segment, "",
			job.worldBuildInstruction,
		)
		chunkCtx, cancel := context.WithTimeout(job.ctx, 180*time.Second)
		raw, err := job.client.Complete(chunkCtx, *job.request)
		cancel()
		if err != nil {
			if job.ctx.Err() != nil {
				result.canceled = true
			} else {
				result.failure = fmt.Errorf("世界刷新请求失败：%w", err)
			}
			break
		}
		payload, parseErr := parseWorldRefresh(raw)
		if parseErr != nil {
			result.failure = fmt.Errorf("世界刷新解析失败：%w", parseErr)
			break
		}
		chunkAdded, chunkUpdated := models.MergeWorldRefresh(job.world, payload)
		result.added += chunkAdded
		result.updated += chunkUpdated
		result.processed++
		segmentIndex := len(job.world.AnalysisSegments)
		job.world.AnalysisSegments = append(job.world.AnalysisSegments, models.CharacterAnalysisSegment{
			Index: segmentIndex, StartCodePoint: chunk.start, EndCodePoint: chunk.end,
		})
		job.world.CompletedAnalysisSegments = appendUnique(job.world.CompletedAnalysisSegments, segmentIndex)
		job.world.AnalysisSegmentCount = len(job.world.AnalysisSegments)
		job.world.AnalysisSourceCodePointCount = job.totalRunes
		job.world.AnalysisWorldRefreshComplete = chunk.end >= job.totalRunes
		job.world.RefreshedUpTo = chunk.end
		job.world.AnalysisSourceHash = job.sourceHash
		now := models.Now()
		job.world.LastRefreshedAt = &now
	}
	return result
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
	return worldRefreshWindowFor(worldRefreshWindowParams{
		settings:      a.settings,
		contextWindow: a.settings.ContextWindowTokens,
		model:         model,
		characters:    characters,
		styleTemplate: styleTemplate,
		instruction:   instruction,
	})
}

type worldRefreshWindowParams struct {
	settings      models.AppSettings
	contextWindow int
	model         string
	characters    []models.CharacterCard
	styleTemplate string
	instruction   string
}

func worldRefreshWindowFor(params worldRefreshWindowParams) (int, int, error) {
	budget, err := llm.MakeBudget(params.settings, params.model, params.contextWindow)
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
		params.characters, params.styleTemplate, "", len(params.characters) > 0, false, nil, "", params.instruction,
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
func parseWorldRefresh(raw string) (models.WorldRefreshPayload, error) {
	raw = strings.TrimSpace(raw)
	if strings.EqualFold(raw, prompts.NoAdditionsMarker) {
		return models.WorldRefreshPayload{NoAdditions: true}, nil
	}
	stripped := stripJSONFence(raw)
	if strings.HasPrefix(stripped, "[") {
		var cards []models.WorldRefreshCharacter
		if err := json.Unmarshal([]byte(stripped), &cards); err != nil {
			return models.WorldRefreshPayload{}, err
		}
		return models.WorldRefreshPayload{Characters: cards}, nil
	}
	object, ok := extractFirstJSONObject(raw)
	if !ok {
		return models.WorldRefreshPayload{}, fmt.Errorf("响应里没有 JSON 对象")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(object), &fields); err != nil {
		return models.WorldRefreshPayload{}, err
	}
	known := false
	for _, key := range []string{"characters", "characters_list", "style_notes", "styleNotes", "plot_events", "plotEvents"} {
		if _, ok := fields[key]; ok {
			known = true
			break
		}
	}
	if !known {
		return models.WorldRefreshPayload{}, fmt.Errorf("响应里没有 characters / style_notes / plot_events")
	}
	var payload models.WorldRefreshPayload
	if err := json.Unmarshal([]byte(object), &payload); err != nil {
		return models.WorldRefreshPayload{}, err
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

func isNoAdditions(text string) bool {
	return strings.Contains(strings.ToUpper(text), prompts.NoAdditionsMarker)
}
