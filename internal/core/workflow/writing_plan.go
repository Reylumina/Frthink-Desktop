package workflow

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

const (
	writingPlanGenerateInstruction = "根据创作目标、世界设定和正文末尾规划本章后续，禁止重复已写内容。仅输出 JSON 对象，含 title、goal、stages。stages 为 2 至 20 个阶段（默认 4 个），每项含 title、outline（具体动作、转折与停笔点）、wordSharePercent（5 至 80 的整数，合计 100）。不写正文。"
	writingPlanPatchInstruction    = "只按用户修改意见对原计划做局部修补，未提及的阶段尽量保持原样，不得推倒重写或丢失其他阶段。保持阶段数量、编号、顺序和总字数，字数占比为 5 至 80 的整数，合计 100。仅输出同结构 JSON，包含全部阶段，不写正文。"
	writingPlanTailRunes           = 5000
	writingPlanPrevOutlineTail     = 800
	writingPlanWorldContextRunes   = 4000
	writingPlanTitleFallbackRunes  = 36
	writingPlanTemperature         = 0.2
	writingPlanMaxTokens           = 16384
)

// WritingPlanInput bundles the manuscript, world cast, and saved plans used to
// build generate and patch prompts per v0.8.405 §2.3 & §2.4.1.
type WritingPlanInput struct {
	SystemPrefix     string
	WorldContext     string
	Goal             string
	TotalTargetWords int
	Manuscript       string
	Plans            []models.WritingPlan
	Characters       []models.CharacterCard
	SourceMessageID  string
}

// WritingPlanMessages builds system and user messages for creating
// a new writing plan from scratch.
func WritingPlanMessages(in WritingPlanInput) []models.LLMMessage {
	total := in.TotalTargetWords
	if total <= 0 {
		total = models.WritingPlanDefaultTargetWords
	}
	goal := strings.TrimSpace(in.Goal)
	sys := joinPromptLines(in.SystemPrefix, writingPlanGenerateInstruction)
	ctxBlock := buildWritingPlanContextBlock(in.WorldContext, in.Plans, "", in.Characters, goal)
	tail := textutil.TailRunes(in.Manuscript, writingPlanTailRunes)
	user := fmt.Sprintf("目标字数：%d\n创作目标：%s\n%s正文末尾：\n%s\n", total, goal, ctxBlock, tail)
	return []models.LLMMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: user},
	}
}

// WritingPlanPatchMessages builds system and user messages for patching an
// existing writing plan in place according to revisionNote.
func WritingPlanPatchMessages(in WritingPlanInput, existing models.WritingPlan, revisionNote string) []models.LLMMessage {
	goal := cmp.Or(strings.TrimSpace(in.Goal), strings.TrimSpace(existing.Goal))
	sys := joinPromptLines(in.SystemPrefix, writingPlanPatchInstruction)
	ctxBlock := buildWritingPlanContextBlock(in.WorldContext, in.Plans, existing.ID, in.Characters, revisionNote+"\n"+goal)
	tail := textutil.TailRunes(in.Manuscript, writingPlanTailRunes)
	formatted := formatWritingPlanForPatch(existing)
	user := fmt.Sprintf("%s\n原计划：\n%s\n用户修改意见：\n%s\n%s\n正文末尾：\n%s",
		writingPlanPatchInstruction, formatted, strings.TrimSpace(revisionNote), ctxBlock, tail)
	return []models.LLMMessage{
		{Role: "system", Content: sys},
		{Role: "user", Content: user},
	}
}

// WritingPlanRequestParams returns the v0.8.405 LLM parameters for plan calls.
func WritingPlanRequestParams(model string, messages []models.LLMMessage) llm.Request {
	req := llm.NewRequest(model, messages)
	req.Temperature = writingPlanTemperature
	req.MaxTokens = writingPlanMaxTokens
	return req
}

func joinPromptLines(prefix, tail string) string {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return tail
	}
	return prefix + "\n" + tail
}

