package distill

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"frthink/internal/core/models"
)

func TestVerifyQuote(t *testing.T) {
	body := "序幕\n😀林渊拔出青霜剑。\n重复句。重复句。"

	// Verified with emoji surrogate pair verifying UTF-16 vs code-point divergence.
	m := VerifyQuote(body, "林渊拔出青霜剑。", 3)
	if !m.OK() || m.Status != EvidenceVerified {
		t.Fatalf("expected verified, got %+v", m)
	}
	if m.StartCodePoint != 4 || m.EndCodePointExclusive != 12 {
		t.Fatalf("code point span = [%d,%d), want [4,12)", m.StartCodePoint, m.EndCodePointExclusive)
	}
	if m.StartUTF16 != 5 || m.EndUTF16Exclusive != 13 {
		t.Fatalf("utf16 span = [%d,%d), want [5,13)", m.StartUTF16, m.EndUTF16Exclusive)
	}
	if m.PrefixHash == "" || m.BodyHash == "" || m.BodyRevision != 3 || m.BodyLengthUTF16 <= m.EndUTF16Exclusive {
		t.Fatalf("missing hashes/meta: %+v", m)
	}

	// Empty quote.
	if got := VerifyQuote(body, "   ", 1); got.Status != EvidenceEmpty {
		t.Fatalf("empty status = %q", got.Status)
	}

	// Too long (> 80 runes).
	longQuote := strings.Repeat("字", MaxQuoteRunes+1)
	if got := VerifyQuote(longQuote, longQuote, 1); got.Status != EvidenceTooLong {
		t.Fatalf("too_long status = %q", got.Status)
	}

	// Not found.
	if got := VerifyQuote(body, "不存在的原文", 1); got.Status != EvidenceNotFound {
		t.Fatalf("not_found status = %q", got.Status)
	}

	// Ambiguous (appears twice).
	if got := VerifyQuote(body, "重复句。", 1); got.Status != EvidenceAmbiguous {
		t.Fatalf("ambiguous status = %q", got.Status)
	}
}

func TestVerifyFactsReport(t *testing.T) {
	body := "林渊在石桥立下誓言。"
	facts := []models.WorldEvidenceFact{
		{ID: "f1", Summary: "立誓", Quote: "林渊在石桥立下誓言。"},
		{ID: "f2", Summary: "缺口", Quote: "无此原文", Gap: true, Conflict: true},
	}
	report := VerifyFacts(body, facts, 2)
	if report.VerifiedCount != 1 || report.UnverifiedCount != 1 || report.GapCount != 1 || report.HighConflictCount != 1 {
		t.Fatalf("unexpected report counts: %+v", report)
	}
	if !report.Facts[0].Verified || report.Facts[1].Verified {
		t.Fatalf("unexpected verified flags: %+v", report.Facts)
	}
	joined := strings.Join(report.Diagnostics, "\n")
	for _, want := range []string{"证据未通过", "仍有未解决缺口", "存在未解决的高优先级冲突"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("diagnostics missing %q: %s", want, joined)
		}
	}
}

