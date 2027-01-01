package revision

import (
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

var (
	thinkClosedRe = regexp.MustCompile(`(?is)<think>.*?</think>`)
	thinkOpenRe   = regexp.MustCompile(`(?is)<think>.*$`)
	codeFenceRe   = regexp.MustCompile("(?s)```(?:json)?\\s*(.*?)\\s*```")
)

// Parse extracts raw op objects from a model response and runs full per-op
// and whole-text hard validation against allSentences and allowedIDs.
// If allowedIDs is nil, all sentences in allSentences are editable.
func Parse(raw string, allSentences []Sentence, allowedIDs map[string]struct{}) ([]Op, []Issue, error) {
	items, err := extractOpItems(raw)
	if err != nil {
		return nil, nil, err
	}
	if len(items) == 0 {
		return nil, nil, nil
	}
	if allowedIDs == nil {
		allowedIDs = make(map[string]struct{}, len(allSentences))
		for _, s := range allSentences {
			allowedIDs[s.ID] = struct{}{}
		}
	}
	ops, issues := Validate(items, allSentences, allowedIDs)
	if len(ops) == 0 && len(issues) > 0 {
		return nil, issues, fmt.Errorf("未发现有效修改建议：%s", issues[0].Message)
	}
	return ops, issues, nil
}

func extractOpItems(raw string) ([]map[string]json.RawMessage, error) {
	cleaned := cleanModelOutput(raw)
	objStr := extractOutermostObject(cleaned)
	if objStr == "" {
		return nil, errors.New("模型未返回可解析的 JSON 修改建议")
	}

	var top map[string]json.RawMessage
	if err := jsonv2.Unmarshal([]byte(objStr), &top); err != nil {
		return nil, fmt.Errorf("修改建议 JSON 格式无效（请检查引号与括号）：%w", err)
	}

	var rawArr json.RawMessage
	found := false
	for _, key := range []string{"ops", "patches", "changes"} {
		if v, ok := top[key]; ok {
			rawArr = v
			found = true
			break
		}
	}
	if !found {
		return nil, errors.New("修改建议缺少 ops 数组")
	}

	var rawElems []json.RawMessage
	if err := jsonv2.Unmarshal(rawArr, &rawElems); err != nil {
		return nil, errors.New("修改建议 ops 字段必须为数组")
	}
	if len(rawElems) > MaxOpsCount {
		return nil, errors.New("修改建议条目过多，无法安全处理")
	}
	if len(rawElems) == 0 {
		return nil, nil
	}

	items := make([]map[string]json.RawMessage, 0, len(rawElems))
	for _, elem := range rawElems {
		var obj map[string]json.RawMessage
		if err := jsonv2.Unmarshal(elem, &obj); err != nil {
			items = append(items, nil)
			continue
		}
		items = append(items, obj)
	}
	return items, nil
}

func cleanModelOutput(raw string) string {
	s := thinkClosedRe.ReplaceAllString(raw, "")
	s = thinkOpenRe.ReplaceAllString(s, "")
	if m := codeFenceRe.FindStringSubmatch(s); len(m) >= 2 {
		s = m[1]
	}
	return strings.TrimSpace(s)
}

func extractOutermostObject(s string) string {
	start := strings.IndexByte(s, '{')
	end := strings.LastIndexByte(s, '}')
	if start < 0 || end <= start {
		return ""
	}
	return s[start : end+1]
}

// Validate parses raw JSON op maps, applies all v0.8.405 per-op hard rules,
// resolves duplicates/conflicts, and runs whole-text combination checks.
func Validate(rawItems []map[string]json.RawMessage, allSentences []Sentence, allowedIDs map[string]struct{}) ([]Op, []Issue) {
	if len(allSentences) == 0 {
		return nil, []Issue{{Code: "empty_source", Message: "没有可修改的正文"}}
	}

	byID := make(map[string]Sentence, len(allSentences))
	for _, s := range allSentences {
		byID[strings.ToUpper(s.ID)] = s
	}

	var issues []Issue
	var accepted []Op
	seen := make(map[string]Op)
	conflicted := make(map[string]struct{})

	for idx, obj := range rawItems {
		op, opIssues, ok := validateOpItem(idx, obj, byID, allSentences, allowedIDs)
		issues = append(issues, opIssues...)
		if !ok {
			continue
		}
		accepted, issues = recordValidatedOp(idx, op, accepted, seen, conflicted, issues)
	}

	return ValidateCombination(allSentences, accepted, issues)
}

func validateOpItem(idx int, obj map[string]json.RawMessage, byID map[string]Sentence, allSentences []Sentence, allowedIDs map[string]struct{}) (Op, []Issue, bool) {
	if obj == nil {
		return Op{}, []Issue{{
			Code:       "invalid_item",
			Message:    fmt.Sprintf("第 %d 条建议不是有效对象", idx+1),
			EntryIndex: idx,
		}}, false
	}

	idStr, target, idIssue := parseOpSentenceID(idx, obj, byID, allowedIDs)
	if idIssue != nil {
		return Op{}, []Issue{*idIssue}, false
	}

	action, actIssue := parseOpAction(idx, idStr, obj)
	if actIssue != nil {
		return Op{}, []Issue{*actIssue}, false
	}

	reason, issues := parseOpReason(idx, idStr, obj)
	var replacement string
	if action == ActionDelete {
		if issue := validateDeleteTarget(idx, idStr, target); issue != nil {
			return Op{}, append(issues, *issue), false
		}
	} else {
		rep, repIssue := parseOpReplacement(idx, idStr, obj)
		if repIssue != nil {
			return Op{}, append(issues, *repIssue), false
		}
		replacement = rep
		if issue := validateReplacement(target, replacement, allSentences, idx); issue != nil {
			return Op{}, append(issues, *issue), false
		}
	}

	return Op{
		Action:      action,
		SentenceID:  idStr,
		Replacement: replacement,
		Reason:      reason,
	}, issues, true
}

func parseOpReason(idx int, idStr string, obj map[string]json.RawMessage) (string, []Issue) {
	rRaw, rFound := firstPresent(obj, "reason", "why")
	if !rFound || string(rRaw) == "null" {
		return "", nil
	}
	var rStr string
	if err := jsonv2.Unmarshal(rRaw, &rStr); err != nil {
		return "", []Issue{{
			Code:       "invalid_reason_type",
			SentenceID: idStr,
			Message:    fmt.Sprintf("第 %d 条建议的理由类型无效", idx+1),
			EntryIndex: idx,
		}}
	}
	return strings.TrimSpace(rStr), nil
}

func validateDeleteTarget(idx int, idStr string, target Sentence) *Issue {
	if target.HasDialogue || target.QuoteMarkers != "" {
		return &Issue{
			Code:       "dialogue_protected",
			SentenceID: idStr,
			Message:    "不能删除包含对白或引号的句子",
			EntryIndex: idx,
		}
	}
	if len(target.Numbers) > 0 {
		return &Issue{
			Code:       "number_protected",
			SentenceID: idStr,
			Message:    "不能删除包含关键数字的句子",
			EntryIndex: idx,
		}
	}
	return nil
}

func parseOpReplacement(idx int, idStr string, obj map[string]json.RawMessage) (string, *Issue) {
	repRaw, repFound := firstPresent(obj, "replacement", "text", "content")
	if !repFound {
		return "", &Issue{
			Code:       "missing_replacement",
			SentenceID: idStr,
			Message:    fmt.Sprintf("第 %d 条替换建议缺少 replacement", idx+1),
			EntryIndex: idx,
		}
	}
	var replacement string
	if err := jsonv2.Unmarshal(repRaw, &replacement); err != nil {
		return "", &Issue{
			Code:       "invalid_replacement_type",
			SentenceID: idStr,
			Message:    fmt.Sprintf("第 %d 条替换建议的正文不是字符串", idx+1),
			EntryIndex: idx,
		}
	}
	return replacement, nil
}

func parseOpSentenceID(idx int, obj map[string]json.RawMessage, byID map[string]Sentence, allowedIDs map[string]struct{}) (string, Sentence, *Issue) {
	entryNum := idx + 1
	idRaw, idFound := firstPresent(obj, "id", "sentenceId", "sentence_id")
	if !idFound {
		return "", Sentence{}, &Issue{Code: "missing_id", Message: fmt.Sprintf("第 %d 条建议缺少句子 ID", entryNum), EntryIndex: idx}
	}
	var idStr string
	if err := jsonv2.Unmarshal(idRaw, &idStr); err != nil {
		return "", Sentence{}, &Issue{Code: "invalid_id_type", Message: fmt.Sprintf("第 %d 条建议的句子 ID 类型无效", entryNum), EntryIndex: idx}
	}
	idStr = strings.ToUpper(strings.TrimSpace(idStr))
	if idStr == "" {
		return "", Sentence{}, &Issue{Code: "missing_id", Message: fmt.Sprintf("第 %d 条建议缺少句子 ID", entryNum), EntryIndex: idx}
	}
	target, exists := byID[idStr]
	if !exists {
		return "", Sentence{}, &Issue{Code: "unknown_sentence", SentenceID: idStr, Message: "句子 ID 不存在：" + idStr, EntryIndex: idx}
	}
	if allowedIDs != nil {
		if _, ok := allowedIDs[idStr]; !ok {
			return "", Sentence{}, &Issue{Code: "out_of_range", SentenceID: idStr, Message: "句子 ID 越界或只读，不能修改：" + idStr, EntryIndex: idx}
		}
	}
	return idStr, target, nil
}

func parseOpAction(idx int, idStr string, obj map[string]json.RawMessage) (Action, *Issue) {
	entryNum := idx + 1
	actRaw, actFound := firstPresent(obj, "op", "action", "type")
	if !actFound {
		return "", &Issue{Code: "missing_action", SentenceID: idStr, Message: fmt.Sprintf("第 %d 条建议缺少动作", entryNum), EntryIndex: idx}
	}
	var actStr string
	if err := jsonv2.Unmarshal(actRaw, &actStr); err != nil {
		return "", &Issue{Code: "invalid_action_type", SentenceID: idStr, Message: fmt.Sprintf("第 %d 条建议的动作类型无效", entryNum), EntryIndex: idx}
	}
	action, ok := normalizeAction(actStr)
	if !ok {
		return "", &Issue{Code: "unknown_action", SentenceID: idStr, Message: "不支持的修改动作：" + strings.TrimSpace(actStr), EntryIndex: idx}
	}
	return action, nil
}

func recordValidatedOp(idx int, op Op, accepted []Op, seen map[string]Op, conflicted map[string]struct{}, issues []Issue) ([]Op, []Issue) {
	idStr := op.SentenceID
	if _, bad := conflicted[idStr]; bad {
		return accepted, append(issues, Issue{
			Code:       "duplicate_conflict",
			SentenceID: idStr,
			Message:    "同一句存在冲突建议，已保留原文",
			EntryIndex: idx,
		})
	}
	if prev, dup := seen[idStr]; dup {
		if prev.Action == op.Action && prev.Replacement == op.Replacement {
			return accepted, append(issues, Issue{
				Code:       "duplicate_sentence",
				SentenceID: idStr,
				Message:    "同一句存在重复建议，已保留首条",
				EntryIndex: idx,
			})
		}
		conflicted[idStr] = struct{}{}
		accepted = slices.DeleteFunc(accepted, func(existing Op) bool {
			return existing.SentenceID == idStr
		})
		return accepted, append(issues, Issue{
			Code:       "duplicate_conflict",
			SentenceID: idStr,
			Message:    "同一句存在冲突建议，已保留原文",
			EntryIndex: idx,
		})
	}
	seen[idStr] = op
	return append(accepted, op), issues
}

func firstPresent(obj map[string]json.RawMessage, keys ...string) (json.RawMessage, bool) {
	for _, k := range keys {
		if v, ok := obj[k]; ok {
			return v, true
		}
	}
	return nil, false
}

func normalizeAction(raw string) (Action, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "delete", "remove", "删除":
		return ActionDelete, true
	case "replace", "rewrite", "替换":
		return ActionReplace, true
	default:
		return "", false
	}
}

