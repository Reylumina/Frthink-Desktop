package narrative

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"frthink/internal/core/models"
)

// DeltaExtraction is the parsed result of one incremental extraction.
type DeltaExtraction struct {
	Delta              PlotNodeDelta
	DroppedSpeculative int
	UngroundedFacts    int
	SceneTransition    *SceneTransitionSignal
}

// BuildExtractionMessages asks the model for state changes that already
// happened in the excerpt, never for future plans.
func BuildExtractionMessages(excerpt string, knownEntities []EntityPage, activeThreads []ProspectiveThread) []models.LLMMessage {
	systemPrompt := `你是一个冷静、只记录已发生事实的叙事状态抽取器。
给定一段刚刚采纳落盘的小说正文，以及当前已知实体列表和未决伏笔列表，请只抽取这段正文里「已经明确发生并写出来的」状态变化，返回一个严格 JSON 对象：
{"new_entities":[{"name":"","kind":"character|location|artifact|lore","identity":"","aliases":[""],"quote":""}],"facts":[{"entity_id":"","attribute":"","value":"","quote":"","retracted":false}],"beliefs":[{"character_id":"","topic":"","believed_truth":"","knows_secret":false,"quote":""}],"threads":[{"thread_id":"","action":"plant|ready|enacted|satisfied|invalidated|update","goal":"","activation_cue":"","recurrence":"once|recurring","related_entity_ids":[""],"quote":""}],"events":[{"id":"","title":"","arc":"","scene":"","participants":[""],"cause":"","development":"","outcome":"","status":"ongoing|resolved","quote":""}],"scene_card":"","scene_transition":{"shifted":false,"previous_layer":"canon_ongoing|canon_closed|subjective_insert","time_anchor":"","neutral_bridge":""}}
硬性约束：
1. 严禁输出 todo、next_steps、未来剧情计划或创作建议，只记录已经发生的事实、角色已知/未知信息变化与伏笔状态迁移。
2. new_entities 仅收录本段新出场、不在已知实体列表内且正文有明确名字的重要实体（龙套路人无需收录）。
3. 每条 new_entities、facts 和 beliefs 都尽量附上正文逐字短引用 quote；无法从原文找到依据时宁可留空也不要编造。
4. attribute 优先使用 location / possession / condition / relation / goal / personality / lore / status。
5. 若本段没有任何需要记录的状态变化，对应数组留空即可。
6. events 只收录本段真正发生的关键事件（一次冲突、一次交易、一次揭示），标题写清发生了什么；arc 填所属故事线，status 在事件因果已闭合时写 resolved；participants 用上面已知实体列表里的 id。
7. scene_transition 只在本段开头明确换场时填写：时间跳跃、地点切换、章节分隔，或转入回忆与梦境。shifted 表示是否换到新场；previous_layer 填 canon_ongoing（上一场仍在同一条主线）、canon_closed（上一场已闭合）或 subjective_insert（回忆、梦境、插叙）；time_anchor 写时间定位，neutral_bridge 用一句中性客观的话衔接上一场的结果。没有换场时 shifted 为 false，其余留空。`
	lines := make([]string, 0)
	if len(knownEntities) > 0 {
		lines = append(lines, "【已知实体（优先复用 entity_id）】")
		sorted := append([]EntityPage(nil), knownEntities...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
		for _, entity := range sorted {
			aliasText := ""
			if len(entity.Aliases) > 0 {
				aliasText = "（别名：" + strings.Join(entity.Aliases, "、") + "）"
			}
			lines = append(lines, fmt.Sprintf("- %s: %s%s [%s]", entity.ID, entity.Name, aliasText, entity.Kind))
		}
	}
	if len(activeThreads) > 0 {
		lines = append(lines, "【当前未决伏笔（优先复用 thread_id）】")
		sorted := append([]ProspectiveThread(nil), activeThreads...)
		sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
		for _, thread := range sorted {
			lines = append(lines, fmt.Sprintf("- %s [%s]: %s", thread.ID, thread.State, thread.Goal))
		}
	}
	lines = append(lines, "【本段新增正文】")
	lines = append(lines, excerpt)
	return []models.LLMMessage{models.SystemMessage(systemPrompt), models.UserMessage(strings.Join(lines, "\n"))}
}

// deltaParser turns one model answer into the events it is allowed to create.
// It holds the grounding context (the node, the excerpt, the offsets and the
// entities already known) so each parsing step reads as a single rule.
type deltaParser struct {
	nodeID          string
	excerpt         string
	pageIndex       int
	baseUTF16Offset int
	now             models.Date

	result     DeltaExtraction
	knownIDs   map[string]bool
	knownNames map[string]bool
	// nameToID resolves a participant the model named instead of giving its id.
	nameToID map[string]string
}

// ParseDelta reads the incremental events out of one model answer. It keeps only
// what the excerpt can ground: an unanchored fact or belief is demoted to
// inferred, and an entity the excerpt never mentions is dropped, because the
// graph must not gain characters nobody wrote.
func ParseDelta(raw, excerpt, nodeID string, pageIndex, baseUTF16Offset int, knownEntities []EntityPage, now models.Date) (DeltaExtraction, error) {
	jsonText, ok := ExtractFirstJSONObject(raw)
	if !ok {
		return DeltaExtraction{}, fmt.Errorf("模型响应中未找到有效 JSON 对象")
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(jsonText), &object); err != nil {
		return DeltaExtraction{}, fmt.Errorf("增量 JSON 结构无效：%w", err)
	}
	if now.IsZero() {
		now = models.Now()
	}
	p := &deltaParser{
		nodeID:          nodeID,
		excerpt:         excerpt,
		pageIndex:       pageIndex,
		baseUTF16Offset: baseUTF16Offset,
		now:             now,
		result:          DeltaExtraction{Delta: PlotNodeDelta{}},
		knownIDs:        map[string]bool{},
		knownNames:      map[string]bool{},
		nameToID:        map[string]string{},
	}
	p.learnKnownEntities(knownEntities)
	p.countSpeculation(object)
	if err := p.checkShape(object); err != nil {
		return DeltaExtraction{}, err
	}
	p.parseNewEntities(object)
	p.parseFacts(object)
	p.parseBeliefs(object)
	p.parseThreads(object)
	p.parseEpisodicEvents(object)
	p.parseSceneCard(object)
	p.parseSceneTransition(object)
	return p.result, nil
}

func (p *deltaParser) learnKnownEntities(knownEntities []EntityPage) {
	for _, page := range knownEntities {
		p.knownIDs[page.ID] = true
		if name := strings.ToLower(strings.TrimSpace(page.Name)); name != "" {
			p.knownNames[name] = true
			p.nameToID[name] = page.ID
		}
		for _, alias := range page.Aliases {
			if alias := strings.ToLower(strings.TrimSpace(alias)); alias != "" {
				p.knownNames[alias] = true
				if _, ok := p.nameToID[alias]; !ok {
					p.nameToID[alias] = page.ID
				}
			}
		}
	}
}

// countSpeculation records the planning keys the model likes to add. They are
// not events, so they are counted as dropped rather than stored.
func (p *deltaParser) countSpeculation(object map[string]any) {
	for _, key := range []string{"todo", "todos", "next_step", "next_steps", "plan", "plans", "future_plans", "suggestions"} {
		if list, ok := object[key].([]any); ok {
			p.result.DroppedSpeculative += len(list)
		} else if object[key] != nil {
			p.result.DroppedSpeculative++
		}
	}
}

// checkShape rejects an answer that carries no event list at all, so a
// mislabelled or truncated reply fails loudly instead of saving nothing.
func (p *deltaParser) checkShape(object map[string]any) error {
	allowed := map[string]bool{
		"new_entities": true, "newEntities": true,
		"facts": true, "fact_events": true, "beliefs": true, "epistemic_beliefs": true,
		"threads": true, "thread_events": true, "scene_card": true, "sceneCard": true,
		"scene_transition": true, "sceneTransition": true,
		"events": true, "episodic_events": true, "episodicEvents": true,
	}
	for key := range object {
		if allowed[key] {
			return nil
		}
	}
	if p.result.DroppedSpeculative > 0 {
		return nil
	}
	return fmt.Errorf("增量 JSON 结构无效：缺少 facts / beliefs / threads / events / scene_card 字段")
}

func (p *deltaParser) anchor(item map[string]any) *TextSpanAnchor {
	return verifiedAnchor(firstString(item, "quote", "evidence"), p.excerpt, p.pageIndex, p.baseUTF16Offset)
}

func (p *deltaParser) parseNewEntities(object map[string]any) {
	items, _ := firstList(object, "new_entities", "newEntities")
	for _, item := range items {
		name := firstString(item, "name", "title")
		if name == "" || p.knownNames[strings.ToLower(name)] {
			continue
		}
		anchor := p.anchor(item)
		grounded := strings.Contains(strings.ToLower(p.excerpt), strings.ToLower(name)) || anchor != nil
		if !grounded {
			continue
		}
		kind := parseEntityKind(firstString(item, "kind", "type"))
		entityID := "auto_" + string(kind) + "_" + models.ContentHash(name)[:8]
		if p.knownIDs[entityID] {
			continue
		}
		aliases := stringList(item["aliases"])
		cleanAliases := make([]string, 0, len(aliases))
		for _, alias := range aliases {
			if alias != "" && !strings.EqualFold(alias, name) {
				cleanAliases = append(cleanAliases, alias)
			}
		}
		page := NewEntityPage(entityID, kind, name)
		page.Aliases = cleanAliases
		page.Identity = firstString(item, "identity", "role", "summary")
		page.UpdatedAt = p.now
		p.result.Delta.EntityPageUpserts = append(p.result.Delta.EntityPageUpserts, page)
		p.knownIDs[entityID] = true
		p.knownNames[strings.ToLower(name)] = true
		for _, alias := range cleanAliases {
			p.knownNames[strings.ToLower(alias)] = true
		}
	}
}

func (p *deltaParser) parseFacts(object map[string]any) {
	items, _ := firstList(object, "facts", "fact_events")
	for index, item := range items {
		entityID := firstString(item, "entity_id", "entityID", "entity")
		attribute := firstString(item, "attribute", "attr")
		value := firstString(item, "value")
		retracted := firstBool(item, "retracted", "is_retracted")
		if entityID == "" || attribute == "" || (value == "" && !retracted) {
			continue
		}
		anchor := p.anchor(item)
		authority := AuthorityCanon
		if anchor == nil {
			authority = AuthorityInferred
			p.result.UngroundedFacts++
		}
		p.result.Delta.FactEvents = append(p.result.Delta.FactEvents, WorldFactEvent{
			ID:       fmt.Sprintf("%s_fact_%d_%s", p.nodeID, index, models.ContentHash(entityID + ":" + attribute + ":" + value)[:8]),
			EntityID: entityID, Attribute: attribute, Value: value, NodeID: p.nodeID,
			Authority: authority, QuoteAnchor: anchor, IsRetracted: retracted, CreatedAt: p.now,
		})
	}
}

func (p *deltaParser) parseBeliefs(object map[string]any) {
	items, _ := firstList(object, "beliefs", "epistemic_beliefs")
	for index, item := range items {
		characterID := firstString(item, "character_id", "characterID", "character")
		topic := firstString(item, "topic")
		truth := firstString(item, "believed_truth", "believedTruth", "truth")
		if characterID == "" || topic == "" || truth == "" {
			continue
		}
		anchor := p.anchor(item)
		authority := AuthorityCanon
		if anchor == nil {
			authority = AuthorityInferred
			p.result.UngroundedFacts++
		}
		p.result.Delta.EpistemicBeliefs = append(p.result.Delta.EpistemicBeliefs, EpistemicBelief{
			ID:          fmt.Sprintf("%s_belief_%d_%s", p.nodeID, index, models.ContentHash(characterID + ":" + topic)[:8]),
			CharacterID: characterID, Topic: topic, BelievedTruth: truth,
			KnowsSecret: firstBool(item, "knows_secret", "knowsSecret"), Authority: authority,
			UpdatedAtNodeID: p.nodeID, QuoteAnchor: anchor, UpdatedAt: p.now,
		})
	}
}

func (p *deltaParser) parseThreads(object map[string]any) {
	items, _ := firstList(object, "threads", "thread_events")
	for index, item := range items {
		threadID := firstString(item, "thread_id", "threadID", "id")
		action := strings.ToLower(firstString(item, "action", "kind"))
		if speculativeAction(action) {
			p.result.DroppedSpeculative++
			continue
		}
		kind, ok := parseThreadAction(action)
		if threadID == "" || !ok {
			continue
		}
		anchor := p.anchor(item)
		authority := AuthorityCanon
		if anchor == nil {
			authority = AuthorityInferred
		}
		event := ProspectiveThreadEvent{
			ID:       fmt.Sprintf("%s_thread_%d_%s", p.nodeID, index, threadID),
			ThreadID: threadID, Kind: kind, Authority: authority,
			NodeID: p.nodeID, CreatedAt: p.now, EvidenceAnchor: anchor,
		}
		if value := optionalString(item, "goal", "title"); value != nil {
			event.Goal = value
		}
		if value := optionalString(item, "activation_cue", "activationCue"); value != nil {
			event.ActivationCue = value
		}
		switch strings.ToLower(firstString(item, "recurrence")) {
		case "recurring":
			value := RecurrenceRecurring
			event.Recurrence = &value
		case "once":
			value := RecurrenceOnce
			event.Recurrence = &value
		}
		event.RelatedEntityIDs = stringList(item["related_entity_ids"])
		if len(event.RelatedEntityIDs) == 0 {
			event.RelatedEntityIDs = stringList(item["relatedEntityIDs"])
		}
		p.result.Delta.ThreadEvents = append(p.result.Delta.ThreadEvents, event)
	}
}

func (p *deltaParser) parseSceneCard(object map[string]any) {
	sceneCard := firstString(object, "scene_card", "sceneCard")
	if sceneCard == "" {
		return
	}
	p.result.Delta.PyramidPatch = &NarrativePyramidPatch{AddedRecentSceneCards: []string{sceneCard}}
}

func verifiedAnchor(quote, excerpt string, pageIndex, baseOffset int) *TextSpanAnchor {
	clean := strings.TrimSpace(quote)
	if clean == "" {
		return nil
	}
	index := strings.Index(excerpt, clean)
	if index < 0 {
		return nil
	}
	paragraph := ""
	for _, line := range strings.Split(excerpt, "\n") {
		if strings.Contains(line, clean) {
			paragraph = line
			break
		}
	}
	if paragraph == "" {
		paragraph = clean
	}
	offset := baseOffset + utf16Length(excerpt[:index])
	anchor := NewTextSpanAnchor(pageIndex, offset, utf16Length(clean), clean, paragraph)
	return &anchor
}

func utf16Length(text string) int {
	return models.UTF16Length(text)
}

func firstList(object map[string]any, keys ...string) ([]map[string]any, bool) {
	for _, key := range keys {
		value, ok := object[key]
		if !ok {
			continue
		}
		items, ok := value.([]any)
		if !ok {
			return nil, false
		}
		out := make([]map[string]any, 0, len(items))
		for _, item := range items {
			if object, ok := item.(map[string]any); ok {
				out = append(out, object)
			}
		}
		return out, true
	}
	return nil, false
}

func firstString(object map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := object[key].(string); ok {
			if trimmed := strings.TrimSpace(value); trimmed != "" {
				return trimmed
			}
		}
	}
	return ""
}