func TestQuickCheckpointQuotaAndResume(t *testing.T) {
	cp := NewQuickCheckpoint("q1")
	for range MaxQuickRequests {
		if err := ConsumeRequestSlot(&cp); err != nil {
			t.Fatalf("unexpected quota error: %v", err)
		}
	}
	err := ConsumeRequestSlot(&cp)
	if !errors.Is(err, ErrQuickQuotaExhausted) || err.Error() != "本次请求名额已用完（最多三次）" {
		t.Fatalf("got err=%v, want %v", err, ErrQuickQuotaExhausted)
	}

	// Resumable RunQuick skips stage 0 if checkpoint already extracted.
	var calls []string
	caller := fakeQuickCaller(func(_ context.Context, _ models.ModelRole, _ []models.LLMMessage, attemptID string) (string, error) {
		calls = append(calls, attemptID)
		if strings.HasSuffix(attemptID, "-extract") {
			return `{"candidates":[{"id":"c1","kind":"character","name":"林渊","summary":"剑修","quote":"林渊拔剑。"}],"evidence_facts":[{"id":"e1","summary":"拔剑","quote":"林渊拔剑。"}]}`, nil
		}
		if strings.HasSuffix(attemptID, "-synthesize") {
			return `{"summary":"林渊拔剑应敌。","evidence_facts":[{"id":"e1","summary":"拔剑","quote":"林渊拔剑。"}]}`, nil
		}
		return `{"notes":["已核对"],"resolvedCount":1}`, nil
	})
	resumeCP := NewQuickCheckpoint("q2")
	res, err := RunQuick(t.Context(), caller, &resumeCP, QuickInput{
		TaskID:             "q2",
		Manuscript:         "林渊拔剑。苏清观战。",
		BodyRevision:       1,
		DistillInstruction: "优先提取动作事件",
		IncludeEvidence:    true,
		EnableReread:       false,
	}, nil)
	if err != nil {
		t.Fatalf("RunQuick failed: %v", err)
	}
	if len(calls) != 2 || res.Checkpoint.RequestCount != 2 || res.Report.VerifiedCount != 1 {
		t.Fatalf("calls=%v reqCount=%d verified=%d", calls, res.Checkpoint.RequestCount, res.Report.VerifiedCount)
	}

	// Re-running completed checkpoint makes zero additional calls.
	calls = nil
	if _, err := RunQuick(t.Context(), caller, &res.Checkpoint, QuickInput{
		TaskID:     "q2",
		Manuscript: "林渊拔剑。苏清观战。",
	}, nil); err != nil {
		t.Fatalf("resume completed failed: %v", err)
	}
	if len(calls) != 0 {
		t.Fatalf("expected 0 calls when resuming completed checkpoint, got %v", calls)
	}
}

func TestQuickRereadExcerptAndSynthesisFeed(t *testing.T) {
	body := "序幕开始。林渊在石桥拔出青霜剑，寒光照亮雾气。重复句。重复句。"
	var rereadPrompt, synthPrompt string
	caller := fakeQuickCaller(func(_ context.Context, _ models.ModelRole, msgs []models.LLMMessage, attemptID string) (string, error) {
		switch {
		case strings.HasSuffix(attemptID, "-extract"):
			return `{"candidates":[{"id":"c1","kind":"character","name":"林渊","summary":"剑修","quote":"林渊在石桥拔出青霜剑"}],"evidence_facts":[{"id":"e1","summary":"重复","quote":"重复句。"}]}`, nil
		case strings.HasSuffix(attemptID, "-reread"):
			rereadPrompt = msgs[1].Content
			return `{"notes":["已确认重复句位于石桥雾气之后"],"resolvedCount":1}`, nil
		case strings.HasSuffix(attemptID, "-synthesize"):
			synthPrompt = msgs[1].Content
			return `{"summary":"林渊石桥拔剑","evidence_facts":[{"id":"e2","summary":"拔剑","quote":"林渊在石桥拔出青霜剑"}],"characters":[{"name":"林渊","identity":"剑修"}],"events":["石桥拔剑"],"imitationNotes":"短句收尾"}`, nil
		default:
			return `{}`, nil
		}
	})
	cp := NewQuickCheckpoint("q-reread")
	res, err := RunQuick(t.Context(), caller, &cp, QuickInput{
		TaskID:             "q-reread",
		Manuscript:         body,
		BodyRevision:       1,
		DistillInstruction: "关注剑招",
		IncludeEvidence:    true,
		EnableReread:       true,
	}, nil)
	if err != nil {
		t.Fatalf("RunQuick with reread failed: %v", err)
	}
	if !strings.Contains(rereadPrompt, "原文片段：") || !strings.Contains(rereadPrompt, "林渊在石桥拔出青霜剑") {
		t.Fatalf("reread prompt missing manuscript excerpt: %s", rereadPrompt)
	}
	if !strings.Contains(synthPrompt, "定向补读结论") || !strings.Contains(synthPrompt, "已确认重复句位于石桥雾气之后") {
		t.Fatalf("synthesize prompt missing reread result: %s", synthPrompt)
	}
	if res.Checkpoint.Draft == nil || len(res.Checkpoint.Draft.Characters) != 1 || len(res.Checkpoint.Draft.Events) != 1 || res.Checkpoint.Draft.ImitationNotes != "短句收尾" {
		t.Fatalf("unexpected draft extras: %+v", res.Checkpoint.Draft)
	}
}

