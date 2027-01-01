package workflow

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// MaxWorldRefreshChunks caps the number of manuscript chunks sent in one world
// refresh run to avoid runaway token spend on very large books.
const MaxWorldRefreshChunks = 256

// LongTextPrefixThreshold triggers long-text prefix mode when a manuscript
// reaches or exceeds 500,000 runes.
const LongTextPrefixThreshold = 500_000

// LongTextMaxCardRunes caps the existing character-card rune deduction in
// long-text prefix mode.
const LongTextMaxCardRunes = 6000

// LongTextReserveRunes reserves budget headroom for prompt instructions and
// output in long-text prefix mode.
const LongTextReserveRunes = 4096

// DefaultWorldRefreshOverlapTokens is the v0.8.405 target chunk overlap in
// tokens before converting to runes.
const DefaultWorldRefreshOverlapTokens = 96

// Chunk describes a planned slice of a manuscript in both code point offsets
// and UTF-8 byte offsets.
type Chunk struct {
	Start, End         int
	ByteStart, ByteEnd int
}

// TextFrom slices the source by byte offsets, so a planned chunk shares the
// manuscript's storage instead of copying every chunk up front.
func (c Chunk) TextFrom(source string) string {
	if c.ByteStart < 0 || c.ByteEnd > len(source) || c.ByteStart > c.ByteEnd {
		return ""
	}
	return source[c.ByteStart:c.ByteEnd]
}

// WindowParams carries the inputs needed to derive chunk and overlap sizes
// from the active provider's effective input budget.
type WindowParams struct {
	Settings      models.AppSettings
	ContextWindow int
	Model         string
	Characters    []models.CharacterCard
	StyleTemplate string
	Instruction   string
}

// WindowSize derives the chunk size from the effective input budget, not from
// a fixed character count. The prompt overhead is measured with the current
// character baseline, so a large world book also shrinks the chunks.
func WindowSize(params WindowParams) (chunkRunes, overlapRunes int, err error) {
	budget, err := llm.MakeBudget(params.Settings, params.Model, params.ContextWindow)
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
		params.Characters, params.StyleTemplate, "", len(params.Characters) > 0, false, nil, "", params.Instruction,
	))
	if params.ContextWindow > 0 {
		chunkTokens := min(max(min(4000, int(float64(target)*0.2)), 256), 4000)
		size := max(chunkTokens*5/6, 200)
		overlap := max(DefaultWorldRefreshOverlapTokens*5/6, 1)
		if overlap >= size/2 {
			overlap = size / 4
		}
		return size, overlap, nil
	}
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

