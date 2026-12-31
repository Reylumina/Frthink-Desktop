package enhance

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"frthink/internal/core/models"
)

func TestMatchNPCsDedupAndCap(t *testing.T) {
	disabled := false
	cards := []models.CharacterCard{
		{ID: "c1", Name: "沈青", Aliases: []string{"阿青"}},
		{ID: "c1", Name: "沈青", Aliases: []string{"阿青"}}, // duplicate ID
		{ID: "c2", Name: "顾言", Enabled: &disabled},
		{ID: "c3", Name: "林晚", Aliases: []string{"晚姐"}},
		{ID: "c4", Name: "周明"},
		{ID: "c5", Name: "苏棠"},
		{ID: "c6", Name: "陆离"},
	}

	got := MatchNPCs("阿青、顾言、晚姐、周明、苏棠和陆离一起走进了门。", cards)
	if len(got) != MaxMatchedNPCs {
		t.Fatalf("len(MatchNPCs) = %d, want %d", len(got), MaxMatchedNPCs)
	}
	wantNames := []string{"沈青", "林晚", "周明", "苏棠"}
	for i, want := range wantNames {
		if got[i].Name != want {
			t.Errorf("got[%d].Name = %q, want %q", i, got[i].Name, want)
		}
	}
}

func TestBuildNPCPromptTruncationBounds(t *testing.T) {
	card := models.CharacterCard{
		Name:                  "沈青",
		Identity:              strings.Repeat("身", 600),
		Personality:           strings.Repeat("性", 700),
		Goals:                 strings.Repeat("目", 600),
		Boundaries:            strings.Repeat("界", 600),
		RelationshipAttitudes: strings.Repeat("关", 700),
		Voice:                 strings.Repeat("声", 500),
		CustomEntries: []models.CharacterCardCustomEntry{
			{
				Title: "台词示例",
				Body: strings.Join([]string{
					strings.Repeat("一", 200),
					strings.Repeat("二", 200),
					strings.Repeat("三", 200),
					strings.Repeat("四", 200),
					strings.Repeat("五", 200),
				}, "\n"),
			},
		},
	}
	situation := strings.Repeat("前", 3500) + "末尾锚点"
	turn := "开头锚点" + strings.Repeat("后", 1500)

	msgs := BuildNPCPrompt(card, situation, turn)
	if len(msgs) != 1 || msgs[0].Role != string(models.RoleUser) {
		t.Fatalf("unexpected messages: %+v", msgs)
	}
	content := msgs[0].Content
	if !strings.HasPrefix(content, "完全代入沈青，只凭本人档案与眼前局面，以第一人称简述真实心理盘算、表面反应、下一步行动意图和1~2句符合口吻的潜台词或台词。不得代替他人决策。\n本人档案：") {
		t.Fatalf("prompt prefix mismatch:\n%s", content[:min(len(content), 200)])
	}
	if !strings.Contains(content, "末尾锚点") || strings.Contains(content, strings.Repeat("前", 3500)) {
		t.Errorf("expected situation tail truncation to 3000 runes")
	}
	if !strings.Contains(content, "开头锚点") || strings.Contains(content, strings.Repeat("后", 1500)) {
		t.Errorf("expected turn context head truncation to 1200 runes")
	}

	_, after, ok := strings.Cut(content, "本人档案：")
	if !ok {
		t.Fatal("missing profile JSON marker")
	}
	jsonLine, _, _ := strings.Cut(after, "\n局面：")
	var payload npcProfilePayload
	if err := json.Unmarshal([]byte(jsonLine), &payload); err != nil {
		t.Fatalf("unmarshal profile JSON: %v", err)
	}
	checks := []struct {
		name string
		got  int
		want int
	}{
		{"identity", utf8.RuneCountInString(payload.Identity), 400},
		{"personality", utf8.RuneCountInString(payload.Personality), 500},
		{"goals", utf8.RuneCountInString(payload.Goals), 400},
		{"boundaries", utf8.RuneCountInString(payload.Boundaries), 400},
		{"relationships", utf8.RuneCountInString(payload.Relationships), 500},
		{"voice", utf8.RuneCountInString(payload.Voice), 300},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s rune count = %d, want %d", c.name, c.got, c.want)
		}
	}
	if len(payload.VoiceSamples) != 4 {
		t.Fatalf("len(voice_samples) = %d, want 4", len(payload.VoiceSamples))
	}
	for i, s := range payload.VoiceSamples {
		if got := utf8.RuneCountInString(s); got != 160 {
			t.Errorf("voice_samples[%d] rune count = %d, want 160", i, got)
		}
	}
}

