// Package prompts is the verbatim port of the 64 prompt templates in
// docs/spec/04-prompts.md. Text must not be reworded: the model's behavior
// and the prompt parity checks depend on exact strings.
package prompts

import (
	"strconv"
	"strings"

	"frthink/internal/core/models"
)

// FreeWritingAgentBase is P01, writing agent base guidelines.
const FreeWritingAgentBase = `适用于各类写作、续写、润色、重写及相关讨论。
准确理解用户意图。生成的内容均作为对话中的候选稿呈现，是否写入、编辑或追加到正文，由用户决定。
需要回顾前文时，可调用只读工具精读已写正文，读取范围仅限续写锚点之前。
依据本次提供的资料作答，遇到未提供的信息时如实说明。探讨问题时直接作答，收到写作要求时再输出正文。
坚持实事求是，清晰区分确切事实与尚待确认的推测；回复紧扣当下需求，直接呈现结果。`

// ProjectAssistantTemplate is P02, project assistant supplement.
const ProjectAssistantTemplate = `本书写作助手补充指令（仅当前项目）：
{{本书写作助手补充指令正文}}`

// SkillBlockTemplate is P04, skill block.
const SkillBlockTemplate = `# {{技能名}}
{{技能内容}}`

// StylePreferenceTemplate is P05, AI flavor review rules.
const StylePreferenceTemplate = `AI 味审查规则（写作时严格遵守）：
{{aiFlavorRules}}`

// UniverseBlockTemplate is P06, shared universe block.
const UniverseBlockTemplate = `# 宇宙共享：{{宇宙名}}
{{内容}}`

// ImitationTemplateBlockTemplate is P07, imitation template block.
const ImitationTemplateBlockTemplate = `仿写模板：
{{仿写模板正文}}`

// PlotOutlineBlockTemplate is P08, plot outline block.
const PlotOutlineBlockTemplate = `剧情梗概（按已确认剧情顺序参考，不得覆盖正文事实）：
{{剧情梗概正文}}`

// CorpusEntryBlockTemplate is P09, corpus entry block.
const CorpusEntryBlockTemplate = `# {{语料库名}} / {{条目名}}
分类：{{分类}}

可选表达参考（不是本书事实，不得直接续接为已发生剧情）：
{{原句}}`

// WorldbookBlockTemplate is P10, worldbook entry block.
const WorldbookBlockTemplate = `# {{词条名}}
{{词条内容}}`

// CharacterBlockTemplate is P11, character card block (Android v0.8.405).
const CharacterBlockTemplate = `# {{人物名}}
身份：{{identity}}
性格：{{personality}}
说话方式：{{voice}}
边界：{{boundaries}}
目标：{{goals}}
别名：{{aliases}}
{{自定义词条名}}：{{自定义词条内容}}`

// LongTermRulesLogBlockTemplate is P12, long-term rules log block.
const LongTermRulesLogBlockTemplate = `【长期写作规则日志】
{{长期规则日志正文}}
【日志结束｜只用于长期规则，不是当前剧情任务；正文是唯一故事事实，本轮用户指令优先】`

// AuthoritativeBodyTemplate is P13, authoritative body block.
const AuthoritativeBodyTemplate = `【当前书稿正文｜{{范围}}】
这是本书当前唯一有效的正文版本。续写任务只能从正文末尾之后生成，不得复述、改写或重新输出已有正文，尤其不得重复最后一句或最后一段；只输出新增内容。
如果当前指令要求人物卡、分析、模板、梗概等非正文任务，按该指令完成，不要把续写规则套用到任务结果。
【正文开始】
{{正文}}
【正文结束｜以上均为已存在正文，续写从最后一个可见字符之后开始】`

// ContinuationAnchorTemplate is P14, continuation anchor block.
const ContinuationAnchorTemplate = `【指定续写锚点｜已有回复末尾，仅用于定位，不代表已写入正文】
{{锚点文本}}
【锚点结束｜只从该处之后生成新内容】`

