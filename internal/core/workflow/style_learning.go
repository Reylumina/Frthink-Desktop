package workflow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

// Android v0.8.405 style-learning sampling parameters.
const (
	StyleSamplingThreshold = 3000
	StyleSamplingHead      = 2000
	StyleSamplingTail      = 1000
	StyleSamplingEllipsis  = "\n\n[...省略中段...]\n\n"
	StyleSamplingPrefix    = "以下为长原文的均匀采样片段，省略标记不属于原文。\n原文："
)

// Android v0.8.405 verbatim style-learning prompt fragments.
const (
	StyleAnalyzePrompt       = "只做文学品读。返回 name、summary、字符串数组 tags 和 analysis 对象，八个字符串字段为 vocabulary, syntax, rhythm, rhetoric, description, language_quality, tone, punctuation。另列 exclusions 字符串数组，仅列须避开的原文人名、地名和专有名词。"
	StyleGuidanceSuffix      = "\n请给出具体、可执行的语言指导和避免表达，禁止空泛评价。"
	StyleExamplesRetrySuffix = "\n上次范例未通过校验。请严格只输出 JSON 对象 {\"examples\": [{\"original\": \"...\", \"styled\": \"...\", \"features\": [\"...\"]}]}，共 3 至 5 组，不得包含排除词或原文句子。"
)

// Style-learning stage names matching Android v0.8.405.
const (
	StyleStageAnalyze  = "analyze"
	StyleStageSkill    = "skill"
	StyleStageExamples = "examples"
)

// Style-learning errors aligned with Android v0.8.405.
var (
	ErrStyleJSONFormat         = errors.New("文风 JSON 格式错误")
	ErrStyleJSONType           = errors.New("文风 JSON 类型错误")
	ErrStyleJSONIncomplete     = errors.New("模型未返回完整的文风 JSON，请重试")
	ErrStyleJSONArray          = errors.New("应为数组")
	ErrStyleGuidanceVague      = errors.New("文风指导过于空泛，请重新提炼")
	ErrStyleResponseIncomplete = errors.New("文风学习响应未正常结束")
)

var (
	styleFencePattern = regexp.MustCompile("(?is)```(?:json)?\\s*(.+?)\\s*```")
	vagueGuidances    = []string{"语言优美", "描写细腻", "语言优美、描写细腻"}
)

// SampleStyleSourceText applies Android v0.8.405 uniform long-text sampling:
// when text exceeds 3000 Unicode code points, it keeps the first 2000 runes,
// inserts the middle ellipsis marker, and appends the last 1000 runes.
func SampleStyleSourceText(text string) (sampled string, isSampled bool) {
	if utf8.RuneCountInString(text) <= StyleSamplingThreshold {
		return text, false
	}
	head := textutil.HeadRunes(text, StyleSamplingHead)
	tail := textutil.TailRunes(text, StyleSamplingTail)
	return head + StyleSamplingEllipsis + tail, true
}

// ValidateStyleGuidance rejects blank guidance or generic clichés that carry
// no actionable writing instructions.
func ValidateStyleGuidance(prompt string) error {
	trimmed := strings.TrimSpace(prompt)
	if trimmed == "" {
		return ErrStyleGuidanceVague
	}
	cleaned := strings.TrimRightFunc(trimmed, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsPunct(r)
	})
	if slices.Contains(vagueGuidances, cleaned) {
		return ErrStyleGuidanceVague
	}
	return nil
}

// StripStyleFence extracts the inner content of a fenced markdown code block
// using the relaxed v0.8.405 regex, falling back to trimmed raw text.
func StripStyleFence(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if m := styleFencePattern.FindStringSubmatch(trimmed); len(m) >= 2 {
		return strings.TrimSpace(m[1])
	}
	return trimmed
}

// ParseStyleJSONObject parses a model reply into a JSON object map, separating
// format errors, type errors, and incomplete outputs. When allowArrayWrapKey is
// non-empty and the top-level JSON value is an array, it wraps the array under
// that key (e.g. {"examples":[...]}).
func ParseStyleJSONObject(raw string, allowArrayWrapKey string) (map[string]json.RawMessage, error) {
	body := StripStyleFence(raw)
	if body == "" {
		return nil, ErrStyleJSONIncomplete
	}
	var value any
	if err := json.Unmarshal([]byte(body), &value); err != nil {
		if extracted, ok := ExtractFirstJSONObject(body); ok {
			body = extracted
			if err2 := json.Unmarshal([]byte(body), &value); err2 != nil {
				return nil, fmt.Errorf("%w: %v", ErrStyleJSONFormat, err2)
			}
		} else {
			return nil, fmt.Errorf("%w: %v", ErrStyleJSONFormat, err)
		}
	}
	switch value.(type) {
	case map[string]any:
		var obj map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &obj); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrStyleJSONFormat, err)
		}
		return obj, nil
	case []any:
		if allowArrayWrapKey != "" {
			return map[string]json.RawMessage{
				allowArrayWrapKey: json.RawMessage(body),
			}, nil
		}
		return nil, ErrStyleJSONType
	default:
		return nil, ErrStyleJSONType
	}
}

