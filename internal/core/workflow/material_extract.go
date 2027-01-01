package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf16"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// MaterialExtractMode selects the extraction target for RunMaterialExtract.
type MaterialExtractMode string

const (
	// MaterialExtractPlot extracts structured plot EventCards without
	// overwriting world.PlotOutline.
	MaterialExtractPlot MaterialExtractMode = "plot"
	// MaterialExtractImitation extracts transferable writing/style template
	// rules into world.StyleTemplate.
	MaterialExtractImitation MaterialExtractMode = "imitation"
)

const (
	// MaxMaterialExtractChunks caps the number of chunks in one material
	// extraction run.
	MaxMaterialExtractChunks = 256
	// MaterialChunkTargetTokens targets ~3000 tokens per chunk.
	MaterialChunkTargetTokens = 3000
	// MaterialExtractTemperature keeps extraction output deterministic.
	MaterialExtractTemperature = 0.2
	materialChunkRunes         = 2500
	materialChunkOverlapRunes  = 200
)

// MaterialExtractJob configures a standalone plot or imitation material
// extraction run over manuscript text.
type MaterialExtractJob struct {
	Ctx         context.Context
	Client      llm.Client
	Request     llm.Request
	Mode        MaterialExtractMode
	World       *models.WorldBook
	Manuscript  string
	Instruction string
	OnProgress  func(done, total int)
}

// MaterialExtractResult summarizes the outcome of RunMaterialExtract.
type MaterialExtractResult struct {
	AddedEvents int
	AddedRules  int
	Processed   int
	Skipped     int
	Canceled    bool
	Failure     error
}

// RunMaterialExtract chunks manuscript (~3000 tokens, max 256 chunks,
// temperature 0.2), invokes prompts.MaterialContract for plot or imitation
// extraction, records MaterialChunkHashes and MaterialSourceProgress per chunk,
// and updates world append-only without overwriting world.PlotOutline.
func RunMaterialExtract(job MaterialExtractJob) MaterialExtractResult {
	if job.World == nil || job.Client == nil || strings.TrimSpace(job.Manuscript) == "" {
		return MaterialExtractResult{}
	}
	if job.Mode != MaterialExtractPlot && job.Mode != MaterialExtractImitation {
		return MaterialExtractResult{Failure: fmt.Errorf("未知的素材提炼模式：%s", job.Mode)}
	}
	chunks := materialExtractChunks(job.Manuscript)
	if len(chunks) == 0 {
		return MaterialExtractResult{}
	}
	ensureMaterialWorldMaps(job.World)
	plot := job.Mode == MaterialExtractPlot
	contract := prompts.MaterialContract(plot, strings.TrimSpace(job.Instruction))
	run := materialExtractRun{
		job:        job,
		plot:       plot,
		chunks:     chunks,
		contract:   contract,
		promptHash: models.SHA256Hex(contract),
		modeKey:    string(job.Mode),
	}
	for i, chunk := range chunks {
		if run.job.Ctx.Err() != nil {
			run.res.Canceled = true
			break
		}
		if !run.processChunk(i, chunk) {
			break
		}
	}
	return run.res
}

type materialExtractRun struct {
	job        MaterialExtractJob
	res        MaterialExtractResult
	plot       bool
	chunks     []Chunk
	contract   string
	promptHash string
	modeKey    string
}

func materialExtractChunks(manuscript string) []Chunk {
	chunks := PlanChunks(manuscript, 0, materialChunkRunes, materialChunkOverlapRunes)
	if len(chunks) > MaxMaterialExtractChunks {
		chunks = chunks[:MaxMaterialExtractChunks]
	}
	return chunks
}

func ensureMaterialWorldMaps(world *models.WorldBook) {
	if world.MaterialChunkHashes == nil {
		world.MaterialChunkHashes = map[string]string{}
	}
	if world.MaterialSourceProgress == nil {
		world.MaterialSourceProgress = map[string]models.MaterialSourceProgress{}
	}
}

