package narrative

import (
	"encoding/json"
	"fmt"
	"strings"

	"frthink/internal/core/models"
)

// EntityDedupeSuggestion says that one page is the same person or place as another and
// should be folded into it. It is what one dedupe round over a kind produces.
type EntityDedupeSuggestion struct {
	SourceID      string
	TargetID      string
	CanonicalName string
	ExtraAliases  []string
}

// DedupePayload is the prompt for one kind plus the index tables its answer refers to,
// so the reply's numbers can be turned back into page ids.
type DedupePayload struct {
	Messages     []models.LLMMessage
	CandidateIDs []string
	ExistingIDs  []string
}

// dedupeAnswer is one candidate's row in the model's reply, decoded.
type dedupeAnswer struct {
	duplicateExisting int
	mergeCandidate    int
	canonical         string
	aliases           []string
}

// DedupeKindOrder is the order the pass walks the archive in, the order iOS uses so a
// character merges before the place they were seen in.
var DedupeKindOrder = []EntityKind{EntityCharacter, EntityLocation, EntityArtifact, EntityLore}

// maxDedupeExisting caps the read-only archive a prompt carries, so a book with hundreds
// of pages still fits one request.
const maxDedupeExisting = 40

// BuildDedupeMessages asks the model which of this round's new pages name something the
// archive already holds, or each other. It returns nil when there is nothing to compare,
// which is the case for a single new page with no archive behind it.
func BuildDedupeMessages(kind EntityKind, candidates, existing []EntityPage) *DedupePayload {
	candidatesOfKind := make([]EntityPage, 0, len(candidates))
	for _, page := range candidates {
		if page.Kind == kind && page.ID != "" {
			candidatesOfKind = append(candidatesOfKind, page)
		}
	}
	existingOfKind := make([]EntityPage, 0, len(existing))
	for _, page := range existing {
		if page.Kind == kind && page.ID != "" {
			existingOfKind = append(existingOfKind, page)
		}
	}
	if len(candidatesOfKind) < 2 && (len(candidatesOfKind) == 0 || len(existingOfKind) == 0) {
		return nil
	}
	ranked := DedupeCandidates(existingOfKind, candidatesOfKind, maxDedupeExisting)
	candidateIDs := make([]string, 0, len(candidatesOfKind))
	for _, page := range candidatesOfKind {
		candidateIDs = append(candidateIDs, page.ID)
	}
	existingIDs := make([]string, 0, len(ranked))
	for _, page := range ranked {
		existingIDs = append(existingIDs, page.ID)
	}
	systemPrompt := fmt.Sprintf(`核对「本轮新增候选」之间及候选与「已有档案」之间是否指代同一现实对象或同一人物，只返回一个 JSON 对象：
{"resolutions":[{"id":0,"duplicate_candidate_id":-1,"merge_with_new_id":-1,"canonical_name":"","aliases":[]}]}
硬性规则：
1. 每个候选 `+"`id`"+`（0 到 %d）必须且仅出现一次。
2. 仅当确认为同一实体（例如本名与别称、简称、头衔变体，且身份描述兼容）时才合并；名称相似但实为不同个体或不确定时，必须保持 `+"`duplicate_candidate_id: -1`"+` 且 `+"`merge_with_new_id: -1`"+`。
3. 若命中「已有档案」，填写其 `+"`candidate_id`"+` 到 `+"`duplicate_candidate_id`"+`，并将 `+"`merge_with_new_id`"+` 设为 -1；不要修改已有档案名称。
4. 若与「已有档案」均不同，但与更小序号的本轮候选为同一实体，将 `+"`duplicate_candidate_id`"+` 设为 -1，并将 `+"`merge_with_new_id`"+` 设为该更小序号 `+"`id`"+`。
5. 禁止把无归属泛称（如师父、黑衣人、掌柜）作为合并依据。`, len(candidatesOfKind)-1)
	lines := []string{
		"【实体分类】" + EntityKindLabel(kind) + "（" + string(kind) + "）",
		"【本轮新增候选】",
	}
	for index, page := range candidatesOfKind {
		lines = append(lines, fmt.Sprintf("- id=%d | %s", index, formatEntityPageLine(page)))
	}
	if len(ranked) == 0 {
		lines = append(lines, "【已有档案（只读参考）】无")
	} else {
		lines = append(lines, "【已有档案（只读参考）】")
		for index, page := range ranked {
			lines = append(lines, fmt.Sprintf("- candidate_id=%d | %s", index, formatEntityPageLine(page)))
		}
	}
	return &DedupePayload{
		Messages:     []models.LLMMessage{models.SystemMessage(systemPrompt), models.UserMessage(strings.Join(lines, "\n"))},
		CandidateIDs: candidateIDs,
		ExistingIDs:  existingIDs,
	}
}

