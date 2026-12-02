package narrative

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"frthink/internal/core/models"
)

// StoryChoice is one candidate next plot direction shown to the author.
type StoryChoice struct {
	ID                string   `json:"id"`
	Title             string   `json:"title"`
	Direction         string   `json:"direction"`
	TensionHook       string   `json:"tensionHook"`
	InvolvedEntityIDs []string `json:"involvedEntityIDs"`
}

// RenderInstruction turns a choice into the composer instruction used by the
// iOS sheet.
func (c StoryChoice) RenderInstruction() string {
	if strings.TrimSpace(c.TensionHook) == "" {
		return c.Title + "：" + c.Direction
	}
	return c.Title + "：" + c.Direction + "（" + c.TensionHook + "）"
}

// SuggestedStoryChoiceTemperature is the divergent temperature used by the
// iOS planner.
const SuggestedStoryChoiceTemperature = 0.75

// BuildStoryChoiceMessages carries writing rules, open threads, key entity
// state, recent scenes and the manuscript tail into a 2-3 branch request.
// StoryChoiceContext carries what settings and the transcript add to a choice
// request. iOS sends the same three things from buildPlanningMessages: the creative
// baseline, the recent conversation and the active point of view, because a branch that
// ignores the author's rules or leaks a blind spot is worse than no branch at all.
// The first comes from settings, the second from the transcript, so they stay out of
// the narrative state.
type StoryChoiceContext struct {
	CreativeBaseline []string
	RecentDialogue   []models.ChatMessage
	POVCharacterID   string
}

func BuildStoryChoiceMessages(state MaterializedNarrativeState, context StoryChoiceContext, manuscriptTail string, desiredCount int) []models.LLMMessage {
	count := desiredCount
	if count < 2 {
		count = 2
	}
	if count > 3 {
		count = 3
	}
	systemPrompt := fmt.Sprintf(`你是一个冷静且擅长戏剧结构的小说剧情推演策划。
请严格遵守写作规则，并结合就绪伏笔、关键实体状态与当前场景末尾，提出 %d 个相互区别、可执行且富有张力的下一步剧情分支选项。
请返回一个严格 JSON 对象（不要输出额外说明）：
{"choices":[{"title":"","direction":"","tension_hook":"","involved_entity_ids":[""]}]}
硬性约束：
1. 必须输出 %d 个明确分支，彼此冲突焦点与节奏重心应明显不同。
2. 不得违反写作规则，也不要让角色说出或做出违背既有客观事实的动作。
3. title 用 4-10 字概括分支；direction 说明核心动作与场面推进（30-70 字）；tension_hook 指出风险、悬念或可顺势兑现的伏笔。`, count, count)

	sections := make([]string, 0)
	if baseline := renderCreativeBaseline(context.CreativeBaseline); baseline != "" {
		sections = append(sections, baseline)
	}
	if authority := state.DirectiveLedger.RenderedAuthorityBlock("", "", nil); strings.TrimSpace(authority) != "" {
		sections = append(sections, authority)
	}
	if intent := renderRecentIntent(context.RecentDialogue); intent != "" {
		sections = append(sections, intent)
	}
	if blind := renderPOVBlindSpots(state, context.POVCharacterID); blind != "" {
		sections = append(sections, blind)
	}

	threads := make([]ProspectiveThread, 0)
	for _, thread := range state.Threads {
		if thread.State == ThreadReady || thread.State == ThreadPending {
			threads = append(threads, thread)
		}
	}
	sort.SliceStable(threads, func(i, j int) bool {
		if threads[i].State != threads[j].State {
			return threads[i].State == ThreadReady
		}
		return threads[i].ID < threads[j].ID
	})
	if len(threads) > 12 {
		threads = threads[:12]
	}
	if len(threads) > 0 {
		lines := make([]string, 0, len(threads))
		for _, thread := range threads {
			cue := ""
			if strings.TrimSpace(thread.ActivationCue) != "" {
				cue = "（触发条件：" + thread.ActivationCue + "）"
			}
			lines = append(lines, fmt.Sprintf("- [%s/%s] %s%s", thread.State, thread.ID, thread.Goal, cue))
		}
		sections = append(sections, "【当前未回收伏笔】\n"+strings.Join(lines, "\n"))
	}

	entities := make([]EntityPage, 0)
	for _, page := range state.EntityPages {
		if page.Enabled {
			entities = append(entities, page)
		}
	}
	sort.SliceStable(entities, func(i, j int) bool { return entities[i].ID < entities[j].ID })
	if len(entities) > 12 {
		entities = entities[:12]
	}
	if len(entities) > 0 {
		lines := make([]string, 0, len(entities))
		for _, entity := range entities {
			facts := state.FactsFor(entity.ID)
			if len(facts) > 4 {
				facts = facts[:4]
			}
			factParts := make([]string, 0, len(facts))
			for _, fact := range facts {
				factParts = append(factParts, fact.Attribute+"="+fact.Value)
			}
			suffix := ""
			if len(factParts) > 0 {
				suffix = "｜" + strings.Join(factParts, "；")
			}
			lines = append(lines, fmt.Sprintf("- [%s] %s%s", entity.ID, entity.Name, suffix))
		}
		sections = append(sections, "【关键实体当前状态】\n"+strings.Join(lines, "\n"))
	}

	scenes := state.Pyramid.RecentSceneCards
	if len(scenes) > 4 {
		scenes = scenes[len(scenes)-4:]
	}
	if len(scenes) > 0 {
		lines := make([]string, 0, len(scenes))
		for _, scene := range scenes {
			lines = append(lines, "- "+scene)
		}
		sections = append(sections, "【最近场景卡】\n"+strings.Join(lines, "\n"))
	}

	tail := strings.TrimSpace(manuscriptTail)
	if tail == "" {
		tail = "（暂无正文）"
	}
	sections = append(sections, "【当前正文末尾】\n"+tail)
	return []models.LLMMessage{
		models.SystemMessage(systemPrompt),
		models.UserMessage(strings.Join(sections, "\n\n")),
	}
}