func (r *materialExtractRun) processChunk(index int, chunk Chunk) bool {
	if r.job.OnProgress != nil {
		r.job.OnProgress(index+1, len(r.chunks))
	}
	chunkText := chunk.TextFrom(r.job.Manuscript)
	chunkHash := models.SHA256Hex(r.modeKey + ":" + r.promptHash + ":" + chunkText)
	cacheKey := fmt.Sprintf("%s:%d:%d", r.modeKey, chunk.Start, chunk.End)
	if r.job.World.MaterialChunkHashes[cacheKey] == chunkHash {
		r.res.Skipped++
		return true
	}
	raw, ok := r.completeChunk(chunkText)
	if !ok {
		return false
	}
	if !r.applyChunkResult(raw) {
		return false
	}
	r.recordChunk(cacheKey, chunkHash, chunk)
	return true
}

func (r *materialExtractRun) completeChunk(chunkText string) (string, bool) {
	req := r.job.Request
	req.Stream = false
	req.Temperature = MaterialExtractTemperature
	req.MaxTokens = max(req.MaxTokens, MinCompletionTokens)
	req.FailOnLength = true
	req.Messages = buildMaterialExtractMessages(r.plot, r.contract, r.job.World, chunkText)
	chunkCtx, cancel := context.WithTimeout(r.job.Ctx, 180*time.Second)
	raw, err := r.job.Client.Complete(chunkCtx, req)
	cancel()
	if err != nil {
		if r.job.Ctx.Err() != nil {
			r.res.Canceled = true
		} else {
			r.res.Failure = fmt.Errorf("素材提炼请求失败：%w", err)
		}
		return "", false
	}
	return raw, true
}

func (r *materialExtractRun) applyChunkResult(raw string) bool {
	if !r.plot {
		r.res.AddedRules += mergeMaterialImitationRules(r.job.World, raw)
		return true
	}
	added, err := mergeMaterialPlotEvents(r.job.World, raw)
	if err != nil {
		r.res.Failure = fmt.Errorf("剧情事件卡解析失败：%w", err)
		return false
	}
	r.res.AddedEvents += added
	return true
}

func (r *materialExtractRun) recordChunk(cacheKey, chunkHash string, chunk Chunk) {
	r.job.World.MaterialChunkHashes[cacheKey] = chunkHash
	prefix := r.job.Manuscript[:chunk.ByteEnd]
	r.job.World.MaterialSourceProgress[r.modeKey] = models.MaterialSourceProgress{
		ProcessedUTF16: utf16Len(prefix),
		PrefixHash:     models.SHA256Hex(prefix),
		PromptHash:     r.promptHash,
	}
	r.res.Processed++
}

func buildMaterialExtractMessages(plot bool, contract string, world *models.WorldBook, chunkText string) []models.LLMMessage {
	systemBlocks := []prompts.PromptBlock{
		{
			Key:      "task:material-extract",
			Category: prompts.CategoryAgentPrompt,
			Title:    prompts.TaskOutputContractTitle,
			Body:     contract,
			Locked:   true,
		},
	}
	baseline := ""
	if plot {
		var lines []string
		for _, ev := range world.Events {
			if title := strings.TrimSpace(ev.Title); title != "" {
				lines = append(lines, "- "+title)
			}
		}
		baseline = strings.Join(lines, "\n")
	} else {
		baseline = strings.TrimSpace(world.StyleTemplate)
	}
	userBlocks := make([]prompts.PromptBlock, 0, 2)
	if baseline != "" {
		userBlocks = append(userBlocks, prompts.PromptBlock{
			Category: prompts.CategoryWorldbook,
			Title:    prompts.MaterialBaselineTitle(plot),
			Body:     baseline,
			Locked:   true,
		})
	}
	userBlocks = append(userBlocks, prompts.PromptBlock{
		Category: prompts.CategoryAuthoritativeBody,
		Title:    prompts.MaterialBodyTitle,
		Body:     chunkText,
		Locked:   true,
	})
	userContent := prompts.SystemPrompt(userBlocks) + "\n\n" + prompts.IncrementalMaterialUserMessage(plot)
	return []models.LLMMessage{
		models.SystemMessage(prompts.SystemPrompt(systemBlocks)),
		models.UserMessage(userContent),
	}
}