func TestScanForbiddenExactNormalizedFuzzy(t *testing.T) {
	text := "她忽然冷笑一声，仿佛一切尽在掌握。心，底，涌上一股说a不b出的寒意。"
	hits := ScanForbidden(text, []string{"冷笑", "心底", "说不出", "不存在"})
	if len(hits) != 3 {
		t.Fatalf("len(hits) = %d, want 3: %+v", len(hits), hits)
	}
	if hits[0].Word != "冷笑" || hits[0].Kind != "exact" {
		t.Errorf("hits[0] = %+v", hits[0])
	}
	if hits[1].Word != "心底" || hits[1].Kind != "normalized" {
		t.Errorf("hits[1] = %+v", hits[1])
	}
	if hits[2].Word != "说不出" || hits[2].Kind != "fuzzy" {
		t.Errorf("hits[2] = %+v", hits[2])
	}
}

func TestParseAndApplyEditsGuards(t *testing.T) {
	draft := "他推开厚重的木门，冷风立刻灌了进来，吹灭了桌上的油灯。他没有说话，只是静静看着窗外的雪。"

	// Valid fenced JSON edit.
	revised, applied, rejected := ParseAndApplyEdits(draft, "```json\n[{\"old\":\"冷风立刻灌了进来\",\"new\":\"寒风猛地灌进屋里\"}]\n```")
	if applied != 1 || rejected != 0 {
		t.Fatalf("valid edit: applied=%d rejected=%d", applied, rejected)
	}
	if !strings.Contains(revised, "寒风猛地灌进屋里") {
		t.Errorf("revised = %q", revised)
	}

	// More than 8 edits rejected as a whole batch.
	nine := make([]Edit, 9)
	for i := range nine {
		nine[i] = Edit{Old: "门", New: "窗"}
	}
	b, _ := json.Marshal(nine)
	got, applied, rejected := ParseAndApplyEdits(draft, string(b))
	if got != draft || applied != 0 || rejected != 9 {
		t.Errorf("9-edit guard: got=%q applied=%d rejected=%d", got, applied, rejected)
	}

	// Span > 160 runes rejected.
	longOld := strings.Repeat("长", 161)
	got, applied, rejected = ParseAndApplyEdits(draft, `[{"old":"`+longOld+`","new":"短"}]`)
	if got != draft || applied != 0 || rejected != 1 {
		t.Errorf("160-rune guard: applied=%d rejected=%d", applied, rejected)
	}

	// Newline rejected.
	got, applied, rejected = ParseAndApplyEdits(draft, `[{"old":"推开","new":"推\n开"}]`)
	if got != draft || applied != 0 || rejected != 1 {
		t.Errorf("newline guard: applied=%d rejected=%d", applied, rejected)
	}

	// Excessive deletion (>15%) rejected.
	got, applied, rejected = ParseAndApplyEdits(draft, `[{"old":"冷风立刻灌了进来，吹灭了桌上的油灯。","new":""}]`)
	if got != draft || applied != 0 || rejected != 1 {
		t.Errorf("15%% deletion guard: applied=%d rejected=%d", applied, rejected)
	}

	// Leading-"我" repeat guard skips silently.
	repeatDraft := "她轻轻叹了一口气，转身离开房间。于是他点头。"
	got, applied, rejected = ParseAndApplyEdits(repeatDraft, `[{"old":"于是他点头。","new":"我她轻轻叹了一口气，转身离开房间。"}]`)
	if got != repeatDraft || applied != 0 || rejected != 0 {
		t.Errorf("leading wo repeat guard: got=%q applied=%d rejected=%d", got, applied, rejected)
	}
}

