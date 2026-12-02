package narrative

import (
	"fmt"
	"strings"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// bookWithParagraphs builds a manuscript of paragraphs, each opening with its own
// number so a selection can be located in the book, and each long enough to
// qualify as an exemplar window.
func bookWithParagraphs(count int) string {
	lines := make([]string, 0, count)
	for index := 0; index < count; index++ {
		lines = append(lines, fmt.Sprintf("第%d段。雨落在铁皮屋顶上，声音一阵密一阵疏。他数着木梁上的水痕，等她开口。", index+1)+
			"“你回来了。”她说。他没有回答，只把湿透的外衣挂在门后。")
	}
	return strings.Join(lines, "\n\n")
}

func TestStyleChunksCoverTheManuscriptWithoutGaps(t *testing.T) {
	text := bookWithParagraphs(40)
	chunks := styleChunks(text, 200, 0)
	if len(chunks) < 4 {
		t.Fatalf("a 40-paragraph book produced %d chunks", len(chunks))
	}
	if joined := strings.Join(chunkTexts(chunks), ""); joined != text {
		t.Fatalf("the chunks lost %d characters of the book", len([]rune(text))-len([]rune(joined)))
	}
	for _, chunk := range chunks {
		if got := llm.Estimate(chunk.Text); got > 260 {
			t.Fatalf("a chunk of budget 200 measures %d tokens", got)
		}
	}
}

func chunkTexts(chunks []styleChunk) []string {
	out := make([]string, 0, len(chunks))
	for _, chunk := range chunks {
		out = append(out, chunk.Text)
	}
	return out
}

func TestExemplarPassagesSpreadAcrossTheBook(t *testing.T) {
	text := bookWithParagraphs(60)
	passages := SelectExemplarPassages(text, 5)
	if len(passages) != 5 {
		t.Fatalf("selected %d passages out of a book with windows", len(passages))
	}
	seen := make(map[string]bool, len(passages))
	for _, passage := range passages {
		if seen[passage] {
			t.Fatalf("the same passage was selected twice")
		}
		seen[passage] = true
		if len([]rune(passage)) < 180 || countSentenceEnds(passage) < 3 {
			t.Fatalf("a passage of %d runes does not qualify", len([]rune(passage)))
		}
	}
	// The selection walks the book from front to back, so the passages appear in
	// the order they were written.
	previous := -1
	for _, passage := range passages {
		offset := strings.Index(text, passage)
		if offset < 0 {
			t.Fatalf("a selected passage is not part of the book")
		}
		if offset <= previous {
			t.Fatalf("the selection is out of order at offset %d after %d", offset, previous)
		}
		previous = offset
	}
}

func TestExemplarPassagesAvoidADialogueHeavyWindow(t *testing.T) {
	// Every window is narration except one made only of quoted lines, which the
	// speech ceiling has to steer around when the slot lands on it.
	narration := "雨落在铁皮屋顶上，声音一阵密一阵疏。他数着木梁上的水痕，等她开口。" +
		"他没有回答，只把湿透的外衣挂在门后。炉子里的火低下去，屋子暗了一层。"
	speech := "“你回来了。”她说。“路上有人跟着。”他没有抬头，只问她吃了没有。" +
		"“吃了。”她说。“雨太大了。”他说。“嗯。”她说。“明天再走。”他说。“好。”她说。"
	parts := make([]string, 0, 30)
	for index := 0; index < 30; index++ {
		if index == 15 {
			parts = append(parts, speech)
			continue
		}
		parts = append(parts, narration)
	}
	text := strings.Join(parts, "\n\n")
	passages := SelectExemplarPassages(text, 3)
	if len(passages) == 0 {
		t.Fatalf("no passage was selected")
	}
	for _, passage := range passages {
		if strings.HasPrefix(passage, "“你回来了。”她说。“路上有人跟着。”") {
			t.Fatalf("the conversation-only window was selected")
		}
	}
}

func TestOverviewSampleKeepsTheTextWhenItFits(t *testing.T) {
	text := bookWithParagraphs(3)
	if got := BuildOverviewSample(text, 100000); got != text {
		t.Fatalf("a book inside the budget came back changed")
	}
}

func TestOverviewSampleSpreadsAcrossTheBook(t *testing.T) {
	text := bookWithParagraphs(80)
	// The budget divided by 820 is the number of buckets, as on iOS, so a sample
	// that has separators needs room for more than one.
	sample := BuildOverviewSample(text, 4000)
	if got := llm.Estimate(sample); got > 4400 {
		t.Fatalf("a 4000-token budget produced %d tokens", got)
	}
	if !strings.Contains(sample, "\n\n---\n\n") {
		t.Fatalf("a layered sample of 80 paragraphs has no separators")
	}
	parts := strings.Split(sample, "\n\n---\n\n")
	first := strings.Index(text, parts[0])
	last := strings.Index(text, parts[len(parts)-1])
	if first < 0 || last < 0 {
		t.Fatalf("a sampled part is not part of the book")
	}
	if first > len(text)/10 {
		t.Fatalf("the sample opens at offset %d instead of near the beginning", first)
	}
	if last < len(text)*3/4 {
		t.Fatalf("the sample stops at offset %d of %d", last, len(text))
	}
}

func TestDistillMessagesAskForTheImitationGuide(t *testing.T) {
	messages := DistillMessages("雨落在屋顶上。", AnalyzeStyleFingerprint("雨落在屋顶上。"), "", 32768)
	if len(messages) != 2 {
		t.Fatalf("the request has %d messages", len(messages))
	}
	system := messages[0].Content
	for _, want := range []string{
		"450 字以内",
		"节奏与对白基线",
		"核心笔法",
		"本书应避开的写法",
		"不写赞美或泛泛的去 AI 味套话",
		"在其基础上融合去重并保持精炼",
	} {
		if !strings.Contains(system, want) {
			t.Fatalf("the system prompt does not ask for %q", want)
		}
	}
	if strings.Contains(strings.ReplaceAll(system, "**", ""), "**") {
		t.Fatalf("the prompt carries a disguised markdown mark")
	}
	if !strings.Contains(system, "不用 >、+、---、代码块或 **") {
		t.Fatalf("the prompt does not forbid checklist marks")
	}
	if messages[0].Role != "system" || messages[1].Role != "user" {
		t.Fatalf("roles are %q and %q", messages[0].Role, messages[1].Role)
	}
}

func TestDistillMessagesPlaceTheStatisticsAndTheExistingTemplate(t *testing.T) {
	fingerprint := StyleFingerprint{AverageSentenceLength: 12.5, ShortSentenceRatio: 0.42, DialogueRatio: 0.31, AverageParagraphLength: 48}
	user := DistillMessages("正文", fingerprint, "", 32768)[1].Content
	if !strings.HasPrefix(user, "参考统计：句均 12.5 字｜短句(≤10字)占比 42%｜对白占比 31%｜段均 48 字") {
		t.Fatalf("the statistics line reads %q", strings.SplitN(user, "\n", 2)[0])
	}
	if !strings.Contains(user, "已有仿写模板（如有则融合去重，无则忽略）：\n无\n") {
		t.Fatalf("an empty template was not reported as 无")
	}
	if !strings.Contains(user, "\n\n全书样章：\n正文") {
		t.Fatalf("the sample is not the last thing in the request")
	}

	fused := DistillMessages("正文", fingerprint, "  已有规范  ", 32768)[1].Content
	if !strings.Contains(fused, "无则忽略）：\n已有规范\n") {
		t.Fatalf("an existing template was not carried into the request")
	}
}

func TestDistillSampleFitsTheSmallerBudget(t *testing.T) {
	text := bookWithParagraphs(60)
	small := DistillMessages(text, AnalyzeStyleFingerprint(text), "", 4096)
	large := DistillMessages(text, AnalyzeStyleFingerprint(text), "", 32768)
	smallSample := small[1].Content
	largeSample := large[1].Content
	if len([]rune(smallSample)) >= len([]rune(largeSample)) {
		t.Fatalf("a 4096-token budget selected %d runes against %d",
			len([]rune(smallSample)), len([]rune(largeSample)))
	}
	if !strings.Contains(smallSample, "全书样章：\n") {
		t.Fatalf("the smaller request lost the sample heading")
	}
}

func TestExemplarPromptsNumberThePassages(t *testing.T) {
	passages := []string{"第一段", "第二段"}
	plain := ExemplarPromptsMessages(passages, nil)
	if plain[1].Content != "[1]\n第一段\n\n[2]\n第二段" {
		t.Fatalf("the passages read %q", plain[1].Content)
	}
	if strings.HasPrefix(plain[0].Content, "参考语言统计") {
		t.Fatalf("a request without a fingerprint carried statistics")
	}
	fingerprint := StyleFingerprint{AverageSentenceLength: 9, ShortSentenceRatio: 0.6, DialogueRatio: 0.5, AverageParagraphLength: 30}
	hinted := ExemplarPromptsMessages(passages, &fingerprint)
	if !strings.HasPrefix(hinted[0].Content, "参考语言统计：句均 9.0 字") {
		t.Fatalf("the statistics hint reads %q", hinted[0].Content[:40])
	}
	for _, want := range []string{"[场景:<动作|对白|描写|心理|转场>｜节奏:<快|中|慢>｜对白:<低|中|高>]", "25至45字", "不要编号"} {
		if !strings.Contains(hinted[0].Content, want) {
			t.Fatalf("the instruction does not ask for %q", want)
		}
	}
}

func TestParseRegister(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want RegisterProfile
	}{
		{
			name: "full label",
			raw:  "[场景:对白｜节奏:中｜对白:高] 用日常物件动作隔开问答停顿。",
			want: RegisterProfile{SceneType: "对白", Tempo: "中", DialogueDensity: "高", Technique: "用日常物件动作隔开问答停顿。"},
		},
		{
			name: "half width marks",
			raw:  "[场景:动作|节奏:快|对白:低] 短句推进，动词收尾。",
			want: RegisterProfile{SceneType: "动作", Tempo: "快", DialogueDensity: "低", Technique: "短句推进，动词收尾。"},
		},
		{
			name: "synonyms",
			raw:  "[场景:打斗｜节奏:偏慢｜对白:偏高] 冷兵器贴身，声音先到。",
			want: RegisterProfile{SceneType: "动作", Tempo: "慢", DialogueDensity: "高", Technique: "冷兵器贴身，声音先到。"},
		},
		{
			name: "unknown scene",
			raw:  "[场景:用餐｜节奏:中] 用器物声响替代寒暄。",
			want: RegisterProfile{Tempo: "中", Technique: "用器物声响替代寒暄。"},
		},
		{
			name: "no label",
			raw:  "原著节选 1",
			want: RegisterProfile{Technique: "原著节选 1"},
		},
		{
			name: "unclosed bracket",
			raw:  "[场景:对白 技法",
			want: RegisterProfile{Technique: "[场景:对白 技法"},
		},
		{
			name: "label without technique",
			raw:  "[场景:描写｜节奏:慢]",
			want: RegisterProfile{SceneType: "描写", Tempo: "慢", Technique: "[场景:描写｜节奏:慢]"},
		},
	}
	for _, test := range cases {
		if got := ParseRegister(test.raw); got != test.want {
			t.Errorf("%s: got %+v, want %+v", test.name, got, test.want)
		}
	}
}

