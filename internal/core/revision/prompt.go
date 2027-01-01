package revision

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
	"frthink/internal/textutil"
)

// SystemPrompt is the verbatim v0.8.405 system message for BUBBLE_REVISION
// (no trailing newline, spec §3.4).
const SystemPrompt = "你是克制、保守的中文小说编辑。只审查当前气泡的自然度与去 AI 味、人物逻辑与说话习惯、过度总结或升华；不得改写对白、引号或事实数字。你只输出严格 JSON 修改清单，不解释、不扩写。"

const (
	maxRuleCount      = 24
	maxRuleRunes      = 240
	maxRuleTotalRunes = 2000
)

// Prompt builds and validates the strict 2-message (system + user) request
// messages for one self-revision batch.
func Prompt(batch Batch, allSentences []Sentence, mode Mode, ctx Context, pov *prompts.POVResolution) ([]models.LLMMessage, error) {
	if pov != nil && strings.TrimSpace(ctx.POVNote) == "" {
		ctx.POVNote = prompts.WritingPOVBlock(*pov).Body
	}
	user := buildUserPrompt(batch, allSentences, mode, ctx)
	msgs := []models.LLMMessage{
		{Role: "system", Content: SystemPrompt},
		{Role: "user", Content: user},
	}
	if err := prompts.ValidateDedicatedMessages(prompts.PurposeBubbleRevision, msgs, SystemPrompt); err != nil {
		return nil, err
	}
	return msgs, nil
}

func buildUserPrompt(batch Batch, allSentences []Sentence, mode Mode, ctx Context) string {
	var b strings.Builder
	writePromptHeader(&b, batch)
	writePromptMode(&b, mode, ctx.Instruction)
	writePromptReferences(&b, ctx)
	writePromptRules(&b, ctx.EnabledRules)
	writePromptSentences(&b, batch.Sentences, allSentences)
	writePromptNeighbors(&b, batch)
	b.WriteString(promptOutputRequirements)
	return b.String()
}

func writePromptHeader(b *strings.Builder, batch Batch) {
	b.WriteString(SystemPrompt)
	b.WriteByte('\n')
	if batch.Total > 0 {
		fmt.Fprintf(b, "【批次】%s\n\n", batch.Label())
	} else {
		b.WriteByte('\n')
	}
}

func writePromptMode(b *strings.Builder, mode Mode, instruction string) {
	b.WriteString("【模式】")
	b.WriteString(NormalizeMode(mode).Description())
	b.WriteByte('\n')
	if instr := strings.TrimSpace(instruction); instr != "" {
		b.WriteString("【附加要求】")
		b.WriteString(instr)
		b.WriteByte('\n')
	}
}

func hasPromptReference(ctx Context) bool {
	return strings.TrimSpace(ctx.ImitationExcerpt) != "" ||
		len(ctx.CharacterVoices) > 0 ||
		strings.TrimSpace(ctx.PrecedingContext) != "" ||
		strings.TrimSpace(ctx.POVNote) != ""
}

