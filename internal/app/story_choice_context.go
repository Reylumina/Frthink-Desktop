package app

import (
	"sort"
	"strings"

	"frthink/internal/core/narrative"
	"frthink/internal/core/prompts"
)

// storyChoiceContext gathers the additions iOS sends with a choice request: the
// author's creative baseline, the last two exchanges and the active point of view.
// Without them the branches were written as if the book had no rules, and a branch
// could hand the point-of-view character something they never learned.
func (a *App) storyChoiceContext(s *Session) narrative.StoryChoiceContext {
	baseline := make([]string, 0, 8)
	if preset := strings.TrimSpace(a.settings.GlobalPreset); preset != "" {
		baseline = append(baseline, preset)
	}
	for _, skill := range a.settings.Skills {
		if !skill.Enabled || strings.TrimSpace(skill.Content) == "" {
			continue
		}
		baseline = append(baseline, prompts.Render(prompts.SkillBlockTemplate, map[string]string{
			"技能名":  skill.Name,
			"技能内容": skill.Content,
		}))
	}
	if flavor := strings.TrimSpace(a.settings.AIFlavorRules); flavor != "" {
		baseline = append(baseline, prompts.Render(prompts.StylePreferenceTemplate, map[string]string{
			"aiFlavorRules": flavor,
		}))
	}
	for _, entry := range a.settings.EnabledUniverseEntries(s.Payload.EnabledUniverseEntryIDs) {
		title := strings.TrimSpace(entry.Title)
		body := strings.TrimSpace(entry.Body)
		if title == "" && body == "" {
			continue
		}
		if title == "" {
			title = "共享世界书"
		}
		baseline = append(baseline, prompts.Render(prompts.UniverseBlockTemplate, map[string]string{
			"宇宙名": title,
			"内容":  body,
		}))
	}
	if lore := alwaysOnLoreBlock(s.NarrativeState.EntityPages); lore != "" {
		baseline = append(baseline, lore)
	}
	if template := strings.TrimSpace(s.Payload.World.StyleTemplate); template != "" {
		baseline = append(baseline, prompts.Render(prompts.ImitationTemplateBlockTemplate, map[string]string{
			"仿写模板正文": template,
		}))
	}
	return narrative.StoryChoiceContext{
		CreativeBaseline: baseline,
		RecentDialogue:   s.Payload.Messages,
		POVCharacterID:   povCharacterID(s.NarrativeState.ActivePOVCharacterID),
	}
}

// povCharacterID dereferences the active point of view, which is nil when the book
// is written in the omniscient voice.
func povCharacterID(active *string) string {
	if active == nil {
		return ""
	}
	return *active
}

// alwaysOnLoreBlock lists the lore pages that are always in force. The desktop does
// not carry an activation mode, so every enabled lore page counts as always on and
// the list is capped the way iOS caps it.
func alwaysOnLoreBlock(pages map[string]narrative.EntityPage) string {
	lore := make([]narrative.EntityPage, 0, len(pages))
	for _, page := range pages {
		if page.Enabled && page.Kind == narrative.EntityLore {
			lore = append(lore, page)
		}
	}
	if len(lore) == 0 {
		return ""
	}
	sort.SliceStable(lore, func(i, j int) bool { return lore[i].Name < lore[j].Name })
	if len(lore) > 12 {
		lore = lore[:12]
	}
	lines := make([]string, 0, len(lore))
	for _, page := range lore {
		detail := strings.TrimSpace(page.Summary)
		if detail == "" {
			detail = strings.TrimSpace(page.Identity)
		}
		if detail == "" {
			lines = append(lines, "- "+page.Name)
			continue
		}
		lines = append(lines, "- "+page.Name+"："+detail)
	}
	return "【常驻世界观】\n" + strings.Join(lines, "\n")
}