func TestParseExemplarPrompts(t *testing.T) {
	raw := "[1] [场景:对白｜节奏:中｜对白:高] 用停顿推进试探。\n" +
		"2. [场景:描写｜节奏:慢] 用光线变化收束一段。\n" +
		"- [场景:动作｜节奏:快] 动词连缀，省略主语。"
	got := ParseExemplarPrompts(raw, 3)
	want := []string{
		"[场景:对白｜节奏:中｜对白:高] 用停顿推进试探。",
		"[场景:描写｜节奏:慢] 用光线变化收束一段。",
		"[场景:动作｜节奏:快] 动词连缀，省略主语。",
	}
	if len(got) != len(want) {
		t.Fatalf("parsed %d lines", len(got))
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("line %d reads %q", index+1, got[index])
		}
	}

	// A reply with the wrong number of lines is rejected whole: labeling by
	// position would give every passage its neighbor's technique.
	if got := ParseExemplarPrompts("第一行\n第二行", 3); got != nil {
		t.Fatalf("a short reply was accepted as %v", got)
	}
	if got := ParseExemplarPrompts("", 1); got != nil {
		t.Fatalf("an empty reply was accepted as %v", got)
	}

	long := strings.Repeat("技法", 120)
	clipped := ParseExemplarPrompts(long, 1)
	if len(clipped) != 1 || len([]rune(clipped[0])) != 140 {
		t.Fatalf("a long label kept %d runes", len([]rune(clipped[0])))
	}
}