func validateReplacement(target Sentence, replacement string, allSentences []Sentence, idx int) *Issue {
	if issue := validateReplacementBasics(target, replacement, idx); issue != nil {
		return issue
	}
	if issue := validateReplacementScope(target, replacement, allSentences, idx); issue != nil {
		return issue
	}
	return validateReplacementPreservation(target, replacement, idx)
}

func validateReplacementBasics(target Sentence, replacement string, idx int) *Issue {
	id := target.ID
	if strings.ContainsAny(replacement, "\n\r\u2028\u2029") {
		return &Issue{Code: "replacement_multiline", SentenceID: id, Message: "替换正文不得换行或跨段", EntryIndex: idx}
	}
	if strings.TrimSpace(replacement) == "" {
		return &Issue{Code: "empty_replacement", SentenceID: id, Message: "替换正文不能为空", EntryIndex: idx}
	}
	origTrimmed := strings.TrimRight(target.Text, "\r\n")
	if replacement == origTrimmed || replacement == target.Text {
		return &Issue{Code: "noop_replacement", SentenceID: id, Message: "替换正文与原句相同", EntryIndex: idx}
	}
	origLen := utf8.RuneCountInString(origTrimmed)
	repLen := utf8.RuneCountInString(replacement)
	maxAllowed := min(8000, max(2*origLen, origLen+24))
	if repLen > maxAllowed {
		return &Issue{Code: "replacement_too_long", SentenceID: id, Message: "替换正文过长，已拒绝异常扩写", EntryIndex: idx}
	}
	if replacementLosesContent(target, replacement) {
		return &Issue{Code: "content_loss", SentenceID: id, Message: "替换会删除过多有效文字", EntryIndex: idx}
	}
	return nil
}