func optionalString(object map[string]any, keys ...string) *string {
	value := firstString(object, keys...)
	if value == "" {
		return nil
	}
	return &value
}

// firstInt reads an integer field that a model may write as a number or a string, which
// is how the dedupe answer reports its indices.
func firstInt(object map[string]any, keys ...string) (int, bool) {
	for _, key := range keys {
		switch value := object[key].(type) {
		case float64:
			return int(value), true
		case int:
			return value, true
		case string:
			trimmed := strings.TrimSpace(value)
			if trimmed == "" {
				continue
			}
			if parsed, err := strconv.Atoi(trimmed); err == nil {
				return parsed, true
			}
		}
	}
	return 0, false
}

func firstBool(object map[string]any, keys ...string) bool {
	for _, key := range keys {
		switch value := object[key].(type) {
		case bool:
			return value
		case string:
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "true", "1", "yes":
				return true
			case "false", "0", "no":
				return false
			}
		case float64:
			return value != 0
		}
	}
	return false
}

func stringList(value any) []string {
	items, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok && strings.TrimSpace(text) != "" {
			out = append(out, strings.TrimSpace(text))
		}
	}
	return out
}

func parseEntityKind(raw string) EntityKind {
	kind, _ := ParseEntityKind(raw)
	return kind
}

// ParseEntityKind accepts the model's English kind names and the Chinese
// synonyms used by the entity extractor prompt.
func ParseEntityKind(raw string) (EntityKind, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "character", "人物", "角色":
		return EntityCharacter, true
	case "location", "地点", "场景":
		return EntityLocation, true
	case "artifact", "物件", "物品", "道具":
		return EntityArtifact, true
	case "lore", "设定", "规则", "世界观":
		return EntityLore, true
	default:
		return EntityCharacter, false
	}
}

func speculativeAction(action string) bool {
	switch action {
	case "todo", "plan", "planned", "next_step", "suggestion":
		return true
	default:
		return false
	}
}

func parseThreadAction(raw string) (ThreadEventKind, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "plant":
		return ThreadPlant, true
	case "ready", "promote_ready", "promoteready":
		return ThreadPromoteReady, true
	case "enacted", "mark_enacted", "markenacted":
		return ThreadMarkEnacted, true
	case "satisfied", "mark_satisfied", "marksatisfied", "resolved":
		return ThreadMarkSatisfied, true
	case "invalidated", "invalidate":
		return ThreadInvalidate, true
	case "update", "update_metadata", "updatemetadata":
		return ThreadUpdateMetadata, true
	default:
		return "", false
	}
}