type fakeCaller struct {
	mu      sync.Mutex
	calls   []fakeCall
	handler func(role models.ModelRole, content, attemptID string) string
}

type fakeCall struct {
	role      models.ModelRole
	attemptID string
	content   string
}

func (f *fakeCaller) Call(_ context.Context, role models.ModelRole, msgs []models.LLMMessage, attemptID string) (string, error) {
	content := ""
	if len(msgs) > 0 {
		content = msgs[0].Content
	}
	f.mu.Lock()
	f.calls = append(f.calls, fakeCall{role: role, attemptID: attemptID, content: content})
	f.mu.Unlock()
	return f.handler(role, content, attemptID), nil
}

func TestRunPipelineFaithfulAdoptsBothRounds(t *testing.T) {
	voteCount := 0
	caller := &fakeCaller{
		handler: func(role models.ModelRole, content, attemptID string) string {
			switch {
			case strings.Contains(content, "筛选与本场最相关"):
				return "资料要点"
			case strings.Contains(content, "只写简短提纲"):
				return "1. 推门 2. 对话"
			case strings.HasPrefix(attemptID, "scene-draft-"):
				return "沈青推开木门，冷笑一声站在雪地里，眼神冷峻。"
			case strings.Contains(content, "匿名比较两稿"):
				voteCount++
				// Round 1 (A=orig, B=cand) -> B; Round 2 (A=cand, B=orig) -> A
				if voteCount%2 == 1 {
					return `{"choice":"B","reason":"更好"}`
				}
				return `{"choice":"A","reason":"更好"}`
			case strings.Contains(content, "遵循校对编辑"):
				return `[{"old":"冷笑一声","new":"低声一叹"}]`
			case strings.Contains(content, "文学润色与去AI味编辑"):
				return `[{"old":"眼神冷峻","new":"目光沉静"}]`
			default:
				return ""
			}
		},
	}

	var stepSnapshots int
	res, err := Run(t.Context(), caller, Input{
		Mode:            ModeFaithful,
		UserPrompt:      "写沈青推门进屋",
		WorldSummary:    "风雪客栈",
		AIReviewEnabled: true,
		ForbiddenWords:  []string{"冷笑"},
		WritingModel:    "gpt-test",
	}, func(_ []Step) {
		stepSnapshots++
	})
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if !res.AdoptedRevision {
		t.Fatalf("expected AdoptedRevision=true, status=%q", res.StatusNote)
	}
	if !strings.Contains(res.FinalText, "低声一叹") || !strings.Contains(res.FinalText, "目光沉静") {
		t.Errorf("FinalText = %q", res.FinalText)
	}
	if len(res.ForbiddenHits) != 0 {
		t.Errorf("expected forbidden word removed, got %+v", res.ForbiddenHits)
	}
	if len(res.NPCNotes) != 0 {
		t.Errorf("faithful mode should not run NPC reasoning, got %d", len(res.NPCNotes))
	}
	if stepSnapshots == 0 {
		t.Error("expected progress callbacks")
	}
}