func replacementLosesContent(target Sentence, replacement string) bool {
	if target.AlnumCount <= 0 {
		return false
	}
	repAlnum := countAlnum(replacement)
	return repAlnum == 0 || (target.AlnumCount >= 8 && repAlnum*3 < target.AlnumCount)
}

func validateReplacementScope(target Sentence, replacement string, allSentences []Sentence, idx int) *Issue {
	id := target.ID
	splitRep := Split(replacement)
	if len(splitRep) != 1 || splitRep[0].Text != replacement {
		return &Issue{Code: "cross_sentence_replacement", SentenceID: id, Message: "替换正文只能是单句，不得跨句扩写", EntryIndex: idx}
	}
	for _, other := range allSentences {
		if other.ID == id {
			continue
		}
		otherText := strings.TrimSpace(other.Text)
		if utf8.RuneCountInString(otherText) >= 6 && strings.Contains(replacement, otherText) {
			return &Issue{Code: "cross_sentence_copy", SentenceID: id, Message: "替换正文包含其他句子的原文，疑似跨句扩写", EntryIndex: idx}
		}
	}
	return nil
}

func validateReplacementPreservation(target Sentence, replacement string, idx int) *Issue {
	id := target.ID
	repSpans, repMarkers := scanQuotes(replacement)
	if !quoteSpansEqual(target.QuoteSpans, repSpans) || target.QuoteMarkers != repMarkers {
		return &Issue{Code: "dialogue_changed", SentenceID: id, Message: "不得改写、删除或新增对白与引号", EntryIndex: idx}
	}
	for _, frag := range target.DialogueFragments {
		if !strings.Contains(replacement, frag) {
			return &Issue{Code: "dialogue_changed", SentenceID: id, Message: "不得改写、删除或新增对白与引号", EntryIndex: idx}
		}
	}

	repNumbers := extractFactNumbers(replacement)
	if !slices.Equal(target.Numbers, repNumbers) {
		return &Issue{Code: "number_changed", SentenceID: id, Message: "不得改动、删除或新增事实数字", EntryIndex: idx}
	}
	return nil
}