func formatWritingPlanForPatch(plan models.WritingPlan) string {
	type patchStage struct {
		Number           int    `json:"number"`
		Title            string `json:"title"`
		Outline          string `json:"outline"`
		WordSharePercent int    `json:"wordSharePercent"`
	}
	type patchPayload struct {
		Title            string       `json:"title"`
		Goal             string       `json:"goal"`
		TotalTargetWords int          `json:"totalTargetWords"`
		Stages           []patchStage `json:"stages"`
	}
	stages := make([]patchStage, 0, len(plan.Stages))
	for i, s := range plan.Stages {
		stages = append(stages, patchStage{
			Number:           i + 1,
			Title:            s.Title,
			Outline:          s.Outline,
			WordSharePercent: s.WordSharePercent,
		})
	}
	payload := patchPayload{
		Title:            plan.DisplayTitle(),
		Goal:             plan.Goal,
		TotalTargetWords: max(1, plan.TotalTargetWords),
		Stages:           stages,
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func buildWritingPlanContextBlock(worldContext string, plans []models.WritingPlan, excludeID string, chars []models.CharacterCard, queryText string) string {
	var b strings.Builder
	appendWorldContext(&b, worldContext)
	appendPreviousPlanContext(&b, plans, excludeID)
	appendMentionedCharacterContext(&b, chars, queryText)
	return b.String()
}

func appendWorldContext(b *strings.Builder, worldContext string) {
	if world := textutil.HeadRunes(strings.TrimSpace(worldContext), writingPlanWorldContextRunes); world != "" {
		fmt.Fprintf(b, "世界设定：\n%s\n", world)
	}
}

func appendPreviousPlanContext(b *strings.Builder, plans []models.WritingPlan, excludeID string) {
	if prev := models.LatestCompletedPlan(plans, excludeID); prev != nil && len(prev.Stages) > 0 {
		lastOutline := textutil.TailRunes(prev.Stages[len(prev.Stages)-1].Outline, writingPlanPrevOutlineTail)
		fmt.Fprintf(b, "前序计划收尾（以正文为准）：%s · %s\n", prev.DisplayTitle(), lastOutline)
	}
}

func appendMentionedCharacterContext(b *strings.Builder, chars []models.CharacterCard, queryText string) {
	if len(chars) == 0 || strings.TrimSpace(queryText) == "" {
		return
	}
	for _, card := range chars {
		if !card.IsEnabled() || !characterMentioned(card, queryText) {
			continue
		}
		if raw, err := json.Marshal(card); err == nil {
			fmt.Fprintf(b, "出场人设（遵守动机、关系、边界和口吻）：%s\n", raw)
		}
	}
}

func characterMentioned(card models.CharacterCard, text string) bool {
	if name := strings.TrimSpace(card.Name); name != "" && strings.Contains(text, name) {
		return true
	}
	for _, alias := range card.Aliases {
		if a := strings.TrimSpace(alias); a != "" && strings.Contains(text, a) {
			return true
		}
	}
	return false
}

func stripThinkingBlocks(raw string) string {
	for {
		start := strings.Index(raw, "<think>")
		if start < 0 {
			return raw
		}
		end := strings.Index(raw[start:], "</think>")
		if end < 0 {
			return raw[:start]
		}
		raw = raw[:start] + raw[start+end+len("</think>"):]
	}
}

type rawWritingPlanStage struct {
	Number           *int   `json:"number"`
	Title            string `json:"title"`
	Outline          string `json:"outline"`
	WordSharePercent any    `json:"wordSharePercent"`
}

type rawWritingPlanJSON struct {
	Title  string                `json:"title"`
	Goal   string                `json:"goal"`
	Stages []rawWritingPlanStage `json:"stages"`
}

func parseSharePercent(v any) int {
	switch val := v.(type) {
	case float64:
		return int(val)
	case int:
		return val
	case string:
		cleaned := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(val), "%"))
		if n, err := strconv.Atoi(cleaned); err == nil {
			return n
		}
		if f, err := strconv.ParseFloat(cleaned, 64); err == nil {
			return int(f)
		}
	}
	return models.WritingPlanDefaultShare
}

// ParseWritingPlan parses a JSON response from the LLM into a normalized
// WritingPlan (2..20 stages, wordSharePercent clamped to 5..80 summing to 100).
// When JSON parsing yields 0 valid stages, it falls back to line-by-line stages.
func ParseWritingPlan(raw string) (models.WritingPlan, error) {
	noThink := strings.TrimSpace(stripThinkingBlocks(raw))
	cleaned := strings.TrimSpace(StripJSONFence(noThink))
	var parsed rawWritingPlanJSON
	stages := writingPlanStagesFromJSON(cleaned, &parsed)
	if len(stages) == 0 {
		stages = fallbackWritingPlanLines(noThink)
	}
	if len(stages) == 0 {
		return models.WritingPlan{}, errors.New("写作计划响应不完整")
	}
	if len(stages) > models.WritingPlanMaxStages {
		stages = stages[:models.WritingPlanMaxStages]
	}
	goal := strings.TrimSpace(parsed.Goal)
	plan := models.WritingPlan{
		ID:               models.NewID(),
		Title:            writingPlanTitle(parsed.Title, goal, noThink),
		Goal:             goal,
		TotalTargetWords: models.WritingPlanDefaultTargetWords,
		Stages:           models.NormalizePlanStages(stages),
		ActiveStageIndex: 0,
		Enabled:          false,
		UpdatedAt:        models.Now(),
	}
	plan.SetActiveStage(0)
	return plan, nil
}

