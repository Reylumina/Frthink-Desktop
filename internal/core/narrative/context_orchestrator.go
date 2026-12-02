package narrative

import (
	"fmt"
	"sort"
	"strings"

	"frthink/internal/core/models"
)

// ManuscriptTailTier selects a default tail size in code points.
type ManuscriptTailTier int

const (
	TailShort    ManuscriptTailTier = 2_000
	TailStandard ManuscriptTailTier = 6_000
	TailLong     ManuscriptTailTier = 12_000
)

// TailTierFromCodePoints maps a requested tail length to a tier.
func TailTierFromCodePoints(codePoints int) ManuscriptTailTier {
	if codePoints <= 3_000 {
		return TailShort
	}
	if codePoints <= 8_500 {
		return TailStandard
	}
	return TailLong
}

// EffectiveTailText applies the same strict causal cutoff as the iOS
// orchestrator, then returns the tail of the causal prefix.
func EffectiveTailText(manuscript string, continuationAnchor *int, tier ManuscriptTailTier, override *int) (causalPrefix string, causalCutoff *int, tailText string) {
	total := utf16Length(manuscript)
	if continuationAnchor != nil && *continuationAnchor > 0 && *continuationAnchor <= total {
		cutoff := *continuationAnchor
		causalPrefix = manuscript[:byteAtUTF16(manuscript, cutoff)]
		causalCutoff = &cutoff
	} else {
		causalPrefix = manuscript
	}
	limit := int(tier)
	if override != nil {
		limit = *override
	}
	limit = max(1, limit)
	tailText = codePointTail(causalPrefix, limit)
	return causalPrefix, causalCutoff, tailText
}

// BuildQueryConeBlock selects on-stage entities, their current facts and
// POV-safe beliefs, one-hop off-stage relations, ready threads, ancestors,
// planned beat and recent pyramid memory.
func BuildQueryConeBlock(state MaterializedNarrativeState, scanText string, povCharacterID *string, causalAncestors []string, plannedBeat string) (string, map[string]bool) {
	enabled := enabledEntityPages(state.EntityPages)
	selected, onStage := onStageEntityPages(enabled, scanText, povCharacterID)
	ready := readyThreads(state.Threads)
	offStage := oneHopRelatedOffStage(state, selected, onStage, enabled, ready, 2)
	parts := make([]string, 0, 8)
	for _, block := range []string{
		renderOnStageEntities(state, selected, povCharacterID),
		renderOffStageEntities(state, offStage),
		renderReadyThreads(ready),
		renderOpenEpisodicEvents(state),
		renderCausalAncestors(causalAncestors),
		renderPlannedBeat(plannedBeat),
		renderClosedPlotlines(state.Pyramid.ClosedPlotlines),
		renderRecentSceneCards(state.Pyramid.RecentSceneCards),
	} {
		if block != "" {
			parts = append(parts, block)
		}
	}
	return strings.Join(parts, "\n\n"), onStage
}

func enabledEntityPages(pages map[string]EntityPage) []EntityPage {
	enabled := make([]EntityPage, 0, len(pages))
	for _, page := range pages {
		if page.Enabled {
			enabled = append(enabled, page)
		}
	}
	sort.SliceStable(enabled, func(i, j int) bool {
		if enabled[i].Kind != enabled[j].Kind {
			return enabled[i].Kind < enabled[j].Kind
		}
		if enabled[i].Name != enabled[j].Name {
			return enabled[i].Name < enabled[j].Name
		}
		return enabled[i].ID < enabled[j].ID
	})
	return enabled
}

// onStageEntityPages picks who is present: whoever the scanned text names, plus
// the point-of-view character. A scene that names nobody falls back to the cast
// only when it is small enough that listing everyone is not noise.
func onStageEntityPages(enabled []EntityPage, scanText string, povCharacterID *string) ([]EntityPage, map[string]bool) {
	selected := make([]EntityPage, 0)
	onStage := make(map[string]bool)
	lowerScan := strings.ToLower(scanText)
	for _, page := range enabled {
		matches := scanText != "" && (strings.Contains(lowerScan, strings.ToLower(page.Name)) ||
			anyAliasIn(page.Aliases, lowerScan))
		isPOV := povCharacterID != nil && page.ID == *povCharacterID
		if matches || isPOV {
			selected = append(selected, page)
			onStage[page.ID] = true
		}
	}
	if len(selected) > 0 {
		return selected, onStage
	}
	characters := make([]EntityPage, 0, len(enabled))
	for _, page := range enabled {
		if page.Kind == EntityCharacter {
			characters = append(characters, page)
		}
	}
	if len(characters) > 3 {
		return selected, onStage
	}
	for _, page := range characters {
		onStage[page.ID] = true
	}
	return characters, onStage
}