// ContinueLatestBubbleInstruction is P15, continue the latest bubble.
const ContinueLatestBubbleInstruction = "继续当前最新气泡：优先从本轮明确提供的“指定续写锚点”最后一个字符之后生成；若没有指定锚点，则从“当前书稿正文”标记的末尾之后继续。不要复述、改写或重新输出锚点及已有正文，只输出新增内容，保持情节、人物与语气连续。"

// ContinueLastFragmentInstruction is P16, continue the last fragment.
const ContinueLastFragmentInstruction = "上一条助手消息只是同一条回复已经生成的末尾片段。请直接从该片段最后一个字符之后继续；不要复述、改写或重复片段中的内容，不要总结，保持上下文、语气和格式连续。"

// Task output contract key and title.
const (
	TaskOutputContractKey   = "builtin:task-output-contract"
	TaskOutputContractTitle = "任务输出格式"
)

// Render replaces {{key}} placeholders once, without expanding values.
func Render(template string, values map[string]string) string {
	if len(values) == 0 || !strings.Contains(template, "{{") {
		return template
	}
	if len(values) <= 2 {
		var pairs [2]templateReplacement
		pairCount := 0
		for key, value := range values {
			pairs[pairCount] = templateReplacement{placeholder: "{{" + key + "}}", value: value}
			pairCount++
		}
		return renderSmallTemplate(template, pairs[:pairCount])
	}
	return renderLargeTemplate(template, values)
}

type templateReplacement struct {
	placeholder string
	value       string
}

func renderSmallTemplate(template string, pairs []templateReplacement) string {
	var out strings.Builder
	out.Grow(estimatedRenderedSize(template, pairs))
	pos := 0
	for pos < len(template) {
		bestIndex, bestPair := nextTemplateMatch(template, pos, pairs)
		if bestPair < 0 {
			if pos == 0 {
				return template
			}
			out.WriteString(template[pos:])
			break
		}
		out.WriteString(template[pos:bestIndex])
		out.WriteString(pairs[bestPair].value)
		pos = bestIndex + len(pairs[bestPair].placeholder)
	}
	return out.String()
}

func estimatedRenderedSize(template string, pairs []templateReplacement) int {
	size := len(template)
	for _, pair := range pairs {
		if len(pair.value) > len(pair.placeholder) {
			size += (len(pair.value) - len(pair.placeholder)) * strings.Count(template, pair.placeholder)
		}
	}
	return size
}

func nextTemplateMatch(template string, pos int, pairs []templateReplacement) (bestIndex, bestPair int) {
	bestIndex, bestPair = -1, -1
	for index, candidate := range pairs {
		offset := strings.Index(template[pos:], candidate.placeholder)
		if offset < 0 {
			continue
		}
		at := pos + offset
		if bestIndex < 0 || at < bestIndex ||
			(at == bestIndex && len(candidate.placeholder) > len(pairs[bestPair].placeholder)) {
			bestIndex, bestPair = at, index
		}
	}
	return bestIndex, bestPair
}

func renderLargeTemplate(template string, values map[string]string) string {
	pairs := make([]string, 0, len(values)*2)
	for key, value := range values {
		pairs = append(pairs, "{{"+key+"}}", value)
	}
	return strings.NewReplacer(pairs...).Replace(template)
}

type characterBlockBuilder struct {
	lines []string
}

func (b *characterBlockBuilder) addField(label, val string) {
	if s := models.SingleLine(val); s != "" {
		b.lines = append(b.lines, label+"："+s)
	}
}

func (b *characterBlockBuilder) addAliases(aliases []string) {
	singles := make([]string, 0, len(aliases))
	for _, alias := range aliases {
		if s := models.SingleLine(alias); s != "" {
			singles = append(singles, s)
		}
	}
	if len(singles) > 0 {
		b.lines = append(b.lines, "别名："+strings.Join(singles, "、"))
	}
}