// ParseStoryChoices extracts up to limit distinct choices. It rejects an empty// or malformed choices list so the UI never shows a partial regeneration.
func ParseStoryChoices(raw string, limit int) ([]StoryChoice, error) {
	jsonText, ok := ExtractFirstJSONObject(raw)
	if !ok {
		return nil, fmt.Errorf("推演响应中未找到有效 JSON 对象")
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(jsonText), &object); err != nil {
		return nil, fmt.Errorf("分支推演 JSON 结构无效：%w", err)
	}
	items, ok := firstList(object, "choices", "branches", "options")
	if !ok {
		return nil, fmt.Errorf("分支推演 JSON 结构无效：缺少 choices 数组")
	}
	if limit < 1 {
		limit = 1
	}
	choices := make([]StoryChoice, 0, min(limit, len(items)))
	seenTitles := make(map[string]bool, len(items))
	for _, item := range items {
		title := firstString(item, "title", "name", "label")
		direction := firstString(item, "direction", "plot", "summary", "action")
		if title == "" || direction == "" || seenTitles[title] {
			continue
		}
		seenTitles[title] = true
		entityIDs := stringList(item["involved_entity_ids"])
		if len(entityIDs) == 0 {
			entityIDs = stringList(item["involvedEntityIDs"])
		}
		choices = append(choices, StoryChoice{
			ID:                fmt.Sprintf("choice_%d_%s", len(choices)+1, models.ContentHash(title)[:8]),
			Title:             title,
			Direction:         direction,
			TensionHook:       firstString(item, "tension_hook", "tensionHook", "hook", "risk"),
			InvolvedEntityIDs: entityIDs,
		})
		if len(choices) >= limit {
			break
		}
	}
	if len(choices) == 0 {
		return nil, fmt.Errorf("分支推演 JSON 结构无效：choices 列表为空或缺少必要字段")
	}
	return choices, nil
}

// renderCreativeBaseline joins the author's preset, skills, flavor rules, shared
// worlds, always-on lore and imitation template under one heading, in the order iOS
// puts them so the most specific instruction wins.
func renderCreativeBaseline(lines []string) string {
	cleaned := make([]string, 0, len(lines))
	for _, line := range lines {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			cleaned = append(cleaned, trimmed)
		}
	}
	if len(cleaned) == 0 {
		return ""
	}
	return "【作者创作基准（必须优先遵守）】\n" + strings.Join(cleaned, "\n\n")
}

// renderRecentIntent summarizes the last two exchanges so the branches continue the
// author's current thread of thought rather than the whole conversation.
func renderRecentIntent(recent []models.ChatMessage) string {
	lines := make([]string, 0, 4)
	start := 0
	if len(recent) > 4 {
		start = len(recent) - 4
	}
	for _, message := range recent[start:] {
		if message.Role != models.RoleUser && message.Role != models.RoleAssistant {
			continue
		}
		raw := message.Content()
		if message.ContextModeValue() == models.MessageContextSummaryOnly && strings.TrimSpace(message.PrunedSummary) != "" {
			raw = message.PrunedSummary
		}
		clean := strings.ReplaceAll(strings.TrimSpace(raw), "\n", " ")
		if clean == "" {
			continue
		}
		if runes := []rune(clean); len(runes) > 120 {
			clean = string(runes[:120]) + "…"
		}
		tag := "上一轮文本"
		if message.Role == models.RoleUser {
			tag = "作者指令"
		}
		lines = append(lines, "- "+tag+"："+clean)
	}
	if len(lines) == 0 {
		return ""
	}
	return "【近期创作意图】\n" + strings.Join(lines, "\n")
}

// renderPOVBlindSpots lists what the point-of-view character does not know, so a
// branch cannot hand them knowledge they never acquired.
func renderPOVBlindSpots(state MaterializedNarrativeState, characterID string) string {
	if characterID == "" {
		return ""
	}
	page, ok := state.EntityPages[characterID]
	if !ok || !page.Enabled {
		return ""
	}
	beliefs := state.BeliefsFor(characterID)
	lines := make([]string, 0, len(beliefs))
	for _, belief := range beliefs {
		if belief.KnowsSecret {
			continue
		}
		if strings.TrimSpace(belief.BelievedTruth) == "" {
			continue
		}
		lines = append(lines, "- 盲区["+belief.Topic+"]："+belief.BelievedTruth)
	}
	if len(lines) == 0 {
		return ""
	}
	return "【当前视角（POV：" + page.Name + "）信息盲区（禁止选项提前泄密）】\n" + strings.Join(lines, "\n")
}
