package narrative

import (
	"fmt"
	"sort"
	"strings"
)

// RenderedMarkdown is the compact, model-readable entity page used by read
// tools and previews. Facts and beliefs are filtered and ordered here so the
// output is stable regardless of map iteration.
func (p EntityPage) RenderedMarkdown(facts []WorldFactEvent, beliefs []EpistemicBelief) string {
	sections := []string{"# " + p.Name}
	if len(p.Aliases) > 0 {
		sections = append(sections, "- 别名："+strings.Join(p.Aliases, "、"))
	}
	identity := strings.TrimSpace(p.Identity)
	summary := strings.TrimSpace(p.Summary)
	overview := make([]string, 0, 2)
	if identity != "" {
		overview = append(overview, identity)
	}
	if summary != "" && summary != identity {
		overview = append(overview, summary)
	}
	if len(overview) > 0 {
		sections = append(sections, "## 身份与摘要\n"+strings.Join(overview, "\n"))
	}
	if voice := strings.TrimSpace(p.VoiceProfile); voice != "" {
		sections = append(sections, "## 声音档案\n"+voice)
	}
	if len(p.HardBoundaries) > 0 {
		lines := make([]string, 0, len(p.HardBoundaries))
		for _, boundary := range p.HardBoundaries {
			lines = append(lines, "- "+boundary)
		}
		sections = append(sections, "## 行为底线\n"+strings.Join(lines, "\n"))
	}

	ownFacts := make([]WorldFactEvent, 0)
	for _, fact := range facts {
		if fact.EntityID == p.ID && !fact.IsRetracted {
			ownFacts = append(ownFacts, fact)
		}
	}
	sort.SliceStable(ownFacts, func(i, j int) bool {
		if ownFacts[i].Attribute != ownFacts[j].Attribute {
			return ownFacts[i].Attribute < ownFacts[j].Attribute
		}
		return ownFacts[i].ID < ownFacts[j].ID
	})
	if len(ownFacts) > 0 {
		lines := make([]string, 0, len(ownFacts))
		for _, fact := range ownFacts {
			line := fmt.Sprintf("- %#q: %s", fact.Attribute, fact.Value)
			if fact.QuoteAnchor != nil && strings.TrimSpace(fact.QuoteAnchor.Quote) != "" {
				line += "（原文「" + fact.QuoteAnchor.Quote + "」）"
			}
			lines = append(lines, line)
		}
		sections = append(sections, "## 当前事实\n"+strings.Join(lines, "\n"))
	}

	ownBeliefs := make([]EpistemicBelief, 0)
	for _, belief := range beliefs {
		if belief.CharacterID == p.ID {
			ownBeliefs = append(ownBeliefs, belief)
		}
	}
	sort.SliceStable(ownBeliefs, func(i, j int) bool {
		if ownBeliefs[i].Topic != ownBeliefs[j].Topic {
			return ownBeliefs[i].Topic < ownBeliefs[j].Topic
		}
		return ownBeliefs[i].ID < ownBeliefs[j].ID
	})
	if len(ownBeliefs) > 0 {
		lines := make([]string, 0, len(ownBeliefs))
		for _, belief := range ownBeliefs {
			tag := "尚未知晓/存在盲区"
			if belief.KnowsSecret {
				tag = "已掌握"
			}
			lines = append(lines, fmt.Sprintf("- [%s] %s：%s", tag, belief.Topic, belief.BelievedTruth))
		}
		sections = append(sections, "## 角色认知 B[c]\n"+strings.Join(lines, "\n"))
	}
	if len(p.ConflictWarnings) > 0 {
		lines := make([]string, 0, len(p.ConflictWarnings))
		for _, warning := range p.ConflictWarnings {
			lines = append(lines, "- ⚠️ "+warning)
		}
		sections = append(sections, "## 待确认冲突\n"+strings.Join(lines, "\n"))
	}
	return strings.Join(sections, "\n\n")
}