// PlanChunks plans chunks by code point offset while slicing the source lazily
// by byte range. Cuts land on the last newline in the final quarter of a chunk
// when possible, and overlap keeps a name or sentence on a boundary intact for
// the next request.
func PlanChunks(text string, start, size, overlap int) []Chunk {
	start = max(start, 0)
	size = max(size, 1000)
	overlap = max(overlap, 0)
	if overlap >= size/2 {
		overlap = size / 4
	}
	totalRunes := utf8.RuneCountInString(text)
	if start >= totalRunes {
		return nil
	}
	posByte := byteOffsetForRuneIndex(text, start)
	var chunks []Chunk
	for pos := start; pos < totalRunes; {
		end, endByte := chunkEnd(text, pos, posByte, size, totalRunes)
		chunks = append(chunks, Chunk{
			Start: pos, End: end, ByteStart: posByte, ByteEnd: endByte,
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

func chunkEnd(text string, start, startByte, size, totalRunes int) (int, int) {
	limit := min(start+size, totalRunes)
	quarter := start + size*3/4
	bytePos := startByte
	lastNewlineByte, lastNewlineCP := -1, -1
	for cp := start; cp < limit; cp++ {
		r, width := utf8.DecodeRuneInString(text[bytePos:])
		if r == '\n' && cp >= quarter {
			lastNewlineByte, lastNewlineCP = bytePos, cp
		}
		bytePos += width
	}
	if limit < totalRunes && lastNewlineByte >= 0 {
		return lastNewlineCP + 1, lastNewlineByte + 1
	}
	return limit, bytePos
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

// ParseWorldRefresh accepts the compact object, the characters_list alias and
// a top-level card array. Empty character arrays are valid and mean that this
// chunk added nobody.
func ParseWorldRefresh(raw string) (models.WorldRefreshPayload, error) {
	raw = strings.TrimSpace(raw)
	if strings.EqualFold(raw, prompts.NoAdditionsMarker) {
		return models.WorldRefreshPayload{NoAdditions: true}, nil
	}
	stripped := StripJSONFence(raw)
	if strings.HasPrefix(stripped, "[") {
		var cards []models.WorldRefreshCharacter
		if err := json.Unmarshal([]byte(stripped), &cards); err != nil {
			return models.WorldRefreshPayload{}, err
		}
		return models.WorldRefreshPayload{Characters: cards}, nil
	}
	object, ok := ExtractFirstJSONObject(raw)
	if !ok {
		return models.WorldRefreshPayload{}, errors.New("响应里没有 JSON 对象")
	}
	if err := validateWorldRefreshObject(object); err != nil {
		return models.WorldRefreshPayload{}, err
	}
	var payload models.WorldRefreshPayload
	if err := json.Unmarshal([]byte(object), &payload); err != nil {
		return models.WorldRefreshPayload{}, err
	}
	if len(payload.Characters) == 0 {
		payload.Characters = payload.Characters2
	}
	payload.StyleNotes = cmp.Or(payload.StyleNotes, payload.StyleNotes2)
	payload.PlotEvents = cmp.Or(payload.PlotEvents, payload.PlotEvents2)
	if IsNoAdditions(string(payload.StyleNotes)) {
		payload.StyleNotes = ""
	}
	if IsNoAdditions(string(payload.PlotEvents)) {
		payload.PlotEvents = ""
	}
	return payload, nil
}

func validateWorldRefreshObject(object string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(object), &fields); err != nil {
		return err
	}
	for _, key := range []string{
		"characters", "characters_list",
		"relations", "events", "techniques", "promises", "unresolved",
		"style_notes", "styleNotes", "plot_events", "plotEvents",
	} {
		if _, ok := fields[key]; ok {
			return nil
		}
	}
	return errors.New("响应里没有 characters / style_notes / plot_events")
}

// ResetWorldAnalysisState clears incremental world refresh tracking fields so
// a changed manuscript is analyzed from the beginning.
func ResetWorldAnalysisState(world *models.WorldBook) {
	world.AnalysisSegments = []models.CharacterAnalysisSegment{}
	world.CompletedAnalysisSegments = []int{}
	world.AnalysisSegmentCount = 0
	world.AnalysisMergedCards = []models.CharacterCard{}
	world.AnalysisMergedDraft = nil
	world.AnalysisWorldRefreshComplete = false
	world.RefreshedUpTo = 0
}

// WorldRefreshJob configures a single incremental world refresh run over
// pre-planned manuscript chunks.
type WorldRefreshJob struct {
	Ctx                   context.Context
	Client                llm.Client
	Request               llm.Request
	World                 *models.WorldBook
	Manuscript            string
	Chunks                []Chunk
	TotalRunes            int
	SourceHash            string
	WorldBuildInstruction string
	OnProgress            func(done, total int)
}

// WorldRefreshResult summarizes the outcome of RunWorldRefreshChunks.
type WorldRefreshResult struct {
	Added, Updated, Processed int
	AnalyzedRunes             int
	PrefixLimited             bool
	StatusNote                string
	Failure                   error
	Canceled                  bool
}

// ComputeLongTextPrefixBudget returns the manuscript rune budget for >=500k
// prefix mode after deducting existing character card runes (capped at 6000)
// and the 4096-rune reserve.
func ComputeLongTextPrefixBudget(cards []models.CharacterCard, contextBudgetRunes int) int {
	if contextBudgetRunes <= 0 {
		contextBudgetRunes = 100_000
	}
	cardRunes := 0
	for _, c := range cards {
		cardRunes += utf8.RuneCountInString(c.Name) +
			utf8.RuneCountInString(c.Identity) +
			utf8.RuneCountInString(c.Personality) +
			utf8.RuneCountInString(c.Voice) +
			utf8.RuneCountInString(c.Goals) +
			utf8.RuneCountInString(c.Boundaries) +
			utf8.RuneCountInString(c.PersonalMemory) +
			utf8.RuneCountInString(c.RelationshipAttitudes)
		if cardRunes >= LongTextMaxCardRunes {
			cardRunes = LongTextMaxCardRunes
			break
		}
	}
	return max(contextBudgetRunes-cardRunes-LongTextReserveRunes, 1000)
}

// RunWorldRefreshChunks runs the planned chunks against the provider without
// touching UI state; progress is reported through OnProgress so the caller
// owns every update and approval step.
func RunWorldRefreshChunks(job WorldRefreshJob) WorldRefreshResult {
	plan := planWorldRefreshChunks(job)
	result := WorldRefreshResult{
		PrefixLimited: plan.prefixLimited,
		AnalyzedRunes: plan.analyzedRunes,
		StatusNote:    plan.statusNote,
	}
	chunkJob := job
	chunkJob.Manuscript = plan.manuscript
	runWorldRefreshChunkLoop(chunkJob, plan.chunks, &result)
	finalizeWorldRefreshCharacters(job, &result)
	return result
}

type worldRefreshPlan struct {
	manuscript    string
	chunks        []Chunk
	prefixLimited bool
	analyzedRunes int
	statusNote    string
}

func planWorldRefreshChunks(job WorldRefreshJob) worldRefreshPlan {
	plan := worldRefreshPlan{manuscript: job.Manuscript, chunks: job.Chunks}
	totalRunes := utf8.RuneCountInString(plan.manuscript)
	if totalRunes >= LongTextPrefixThreshold {
		applyWorldRefreshPrefixLimit(&plan, job.World, totalRunes)
	}
	if len(plan.chunks) > MaxWorldRefreshChunks {
		plan.chunks = plan.chunks[:MaxWorldRefreshChunks]
	}
	return plan
}

func applyWorldRefreshPrefixLimit(plan *worldRefreshPlan, world *models.WorldBook, totalRunes int) {
	var cards []models.CharacterCard
	if world != nil {
		cards = world.Characters
	}
	prefixBudget := ComputeLongTextPrefixBudget(cards, 0)
	if prefixBudget >= totalRunes {
		return
	}
	cutByte := byteOffsetForRuneIndex(plan.manuscript, prefixBudget)
	if nl := strings.LastIndexByte(plan.manuscript[:cutByte], '\n'); nl > cutByte/2 {
		cutByte = nl + 1
	}
	plan.manuscript = plan.manuscript[:cutByte]
	analyzed := utf8.RuneCountInString(plan.manuscript)
	plan.prefixLimited = true
	plan.analyzedRunes = analyzed
	plan.statusNote = fmt.Sprintf("已分析正文前 %d 字，其余未分析", analyzed)
	plan.chunks = limitChunksToAnalyzed(plan.chunks, analyzed, len(plan.manuscript))
}

func limitChunksToAnalyzed(chunks []Chunk, analyzed, byteLen int) []Chunk {
	filtered := make([]Chunk, 0, len(chunks))
	for _, ch := range chunks {
		if ch.Start >= analyzed {
			break
		}
		if ch.End > analyzed {
			ch.End = analyzed
			ch.ByteEnd = byteLen
		}
		filtered = append(filtered, ch)
	}
	return filtered
}

func runWorldRefreshChunkLoop(job WorldRefreshJob, chunks []Chunk, result *WorldRefreshResult) {
	for i, chunk := range chunks {
		if job.Ctx.Err() != nil {
			result.Canceled = true
			return
		}
		if job.OnProgress != nil {
			job.OnProgress(i+1, len(chunks))
		}
		if !processWorldRefreshChunk(job, i, chunk, len(chunks), result) {
			return
		}
	}
}

func processWorldRefreshChunk(job WorldRefreshJob, index int, chunk Chunk, total int, result *WorldRefreshResult) bool {
	raw, err := completeWorldRefreshChunk(job, index, chunk, total)
	if err != nil {
		if job.Ctx.Err() != nil {
			result.Canceled = true
		} else {
			result.Failure = fmt.Errorf("世界刷新请求失败：%w", err)
		}
		return false
	}
	payload, parseErr := ParseWorldRefresh(raw)
	if parseErr != nil {
		result.Failure = fmt.Errorf("世界刷新解析失败：%w", parseErr)
		return false
	}
	chunkAdded, chunkUpdated := models.MergeWorldRefresh(job.World, payload)
	result.Added += chunkAdded
	result.Updated += chunkUpdated
	result.Processed++
	recordWorldRefreshSegment(job.World, chunk, job.TotalRunes, job.SourceHash)
	return true
}

func finalizeWorldRefreshCharacters(job WorldRefreshJob, result *WorldRefreshResult) {
	if result.Canceled || result.Failure != nil || job.World == nil || len(job.World.Characters) < 2 {
		return
	}
	job.World.Characters = models.MergeConnectedCharacters(job.World.Characters)
	if (result.Added > 0 || result.Updated > 0) && len(job.World.Characters) >= 2 && job.Client != nil {
		dedupeWorldCharacters(job.Ctx, job.Client, job.Request, job.World)
	}
}

func completeWorldRefreshChunk(job WorldRefreshJob, index int, chunk Chunk, total int) (string, error) {
	segment := &prompts.Segment{Index: index + 1, Total: total, Start: chunk.Start + 1, End: chunk.End}
	req := job.Request
	req.Messages = prompts.WorldRefreshMessages(
		job.World.Characters, job.World.StyleTemplate, chunk.TextFrom(job.Manuscript),
		len(job.World.Characters) > 0, false, segment, "",
		job.WorldBuildInstruction,
	)
	chunkCtx, cancel := context.WithTimeout(job.Ctx, 180*time.Second)
	defer cancel()
	return job.Client.Complete(chunkCtx, req)
}

type dedupeGroup struct {
	CandidateIndexes []int    `json:"candidate_indexes"`
	ExistingID       string   `json:"existing_id"`
	CanonicalName    string   `json:"canonical_name"`
	Aliases          []string `json:"aliases"`
}

func dedupeWorldCharacters(ctx context.Context, client llm.Client, baseReq llm.Request, world *models.WorldBook) {
	if world == nil || len(world.Characters) < 2 {
		return
	}
	candidates := make([]string, len(world.Characters))
	existingNames := make([]string, len(world.Characters))
	for i, c := range world.Characters {
		label := strings.TrimSpace(c.Name)
		if len(c.Aliases) > 0 {
			label += "（别称：" + strings.Join(c.Aliases, "、") + "）"
		}
		candidates[i] = label
		existingNames[i] = c.ID + ": " + label
	}
	req := baseReq
	req.Messages = prompts.DedupeMessages(candidates, existingNames)
	dedupeCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	raw, err := client.Complete(dedupeCtx, req)
	if err != nil {
		return
	}
	obj, ok := ExtractFirstJSONObject(raw)
	if !ok {
		return
	}
	var resp struct {
		Groups []dedupeGroup `json:"groups"`
	}
	if err := json.Unmarshal([]byte(obj), &resp); err != nil || len(resp.Groups) == 0 {
		return
	}
	applyCharacterDedupeGroups(world, resp.Groups)
}

func applyCharacterDedupeGroups(world *models.WorldBook, groups []dedupeGroup) {
	remove := make([]bool, len(world.Characters))
	changed := false
	for _, group := range groups {
		if applyCharacterDedupeGroup(world, group, remove) {
			changed = true
		}
	}
	if !changed {
		return
	}
	merged := make([]models.CharacterCard, 0, len(world.Characters))
	for i, c := range world.Characters {
		if !remove[i] {
			merged = append(merged, c)
		}
	}
	world.Characters = merged
}

func applyCharacterDedupeGroup(world *models.WorldBook, group dedupeGroup, remove []bool) bool {
	if len(group.CandidateIndexes) < 2 {
		return false
	}
	validIdxs := validCharacterDedupeCandidates(world.Characters, group.CandidateIndexes, remove)
	if len(validIdxs) < 2 {
		return false
	}
	targetIdx := findCharacterDedupeTarget(world.Characters, group.ExistingID, remove)
	if targetIdx < 0 {
		targetIdx = validIdxs[0]
	}
	dst := &world.Characters[targetIdx]
	if len(group.Aliases) > 0 {
		dst.Aliases = models.MergeAliases(dst.Aliases, models.AliasesExceptName(group.Aliases, dst.Name))
	}
	changed := false
	for _, idx := range validIdxs {
		if idx == targetIdx {
			continue
		}
		mergeCharacterDedupeSource(dst, world.Characters[idx])
		remove[idx] = true
		changed = true
	}
	return changed
}

func findCharacterDedupeTarget(cards []models.CharacterCard, existingID string, remove []bool) int {
	if existingID == "" {
		return -1
	}
	for i, card := range cards {
		if card.ID == existingID && !remove[i] {
			return i
		}
	}
	return -1
}

func validCharacterDedupeCandidates(cards []models.CharacterCard, indexes []int, remove []bool) []int {
	valid := make([]int, 0, len(indexes))
	for _, idx := range indexes {
		if idx >= 0 && idx < len(cards) && !remove[idx] {
			valid = append(valid, idx)
		}
	}
	return valid
}

func mergeCharacterDedupeSource(dst *models.CharacterCard, src models.CharacterCard) {
	if src.Name != "" && src.Name != dst.Name {
		dst.Aliases = models.MergeAliases(dst.Aliases, []string{src.Name})
	}
	dst.Aliases = models.MergeAliases(dst.Aliases, models.AliasesExceptName(src.Aliases, dst.Name))
	dst.Identity = models.AppendWorldText(dst.Identity, src.Identity)
	dst.Personality = models.AppendWorldText(dst.Personality, src.Personality)
	dst.Voice = models.AppendWorldText(dst.Voice, src.Voice)
	dst.Goals = models.AppendWorldText(dst.Goals, src.Goals)
	dst.Boundaries = models.AppendWorldText(dst.Boundaries, src.Boundaries)
	dst.PersonalMemory = models.AppendWorldText(dst.PersonalMemory, src.PersonalMemory)
	dst.RelationshipAttitudes = models.AppendWorldText(dst.RelationshipAttitudes, src.RelationshipAttitudes)
}

func recordWorldRefreshSegment(world *models.WorldBook, chunk Chunk, totalRunes int, sourceHash string) {
	segmentIndex := len(world.AnalysisSegments)
	world.AnalysisSegments = append(world.AnalysisSegments, models.CharacterAnalysisSegment{
		Index: segmentIndex, StartCodePoint: chunk.Start, EndCodePoint: chunk.End,
	})
	if !slices.Contains(world.CompletedAnalysisSegments, segmentIndex) {
		world.CompletedAnalysisSegments = append(world.CompletedAnalysisSegments, segmentIndex)
	}
	world.AnalysisSegmentCount = len(world.AnalysisSegments)
	world.AnalysisSourceCodePointCount = totalRunes
	world.AnalysisWorldRefreshComplete = chunk.End >= totalRunes
	world.RefreshedUpTo = chunk.End
	world.AnalysisSourceHash = sourceHash
	now := models.Now()
	world.LastRefreshedAt = &now
}

// WorldRefreshSummary formats the user-facing completion message for a world
// refresh run.
func WorldRefreshSummary(added, updated int) string {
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
