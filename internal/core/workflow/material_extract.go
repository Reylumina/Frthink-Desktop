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
	var res MaterialExtractResult
	if job.World == nil || job.Client == nil || strings.TrimSpace(job.Manuscript) == "" {
		return res
	}
	if job.Mode != MaterialExtractPlot && job.Mode != MaterialExtractImitation {
		res.Failure = fmt.Errorf("未知的素材提炼模式：%s", job.Mode)
		return res
	}
	plot := job.Mode == MaterialExtractPlot
	chunks := PlanChunks(job.Manuscript, 0, materialChunkRunes, materialChunkOverlapRunes)
	if len(chunks) > MaxMaterialExtractChunks {
		chunks = chunks[:MaxMaterialExtractChunks]
	}
	if len(chunks) == 0 {
		return res
	}

	if job.World.MaterialChunkHashes == nil {
		job.World.MaterialChunkHashes = map[string]string{}
	}
	if job.World.MaterialSourceProgress == nil {
		job.World.MaterialSourceProgress = map[string]models.MaterialSourceProgress{}
	}

	contract := prompts.MaterialContract(plot, strings.TrimSpace(job.Instruction))
	promptHash := SHA256Hex(contract)
	modeKey := string(job.Mode)

	for i, chunk := range chunks {
		if job.Ctx.Err() != nil {
			res.Canceled = true
			break
		}
		if job.OnProgress != nil {
			job.OnProgress(i+1, len(chunks))
		}
		chunkText := chunk.TextFrom(job.Manuscript)
		chunkHash := SHA256Hex(modeKey + ":" + promptHash + ":" + chunkText)
		cacheKey := fmt.Sprintf("%s:%d:%d", modeKey, chunk.Start, chunk.End)
		if job.World.MaterialChunkHashes[cacheKey] == chunkHash {
			res.Skipped++
			continue
		}

		req := job.Request
		req.Stream = false
		req.Temperature = MaterialExtractTemperature
		req.MaxTokens = max(req.MaxTokens, MinCompletionTokens)
		req.FailOnLength = true
		req.Messages = buildMaterialExtractMessages(plot, contract, job.World, chunkText)

		chunkCtx, cancel := context.WithTimeout(job.Ctx, 180*time.Second)
		raw, err := job.Client.Complete(chunkCtx, req)
		cancel()
		if err != nil {
			if job.Ctx.Err() != nil {
				res.Canceled = true
			} else {
				res.Failure = fmt.Errorf("素材提炼请求失败：%w", err)
			}
			break
		}

		if plot {
			added, parseErr := mergeMaterialPlotEvents(job.World, raw)
			if parseErr != nil {
				res.Failure = fmt.Errorf("剧情事件卡解析失败：%w", parseErr)
				break
			}
			res.AddedEvents += added
		} else {
			res.AddedRules += mergeMaterialImitationRules(job.World, raw)
		}

		job.World.MaterialChunkHashes[cacheKey] = chunkHash
		prefix := job.Manuscript[:chunk.ByteEnd]
		job.World.MaterialSourceProgress[modeKey] = models.MaterialSourceProgress{
			ProcessedUTF16: utf16Len(prefix),
			PrefixHash:     SHA256Hex(prefix),
			PromptHash:     promptHash,
		}
		res.Processed++
	}
	return res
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
	start := strings.IndexByte(stripped, '[')
	end := strings.LastIndexByte(stripped, ']')
	if start < 0 || end < start {
		return 0, errors.New("响应里没有事件 JSON 数组")
	}
	var items []materialEventWire
	if err := json.Unmarshal([]byte(stripped[start:end+1]), &items); err != nil {
		return 0, err
	}
	existing := make(map[string]int, len(world.Events))
	for i, ev := range world.Events {
		if title := strings.TrimSpace(ev.Title); title != "" {
			existing[title] = i
		}
	}
	added := 0
	for _, item := range items {
		title := strings.TrimSpace(item.Title)
		if title == "" {
			continue
		}
		if idx, ok := existing[title]; ok {
			dst := &world.Events[idx]
			dst.Scene = models.AppendWorldText(dst.Scene, item.Scene)
			dst.Cause = models.AppendWorldText(dst.Cause, item.Cause)
			dst.Development = models.AppendWorldText(dst.Development, item.Development)
			dst.Consequence = models.AppendWorldText(dst.Consequence, item.Consequence)
			for _, name := range item.Characters {
				if trimmed := strings.TrimSpace(name); trimmed != "" && !slices.Contains(dst.Characters, trimmed) {
					dst.Characters = append(dst.Characters, trimmed)
				}
			}
			continue
		}
		ev := models.NewEventCard(title)
		ev.Scene = strings.TrimSpace(item.Scene)
		ev.Cause = strings.TrimSpace(item.Cause)
		ev.Development = strings.TrimSpace(item.Development)
		ev.Consequence = strings.TrimSpace(item.Consequence)
		for _, name := range item.Characters {
			if trimmed := strings.TrimSpace(name); trimmed != "" && !slices.Contains(ev.Characters, trimmed) {
				ev.Characters = append(ev.Characters, trimmed)
			}
		}
		existing[title] = len(world.Events)
		world.Events = append(world.Events, ev)
		added++
	}
	return added, nil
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