func requireStringField(obj map[string]json.RawMessage, key string) (string, error) {
	raw, ok := obj[key]
	if !ok {
		return "", ErrStyleJSONIncomplete
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", ErrStyleJSONType
	}
	if strings.TrimSpace(s) == "" {
		return "", ErrStyleJSONIncomplete
	}
	return strings.TrimSpace(s), nil
}

func parseStringArrayField(obj map[string]json.RawMessage, key string, required bool) ([]string, error) {
	raw, ok := obj[key]
	if !ok {
		if required {
			return nil, ErrStyleJSONIncomplete
		}
		return []string{}, nil
	}
	var items []string
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("%s: %w", key, ErrStyleJSONArray)
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out, nil
}

// SanitizeStyleCheckpoint prepares a checkpoint for execution or resumption.
// It validates completed in 0..3, copies parts/exclusions, and rolls back
// completed >= 2 to completed = 1 when parts["skill_prompt"] fails the vague
// guidance guard. The bool return reports whether rollback occurred.
func SanitizeStyleCheckpoint(cp *models.StyleCheckpoint) (models.StyleCheckpoint, bool, error) {
	if cp == nil {
		next := models.StyleCheckpoint{}
		next.Normalize()
		return next, false, nil
	}
	if cp.Completed < 0 || cp.Completed > 3 {
		return models.StyleCheckpoint{}, false, fmt.Errorf("failed requirement: completed=%d out of 0..3", cp.Completed)
	}
	next := *models.CloneStyleCheckpoint(cp)
	next.Normalize()

	if next.Completed >= 2 {
		var prompt string
		if raw, ok := next.Parts["skill_prompt"]; ok {
			_ = json.Unmarshal(raw, &prompt)
		}
		if ValidateStyleGuidance(prompt) == nil {
			return next, false, nil
		}
		delete(next.Parts, "skill_prompt")
		delete(next.Parts, "avoid_patterns")
		delete(next.Parts, "examples")
		next.Completed = 1
		return next, true, nil
	}
	return next, false, nil
}

// StyleAnalyzeMessages builds the Stage 0 (analyze) prompt messages.
func StyleAnalyzeMessages(sourceText string) []models.LLMMessage {
	sampled, isSampled := SampleStyleSourceText(sourceText)
	userContent := "原文：" + sampled
	if isSampled {
		userContent = StyleSamplingPrefix + sampled
	}
	return []models.LLMMessage{
		models.SystemMessage(StyleAnalyzePrompt),
		models.UserMessage(userContent),
	}
}

// StyleSkillMessages builds the Stage 1 (skill) prompt messages.
func StyleSkillMessages(cp models.StyleCheckpoint) []models.LLMMessage {
	filtered := make(map[string]json.RawMessage, len(cp.Parts))
	for k, v := range cp.Parts {
		if k == "source_text" {
			continue
		}
		filtered[k] = v
	}
	partsJSON, _ := json.Marshal(filtered)
	exclusions := strings.Join(cp.Exclusions, "、")
	userContent := "文学品读结果：\n" + string(partsJSON)
	if exclusions != "" {
		userContent += "\n须避开的原文专名：" + exclusions
	}
	userContent += "\n请返回 JSON 对象，包含字符串 skill_prompt 和字符串数组 avoid_patterns。" + StyleGuidanceSuffix
	return []models.LLMMessage{
		models.SystemMessage("你是一位文学编辑，负责把文学品读提炼成可执行的文风技能指令。只返回 JSON 对象。"),
		models.UserMessage(userContent),
	}
}