type materialEventWire struct {
	Title       string   `json:"title"`
	Scene       string   `json:"scene"`
	Characters  []string `json:"characters"`
	Cause       string   `json:"cause"`
	Development string   `json:"development"`
	Consequence string   `json:"consequence"`
}

func mergeMaterialPlotEvents(world *models.WorldBook, raw string) (int, error) {
	stripped := StripJSONFence(strings.TrimSpace(raw))
	if IsNoAdditions(stripped) {
		return 0, nil
	}
	items, err := decodeMaterialEventItems(stripped)
	if err != nil {
		return 0, err
	}
	existing := materialEventIndex(world.Events)
	added := 0
	for _, item := range items {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		if idx, ok := existing[title]; ok {
			mergeMaterialEvent(&world.Events[idx], item)
			continue
		}
		existing[title] = len(world.Events)
		world.Events = append(world.Events, newMaterialEvent(item))
		added++
	}
	return added, nil
}

func decodeMaterialEventItems(stripped string) ([]materialEventWire, error) {
	start := strings.IndexByte(stripped, '[')
	end := strings.LastIndexByte(stripped, ']')
	if start < 0 || end < start {
		return nil, errors.New("响应里没有事件 JSON 数组")
	}
	var items []materialEventWire
	if err := json.Unmarshal([]byte(stripped[start:end+1]), &items); err != nil {
		return nil, err
	}
	return items, nil
}

func materialEventIndex(events []models.EventCard) map[string]int {
	existing := make(map[string]int, len(events))
	for i, ev := range events {
		if title := strings.TrimSpace(ev.Title); title != "" {
			existing[title] = i
		}
	}
	return existing
}

func mergeMaterialEvent(dst *models.EventCard, item materialEventWire) {
	dst.Scene = models.AppendWorldText(dst.Scene, item.Scene)
	dst.Cause = models.AppendWorldText(dst.Cause, item.Cause)
	dst.Development = models.AppendWorldText(dst.Development, item.Development)
	dst.Consequence = models.AppendWorldText(dst.Consequence, item.Consequence)
	appendMaterialEventCharacters(dst, item.Characters)
}

func newMaterialEvent(item materialEventWire) models.EventCard {
	ev := models.NewEventCard(strings.TrimSpace(item.Title))
	ev.Scene = strings.TrimSpace(item.Scene)
	ev.Cause = strings.TrimSpace(item.Cause)
	ev.Development = strings.TrimSpace(item.Development)
	ev.Consequence = strings.TrimSpace(item.Consequence)
	appendMaterialEventCharacters(&ev, item.Characters)
	return ev
}

func appendMaterialEventCharacters(dst *models.EventCard, names []string) {
	for _, name := range names {
		if trimmed := strings.TrimSpace(name); trimmed != "" && !slices.Contains(dst.Characters, trimmed) {
			dst.Characters = append(dst.Characters, trimmed)
		}
	}
}

func mergeMaterialImitationRules(world *models.WorldBook, raw string) int {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.EqualFold(trimmed, prompts.NoAdditionsMarker) {
		return 0
	}
	existing := strings.TrimSpace(world.StyleTemplate)
	seen := make(map[string]struct{})
	for line := range strings.Lines(existing) {
		if t := strings.TrimSpace(line); t != "" {
			seen[t] = struct{}{}
		}
	}
	var additions []string
	for line := range strings.Lines(trimmed) {
		t := strings.TrimSpace(line)
		if t == "" || IsNoAdditions(t) {
			continue
		}
		if _, dup := seen[t]; dup {
			continue
		}
		seen[t] = struct{}{}
		additions = append(additions, t)
	}
	if len(additions) == 0 {
		return 0
	}
	joined := strings.Join(additions, "\n")
	if existing == "" {
		world.StyleTemplate = joined
	} else {
		world.StyleTemplate = existing + "\n" + joined
	}
	return len(additions)
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}