// A sample whose register contradicts the request is dropped rather than
// down-ranked, and a request that asks for less talk drops the talkative sample.
func TestStyleExemplarMatchDropsAContradictingRegister(t *testing.T) {
	action := models.CorpusEntry{
		ID: "action", Title: "[场景:动作｜节奏:快] 动词连缀，省略主语。", Category: "仿写样本",
		Text: "刀锋擦过石阶，火星溅在墙上。他侧身，抬手，短促地吸气。",
	}
	talk := models.CorpusEntry{
		ID: "talk", Title: "[场景:对白｜节奏:中] 用停顿推进试探。", Category: "仿写样本",
		Text: "“你迟到了。”他说。“路上堵。”她说。“堵了一路？”他说。“一路。”她说。",
	}

	chase := SelectStyleReferences([]models.CorpusEntry{action, talk}, 2, 0, "写一场追逐打斗", "写一场追逐打斗", false)
	if len(chase) == 0 {
		t.Fatalf("a request for an action scene selected nothing")
	}
	for _, reference := range chase {
		if reference.Entry.ID == "talk" {
			t.Fatalf("an action request took a conversation sample")
		}
	}

	quiet := SelectStyleReferences([]models.CorpusEntry{action, talk}, 2, 0, "少写对话，只写环境", "少写对话，只写环境", false)
	for _, reference := range quiet {
		if reference.Entry.ID == "talk" {
			t.Fatalf("a request to write less conversation took a conversation sample")
		}
	}
}

func TestFingerprintSummaryRoundsLikeSwift(t *testing.T) {
	// 0.455 * 100 sits just under a half, 0.445 just under too; both round to the
	// nearest whole percent the way Swift's rounded() does.
	cases := []struct {
		ratio float64
		want  string
	}{
		{0.455, "46%"},
		{0.445, "45%"},
		{0.5, "50%"},
	}
	for _, test := range cases {
		fingerprint := StyleFingerprint{ShortSentenceRatio: test.ratio}
		line := fingerprint.SummaryLine()
		if !strings.Contains(line, "短句(≤10字)占比 "+test.want) {
			t.Fatalf("ratio %.3f reads %q", test.ratio, line)
		}
	}
}