func quoteSpansEqual(a, b []QuoteSpan) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Text != b[i].Text {
			return false
		}
	}
	return true
}

// ValidateCombination enforces whole-document safety checks (blank-version
// guard and 60% max deletion ratio) across a combined op set.
func ValidateCombination(allSentences []Sentence, ops []Op, issues []Issue) ([]Op, []Issue) {
	if len(ops) == 0 {
		return nil, issues
	}
	current := slices.Clone(ops)
	maxIter := len(allSentences) + 2
	for range maxIter {
		revised, _ := Apply(allSentences, current)
		if strings.TrimSpace(revised) == "" {
			kept, nextIssues, dropped := dropDeleteOps(current, issues,
				"blank_version", "不能删除全部正文，至少保留一句")
			if dropped {
				current, issues = kept, nextIssues
				continue
			}
			issues = append(issues, Issue{Code: "blank_version", Message: "不能删除全部正文，至少保留一句"})
			return nil, issues
		}
		if deletionExceedsLimit(allSentences, current) {
			kept, nextIssues, dropped := dropDeleteOps(current, issues,
				"excessive_deletion", "删除内容过多，请保留原文主体")
			if dropped {
				current, issues = kept, nextIssues
				continue
			}
			return nil, append(issues, Issue{Code: "excessive_deletion", Message: "删除内容过多，请保留原文主体"})
		}
		return current, issues
	}
	return current, issues
}

