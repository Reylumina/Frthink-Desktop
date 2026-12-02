package narrative

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"frthink/internal/core/models"
)

// EntityExtractionResult is the merged set of entity pages and the counts
// shown after an entity pass.
type EntityExtractionResult struct {
	Upserts []EntityPage
	Added   int
	Updated int
}

// BuildEntityExtractionMessages asks the model to refine the four entity
// kinds without inventing facts outside the supplied tail.
func BuildEntityExtractionMessages(manuscriptTail string, existingPages []EntityPage, targetKind *EntityKind) []models.LLMMessage {
	scope := "请覆盖正文中活跃的 `character`（人物）、`location`（地点）、`artifact`（物件）与 `lore`（世界设定）。"
	if targetKind != nil {
		scope = fmt.Sprintf("本次只需重点提取并完善分类为 %#q（%s）的条目。", string(*targetKind), EntityKindLabel(*targetKind))
	}
	systemPrompt := "你是一个严谨的小说设定整理编辑，负责从正文中提炼与更新设定档案。\n" + scope + "\n" +
		"请严格返回一个 JSON 对象（不要输出额外说明）：\n" +
		"{\"entities\":[{\"id\":\"\",\"kind\":\"character|location|artifact|lore\",\"name\":\"\",\"aliases\":[\"\"],\"identity\":\"\",\"summary\":\"\",\"voice_profile\":\"\",\"hard_boundaries\":[\"\"]}]}\n" +
		"约束要求：\n" +
		"1. 若设定已在下方「现有档案」中出现，请沿用其 exact `id`，仅补充或修正有原文依据的新信息。\n" +
		"2. 新发现的重要角色、关键地点、关键物件或世界规则可新建条目（`id` 留空即可），仅依据正文明确描写，不得凭空捏造。\n" +
		"3. `summary` 用 1-3 句简明概括当前设定现状；`voice_profile` 仅人物填写说话口吻或风格；`hard_boundaries` 列出不可违背的行为底线或规则。\n" +
		"4. 若正文中没有任何新增或变更的设定，返回 `{\"entities\":[]}`。"

	relevant := make([]EntityPage, 0, len(existingPages))
	for _, page := range existingPages {
		if targetKind == nil || page.Kind == *targetKind {
			relevant = append(relevant, page)
		}
	}
	sort.SliceStable(relevant, func(i, j int) bool {
		if relevant[i].Kind != relevant[j].Kind {
			return relevant[i].Kind < relevant[j].Kind
		}
		return relevant[i].Name < relevant[j].Name
	})
	lines := make([]string, 0)
	if len(relevant) > 0 {
		lines = append(lines, "【现有档案（优先沿用 id）】")
		limit := min(len(relevant), 60)
		for _, page := range relevant[:limit] {
			aliasText := ""
			if len(page.Aliases) > 0 {
				aliasText = "（别名：" + strings.Join(page.Aliases, "、") + "）"
			}
			summary := strings.TrimSpace(page.Summary)
			summaryPart := ""
			if summary != "" {
				summaryPart = "：" + summary
			}
			lines = append(lines, fmt.Sprintf("- [%s] %s | %s%s%s", page.Kind, page.ID, page.Name, aliasText, summaryPart))
		}
	}
	lines = append(lines, "【正文参考片段】", manuscriptTail)
	return []models.LLMMessage{models.SystemMessage(systemPrompt), models.UserMessage(strings.Join(lines, "\n"))}
}