// StyleExamplesMessages builds the Stage 2 (examples) prompt messages.
func StyleExamplesMessages(cp models.StyleCheckpoint, retry bool) []models.LLMMessage {
	var prompt string
	if raw, ok := cp.Parts["skill_prompt"]; ok {
		_ = json.Unmarshal(raw, &prompt)
	}
	userContent := "文风指导：\n" + prompt
	if len(cp.Exclusions) > 0 {
		userContent += "\n不得包含以下排除词：" + strings.Join(cp.Exclusions, "、")
	}
	userContent += "\n请生成 3 至 5 组原创对比范例，返回 JSON 对象 {\"examples\": [{\"original\": \"...\", \"styled\": \"...\", \"features\": [\"...\"]}]}。"
	if retry {
		userContent += StyleExamplesRetrySuffix
	}
	return []models.LLMMessage{
		models.SystemMessage("你是一位文学编辑，负责撰写原创文风对比范例。只返回 JSON 对象。"),
		models.UserMessage(userContent),
	}
}

// ParseStyleAnalyzePart parses and validates the Stage 0 response, returning
// merged parts and exclusions.
func ParseStyleAnalyzePart(raw string) (map[string]json.RawMessage, []string, error) {
	obj, err := ParseStyleJSONObject(raw, "")
	if err != nil {
		return nil, nil, err
	}
	name, err := requireStringField(obj, "name")
	if err != nil {
		return nil, nil, err
	}
	summary, err := requireStringField(obj, "summary")
	if err != nil {
		return nil, nil, err
	}
	tags, err := parseStringArrayField(obj, "tags", true)
	if err != nil {
		return nil, nil, err
	}
	analysisRaw, ok := obj["analysis"]
	if !ok {
		return nil, nil, ErrStyleJSONIncomplete
	}
	var analysis models.StyleAnalysis
	if err := json.Unmarshal(analysisRaw, &analysis); err != nil {
		return nil, nil, ErrStyleJSONType
	}
	if styleAnalysisBlank(analysis) {
		return nil, nil, ErrStyleJSONIncomplete
	}
	exclusions, err := parseStringArrayField(obj, "exclusions", false)
	if err != nil {
		return nil, nil, err
	}
	parts := make(map[string]json.RawMessage, 4)
	parts["name"], _ = json.Marshal(name)
	parts["summary"], _ = json.Marshal(summary)
	parts["tags"], _ = json.Marshal(tags)
	parts["analysis"], _ = json.Marshal(analysis)
	return parts, exclusions, nil
}

func styleAnalysisBlank(analysis models.StyleAnalysis) bool {
	return strings.TrimSpace(analysis.Vocabulary) == "" &&
		strings.TrimSpace(analysis.Syntax) == "" &&
		strings.TrimSpace(analysis.Rhythm) == "" &&
		strings.TrimSpace(analysis.Rhetoric) == "" &&
		strings.TrimSpace(analysis.Description) == "" &&
		strings.TrimSpace(analysis.LanguageQuality) == "" &&
		strings.TrimSpace(analysis.Tone) == "" &&
		strings.TrimSpace(analysis.Punctuation) == ""
}

// ParseStyleSkillPart parses and validates the Stage 1 response, enforcing the
// vague-guidance guard.
func ParseStyleSkillPart(raw string) (map[string]json.RawMessage, error) {
	obj, err := ParseStyleJSONObject(raw, "")
	if err != nil {
		return nil, err
	}
	prompt, err := requireStringField(obj, "skill_prompt")
	if err != nil {
		return nil, err
	}
	if err := ValidateStyleGuidance(prompt); err != nil {
		return nil, err
	}
	avoid, err := parseStringArrayField(obj, "avoid_patterns", false)
	if err != nil {
		return nil, err
	}
	parts := make(map[string]json.RawMessage, 2)
	parts["skill_prompt"], _ = json.Marshal(prompt)
	parts["avoid_patterns"], _ = json.Marshal(avoid)
	return parts, nil
}

// ParseStyleExamplesPart parses and validates the Stage 2 response, allowing a
// top-level JSON array to be wrapped as {"examples":[...]}.
func ParseStyleExamplesPart(raw string, exclusions []string) ([]models.StyleExample, error) {
	obj, err := ParseStyleJSONObject(raw, "examples")
	if err != nil {
		return nil, err
	}
	exRaw, ok := obj["examples"]
	if !ok {
		return nil, ErrStyleJSONIncomplete
	}
	var examples []models.StyleExample
	if err := json.Unmarshal(exRaw, &examples); err != nil {
		return nil, fmt.Errorf("examples: %w", ErrStyleJSONArray)
	}
	if len(examples) < 3 || len(examples) > 5 {
		return nil, fmt.Errorf("%w: examples count=%d", ErrStyleJSONIncomplete, len(examples))
	}
	for _, ex := range examples {
		if strings.TrimSpace(ex.EffectiveText()) == "" {
			return nil, ErrStyleJSONIncomplete
		}
		combined := ex.Original + "\n" + ex.Styled + "\n" + ex.Text
		for _, excl := range exclusions {
			if excl != "" && strings.Contains(combined, excl) {
				return nil, fmt.Errorf("范例包含排除词：%s", excl)
			}
		}
	}
	return examples, nil
}