func readyThreads(threads map[string]ProspectiveThread) []ProspectiveThread {
	ready := make([]ProspectiveThread, 0, len(threads))
	for _, thread := range threads {
		if thread.State == ThreadReady {
			ready = append(ready, thread)
		}
	}
	sort.SliceStable(ready, func(i, j int) bool { return ready[i].ID < ready[j].ID })
	return ready
}

// renderOnStageEntities writes the on-stage block. A belief marked secret stays
// out unless the page is the point of view, so the writer cannot leak what the
// narrator does not know.
func renderOnStageEntities(state MaterializedNarrativeState, selected []EntityPage, povCharacterID *string) string {
	if len(selected) == 0 {
		return ""
	}
	lines := make([]string, 0, len(selected)+1)
	lines = append(lines, "【当前在场实体与私有认知边界】")
	for _, page := range selected {
		details := make([]string, 0)
		if identity := strings.TrimSpace(page.Identity); identity != "" {
			details = append(details, "设定："+identity)
		}
		if voice := strings.TrimSpace(page.VoiceProfile); voice != "" {
			details = append(details, "声线："+voice)
		}
		if len(page.HardBoundaries) > 0 {
			details = append(details, "底线："+strings.Join(page.HardBoundaries, "；"))
		}
		for _, fact := range state.FactsFor(page.ID) {
			details = append(details, fact.Attribute+"="+fact.Value)
		}
		for _, belief := range state.BeliefsFor(page.ID) {
			if povCharacterID != nil && page.ID != *povCharacterID && belief.KnowsSecret {
				continue
			}
			prefix := "盲区/误认为[" + belief.Topic + "]"
			if belief.KnowsSecret {
				prefix = "已知[" + belief.Topic + "]"
			}
			details = append(details, prefix+"："+belief.BelievedTruth)
		}
		lines = append(lines, entityHeader(page, details))
	}
	return strings.Join(lines, "\n")
}

// renderOffStageEntities keeps the related but absent cast short: a truncated
// summary and at most two facts each, because these pages only matter as context.
func renderOffStageEntities(state MaterializedNarrativeState, offStage []EntityPage) string {
	if len(offStage) == 0 {
		return ""
	}
	lines := make([]string, 0, len(offStage)+1)
	lines = append(lines, "【关联离场实体（一跳）】")
	for _, page := range offStage {
		details := make([]string, 0, 2)
		summary := strings.TrimSpace(page.Summary)
		if summary == "" {
			summary = strings.TrimSpace(page.Identity)
		}
		if summary != "" {
			if runes := []rune(summary); len(runes) > 60 {
				summary = string(runes[:60]) + "…"
			}
			details = append(details, "简述："+summary)
		}
		facts := state.FactsFor(page.ID)
		if len(facts) > 2 {
			facts = facts[:2]
		}
		for _, fact := range facts {
			details = append(details, fact.Attribute+"="+fact.Value)
		}
		lines = append(lines, entityHeader(page, details))
	}
	return strings.Join(lines, "\n")
}

func entityHeader(page EntityPage, details []string) string {
	header := fmt.Sprintf("- %s（%s/%s）", page.Name, page.Kind, page.ID)
	if len(details) > 0 {
		header += "：" + strings.Join(details, "｜")
	}
	return header
}

func renderReadyThreads(ready []ProspectiveThread) string {
	if len(ready) == 0 {
		return ""
	}
	lines := []string{"【条件已就绪待推进伏笔（Ready）】"}
	for _, thread := range ready {
		cue := strings.TrimSpace(thread.ActivationCue)
		if cue == "" {
			lines = append(lines, fmt.Sprintf("- [%s] %s", thread.ID, thread.Goal))
			continue
		}
		lines = append(lines, fmt.Sprintf("- [%s] %s（触发线索：%s）", thread.ID, thread.Goal, cue))
	}
	return strings.Join(lines, "\n")
}