func TestVerifyFactsKnowerAndLinks(t *testing.T) {
	body := "林渊在石桥立下誓言。苏清点头。"
	facts := []models.WorldEvidenceFact{
		{
			ID:      "f1",
			Summary: "立誓",
			Quote:   "林渊在石桥立下誓言。",
			Knowers: []models.WorldEvidenceKnower{{Name: "林渊"}, {Name: "陌生人"}},
		},
		{
			ID:         "f2",
			Summary:    "推翻旧誓",
			Quote:      "苏清点头。",
			Supersedes: "f1",
			DependsOn:  []string{"missing-id"},
		},
	}
	report := VerifyFacts(body, facts, 1)
	if report.GapCount != 2 {
		t.Fatalf("GapCount = %d, want 2 (ungrounded knower + missing dependency); diag=%v", report.GapCount, report.Diagnostics)
	}
	if report.HighConflictCount != 2 {
		t.Fatalf("HighConflictCount = %d, want 2 (supersedes pair); diag=%v", report.HighConflictCount, report.Diagnostics)
	}
}

func TestInstructionTruncationQuickAndHeavy(t *testing.T) {
	longInst := "  " + strings.Repeat("甲", 4500) + "  "
	msgs := BuildQuickExtractPrompt("正文", longInst, true)
	user := msgs[1].Content
	wantQuick := "\n本书蒸馏指令：" + strings.Repeat("甲", MaxInstructionRunes) + "\n"
	if !strings.Contains(user, wantQuick) {
		t.Fatalf("quick extract prompt missing exact 4000-rune instruction block")
	}
	if strings.Contains(user, strings.Repeat("甲", MaxInstructionRunes+1)) {
		t.Fatalf("quick extract prompt exceeded 4000 runes")
	}

	heavyPrompt := BuildHeavyPrompt("正文", strings.Repeat("乙", 4500), strings.Repeat("丙", 4500))
	if !strings.Contains(heavyPrompt, "\n【本书蒸馏指令】\n"+strings.Repeat("乙", MaxInstructionRunes)+"\n") {
		t.Fatalf("heavy prompt missing 4000-rune distill instruction block")
	}
	if !strings.Contains(heavyPrompt, "\n【全局人设与分析视角】\n"+strings.Repeat("丙", MaxInstructionRunes)+"\n") {
		t.Fatalf("heavy prompt missing 4000-rune global persona block")
	}
	if utf8.RuneCountInString(heavyPrompt) > 2+2*MaxInstructionRunes+60 {
		t.Fatalf("heavy prompt too long: %d runes", utf8.RuneCountInString(heavyPrompt))
	}
}

func TestDetectVolumesAndConfigHash(t *testing.T) {
	body := "# 第一卷 起风\n正文一\n卷二 逐鹿\nVolume 3 Return\n普通行"
	vols := DetectVolumes(body)
	if len(vols) != 3 {
		t.Fatalf("got %d volumes: %+v", len(vols), vols)
	}
	if vols[0].Title != "第一卷 起风" || vols[1].Title != "卷二 逐鹿" || vols[2].Title != "Volume 3 Return" {
		t.Fatalf("unexpected volume titles: %+v", vols)
	}

	h1 := ConfigHash(HeavyConfig{Instruction: "  规则A ", InputLimit: 8000})
	h2 := ConfigHash(HeavyConfig{Instruction: "规则A", InputLimit: 8000})
	h3 := ConfigHash(HeavyConfig{Instruction: "规则B", InputLimit: 8000})
	if h1 != h2 || h1 == h3 || len(h1) != 64 {
		t.Fatalf("unexpected config hashes: h1=%s h2=%s h3=%s", h1, h2, h3)
	}
}