// AssembleStyleSkill materializes a complete StyleSkill from a
// checkpoint whose completed count has reached 3.
func AssembleStyleSkill(cp models.StyleCheckpoint, sourceText, sourceHash string) (models.StyleSkill, error) {
	if cp.Completed < 3 {
		return models.StyleSkill{}, ErrStyleJSONIncomplete
	}
	if sourceText == "" {
		if raw, ok := cp.Parts["source_text"]; ok {
			_ = json.Unmarshal(raw, &sourceText)
		}
	}
	if sourceHash == "" && sourceText != "" {
		sourceHash = models.SHA256Hex(sourceText)
	}
	skill := models.StyleSkill{
		ID:         cp.ResultID,
		Enabled:    true,
		SourceText: sourceText,
		SourceHash: sourceHash,
		CreatedAt:  models.Now(),
		UpdatedAt:  models.Now(),
	}
	if skill.ID == "" {
		skill.ID = models.NewID()
	}
	decodeStylePart(cp.Parts, "name", &skill.Name)
	decodeStylePart(cp.Parts, "summary", &skill.Summary)
	decodeStylePart(cp.Parts, "tags", &skill.Tags)
	decodeStylePart(cp.Parts, "analysis", &skill.Analysis)
	decodeStylePart(cp.Parts, "skill_prompt", &skill.SkillPrompt)
	decodeStylePart(cp.Parts, "avoid_patterns", &skill.AvoidPatterns)
	decodeStylePart(cp.Parts, "examples", &skill.Examples)
	if strings.TrimSpace(skill.Name) == "" {
		return models.StyleSkill{}, ErrStyleJSONIncomplete
	}
	if err := ValidateStyleGuidance(skill.SkillPrompt); err != nil {
		return models.StyleSkill{}, err
	}
	skill.Normalize()
	return skill, nil
}

func decodeStylePart(parts map[string]json.RawMessage, key string, target any) {
	if raw, ok := parts[key]; ok {
		_ = json.Unmarshal(raw, target)
	}
}

// StyleLearningOptions configures a resumable style-learning run.
type StyleLearningOptions struct {
	Client         llm.Client
	Model          string
	SourceText     string
	Checkpoint     *models.StyleCheckpoint
	OnStage        func(stage string, done, total int, cp models.StyleCheckpoint)
	SaveCheckpoint func(cp models.StyleCheckpoint) error
}

// RunStyleLearning executes the three-stage resumable style learning pipeline
// (analyze -> skill -> examples) following Android v0.8.405.
func RunStyleLearning(ctx context.Context, opts StyleLearningOptions) (models.StyleSkill, models.StyleCheckpoint, error) {
	cp, rolledBack, err := SanitizeStyleCheckpoint(opts.Checkpoint)
	if err != nil {
		return models.StyleSkill{}, models.StyleCheckpoint{}, err
	}
	if rolledBack && opts.SaveCheckpoint != nil {
		if err := opts.SaveCheckpoint(cp); err != nil {
			return models.StyleSkill{}, cp, err
		}
	}
	sourceText := prepareStyleSourceText(opts.SourceText, &cp)
	stages := []string{StyleStageAnalyze, StyleStageSkill, StyleStageExamples}
	notifyCompletedStyleStages(opts, cp, stages)
	for i := cp.Completed; i < len(stages); i++ {
		if err := styleContextErr(ctx); err != nil {
			return models.StyleSkill{}, cp, err
		}
		if err := runStyleLearningStage(ctx, opts, &cp, stages[i], sourceText); err != nil {
			return models.StyleSkill{}, cp, err
		}
		if err := finishStyleLearningStage(opts, &cp, stages[i], i+1, len(stages)); err != nil {
			return models.StyleSkill{}, cp, err
		}
	}

	hash := models.SHA256Hex(sourceText)
	skill, err := AssembleStyleSkill(cp, sourceText, hash)
	return skill, cp, err
}