func writePromptReferences(b *strings.Builder, ctx Context) {
	if !hasPromptReference(ctx) {
		return
	}
	b.WriteString("【只读参考｜仅用于理解文风、人物说话习惯与视角，不得改写、复述或对其输出修改】\n")
	if ex := strings.TrimSpace(ctx.ImitationExcerpt); ex != "" {
		b.WriteString("本书仿写思路（只读节选）：\n")
		b.WriteString(ex)
		b.WriteByte('\n')
	}
	if len(ctx.CharacterVoices) > 0 {
		b.WriteString("实际相关人物说话习惯（只读）：\n")
		for _, voice := range ctx.CharacterVoices {
			name := strings.TrimSpace(voice.Name)
			habit := strings.TrimSpace(voice.Voice)
			if name == "" && habit == "" {
				continue
			}
			fmt.Fprintf(b, "- %s：%s\n", name, habit)
		}
	}
	if pre := strings.TrimSpace(ctx.PrecedingContext); pre != "" {
		b.WriteString("当前气泡之前的短上下文（只读）：\n")
		b.WriteString(pre)
		b.WriteByte('\n')
	}
	if pov := strings.TrimSpace(ctx.POVNote); pov != "" {
		b.WriteString("视角边界（只读）：")
		b.WriteString(pov)
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
}

func writePromptRules(b *strings.Builder, enabled []string) {
	b.WriteString("【启用的审查规则】\n")
	rules := normalizeRules(enabled)
	if len(rules) == 0 {
		b.WriteString("- 保持原意、动作与对白，删除空泛总结和 AI 套话，不强删关键词。\n")
	} else {
		for _, r := range rules {
			b.WriteString("- ")
			b.WriteString(r)
			b.WriteByte('\n')
		}
	}
}

func writePromptSentences(b *strings.Builder, sentences, allSentences []Sentence) {
	b.WriteString("\n【待修改句子｜只允许对这些 ID 输出 ops】\n")
	if len(sentences) == 0 {
		b.WriteString("（本批没有可修改句子）\n")
		return
	}
	for _, sentence := range sentences {
		writePromptSentence(b, sentence, allSentences)
	}
}

func writePromptSentence(b *strings.Builder, sentence Sentence, allSentences []Sentence) {
	fmt.Fprintf(b, "[%s] %s\n", sentence.ID, strings.TrimRight(sentence.Text, "\r\n"))
	if len(sentence.Hints) > 0 {
		b.WriteString("[提示] ")
		b.WriteString(strings.Join(sentence.Hints, "；"))
		b.WriteByte('\n')
	}
	prevIndex := sentence.Index - 1
	if sentence.Index > 0 && prevIndex < len(allSentences) {
		if prevText := strings.TrimSpace(allSentences[prevIndex].Text); prevText != "" {
			b.WriteString("[上文] ")
			b.WriteString(textutil.HeadRunes(prevText, PrevSentenceMaxRunes))
			b.WriteByte('\n')
		}
	}
}

func writePromptNeighbors(b *strings.Builder, batch Batch) {
	if len(batch.PrevNeighbors) == 0 && len(batch.NextNeighbors) == 0 {
		return
	}
	b.WriteString("\n【邻接只读｜仅供参考，不得输出修改】\n")
	for _, neighbor := range batch.PrevNeighbors {
		writePromptNeighbor(b, neighbor)
	}
	for _, neighbor := range batch.NextNeighbors {
		writePromptNeighbor(b, neighbor)
	}
}

func writePromptNeighbor(b *strings.Builder, neighbor Sentence) {
	fmt.Fprintf(
		b,
		"[只读 %s] %s\n",
		neighbor.ID,
		textutil.TruncateRunes(strings.TrimRight(neighbor.Text, "\r\n"), NeighborMaxRunes),
	)
}

const promptOutputRequirements = "\n【输出要求】\n" +
	"只输出严格 JSON，不要代码块或解释。未列出的句子保持原样；没有建议时输出 {\"ops\":[]}。\n" +
	"只审查自然度与去 AI 味、人物逻辑与说话习惯、过度总结/升华；只读参考与邻句不得修改或复述。\n" +
	"delete 表示整句删除，不得删除含对白、引号或关键数字的句子，不得删空或过量删除；\n" +
	"replace 只替换对应的单句，不换行、不跨句扩写、不长篇改写，不得改动对白、引号或事实数字。\n" +
	"每个句子 ID 只能出现一次；不存在的、越界的或只读的 ID 会被拒绝。\n" +
	"示例：{\"ops\":[{\"id\":\"S2\",\"op\":\"delete\",\"reason\":\"空泛总结句\"},{\"id\":\"S5\",\"op\":\"replace\",\"replacement\":\"他握紧刀柄，指节发白。\",\"reason\":\"清除套话\"}]}\n"

func normalizeRules(rules []string) []string {
	seen := make(map[string]struct{}, len(rules))
	var out []string
	totalRunes := 0
	for _, raw := range rules {
		r := strings.TrimSpace(raw)
		if r == "" {
			continue
		}
		if _, dup := seen[r]; dup {
			continue
		}
		seen[r] = struct{}{}
		r = textutil.HeadRunes(r, maxRuleRunes)
		rLen := utf8.RuneCountInString(r)
		if len(out) >= maxRuleCount || totalRunes+rLen > maxRuleTotalRunes {
			break
		}
		out = append(out, r)
		totalRunes += rLen
	}
	return out
}