// formatEntityPageLine is one page as the prompt shows it: the name, its aliases, and the
// first eighty characters of what the archive knows about it.
func formatEntityPageLine(page EntityPage) string {
	aliasText := ""
	if len(page.Aliases) > 0 {
		aliasText = "（别名：" + strings.Join(page.Aliases, "、") + "）"
	}
	anchor := strings.TrimSpace(page.Identity)
	if anchor == "" {
		anchor = strings.TrimSpace(page.Summary)
	}
	anchor = strings.ReplaceAll(anchor, "\n", "；")
	if clipped := []rune(anchor); len(clipped) > 80 {
		anchor = string(clipped[:80]) + "…"
	}
	if anchor == "" {
		return page.Name + aliasText
	}
	return page.Name + aliasText + "：" + anchor
}

// ParseDedupeResponse turns the model's answer into merge suggestions. Every candidate
// has to appear once: a reply that skips one is treated as unusable rather than read as
// "no duplicate", because a silent default would keep a duplicate the model never
// considered.
func ParseDedupeResponse(raw string, candidateIDs, existingIDs []string) ([]EntityDedupeSuggestion, error) {
	if len(candidateIDs) == 0 {
		return nil, nil
	}
	jsonText, ok := ExtractFirstJSONObject(raw)
	if !ok {
		return nil, fmt.Errorf("去重响应里没有 JSON 对象")
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(jsonText), &object); err != nil {
		return nil, fmt.Errorf("去重响应不是 JSON 字典：%w", err)
	}
	items, ok := firstList(object, "resolutions", "entity_resolutions", "items")
	if !ok || len(items) == 0 {
		return nil, fmt.Errorf("去重响应缺少 resolutions 数组")
	}
	answers := make(map[int]dedupeAnswer, len(items))
	for _, item := range items {
		id, ok := firstInt(item, "id")
		if !ok || id < 0 || id >= len(candidateIDs) {
			continue
		}
		if _, seen := answers[id]; seen {
			continue
		}
		duplicateExisting := -1
		if value, ok := firstInt(item, "duplicate_candidate_id", "duplicateCandidateId"); ok {
			duplicateExisting = value
		}
		mergeCandidate := -1
		if value, ok := firstInt(item, "merge_with_new_id", "mergeWithNewId"); ok {
			mergeCandidate = value
		}
		if duplicateExisting >= len(existingIDs) || duplicateExisting < -1 {
			return nil, fmt.Errorf("去重响应引用了不存在的已有档案 %d", duplicateExisting)
		}
		if mergeCandidate >= len(candidateIDs) || mergeCandidate < -1 || mergeCandidate == id {
			return nil, fmt.Errorf("去重响应引用了不存在的候选 %d", mergeCandidate)
		}
		answers[id] = dedupeAnswer{
			duplicateExisting: duplicateExisting,
			mergeCandidate:    mergeCandidate,
			canonical:         firstString(item, "canonical_name", "canonicalName", "name"),
			aliases:           stringList(item["aliases"]),
		}
	}
	if len(answers) != len(candidateIDs) {
		return nil, fmt.Errorf("去重响应只覆盖了 %d / %d 个候选", len(answers), len(candidateIDs))
	}
	suggestions := make([]EntityDedupeSuggestion, 0, len(candidateIDs))
	for index, candidateID := range candidateIDs {
		entry := answers[index]
		if entry.duplicateExisting >= 0 {
			if target := existingIDs[entry.duplicateExisting]; candidateID != target {
				suggestions = append(suggestions, EntityDedupeSuggestion{
					SourceID: candidateID, TargetID: target, ExtraAliases: entry.aliases,
				})
			}
			continue
		}
		if entry.mergeCandidate < 0 {
			continue
		}
		target, existingTarget := resolveDedupeChain(entry.mergeCandidate, answers, candidateIDs, existingIDs, index)
		if existingTarget != "" {
			if candidateID != existingTarget {
				suggestions = append(suggestions, EntityDedupeSuggestion{
					SourceID: candidateID, TargetID: existingTarget, ExtraAliases: entry.aliases,
				})
			}
			continue
		}
		if candidateID != target {
			suggestions = append(suggestions, EntityDedupeSuggestion{
				SourceID: candidateID, TargetID: target, CanonicalName: entry.canonical, ExtraAliases: entry.aliases,
			})
		}
	}
	return suggestions, nil
}

// resolveDedupeChain walks a candidate's merge pointer up the chain, so A merging into B
// and B into an archive page leaves one suggestion from A to the archive. A cycle stops
// the walk, which keeps a bad answer from looping.
func resolveDedupeChain(start int, answers map[int]dedupeAnswer, candidateIDs, existingIDs []string, from int) (string, string) {
	cursor := start
	visited := map[int]bool{from: true}
	for {
		if visited[cursor] {
			return candidateIDs[from], ""
		}
		visited[cursor] = true
		parent, ok := answers[cursor]
		if !ok {
			return candidateIDs[cursor], ""
		}
		if parent.duplicateExisting >= 0 {
			return candidateIDs[cursor], existingIDs[parent.duplicateExisting]
		}
		if parent.mergeCandidate < 0 {
			return candidateIDs[cursor], ""
		}
		cursor = parent.mergeCandidate
	}
}

// sortEntityPagesForDedupe is unused
