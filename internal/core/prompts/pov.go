package prompts

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// POVKind classifies how a requested narrative POV resolved against active character cards.
type POVKind string

// The four possible outcomes of resolving a narrative POV against active characters.
const (
	POVNone       POVKind = "none"
	POVResolved   POVKind = "resolved"
	POVAmbiguous  POVKind = "ambiguous"
	POVUnresolved POVKind = "unresolved"
)

// POVResolution captures the result of matching a requested POV name against active characters.
type POVResolution struct {
	Kind          POVKind
	RequestedName string
	Character     *models.CharacterCard
}

const maxStyleSkillExamples = 5

var (
	povQuotedPatterns = []*regexp.Regexp{
		regexp.MustCompile(`「[^」]*」`),
		regexp.MustCompile(`『[^』]*』`),
		regexp.MustCompile(`"[^"]*"`),
		regexp.MustCompile(`“[^”]*”`),
		regexp.MustCompile(`《[^》]*》`),
		regexp.MustCompile(`（[^）]*）`),
		regexp.MustCompile(`\([^)]*\)`),
	}
	povClauseSplitRe = regexp.MustCompile(`[，,。；;！!？?\n]+`)
	povNegativeRe    = regexp.MustCompile(`(?:不要|别用|禁止|不再|避免|并非|不是|不用|不得|别以|不以|拒绝).*视角`)
	povExtractRes    = []*regexp.Regexp{
		regexp.MustCompile(`(?:以|从|采用|使用|改用|用|换成|换为|改为|改成|切换到|切换为|切换)\s*([^\s，。；;、：:]{1,24}?)\s*(?:的)?视角`),
		regexp.MustCompile(`视角\s*[:：]\s*([^\s，。；;、：:]{1,24})`),
		regexp.MustCompile(`([^\s，。；;、：:]{1,24}?)\s*(?:的)?视角`),
	}
	povResetPhrases = []string{
		"全知视角", "改为全知", "改成全知", "解除视角", "取消视角", "不限视角",
	}
)

// ParseNarrativePOV extracts the latest requested character POV name from user text.
// Returns an empty string when no POV is specified or when an omniscient reset phrase
// appears as the latest POV directive.
func ParseNarrativePOV(text string) string {
	cleaned := strings.ReplaceAll(text, "从现在开始", " ")
	for _, re := range povQuotedPatterns {
		cleaned = re.ReplaceAllString(cleaned, " ")
	}
	clauses := povClauseSplitRe.Split(cleaned, -1)
	for _, rawClause := range slices.Backward(clauses) {
		clause := strings.TrimSpace(rawClause)
		if clause == "" {
			continue
		}
		if povNegativeRe.MatchString(clause) {
			continue
		}
		if isPOVResetClause(clause) {
			return ""
		}
		if name := extractPOVName(clause); name != "" {
			return name
		}
	}
	return ""
}

func isPOVResetClause(clause string) bool {
	for _, phrase := range povResetPhrases {
		if strings.Contains(clause, phrase) {
			return true
		}
	}
	return false
}

func extractPOVName(clause string) string {
	for _, re := range povExtractRes {
		matches := re.FindStringSubmatch(clause)
		if len(matches) < 2 {
			continue
		}
		name := strings.TrimSpace(matches[1])
		name = strings.TrimSuffix(name, "的")
		if name == "" || name == "全知" {
			continue
		}
		return name
	}
	return ""
}

// ResolveNarrativePOV matches a requested POV character name or alias against active cards.
func ResolveNarrativePOV(requested string, active []models.CharacterCard) POVResolution {
	name := strings.TrimSpace(requested)
	if name == "" {
		return POVResolution{Kind: POVNone}
	}
	matches := make([]models.CharacterCard, 0, 2)
	for _, card := range active {
		if characterMatchesName(card, name) {
			matches = append(matches, card)
		}
	}
	switch len(matches) {
	case 0:
		return POVResolution{Kind: POVUnresolved, RequestedName: name}
	case 1:
		matched := matches[0]
		return POVResolution{Kind: POVResolved, RequestedName: name, Character: &matched}
	default:
		return POVResolution{Kind: POVAmbiguous, RequestedName: name}
	}
}

func characterMatchesName(card models.CharacterCard, target string) bool {
	if strings.EqualFold(strings.TrimSpace(card.Name), target) {
		return true
	}
	for _, alias := range card.Aliases {
		if strings.EqualFold(strings.TrimSpace(alias), target) {
			return true
		}
	}
	return false
}