// ParseEntities merges a model reply into existing pages. An incoming id or
// name resolves to an existing page before a new page is created.
func ParseEntities(raw string, existingPages []EntityPage, targetKind *EntityKind, now models.Date) (EntityExtractionResult, error) {
	jsonText, ok := ExtractFirstJSONObject(raw)
	if !ok {
		return EntityExtractionResult{}, fmt.Errorf("模型响应中未找到有效 JSON 对象")
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(jsonText), &object); err != nil {
		return EntityExtractionResult{}, fmt.Errorf("无法解析为设定 JSON 字典：%w", err)
	}
	items, ok := firstList(object, "entities", "items", "pages")
	if !ok {
		return EntityExtractionResult{}, fmt.Errorf("缺少 entities 数组字段")
	}
	if now.IsZero() {
		now = models.Now()
	}
	byID := make(map[string]EntityPage, len(existingPages))
	usedIDs := make(map[string]bool, len(existingPages))
	for _, page := range existingPages {
		byID[page.ID] = page
		usedIDs[page.ID] = true
	}
	result := EntityExtractionResult{Upserts: make([]EntityPage, 0)}
	for _, item := range items {
		name := firstString(item, "name", "title")
		if name == "" || IsGenericRoleTerm(name) {
			// An unattributed title describes whoever is in the scene; a page for it would
			// collect facts about several people, so the pass drops it.
			continue
		}
		kind := EntityCharacter
		if targetKind != nil {
			kind = *targetKind
		} else if parsed, ok := ParseEntityKind(firstString(item, "kind", "type", "category")); ok {
			kind = parsed
		}
		rawID := firstString(item, "id", "entity_id")
		existing, found := resolveEntityPage(rawID, name, kind, existingPages, byID)
		aliases := extractStringArray(item["aliases"])
		identity := firstString(item, "identity", "role")
		summary := firstString(item, "summary", "description", "brief")
		voice := firstString(item, "voice_profile", "voiceProfile", "voice")
		boundaries := extractStringArray(item["hard_boundaries"])
		if len(boundaries) == 0 {
			boundaries = extractStringArray(item["hardBoundaries"])
		}
		if len(boundaries) == 0 {
			boundaries = extractStringArray(item["boundaries"])
		}
		if found {
			merged := existing
			merged.Aliases = SanitizedAliases(append(append([]string(nil), existing.Aliases...), aliases...), merged.Name)
			if identity != "" {
				merged.Identity = AppendUniqueSentences(existing.Identity, identity)
			}
			if summary != "" {
				merged.Summary = AppendUniqueSentences(existing.Summary, summary)
			}
			if voice != "" && merged.Kind == EntityCharacter {
				merged.VoiceProfile = AppendUniqueSentences(existing.VoiceProfile, voice)
			}
			if len(boundaries) > 0 {
				merged.HardBoundaries = dedupeStrings(append(append([]string(nil), existing.HardBoundaries...), boundaries...))
			}
			changed := !sameStringSlices(merged.Aliases, existing.Aliases) ||
				merged.Identity != existing.Identity || merged.Summary != existing.Summary ||
				merged.VoiceProfile != existing.VoiceProfile ||
				!sameStringSlices(merged.HardBoundaries, existing.HardBoundaries)
			if !changed {
				continue
			}
			merged.UpdatedAt = now
			result.Upserts = append(result.Upserts, merged)
			result.Updated++
			continue
		}
		candidateID := rawID
		if candidateID == "" || usedIDs[candidateID] {
			slug := 0
			for {
				seed := string(kind) + ":" + name
				if slug > 0 {
					seed = fmt.Sprintf("%s:%s:%d", kind, name, slug)
				}
				candidateID = string(kind) + "_" + models.ContentHash(seed)[:12]
				slug++
				if !usedIDs[candidateID] {
					break
				}
			}
		}
		page := NewEntityPage(candidateID, kind, name)
		page.Aliases = SanitizedAliases(aliases, name)
		page.Identity = strings.TrimSpace(identity)
		page.Summary = DeduplicateCrossFieldText(summary, []string{page.Identity})
		page.HardBoundaries = dedupeStrings(boundaries)
		if kind == EntityCharacter {
			page.VoiceProfile = DeduplicateCrossFieldText(voice, []string{page.Identity, page.Summary})
		}
		page.UpdatedAt = now
		result.Upserts = append(result.Upserts, page)
		usedIDs[candidateID] = true
		result.Added++
	}
	return result, nil
}

func resolveEntityPage(id, name string, kind EntityKind, existing []EntityPage, byID map[string]EntityPage) (EntityPage, bool) {
	if id != "" {
		if page, ok := byID[id]; ok {
			return page, true
		}
	}
	lowerName := strings.ToLower(name)
	for _, page := range existing {
		if page.Kind != kind {
			continue
		}
		if strings.ToLower(page.Name) == lowerName {
			return page, true
		}
		for _, alias := range page.Aliases {
			if strings.ToLower(strings.TrimSpace(alias)) == lowerName {
				return page, true
			}
		}
	}
	for _, page := range existing {
		if strings.ToLower(page.Name) == lowerName {
			return page, true
		}
	}
	return EntityPage{}, false
}

func extractStringArray(value any) []string {
	switch current := value.(type) {
	case []string:
		return dedupeStrings(current)
	case []any:
		out := make([]string, 0, len(current))
		for _, item := range current {
			if text, ok := item.(string); ok {
				out = append(out, text)
			}
		}
		return dedupeStrings(out)
	case string:
		parts := strings.FieldsFunc(current, func(r rune) bool {
			return r == '，' || r == '、' || r == ',' || r == '\n'
		})
		return dedupeStrings(parts)
	default:
		return nil
	}
}

func dedupeStrings(items []string) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		clean := strings.TrimSpace(raw)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	return out
}

func sameStringSlices(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

// EntityKindLabel is the Chinese name of a kind. The interface and the extraction prompts
// both need it, so it lives here once instead of being spelled out per page.
func EntityKindLabel(kind EntityKind) string {
	switch kind {
	case EntityLocation:
		return "地点"
	case EntityArtifact:
		return "物件"
	case EntityLore:
		return "设定"
	default:
		return "人物"
	}
}