func (b *characterBlockBuilder) addCustomEntries(entries []models.CharacterCardCustomEntry) {
	for _, entry := range entries {
		title := models.SingleLine(entry.Title)
		body := models.SingleLine(entry.Body)
		if title != "" && body != "" {
			b.lines = append(b.lines, title+"："+body)
		}
	}
}

func (b *characterBlockBuilder) render(name string) string {
	hasFields := (name == "" && len(b.lines) > 0) || (name != "" && len(b.lines) > 1)
	if !hasFields {
		if name == "" {
			return ""
		}
		return "# " + name + "\n（仅保留姓名与视角身份）"
	}
	return strings.Join(b.lines, "\n")
}

// CharacterBlockForAnchor renders one character card (P11) aligned with Android
// v0.8.405. When trimForAnchor is true (continuationAnchorOffset >= 0), goals,
// aliases, and custom entries are omitted.
func CharacterBlockForAnchor(card models.CharacterCard, trimForAnchor bool) string {
	name := models.SingleLine(card.Name)
	var b characterBlockBuilder
	if name != "" {
		b.lines = append(b.lines, "# "+name)
	}
	b.addField("身份", card.Identity)
	b.addField("性格", card.Personality)
	b.addField("说话方式", card.Voice)
	for _, sample := range card.VoiceSamples {
		b.addField("对白示例", sample)
	}
	b.addField("边界", card.Boundaries)
	if !trimForAnchor {
		b.addField("目标", card.Goals)
		b.addAliases(card.Aliases)
		b.addCustomEntries(card.CustomEntries)
	}
	return b.render(name)
}

// CharacterBaseline renders the read-only baseline line for P30.
func CharacterBaseline(card models.CharacterCard) string {
	out := "人物：" + card.Name
	if len(card.Aliases) > 0 {
		out += "\n别称：" + strings.Join(card.Aliases, "、")
	}
	return out
}

// BodyRange is the {{范围}} value of P13.
type BodyRange struct {
	Kind  string // "anchor", "full", "tail", "range"
	Count int
	Start int
	End   int
}

// FullBodyRange means the whole manuscript.
func FullBodyRange() BodyRange {
	return BodyRange{Kind: "full"}
}

// TailBodyRange means the last Count code points.
func TailBodyRange(count int) BodyRange {
	return BodyRange{Kind: "tail", Count: count}
}

// RangeBodyRange means a 0-based [start, end) code point slice of the manuscript.
func RangeBodyRange(start, end int) BodyRange {
	return BodyRange{Kind: "range", Count: max(0, end-start), Start: start, End: end}
}

// AnchorBodyRange means everything before the anchor, Count code points.
func AnchorBodyRange(count int) BodyRange {
	return BodyRange{Kind: "anchor", Count: count}
}

// Label renders the range for the P13 heading.
func (r BodyRange) Label() string {
	switch r.Kind {
	case "anchor":
		return "锚点前 " + strconv.Itoa(r.Count) + " 字"
	case "tail":
		return "末尾 " + strconv.Itoa(r.Count) + " 字"
	case "range":
		if r.End <= r.Start {
			return "正文第 0 字"
		}
		return "正文第 " + strconv.Itoa(r.Start+1) + "–" + strconv.Itoa(r.End) + " 字"
	default:
		return "全文"
	}
}

// CharacterJSONContract concatenates P20/P21 + P22 + optional P23 + P24.
func CharacterJSONContract(full bool, targetCharacter string, incremental bool) string {
	text := CharacterContractCompact
	if full {
		text = CharacterContractFull
	}
	text += CharacterContractExtra
	if targetCharacter != "" {
		text += Render(TargetCharacterClauseTemplate, map[string]string{"目标角色名": targetCharacter})
	}
	if incremental {
		text += IncrementalCharacterClause
	}
	return text
}

// MaterialBaselineTitle renders P37.
func MaterialBaselineTitle(plot bool) string {
	value := "仿写模板"
	if plot {
		value = "剧情梗概"
	}
	return Render(MaterialBaselineTitleTemplate, map[string]string{"剧情梗概|仿写模板": value})
}