func TestRunPipelineCreativeNPCAndBlindVoteFallback(t *testing.T) {
	caller := &fakeCaller{
		handler: func(role models.ModelRole, content, attemptID string) string {
			switch {
			case role == models.ModelRoleRoleplay:
				if strings.Contains(content, "完全代入林晚") {
					return "" // triggers skipped branch
				}
				return "沈青盘算：先试探对方来意。"
			case strings.Contains(content, "筛选与本场最相关"):
				return "资料"
			case strings.Contains(content, "只写简短场景提纲"):
				return "提纲"
			case strings.HasPrefix(attemptID, "scene-draft-"):
				if !strings.Contains(content, "【本轮出场角色独立推演简报】") {
					t.Error("draft prompt missing NPC briefing block")
				}
				return "沈青推开木门，眼神里带着警惕，沉默地环顾四周。"
			case strings.Contains(content, "匿名比较两稿"):
				return `{"choice":"平","reason":"相近"}` // tie -> keep original
			case strings.Contains(content, "事实与人设校对编辑"):
				return `[{"old":"带着警惕","new":"透着防备"}]`
			default:
				return "[]"
			}
		},
	}

	res, err := Run(t.Context(), caller, Input{
		Mode:        ModeCreative,
		UserPrompt:  "沈青和林晚在客栈碰面",
		MentionText: "沈青和林晚",
		Characters: []models.CharacterCard{
			{ID: "c1", Name: "沈青"},
			{ID: "c2", Name: "林晚"},
		},
	}, nil)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if len(res.NPCNotes) != 1 || !strings.Contains(res.NPCNotes[0], "沈青盘算") {
		t.Fatalf("NPCNotes = %+v", res.NPCNotes)
	}
	if res.AdoptedRevision {
		t.Errorf("tie vote should keep draft, got status=%q", res.StatusNote)
	}
	if !strings.Contains(res.StatusNote, "保留初稿") {
		t.Errorf("StatusNote = %q", res.StatusNote)
	}
	// Verify skipped NPC step label.
	foundSkipped := false
	for _, st := range res.Steps {
		if strings.Contains(st.Label, "林晚") && st.Status == StepSkipped && strings.Contains(st.Label, "已跳过") {
			foundSkipped = true
		}
	}
	if !foundSkipped {
		t.Errorf("expected skipped step for 林晚 in %+v", res.Steps)
	}
}

func TestPlanAndDraftIncludeFormattedCharacters(t *testing.T) {
	disabled := false
	var planPrompt, draftPrompt string
	caller := &fakeCaller{
		handler: func(role models.ModelRole, content, attemptID string) string {
			switch {
			case strings.Contains(content, "只写简短提纲"):
				planPrompt = content
				return "提纲"
			case strings.HasPrefix(attemptID, "scene-draft-"):
				draftPrompt = content
				return "沈青站在门前。"
			default:
				return "[]"
			}
		},
	}

	_, err := Run(t.Context(), caller, Input{
		Mode:          ModeFaithful,
		UserPrompt:    "沈青推门",
		Relationships: "沈青与顾言旧识",
		Characters: []models.CharacterCard{
			{ID: "c1", Name: "沈青", Aliases: []string{"阿青"}, Identity: "捕快", Voice: "言简意赅"},
			{ID: "c2", Name: "隐藏角色", Enabled: &disabled, Identity: "不应出现"},
		},
	}, nil)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	for _, tc := range []struct {
		name string
		text string
	}{
		{"plan", planPrompt},
		{"draft", draftPrompt},
	} {
		if !strings.Contains(tc.text, "【核心人物】") || !strings.Contains(tc.text, "沈青（阿青）") || !strings.Contains(tc.text, "捕快") {
			t.Errorf("%s prompt missing formatted character summary:\n%s", tc.name, tc.text)
		}
		if strings.Contains(tc.text, "隐藏角色") {
			t.Errorf("%s prompt leaked disabled character", tc.name)
		}
	}
	if !strings.Contains(draftPrompt, "【人物关系】\n沈青与顾言旧识") {
		t.Errorf("draft prompt missing separate relationships section:\n%s", draftPrompt)
	}
}

func TestExtractVoiceSamplesPrefersCardField(t *testing.T) {
	card := models.CharacterCard{
		Name: "沈青",
		VoiceSamples: []string{
			"  ",
			strings.Repeat("甲", 200),
			"第二句台词",
		},
		CustomEntries: []models.CharacterCardCustomEntry{
			{
				Title: "台词示例",
				Body:  "第三句\n第四句\n第五句",
			},
		},
	}
	got := extractVoiceSamples(card)
	if len(got) != 4 {
		t.Fatalf("len(extractVoiceSamples) = %d, want 4: %+v", len(got), got)
	}
	if utf8.RuneCountInString(got[0]) != 160 {
		t.Errorf("got[0] rune count = %d, want 160", utf8.RuneCountInString(got[0]))
	}
	if got[1] != "第二句台词" || got[2] != "第三句" || got[3] != "第四句" {
		t.Fatalf("unexpected samples: %+v", got)
	}
}