func prepareStyleSourceText(sourceText string, cp *models.StyleCheckpoint) string {
	if strings.TrimSpace(sourceText) != "" {
		cp.Parts["source_text"], _ = json.Marshal(sourceText)
		return sourceText
	}
	if raw, ok := cp.Parts["source_text"]; ok {
		_ = json.Unmarshal(raw, &sourceText)
	}
	return sourceText
}

func notifyCompletedStyleStages(opts StyleLearningOptions, cp models.StyleCheckpoint, stages []string) {
	if opts.OnStage == nil {
		return
	}
	for i := range cp.Completed {
		opts.OnStage(stages[i], i+1, len(stages), *models.CloneStyleCheckpoint(&cp))
	}
}

func styleContextErr(ctx context.Context) error {
	if ctx == nil {
		return nil
	}
	return ctx.Err()
}

func runStyleLearningStage(ctx context.Context, opts StyleLearningOptions, cp *models.StyleCheckpoint, stage, sourceText string) error {
	switch stage {
	case StyleStageAnalyze:
		return runStyleAnalyzeStage(ctx, opts, cp, sourceText)
	case StyleStageSkill:
		return runStyleSkillStage(ctx, opts, cp)
	case StyleStageExamples:
		return runStyleExamplesLearningStage(ctx, opts, cp)
	default:
		return nil
	}
}

func runStyleAnalyzeStage(ctx context.Context, opts StyleLearningOptions, cp *models.StyleCheckpoint, sourceText string) error {
	raw, err := completeStyleStage(ctx, opts.Client, opts.Model, StyleAnalyzeMessages(sourceText))
	if err != nil {
		return err
	}
	parts, exclusions, err := ParseStyleAnalyzePart(raw)
	if err != nil {
		return err
	}
	maps.Copy(cp.Parts, parts)
	cp.Exclusions = exclusions
	return nil
}

func runStyleSkillStage(ctx context.Context, opts StyleLearningOptions, cp *models.StyleCheckpoint) error {
	raw, err := completeStyleStage(ctx, opts.Client, opts.Model, StyleSkillMessages(*cp))
	if err != nil {
		return err
	}
	parts, err := ParseStyleSkillPart(raw)
	if err != nil {
		return err
	}
	maps.Copy(cp.Parts, parts)
	return nil
}

func runStyleExamplesLearningStage(ctx context.Context, opts StyleLearningOptions, cp *models.StyleCheckpoint) error {
	examples, err := runStyleExamplesStage(ctx, opts.Client, opts.Model, *cp)
	if err != nil {
		return err
	}
	cp.Parts["examples"], _ = json.Marshal(examples)
	return nil
}

func finishStyleLearningStage(opts StyleLearningOptions, cp *models.StyleCheckpoint, stage string, completed, total int) error {
	cp.Completed = completed
	if opts.SaveCheckpoint != nil {
		if err := opts.SaveCheckpoint(*cp); err != nil {
			return err
		}
	}
	if opts.OnStage != nil {
		opts.OnStage(stage, completed, total, *models.CloneStyleCheckpoint(cp))
	}
	return nil
}

func runStyleExamplesStage(ctx context.Context, client llm.Client, model string, cp models.StyleCheckpoint) ([]models.StyleExample, error) {
	raw, err := completeStyleStage(ctx, client, model, StyleExamplesMessages(cp, false))
	if err != nil {
		return nil, err
	}
	examples, err := ParseStyleExamplesPart(raw, cp.Exclusions)
	if err == nil {
		return examples, nil
	}
	rawRetry, errRetry := completeStyleStage(ctx, client, model, StyleExamplesMessages(cp, true))
	if errRetry != nil {
		return nil, errRetry
	}
	return ParseStyleExamplesPart(rawRetry, cp.Exclusions)
}

func completeStyleStage(ctx context.Context, client llm.Client, model string, messages []models.LLMMessage) (string, error) {
	if client == nil {
		return "", errors.New("未配置可用模型客户端")
	}
	req := llm.NewRequest(model, messages)
	req.Stream = false
	req.FailOnLength = true
	raw, err := client.Complete(ctx, req)
	if err != nil {
		if apiErr, ok := errors.AsType[*llm.Error](err); ok && apiErr.Kind == llm.ErrTruncated {
			return "", fmt.Errorf("%w: %v", ErrStyleResponseIncomplete, err)
		}
		return "", err
	}
	if strings.TrimSpace(raw) == "" {
		return "", ErrStyleResponseIncomplete
	}
	return raw, nil
}