// WritingPOVBlock builds the locked task:writing-pov prompt block for the current turn
// verbatim from Android v0.8.405 (spec/04-prompts.md §2).
func WritingPOVBlock(res POVResolution) PromptBlock {
	var branch string
	switch res.Kind {
	case POVResolved:
		name := strings.TrimSpace(res.RequestedName)
		if res.Character != nil && strings.TrimSpace(res.Character.Name) != "" {
			name = strings.TrimSpace(res.Character.Name)
		}
		branch = fmt.Sprintf("当前叙事视角人物：%s。只可使用该角色在续写锚点前已获知的事实与本人认知；未获知信息、他人私下认知、锚点之后揭示内容不得写成该角色已知。\n", name)
	case POVAmbiguous:
		branch = "视角人物名称存在同名/别名歧义，未合并或猜测任何角色。无法确定单一限知视角：本轮不注入任何角色私有记忆或角色认知，只可使用锚点前客观事实；不得把任何角色的私有认知当作客观事实或已知信息。\n"
	case POVUnresolved:
		branch = "指令指定的视角人物无法在当前启用人物中唯一解析（未知人物、别名或已禁用人物）。不猜测视角人物：本轮不注入任何角色私有记忆或角色认知，只可使用锚点前客观事实；不得把任何角色的私有认知当作客观事实或已知信息。\n"
	default:
		branch = "未指定单一角色限知视角：严格区分锚点前客观事实与各角色认知；角色认知仅是该角色相信的说法，不得当作已发生事实。\n"
	}
	body := "【叙事视角与信息边界】\n" +
		branch +
		"作者本轮指令、项目要求与未来安排仅代表作者意图：尚未在正文发生的安排不得写成已发生事实或角色已知。正文证据是故事事实依据，禁止编造未列出的事实。"
	return PromptBlock{
		Key:      "task:writing-pov",
		Category: CategoryAgentPrompt,
		Scope:    ScopeCurrentTurn,
		Title:    "叙事视角与信息边界",
		Body:     body,
		Locked:   true,
	}
}

// StyleSkillBlock renders a project-scoped style skill into a skill:style:<id> block
// verbatim from Android v0.8.405 (spec/04-prompts.md §2), capping reference examples at five.
func StyleSkillBlock(skill StyleSkillInput) PromptBlock {
	id := strings.TrimSpace(skill.ID)
	name := strings.TrimSpace(skill.Name)
	if name == "" {
		name = id
	}
	lines := []string{"【目标文风】"}
	lines = appendStyleSkillPrompt(lines, skill.Prompt)
	lines = appendStyleSkillAvoidPatterns(lines, skill.AvoidPatterns)
	lines = appendStyleSkillExamples(lines, skill.Examples)
	lines = append(lines, "保护事实、人物关系、事件顺序、叙述视角与对白意图。刻意重复、短句、省略若属目标文风，不得仅因通用去AI味规则删除。")
	return PromptBlock{
		Key:      "skill:style:" + id,
		Category: CategorySkill,
		Scope:    ScopeProject,
		Title:    "文风：" + name,
		Body:     strings.Join(lines, "\n"),
	}
}

func appendStyleSkillPrompt(lines []string, prompt string) []string {
	if trimmed := strings.TrimSpace(prompt); trimmed != "" {
		return append(lines, trimmed)
	}
	return lines
}

func appendStyleSkillAvoidPatterns(lines []string, patterns []string) []string {
	avoid := make([]string, 0, len(patterns))
	for _, pattern := range patterns {
		if p := strings.TrimSpace(pattern); p != "" {
			avoid = append(avoid, p)
		}
	}
	if len(avoid) > 0 {
		return append(lines, "避免："+strings.Join(avoid, "；"))
	}
	return lines
}

func appendStyleSkillExamples(lines []string, examples []StyleExample) []string {
	if len(examples) == 0 {
		return lines
	}
	limit := min(len(examples), maxStyleSkillExamples)
	lines = append(lines, "以下范例仅供表达参考，严禁带入人名、物品或情节。")
	for _, example := range examples[:limit] {
		lines = append(lines, styleSkillExampleLines(example)...)
	}
	return lines
}

func styleSkillExampleLines(example StyleExample) []string {
	plain := strings.TrimSpace(example.Plain)
	if plain == "" {
		plain = strings.TrimSpace(example.Title)
	}
	styled := "应用文风后：" + strings.TrimSpace(example.Text)
	if suffix := styleSkillExampleSuffix(example); suffix != "" {
		styled += "（" + suffix + "）"
	}
	return []string{"普通表达：" + plain, styled}
}

func styleSkillExampleSuffix(example StyleExample) string {
	features := make([]string, 0, len(example.Features))
	for _, feature := range example.Features {
		if trimmed := strings.TrimSpace(feature); trimmed != "" {
			features = append(features, trimmed)
		}
	}
	if len(features) > 0 {
		return strings.Join(features, "、")
	}
	return strings.TrimSpace(example.Note)
}