// IncrementalMaterialUserMessage renders P39.
func IncrementalMaterialUserMessage(plot bool) string {
	value := "仿写模板"
	if plot {
		value = "剧情梗概"
	}
	return Render(IncrementalMaterialUserTemplate, map[string]string{"剧情梗概|仿写模板": value})
}

// MaterialContract is P19 plus the matching built-in appendix.
func MaterialContract(plot bool, instruction string) string {
	if instruction == "" {
		if plot {
			instruction = PlotOutlineInstructionDefault
		} else {
			instruction = ImitationInstructionDefault
		}
	}
	if plot {
		return instruction + MaterialAppendixPlot
	}
	return instruction + MaterialAppendixImitation
}

// Segment describes one manuscript segment.
type Segment struct {
	Index int
	Total int
	Start int
	End   int
}

// Range renders "start–end".
func (s Segment) Range() string {
	return strconv.Itoa(s.Start) + SegmentRangeSeparator + strconv.Itoa(s.End)
}

// SegmentBody renders P29.
func SegmentBody(text string, segment *Segment) string {
	if segment == nil {
		return text
	}
	return Render(SegmentBodyTemplate, map[string]string{
		"段序号":  strconv.Itoa(segment.Index),
		"总段数":  strconv.Itoa(segment.Total),
		"字符范围": segment.Range(),
		"正文片段": text,
	})
}

// SegmentExtractionMessage renders P27/P28, dropping the prefix when the
// segment is unknown.
func SegmentExtractionMessage(incremental bool, segment *Segment) string {
	template := SegmentExtractionInitialTemplate
	if incremental {
		template = SegmentExtractionIncrementalTemplate
	}
	if segment != nil {
		return Render(template, map[string]string{
			"段序号": strconv.Itoa(segment.Index),
			"总段数": strconv.Itoa(segment.Total),
			"起":   strconv.Itoa(segment.Start),
			"止":   strconv.Itoa(segment.End),
		})
	}
	if idx := strings.Index(template, "）。"); idx >= 0 {
		return template[idx+len("）。"):]
	}
	return template
}

// LongTermRulesUserMessage renders P55.
func LongTermRulesUserMessage(priorSummary string, turns []string) string {
	log := strings.TrimSpace(priorSummary)
	var b strings.Builder
	b.WriteString("【已有长期规则日志｜需要过滤、合并】\n")
	if log == "" {
		b.WriteString(MarkerEmptyLogPlaceholder)
	} else {
		b.WriteString(priorSummary)
	}
	b.WriteString("\n【新增的已结束用户轮次】\n")
	for _, turn := range turns {
		b.WriteString("用户消息：\n")
		b.WriteString(turn)
		b.WriteString("\n\n")
	}
	b.WriteString("【数据结束】")
	return b.String()
}

// CorpusRequestBody renders the P58 JSON user message.
func CorpusRequestBody(rules string, categories, fragments []string) string {
	if rules == "" {
		rules = CorpusDefaultRules
	}
	rows := make([]string, 0, len(fragments))
	for index, fragment := range fragments {
		rows = append(rows, `{"source": "C`+strconv.Itoa(index)+`", "text": `+JSONString(fragment)+`}`)
	}
	categoryList := make([]string, 0, len(categories))
	for _, category := range categories {
		categoryList = append(categoryList, JSONString(category))
	}
	return `{"rules": ` + JSONString(rules) +
		`, "categories": [` + strings.Join(categoryList, ", ") +
		`], "fragments": [` + strings.Join(rows, ", ") + `]}`
}

// JSONString escapes a string for a JSON document.
func JSONString(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range value {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 {
				b.WriteString(`\u`)
				const hex = "0123456789abcdef"
				b.WriteByte('0')
				b.WriteByte('0')
				b.WriteByte(hex[(r>>4)&0xf])
				b.WriteByte(hex[r&0xf])
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}
