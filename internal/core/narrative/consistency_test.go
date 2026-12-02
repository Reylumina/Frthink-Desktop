package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

// The audit prompt carries the four sections the iOS workflow sends: the world book's
// enabled characters with their dynamic snapshot, its open plot threads, the earlier
// passages and the tail under review.
func TestTheConsistencyPromptCarriesItsSections(t *testing.T) {
	characters := []models.CharacterCard{{
		Name:     "某人",
		Identity: "某城的账房先生",
		DynamicSnapshot: &models.CharacterDynamicSnapshot{
			Location: "栈桥", Condition: "带伤", Possessions: []string{"铜钥匙"},
		},
	}}
	threads := []models.PlotThread{
		{ID: "t1", Title: "交出铜钥匙", Obligation: "在城门关闭前交出",
			RelatedCharacters: []string{"某人"}, Status: models.PlotThreadOpen},
		{ID: "t2", Title: "旧案", Status: models.PlotThreadResolved},
	}
	messages := BuildConsistencyMessages("他走进码头。", []string{"许多年前他来过这里。"}, characters, threads)
	if len(messages) != 2 {
		t.Fatalf("messages = %d", len(messages))
	}
	system, user := messages[0].Content, messages[1].Content
	for _, want := range []string{"时间线与逻辑", "fact_quote", "只报告有明确文本证据的真矛盾"} {
		if !strings.Contains(system, want) {
			t.Fatalf("the system prompt is missing %q", want)
		}
	}
	for _, want := range []string{
		"# 既有角色与快照",
		"• 某人｜身份：某城的账房先生｜• 某人现处栈桥，状态为带伤，随身持有铜钥匙。",
		"# 未决伏笔",
		"• 交出铜钥匙（涉及某人）：在城门关闭前交出",
		"# 早期相关正文", "许多年前他来过这里。",
		"# 待审校末尾正文", "他走进码头。",
	} {
		if !strings.Contains(user, want) {
			t.Fatalf("the user prompt is missing %q:\n%s", want, user)
		}
	}
	if strings.Contains(user, "旧案") {
		t.Fatalf("a resolved thread reached the prompt:\n%s", user)
	}
}

// An empty archive still produces a complete prompt, so an audit on a fresh book asks for
// what it has instead of failing.
func TestTheConsistencyPromptFillsEmptySections(t *testing.T) {
	messages := BuildConsistencyMessages("他走进码头。", nil, nil, nil)
	user := messages[1].Content
	for _, want := range []string{"（暂无角色卡）", "（暂无未决伏笔）", "（无额外历史片段）"} {
		if !strings.Contains(user, want) {
			t.Fatalf("the user prompt is missing %q:\n%s", want, user)
		}
	}
}

// The audit answer becomes issues, and an empty list is a clean pass rather than an error.
func TestTheConsistencyAnswerBecomesIssues(t *testing.T) {
	raw := `{"issues":[{"category":"人物认知与记忆","severity":"高",
		"fact_quote":"某人不知账册被换","contradiction_quote":"「账册早就换过了。」",
		"reason":"他还不知道这件事"}]}`
	issues, err := ParseConsistencyIssues(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || issues[0].Severity != "高" || issues[0].FactQuote == "" {
		t.Fatalf("issues = %+v", issues)
	}
	if got := ConsistencySummary(issues); !strings.Contains(got, "1 处") {
		t.Fatalf("summary = %q", got)
	}
	clean, err := ParseConsistencyIssues(`{"issues":[]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(clean) != 0 {
		t.Fatalf("an empty answer produced %d issues", len(clean))
	}
	if got := ConsistencySummary(clean); !strings.Contains(got, "通过") {
		t.Fatalf("summary = %q", got)
	}
}

// A reply without the issues key is a broken answer, not a clean pass: reporting it as
// clean would hide a truncated response.
func TestAMalformedAuditAnswerIsAnError(t *testing.T) {
	if _, err := ParseConsistencyIssues(`{"contradictions": []}`); err != nil {
		t.Fatalf("the alias key was rejected: %v", err)
	}
	if _, err := ParseConsistencyIssues(`{"verdict":"fine"}`); err == nil {
		t.Fatal("an answer without issues was accepted")
	}
	if _, err := ParseConsistencyIssues("not json"); err == nil {
		t.Fatal("a non-JSON answer was accepted")
	}
}

// An issue without a severity is kept, at the middle level, because the contradiction is
// what matters to the writer.
func TestAnIssueWithoutSeverityKeepsTheMiddleLevel(t *testing.T) {
	issues, err := ParseConsistencyIssues(`{"issues":[{"contradiction_quote":"他已在城中","reason":"位置冲突"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 1 || issues[0].Severity != "中" {
		t.Fatalf("issues = %+v", issues)
	}
	_ = models.Now()
}