func dropDeleteOps(ops []Op, issues []Issue, code, message string) ([]Op, []Issue, bool) {
	var kept []Op
	dropped := false
	for _, op := range ops {
		if op.Action != ActionDelete {
			kept = append(kept, op)
			continue
		}
		dropped = true
		issues = append(issues, Issue{
			Code:       code,
			SentenceID: op.SentenceID,
			Message:    message,
		})
	}
	return kept, issues, dropped
}

func deletionExceedsLimit(allSentences []Sentence, ops []Op) bool {
	totalChars := totalSentenceRunes(allSentences)
	deletedChars := deletedSentenceRunes(allSentences, ops)
	return totalChars > 0 && deletedChars*100 > totalChars*60
}

func totalSentenceRunes(all []Sentence) int {
	total := 0
	for _, s := range all {
		total += utf8.RuneCountInString(s.Text)
	}
	return total
}

func deletedSentenceRunes(all []Sentence, ops []Op) int {
	byID := make(map[string]Sentence, len(all))
	for _, s := range all {
		byID[s.ID] = s
	}
	total := 0
	for _, op := range ops {
		if op.Action == ActionDelete {
			if s, ok := byID[op.SentenceID]; ok {
				total += utf8.RuneCountInString(s.Text)
			}
		}
	}
	return total
}

// Apply deterministically applies ops to sentences and returns the revised
// full text along with diff preview entries (all pre-selected by default).
func Apply(sentences []Sentence, ops []Op) (string, []DiffEntry) {
	opMap := make(map[string]Op, len(ops))
	for _, op := range ops {
		opMap[strings.ToUpper(op.SentenceID)] = op
	}
	var out strings.Builder
	var diff []DiffEntry
	for _, s := range sentences {
		op, ok := opMap[s.ID]
		if !ok {
			out.WriteString(s.Text)
			continue
		}
		switch op.Action {
		case ActionDelete:
			diff = append(diff, DiffEntry{
				SentenceID: s.ID,
				Action:     ActionDelete,
				Original:   strings.TrimRight(s.Text, "\r\n"),
				Revised:    "",
				Reason:     op.Reason,
				Selected:   true,
			})
		case ActionReplace:
			suffix := trailingNewlines(s.Text)
			revised := op.Replacement + suffix
			out.WriteString(revised)
			diff = append(diff, DiffEntry{
				SentenceID: s.ID,
				Action:     ActionReplace,
				Original:   strings.TrimRight(s.Text, "\r\n"),
				Revised:    op.Replacement,
				Reason:     op.Reason,
				Selected:   true,
			})
		default:
			out.WriteString(s.Text)
		}
	}
	return out.String(), diff
}

func trailingNewlines(s string) string {
	trimmed := strings.TrimRight(s, "\r\n")
	return s[len(trimmed):]
}
