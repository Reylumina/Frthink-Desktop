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

// WritingPOVBlock builds the locked task:writing-pov prompt block for the current turn.
func WritingPOVBlock(res POVResolution) PromptBlock {
	var body string
	switch res.Kind {
	case POVResolved:
		name := strings.TrimSpace(res.RequestedName)
		if res.Character != nil && strings.TrimSpace(res.Character.Name) != "" {
			name = strings.TrimSpace(res.Character.Name)
		}
		body = fmt.Sprintf("本轮采用「%s」的限制视角进行叙事：仅呈现该角色能感知、知晓或合理推断的信息，不要直接泄露其不知晓的他方秘密或心理活动。", name)
	case POVAmbiguous:
		body = fmt.Sprintf("本轮指定的叙事视角「%s」匹配到多名在场角色，存在歧义。请先不要擅自选定角色视角，暂按客观叙事处理或向用户确认目标角色。", strings.TrimSpace(res.RequestedName))
	case POVUnresolved:
		body = fmt.Sprintf("本轮指定的叙事视角「%s」未匹配到任何已启用的角色卡。请不要编造该角色的未知设定，暂按全知或当前默认视角稳妥续写。", strings.TrimSpace(res.RequestedName))
	default:
		body = "本轮未指定单一角色限制视角，按默认全知/当前对话既定叙事视角续写。"
	}
	return PromptBlock{
		Key:      "task:writing-pov",
		Category: CategoryAgentPrompt,
		Scope:    ScopeCurrentTurn,
		Title:    "叙事视角",
		Body:     body,
		Locked:   true,
	}
}

// StyleSkillBlock renders a project-scoped style skill into a skill:style:<id> block,
// capping reference examples at five.
func StyleSkillBlock(skill StyleSkillInput) PromptBlock {
	id := strings.TrimSpace(skill.ID)
	name := strings.TrimSpace(skill.Name)
	if name == "" {
		name = id
	}
	var sections []string
	if prompt := strings.TrimSpace(skill.Prompt); prompt != "" {
		sections = append(sections, prompt)
	}
	if len(skill.AvoidPatterns) > 0 {
		avoid := make([]string, 0, len(skill.AvoidPatterns))
		for _, pattern := range skill.AvoidPatterns {
			if p := strings.TrimSpace(pattern); p != "" {
				avoid = append(avoid, "- "+p)
			}
		}
		if len(avoid) > 0 {
			sections = append(sections, "避免模式：\n"+strings.Join(avoid, "\n"))
		}
	}
	if len(skill.Examples) > 0 {
		limit := min(len(skill.Examples), maxStyleSkillExamples)
		lines := make([]string, 0, limit)
		for i := range limit {
			ex := skill.Examples[i]
			header := fmt.Sprintf("示例 %d", i+1)
			if title := strings.TrimSpace(ex.Title); title != "" {
				header += "：" + title
			}
			entry := header + "\n" + strings.TrimSpace(ex.Text)
			if note := strings.TrimSpace(ex.Note); note != "" {
				entry += "\n说明：" + note
			}
			lines = append(lines, entry)
		}
		sections = append(sections, "参考示例：\n"+strings.Join(lines, "\n\n"))
	}
	return PromptBlock{
		Key:      "skill:style:" + id,
		Category: CategorySkill,
		Scope:    ScopeProject,
		Title:    "风格技能：" + name,
		Body:     strings.Join(sections, "\n\n"),
	}
}