func TestFactExtractionConflictCheckAndContextVote(t *testing.T) {
	var factPrompt, stylePrompt string
	var votePrompts []string
	voteCount := 0
	caller := &fakeCaller{
		handler: func(role models.ModelRole, content, attemptID string) string {
			switch {
			case strings.Contains(content, "筛选与本场最相关"):
				return "客栈夜间封门"
			case strings.Contains(content, "只写简短提纲"):
				return "提纲"
			case strings.HasPrefix(attemptID, "scene-draft-"):
				return "沈青推开客栈后门，冷峻地说他早已知道密信内容。"
			case strings.Contains(content, "逐条提取事实"):
				return "沈青推开后门；沈青称早已知道密信内容。"
			case strings.Contains(content, "仅疑似冲突时补查"):
				return "冲突：沈青此前并不知晓密信内容。"
			case strings.Contains(content, "匿名比较两稿"):
				votePrompts = append(votePrompts, content)
				voteCount++
				if voteCount%2 == 1 {
					return `{"choice":"B","reason":"更一致"}`
				}
				return `{"choice":"A","reason":"更一致"}`
			case strings.Contains(content, "遵循校对编辑"):
				factPrompt = content
				return `[{"old":"早已知道密信内容","new":"尚未见过那封密信"}]`
			case strings.Contains(content, "文学润色与去AI味编辑"):
				stylePrompt = content
				return `[{"old":"冷峻地说","new":"低声道"}]`
			default:
				return ""
			}
		},
	}

	res, err := Run(t.Context(), caller, Input{
		Mode:            ModeFaithful,
		UserPrompt:      "写沈青推门试探",
		GlobalPersona:   "冷峻克制的武侠叙述者",
		WorldSummary:    "风雪客栈，密信尚未拆封",
		StyleTemplate:   "短句白描，少形容词",
		Characters:      []models.CharacterCard{{ID: "c1", Name: "沈青", Boundaries: "不知密信内容"}},
		AIReviewEnabled: true,
	}, nil)
	if err != nil {
		t.Fatalf("Run error: %v", err)
	}
	if !res.AdoptedRevision {
		t.Fatalf("expected revisions adopted, status=%q", res.StatusNote)
	}
	if !strings.Contains(factPrompt, "【事实补查】\n冲突：沈青此前并不知晓密信内容。") {
		t.Errorf("fact prompt missing supplement:\n%s", factPrompt)
	}
	if !strings.Contains(factPrompt, "冷峻克制的武侠叙述者") || !strings.Contains(factPrompt, "【核心人物】") || !strings.Contains(factPrompt, "【世界与设定】") {
		t.Errorf("fact prompt missing persona/characters/world:\n%s", factPrompt)
	}
	if !strings.Contains(stylePrompt, "冷峻克制的武侠叙述者") || !strings.Contains(stylePrompt, "【世界与设定】") {
		t.Errorf("style prompt missing persona/book context:\n%s", stylePrompt)
	}
	if len(votePrompts) == 0 {
		t.Fatal("expected blind vote prompts")
	}
	for i, vp := range votePrompts {
		if !strings.Contains(vp, "写作需求：写沈青推门试探") ||
			!strings.Contains(vp, "全局设定：冷峻克制的武侠叙述者") ||
			!strings.Contains(vp, "文风基准：短句白描，少形容词") ||
			!strings.Contains(vp, "世界设定：风雪客栈，密信尚未拆封") {
			t.Errorf("votePrompt[%d] missing context prefix:\n%s", i, vp)
		}
	}
}

func TestConflictCheckSkipsReady(t *testing.T) {
	caller := &fakeCaller{
		handler: func(role models.ModelRole, content, attemptID string) string {
			if strings.Contains(content, "仅疑似冲突时补查") {
				return "ready"
			}
			return ""
		},
	}
	if got := checkFactConflicts(t.Context(), caller, "事实A", "证据B", "初稿C"); got != "" {
		t.Fatalf("expected empty supplement for ready, got %q", got)
	}
}