func writingPlanStagesFromJSON(cleaned string, parsed *rawWritingPlanJSON) []models.WritingPlanStage {
	obj, ok := ExtractFirstJSONObject(cleaned)
	if !ok {
		return nil
	}
	if err := json.Unmarshal([]byte(obj), parsed); err != nil || parsed.Stages == nil {
		return nil
	}
	stages := make([]models.WritingPlanStage, 0, len(parsed.Stages))
	for _, rawStage := range parsed.Stages {
		if stage, ok := newParsedWritingPlanStage(rawStage.Title, rawStage.Outline, rawStage.WordSharePercent); ok {
			stages = append(stages, stage)
		}
	}
	return stages
}

func newParsedWritingPlanStage(title, outline string, share any) (models.WritingPlanStage, bool) {
	title = strings.TrimSpace(title)
	outline = strings.TrimSpace(outline)
	if title == "" && outline == "" {
		return models.WritingPlanStage{}, false
	}
	if title == "" {
		title = models.WritingPlanUnnamedStageTitle
	}
	return models.WritingPlanStage{
		ID:               models.NewID(),
		Title:            title,
		Outline:          outline,
		WordSharePercent: parseSharePercent(share),
		Status:           models.WritingPlanStagePending,
	}, true
}

func writingPlanTitle(rawTitle, goal, noThink string) string {
	if title := strings.TrimSpace(rawTitle); title != "" {
		return title
	}
	if title := textutil.HeadRunes(cmp.Or(goal, noThink), writingPlanTitleFallbackRunes); title != "" {
		return title
	}
	return models.WritingPlanDefaultTitle
}

func fallbackWritingPlanLines(raw string) []models.WritingPlanStage {
	var stages []models.WritingPlanStage
	inFence := false
	for line := range strings.Lines(raw) {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence || trimmed == "" || strings.HasPrefix(trimmed, "#") || trimmed == "{}" || trimmed == "[]" {
			continue
		}
		stages = append(stages, models.WritingPlanStage{
			ID:               models.NewID(),
			Title:            fmt.Sprintf("阶段 %d", len(stages)+1),
			Outline:          trimmed,
			WordSharePercent: models.WritingPlanDefaultShare,
			Status:           models.WritingPlanStagePending,
		})
		if len(stages) >= models.WritingPlanMaxStages {
			break
		}
	}
	return stages
}

// ParseWritingPlanPatch parses a patch response while validating 1-based
// stage numbering and preserving existing identity, enabled flag, and totalTargetWords.
func ParseWritingPlanPatch(raw string, existing models.WritingPlan) (models.WritingPlan, error) {
	cleaned := strings.TrimSpace(StripJSONFence(stripThinkingBlocks(raw)))
	obj, ok := ExtractFirstJSONObject(cleaned)
	if !ok {
		return models.WritingPlan{}, errors.New("写作计划响应不完整")
	}
	var parsed rawWritingPlanJSON
	if err := json.Unmarshal([]byte(obj), &parsed); err != nil {
		return models.WritingPlan{}, fmt.Errorf("写作计划解析失败: %w", err)
	}
	if parsed.Stages == nil {
		return models.WritingPlan{}, errors.New("写作计划缺少 stages 数组")
	}
	stages := make([]models.WritingPlanStage, 0, len(parsed.Stages))
	for i, s := range parsed.Stages {
		if s.Number == nil || *s.Number != i+1 {
			return models.WritingPlan{}, errors.New("阶段编号不匹配")
		}
		title := strings.TrimSpace(s.Title)
		outline := strings.TrimSpace(s.Outline)
		if title == "" && outline != "" {
			title = models.WritingPlanUnnamedStageTitle
		}
		stages = append(stages, models.WritingPlanStage{
			ID:               models.NewID(),
			Title:            title,
			Outline:          outline,
			WordSharePercent: parseSharePercent(s.WordSharePercent),
			Status:           models.WritingPlanStagePending,
		})
	}
	if len(stages) < models.WritingPlanMinStages {
		return models.WritingPlan{}, fmt.Errorf("写作计划阶段数量不足（至少 %d 个）", models.WritingPlanMinStages)
	}
	plan := models.WritingPlan{
		ID:               existing.ID,
		Title:            cmp.Or(strings.TrimSpace(parsed.Title), existing.DisplayTitle()),
		Goal:             cmp.Or(strings.TrimSpace(parsed.Goal), existing.Goal),
		TotalTargetWords: max(1, existing.TotalTargetWords),
		Stages:           models.NormalizePlanStages(stages),
		ActiveStageIndex: existing.ActiveStageIndex,
		Enabled:          existing.Enabled,
		SourceMessageID:  existing.SourceMessageID,
		UpdatedAt:        models.Now(),
	}
	plan.SetActiveStage(existing.ActiveStageIndex)
	return plan, nil
}