func renderCausalAncestors(causalAncestors []string) string {
	if len(causalAncestors) == 0 {
		return ""
	}
	lines := make([]string, 0, len(causalAncestors))
	for _, ancestor := range causalAncestors {
		lines = append(lines, "- "+ancestor)
	}
	return "【当前情节因果脉络】\n" + strings.Join(lines, "\n")
}

func renderPlannedBeat(plannedBeat string) string {
	beat := strings.TrimSpace(plannedBeat)
	if beat == "" {
		return ""
	}
	return "【本幕待写目标】\n- " + beat
}

func renderClosedPlotlines(closed []string) string {
	if len(closed) > 5 {
		closed = closed[len(closed)-5:]
	}
	return bulletBlock(closed, "【近期阶段/章节摘要】")
}

func renderRecentSceneCards(recent []string) string {
	if len(recent) > 3 {
		recent = recent[len(recent)-3:]
	}
	return bulletBlock(recent, "【近期场拍卡】")
}

// bulletBlock writes a headed bullet list, dropping entries that are only
// whitespace and returning nothing when no entry survives.
func bulletBlock(items []string, heading string) string {
	lines := make([]string, 0, len(items))
	for _, item := range items {
		if clean := strings.TrimSpace(item); clean != "" {
			lines = append(lines, "- "+clean)
		}
	}
	if len(lines) == 0 {
		return ""
	}
	return heading + "\n" + strings.Join(lines, "\n")
}

func oneHopRelatedOffStage(state MaterializedNarrativeState, selected []EntityPage, onStage map[string]bool, enabled []EntityPage, ready []ProspectiveThread, limit int) []EntityPage {
	if limit <= 0 {
		return nil
	}
	offStage := make([]EntityPage, 0)
	for _, page := range enabled {
		if !onStage[page.ID] {
			offStage = append(offStage, page)
		}
	}
	if len(offStage) == 0 {
		return nil
	}
	matched := make(map[string]bool)
	for _, thread := range ready {
		for _, entityID := range thread.RelatedEntityIDs {
			if !onStage[entityID] {
				matched[entityID] = true
			}
		}
	}
	relationValues := make([]string, 0)
	for _, page := range selected {
		for _, fact := range state.FactsFor(page.ID) {
			if fact.Attribute == "relation" || fact.Attribute == "关系" {
				relationValues = append(relationValues, fact.Value)
			}
		}
	}
	if len(relationValues) > 0 {
		for _, candidate := range offStage {
			name := strings.TrimSpace(candidate.Name)
			aliases := make([]string, 0)
			for _, alias := range candidate.Aliases {
				if clean := strings.TrimSpace(alias); len([]rune(clean)) >= 2 {
					aliases = append(aliases, clean)
				}
			}
			for _, value := range relationValues {
				if name != "" && (value == name || (len([]rune(name)) >= 2 && strings.Contains(strings.ToLower(value), strings.ToLower(name)))) {
					matched[candidate.ID] = true
					break
				}
				hit := false
				for _, alias := range aliases {
					if strings.Contains(strings.ToLower(value), strings.ToLower(alias)) {
						hit = true
						break
					}
				}
				if hit {
					matched[candidate.ID] = true
					break
				}
			}
		}
	}
	out := make([]EntityPage, 0, limit)
	for _, page := range offStage {
		if matched[page.ID] {
			out = append(out, page)
			if len(out) >= limit {
				break
			}
		}
	}
	return out
}

// MergeConsecutiveNonSystemRoles combines adjacent same-role messages for
// gateways that require strict role alternation.
func MergeConsecutiveNonSystemRoles(messages []models.LLMMessage) []models.LLMMessage {
	out := make([]models.LLMMessage, 0, len(messages))
	for _, message := range messages {
		if message.Role != "system" && len(out) > 0 {
			last := &out[len(out)-1]
			if last.Role == message.Role && len(message.ToolCalls) == 0 && len(last.ToolCalls) == 0 {
				if last.Content == "" {
					last.Content = message.Content
				} else if message.Content != "" {
					last.Content += "\n\n" + message.Content
				}
				continue
			}
		}
		out = append(out, message)
	}
	return out
}

func anyAliasIn(aliases []string, lowerText string) bool {
	for _, alias := range aliases {
		if alias != "" && strings.Contains(lowerText, strings.ToLower(alias)) {
			return true
		}
	}
	return false
}

func codePointTail(text string, limit int) string {
	runes := []rune(text)
	if limit <= 0 || len(runes) <= limit {
		return text
	}
	return string(runes[len(runes)-limit:])
}
