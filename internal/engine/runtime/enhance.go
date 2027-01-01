package runtime

import (
	"cmp"
	"context"
	"slices"
	"strings"

	"frthink/internal/core/enhance"
	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

// BuildEnhancedInput assembles the full enhance.Input from app settings,
// project payload, manuscript body, and user prompt text.
func BuildEnhancedInput(
	settings models.AppSettings,
	projectID string,
	payload models.ProjectPayload,
	body string,
	text string,
	mode enhance.Mode,
) enhance.Input {
	return enhance.Input{
		Mode:            mode,
		UserPrompt:      enhancedUserPrompt(payload, text),
		RecentContext:   body,
		GlobalPersona:   settings.EffectiveGlobalPreset(),
		GlobalSkill:     strings.Join(enabledSkillContents(settings), "\n\n"),
		WorldSummary:    payload.World.Setting,
		Relationships:   strings.Join(payload.World.Relationships, "\n"),
		CurrentState:    payload.World.CurrentState,
		Characters:      models.CloneCharacterCards(payload.World.Characters),
		MentionText:     text,
		PlotSummary:     enhancedPlotSummary(payload),
		StyleTemplate:   payload.World.StyleTemplate,
		StyleSkillBlock: activeStyleSkillBlock(settings, payload),
		CorpusNotes:     strings.Join(enabledCorpusNotes(settings, projectID), "\n"),
		POVHint:         enhancedPOVHint(payload, text),
		AIFlavorRules:   enhancedAIFlavorRules(settings),
		ForbiddenWords:  slices.Clone(settings.ForbiddenWords),
		AIReviewEnabled: true,
	}
}

func enhancedAIFlavorRules(settings models.AppSettings) []string {
	var rules []string
	for line := range strings.Lines(settings.EffectiveAIFlavorRules()) {
		if t := strings.TrimSpace(line); t != "" {
			rules = append(rules, t)
		}
	}
	return rules
}

func enhancedUserPrompt(payload models.ProjectPayload, text string) string {
	activePlan := payload.ActiveWritingPlan()
	if activePlan == nil || !activePlan.Enabled {
		return text
	}
	block := prompts.WritingPlanBlock(*activePlan)
	if block.Body == "" {
		return text
	}
	return text + "\n\n" + block.Body
}

func activeStyleSkillBlock(settings models.AppSettings, payload models.ProjectPayload) string {
	sk := settings.StyleLibrary.ActiveEnabled(payload.SelectedStyleSkillID)
	if sk == nil {
		return ""
	}
	examples := make([]prompts.StyleExample, 0, len(sk.Examples))
	for _, ex := range sk.Examples {
		if t := ex.EffectiveText(); t != "" {
			examples = append(examples, prompts.StyleExample{
				Title: ex.Title, Plain: ex.Original, Text: t, Note: ex.EffectiveNote(), Features: slices.Clone(ex.Features),
			})
		}
	}
	return prompts.StyleSkillBlock(prompts.StyleSkillInput{
		ID: sk.ID, Name: sk.Name, Prompt: sk.SkillPrompt, AvoidPatterns: slices.Clone(sk.AvoidPatterns), Examples: examples,
	}).Body
}

func enabledSkillContents(settings models.AppSettings) []string {
	var skillParts []string
	for _, sk := range settings.Skills {
		if sk.Enabled && strings.TrimSpace(sk.Content) != "" {
			skillParts = append(skillParts, strings.TrimSpace(sk.Content))
		}
	}
	return skillParts
}

func enabledCorpusNotes(settings models.AppSettings, projectID string) []string {
	var corpusParts []string
	if !settings.CorpusEnabled {
		return corpusParts
	}
	for _, lib := range settings.CorpusLibraries {
		if !lib.Enabled || (lib.ProjectID != nil && *lib.ProjectID != projectID) {
			continue
		}
		for _, e := range lib.Entries {
			if t := strings.TrimSpace(e.Text); t != "" {
				corpusParts = append(corpusParts, t)
			}
		}
	}
	return corpusParts
}

func enhancedPlotSummary(payload models.ProjectPayload) string {
	plotSummary := strings.TrimSpace(payload.World.PlotOutline)
	var eventTitles []string
	for _, ev := range payload.World.Events {
		if t := strings.TrimSpace(ev.Title); t != "" {
			eventTitles = append(eventTitles, t)
		}
	}
	if len(eventTitles) == 0 {
		return plotSummary
	}
	eventsBlock := "剧情事件：" + strings.Join(eventTitles, "；")
	if plotSummary == "" {
		return eventsBlock
	}
	return plotSummary + "\n" + eventsBlock
}

func enhancedPOVHint(payload models.ProjectPayload, text string) string {
	activeChars := prompts.ActiveCharacters(payload.World)
	return prompts.WritingPOVBlock(prompts.ResolveNarrativePOV(prompts.ParseNarrativePOV(text), activeChars)).Body
}

type runtimeEnhanceCaller struct {
	runtime  *ProviderRuntime
	settings models.AppSettings
	provider models.ProviderSetting
	apiKey   string
	maxToks  int
}

func (c runtimeEnhanceCaller) Call(
	ctx context.Context,
	role models.ModelRole,
	messages []models.LLMMessage,
	attemptID string,
) (string, error) {
	model := ResolveRoleModel(c.settings, c.provider, role)
	req := llm.NewRequest(model, messages)
	req.Stream = false
	req.AttemptID = attemptID
	req.MaxTokens = max(c.maxToks, 1024)
	switch role {
	case models.ModelRolePrimary:
		req.Temperature = 0.7
	case models.ModelRoleRoleplay:
		req.Temperature = 0.65
	default:
		req.Temperature = 0.2
	}
	client := c.runtime.NewClient(c.provider, c.apiKey)
	return client.Complete(ctx, req)
}

// RunEnhancedWriting executes the v0.8.405 5-stage local Enhanced Writing
// pipeline, routing each stage to its designated ModelRole via ResolveRoleModel.
func (r *ProviderRuntime) RunEnhancedWriting(
	ctx context.Context,
	settings models.AppSettings,
	provider models.ProviderSetting,
	apiKey string,
	in enhance.Input,
	onStep func([]enhance.Step),
) (enhance.Result, error) {
	if in.WritingModel == "" {
		in.WritingModel = ResolveRoleModel(settings, provider, models.ModelRolePrimary)
	}
	maxToks := cmp.Or(in.MaxOutputTokens, provider.MaxTokens, 4096)
	caller := runtimeEnhanceCaller{
		runtime:  r,
		settings: settings,
		provider: provider,
		apiKey:   apiKey,
		maxToks:  maxToks,
	}
	return enhance.Run(ctx, caller, in, onStep)
}