func TestValidateBinding(t *testing.T) {
	expected := models.DistillationJobBinding{
		ProjectKey:    "p1",
		VersionKey:    "v1",
		SelectionHash: "sel1",
		BaselineHash:  "base1",
	}
	goodJob := models.DistillationJob{
		ID:                "j1",
		WorkspaceProtocol: WorkspaceProtocolV1,
		Binding:           &expected,
	}
	if err := ValidateBinding(goodJob, expected); err != nil {
		t.Fatalf("expected valid binding, got %v", err)
	}

	oldProto := goodJob
	oldProto.WorkspaceProtocol = "legacy-v0"
	if err := ValidateBinding(oldProto, expected); !errors.Is(err, ErrCoreUpgradeRequired) {
		t.Fatalf("expected ErrCoreUpgradeRequired, got %v", err)
	}

	missingBinding := goodJob
	missingBinding.Binding = nil
	if err := ValidateBinding(missingBinding, expected); err == nil {
		t.Fatal("expected error for missing binding")
	}

	mismatch := expected
	mismatch.SelectionHash = "sel-other"
	mismatchJob := goodJob
	mismatchJob.Binding = &mismatch
	if err := ValidateBinding(mismatchJob, expected); err == nil {
		t.Fatal("expected error for mismatched selectionHash")
	}
}

type fakeQuickCaller func(ctx context.Context, role models.ModelRole, messages []models.LLMMessage, attemptID string) (string, error)

func (f fakeQuickCaller) Call(ctx context.Context, role models.ModelRole, messages []models.LLMMessage, attemptID string) (string, error) {
	return f(ctx, role, messages, attemptID)
}

func TestBuildQuickReadPlan(t *testing.T) {
	short := "第一章 短文内容。"
	sampled, plan, isSampled := BuildQuickReadPlan(short, 100)
	if isSampled || plan != "full" || sampled != short {
		t.Fatalf("short plan = (%q, %q, %v)", sampled, plan, isSampled)
	}

	var b strings.Builder
	for i := range 200 {
		b.WriteString("第")
		b.WriteString(strings.Repeat("行", 20))
		if i == 0 {
			b.WriteString("HEAD_MARK")
		}
		if i == 199 {
			b.WriteString("TAIL_MARK")
		}
		b.WriteByte('\n')
	}
	longText := b.String()
	sampled, plan, isSampled = BuildQuickReadPlan(longText, 1200)
	if !isSampled {
		t.Fatalf("expected sampledMode=true, plan=%q", plan)
	}
	if !strings.HasPrefix(plan, "sampled:") {
		t.Fatalf("unexpected plan summary: %q", plan)
	}
	if !strings.HasPrefix(sampled, "【提示：本次为超窗选读，仅覆盖头/中/尾采样片段】\n") {
		t.Fatalf("missing leading notice in sampled output")
	}
	if !strings.Contains(sampled, "【片段间省略｜已跳过中间正文】") {
		t.Fatalf("missing slice joiner in sampled output")
	}
	if !strings.Contains(sampled, "HEAD_MARK") || !strings.Contains(sampled, "TAIL_MARK") {
		t.Fatalf("sampled output missing head or tail markers")
	}

	// RunQuick records cp.ReadPlan using BudgetRunes.
	cp := NewQuickCheckpoint("q-budget")
	caller := fakeQuickCaller(func(_ context.Context, _ models.ModelRole, _ []models.LLMMessage, _ string) (string, error) {
		return `{"candidates":[],"evidence_facts":[]}`, nil
	})
	res, err := RunQuick(t.Context(), caller, &cp, QuickInput{
		TaskID:      "q-budget",
		Manuscript:  longText,
		BudgetRunes: 1200,
	}, nil)
	if err != nil {
		t.Fatalf("RunQuick failed: %v", err)
	}
	if !strings.HasPrefix(res.Checkpoint.ReadPlan, "sampled:") {
		t.Fatalf("expected sampled ReadPlan in checkpoint, got %q", res.Checkpoint.ReadPlan)
	}
}
