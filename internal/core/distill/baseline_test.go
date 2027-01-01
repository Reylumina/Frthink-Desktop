package distill_test

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"frthink/internal/core/distill"
	"frthink/internal/core/models"
)

const (
	baselineQuickReadNotice              = "【提示：本次为超窗选读，仅覆盖头/中/尾采样片段】\n"
	baselineQuickReadJoiner              = "\n\n【片段间省略｜已跳过中间正文】\n\n"
	baselineQuickSynthesizeSystem        = `只依据初筛候选、短引和定向补读结果进行综合推敲，不重传原文，不补造。每条成果必须附逐字来自正文且全篇唯一、不超过80字的最短引文 quote。返回 {"summary":"","evidence_facts":[{"id":"","summary":"","quote":"","knowers":[],"supersedes":"","revokes":[],"dependsOn":[]}],"characters":[{"name":"","identity":"","personality":""}],"events":[""],"imitationNotes":""}。没有的数组返回 []。`
	baselineQuickSynthesisEvidenceSuffix = ` 仅保留有直接原文 quote 支持的 evidence_facts。`
)

func TestRetainedConstantsBaseline(t *testing.T) {
	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "workspace protocol", got: distill.WorkspaceProtocolV1, want: "distill-edit-v1"},
		{name: "quote limit", got: fmt.Sprint(distill.MaxQuoteRunes), want: "80"},
		{name: "quick request quota", got: fmt.Sprint(distill.MaxQuickRequests), want: "3"},
		{name: "instruction cap", got: fmt.Sprint(distill.MaxInstructionRunes), want: "4000"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if testCase.got != testCase.want {
				t.Fatalf("constant = %q, want %q", testCase.got, testCase.want)
			}
		})
	}
}

func TestDetectVolumesBaseline(t *testing.T) {
	mixed := "😀序\n第一卷 起风\n正文\n卷三\nVolume II\nBook Three\n# 第二卷 雨\n"
	tests := []struct {
		name string
		body string
		want []distill.HeavyVolumeMark
	}{
		{name: "empty", body: "", want: nil},
		{name: "whitespace and marks", body: " \n#\n##\n", want: nil},
		{name: "non headings", body: "卷外 标题\nVolume\nBook \n序章\n", want: nil},
		{name: "too long", body: "第一卷 " + strings.Repeat("长", 77), want: nil},
		{
			name: "mixed languages and markdown",
			body: mixed,
			want: []distill.HeavyVolumeMark{
				{StartCP: 3, Title: "第一卷 起风"},
				{StartCP: 13, Title: "卷三"},
				{StartCP: 16, Title: "Volume II"},
				{StartCP: 26, Title: "Book Three"},
				{StartCP: 37, Title: "第二卷 雨"},
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := distill.DetectVolumes(testCase.body)
			if !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("DetectVolumes() = %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func TestBuildHeavyPromptBaseline(t *testing.T) {
	instructionCap := strings.Repeat("甲", distill.MaxInstructionRunes) + "乙"
	personaCap := strings.Repeat("人", distill.MaxInstructionRunes) + "设"
	tests := []struct {
		name        string
		body        string
		instruction string
		persona     string
		want        string
	}{
		{name: "zero", want: ""},
		{name: "body only", body: "正文", want: "正文"},
		{name: "blank additions ignored", body: "正文", instruction: " \n\t", persona: "  ", want: "正文"},
		{
			name: "instruction only", body: "正文", instruction: " 指令 ",
			want: "正文\n【本书蒸馏指令】\n 指令 \n",
		},
		{
			name: "persona only", body: "正文", persona: " 人设 ",
			want: "正文\n【全局人设与分析视角】\n 人设 \n",
		},
		{
			name: "both additions", body: "正文", instruction: " 指令 ", persona: " 人设 ",
			want: "正文\n【本书蒸馏指令】\n 指令 \n\n【全局人设与分析视角】\n 人设 \n",
		},
		{
			name: "cap at first 4000 runes", body: "正文", instruction: instructionCap, persona: personaCap,
			want: "正文\n【本书蒸馏指令】\n" + strings.Repeat("甲", distill.MaxInstructionRunes) +
				"\n\n【全局人设与分析视角】\n" + strings.Repeat("人", distill.MaxInstructionRunes) + "\n",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := distill.BuildHeavyPrompt(testCase.body, testCase.instruction, testCase.persona)
			if got != testCase.want {
				t.Fatalf("BuildHeavyPrompt() = %q, want %q", got, testCase.want)
			}
		})
	}
}

func TestBuildQuickReadPlanBaseline(t *testing.T) {
	headTail := baselineQuickReadNotice + "ab" + baselineQuickReadJoiner + "j"
	headTailSummary := fmt.Sprintf("sampled:%d/10:head+mid0+tail", utf8.RuneCountInString(headTail))
	midManuscript := strings.Repeat("0123456789", 6)
	midSample := baselineQuickReadNotice + "012345678901234" +
		baselineQuickReadJoiner + "567" +
		baselineQuickReadJoiner + "789" +
		baselineQuickReadJoiner + "123" +
		baselineQuickReadJoiner + "456789"
	midSummary := fmt.Sprintf("sampled:%d/60:head+mid3+tail", utf8.RuneCountInString(midSample))
	tests := []struct {
		name          string
		manuscript    string
		maxRunes      int
		wantSampled   string
		wantSummary   string
		wantSampledOn bool
	}{
		{name: "zero budget empty", maxRunes: 0, wantSummary: "full"},
		{name: "negative budget uses default", manuscript: "abc", maxRunes: -7, wantSampled: "abc", wantSummary: "full"},
		{name: "exact budget", manuscript: "abcde", maxRunes: 5, wantSampled: "abcde", wantSummary: "full"},
		{
			name: "head and tail", manuscript: "abcdefghij", maxRunes: 5,
			wantSampled: headTail, wantSummary: headTailSummary, wantSampledOn: true,
		},
		{
			name: "head middle and tail", manuscript: midManuscript, maxRunes: 30,
			wantSampled: midSample, wantSummary: midSummary, wantSampledOn: true,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			sampled, summary, sampledOn := distill.BuildQuickReadPlan(testCase.manuscript, testCase.maxRunes)
			if sampled != testCase.wantSampled || summary != testCase.wantSummary || sampledOn != testCase.wantSampledOn {
				t.Fatalf("BuildQuickReadPlan() = (%q, %q, %v), want (%q, %q, %v)",
					sampled, summary, sampledOn, testCase.wantSampled, testCase.wantSummary, testCase.wantSampledOn)
			}
		})
	}
}

func TestBuildQuickSynthesizePromptBaseline(t *testing.T) {
	longInstruction := "  " + strings.Repeat("甲", distill.MaxInstructionRunes) + "乙  "
	tests := []struct {
		name            string
		candidates      []distill.QuickCandidate
		facts           []models.WorldEvidenceFact
		instruction     string
		includeEvidence bool
		reread          *distill.QuickRereadResult
		wantSystem      string
		wantUser        string
	}{
		{
			name:       "empty inputs",
			wantSystem: baselineQuickSynthesizeSystem,
			wantUser:   "综合推敲输入：\n初筛候选：\n\n请输出综合 JSON。",
		},
		{
			name: "full input with evidence",
			candidates: []distill.QuickCandidate{
				{Kind: "character", Name: "林舟", Summary: "侦探", Quote: "林舟来了"},
				{Kind: "event", Name: "到访", Summary: "林舟到访", Quote: "林舟来了"},
			},
			facts: []models.WorldEvidenceFact{
				{ID: "f1", Summary: "到访", Quote: "林舟来了", Verified: true},
				{ID: "f2", Summary: "疑点", Quote: "未找到", Gap: true, Conflict: true},
			},
			instruction:     " 蒸馏 ",
			includeEvidence: true,
			reread: &distill.QuickRereadResult{
				ResolvedCount: 2,
				Notes:         []string{" 确认一 ", "", "确认二"},
			},
			wantSystem: baselineQuickSynthesizeSystem + baselineQuickSynthesisEvidenceSuffix,
			wantUser: `综合推敲输入：
本书蒸馏指令：蒸馏

初筛候选：
- [character] 林舟: 侦探 (quote=林舟来了)
- [event] 到访: 林舟到访 (quote=林舟来了)

已校验/待复核证据：
- f1: 到访 (verified=true gap=false conflict=false quote=林舟来了)
- f2: 疑点 (verified=false gap=true conflict=true quote=未找到)

定向补读结论（resolved=2）：
- 确认一
- 确认二

请输出综合 JSON。`,
		},
		{
			name:       "blank reread note keeps section",
			reread:     &distill.QuickRereadResult{Notes: []string{"  "}},
			wantSystem: baselineQuickSynthesizeSystem,
			wantUser: `综合推敲输入：
初筛候选：

定向补读结论（resolved=0）：

请输出综合 JSON。`,
		},
		{
			name:        "instruction cap",
			instruction: longInstruction,
			wantSystem:  baselineQuickSynthesizeSystem,
			wantUser: "综合推敲输入：\n本书蒸馏指令：" + strings.Repeat("甲", distill.MaxInstructionRunes) +
				"\n\n初筛候选：\n\n请输出综合 JSON。",
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := distill.BuildQuickSynthesizePrompt(testCase.candidates, testCase.facts,
				testCase.instruction, testCase.includeEvidence, testCase.reread)
			want := []models.LLMMessage{
				models.SystemMessage(testCase.wantSystem),
				models.UserMessage(testCase.wantUser),
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("BuildQuickSynthesizePrompt() = %+v, want %+v", got, want)
			}
		})
	}
}

func TestNewQuickCheckpointBaseline(t *testing.T) {
	tests := []struct {
		name   string
		taskID string
	}{
		{name: "empty task id", taskID: ""},
		{name: "task id", taskID: "task-1"},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := distill.NewQuickCheckpoint(testCase.taskID)
			if got.TaskID != testCase.taskID || got.Status != "idle" ||
				got.Candidates == nil || len(got.Candidates) != 0 ||
				got.ExtractionEvidence == nil || len(got.ExtractionEvidence) != 0 ||
				got.TargetResults == nil || len(got.TargetResults) != 0 ||
				got.Diagnostics == nil || len(got.Diagnostics) != 0 ||
				got.StartedAt <= 0 || got.UpdatedAt != got.StartedAt {
				t.Fatalf("NewQuickCheckpoint(%q) = %+v", testCase.taskID, got)
			}
		})
	}
}

type consumeRequestSlotCase struct {
	name          string
	initial       *distill.QuickCheckpoint
	nilCheckpoint bool
	wantErrText   string
	wantQuota     bool
	wantCount     int
	wantUpdated   bool
}

func TestConsumeRequestSlotBaseline(t *testing.T) {
	tests := []consumeRequestSlotCase{
		{name: "nil checkpoint", nilCheckpoint: true, wantErrText: "checkpoint is nil"},
		{name: "first slot", initial: &distill.QuickCheckpoint{UpdatedAt: 1}, wantCount: 1, wantUpdated: true},
		{name: "second slot", initial: &distill.QuickCheckpoint{RequestCount: 1, UpdatedAt: 1}, wantCount: 2, wantUpdated: true},
		{name: "third slot", initial: &distill.QuickCheckpoint{RequestCount: 2, UpdatedAt: 1}, wantCount: 3, wantUpdated: true},
		{
			name: "quota exhausted", initial: &distill.QuickCheckpoint{RequestCount: 3, UpdatedAt: 1},
			wantQuota: true, wantCount: 3,
		},
		{
			name: "above quota", initial: &distill.QuickCheckpoint{RequestCount: 4, UpdatedAt: 1},
			wantQuota: true, wantCount: 4,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			assertConsumeRequestSlotCase(t, testCase)
		})
	}
}

func assertConsumeRequestSlotCase(t *testing.T, testCase consumeRequestSlotCase) {
	t.Helper()
	checkpoint := testCase.initial
	if testCase.nilCheckpoint {
		checkpoint = nil
	}
	err := distill.ConsumeRequestSlot(checkpoint)
	switch {
	case testCase.wantQuota:
		if !errors.Is(err, distill.ErrQuickQuotaExhausted) {
			t.Fatalf("quota error = %v, want ErrQuickQuotaExhausted", err)
		}
	case testCase.wantErrText != "":
		if err == nil || err.Error() != testCase.wantErrText {
			t.Fatalf("error = %v, want %q", err, testCase.wantErrText)
		}
	default:
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
	if checkpoint == nil {
		return
	}
	if checkpoint.RequestCount != testCase.wantCount {
		t.Fatalf("request count = %d, want %d", checkpoint.RequestCount, testCase.wantCount)
	}
	if testCase.wantUpdated && checkpoint.UpdatedAt <= 1 {
		t.Fatalf("UpdatedAt was not refreshed: %+v", checkpoint)
	}
}

func TestVerifyQuoteBaseline(t *testing.T) {
	body := "前😀引文后"
	tests := []struct {
		name     string
		body     string
		quote    string
		revision int
		want     distill.EvidenceMatch
	}{
		{
			name: "empty quote", body: "正文😀", quote: " \n\t", revision: 4,
			want: distill.EvidenceMatch{
				Status: distill.EvidenceEmpty, StartUTF16: -1, EndUTF16Exclusive: -1,
				StartCodePoint: -1, EndCodePointExclusive: -1,
				BodyHash: baselineSHA256("正文😀"), BodyLengthUTF16: 4, BodyRevision: 4,
				Reason: "引文为空",
			},
		},
		{
			name: "too long", body: "x", quote: strings.Repeat("词", distill.MaxQuoteRunes+1), revision: 1,
			want: distill.EvidenceMatch{
				Status: distill.EvidenceTooLong, StartUTF16: -1, EndUTF16Exclusive: -1,
				StartCodePoint: -1, EndCodePointExclusive: -1,
				BodyHash: baselineSHA256("x"), BodyLengthUTF16: 1, BodyRevision: 1,
				Reason: fmt.Sprintf("引文超过 %d 字上限", distill.MaxQuoteRunes),
			},
		},
		{
			name: "max accepted", body: strings.Repeat("字", distill.MaxQuoteRunes),
			quote: strings.Repeat("字", distill.MaxQuoteRunes), revision: 2,
			want: distill.EvidenceMatch{
				Status: distill.EvidenceVerified, EndUTF16Exclusive: distill.MaxQuoteRunes,
				EndCodePointExclusive: distill.MaxQuoteRunes,
				PrefixHash:            baselineSHA256(""), BodyHash: baselineSHA256(strings.Repeat("字", distill.MaxQuoteRunes)),
				BodyLengthUTF16: distill.MaxQuoteRunes, BodyRevision: 2,
			},
		},
		{
			name: "not found", body: "甲乙", quote: "丙",
			want: distill.EvidenceMatch{
				Status: distill.EvidenceNotFound, StartUTF16: -1, EndUTF16Exclusive: -1,
				StartCodePoint: -1, EndCodePointExclusive: -1,
				BodyHash: baselineSHA256("甲乙"), BodyLengthUTF16: 2, Reason: "正文中未找到逐字引文",
			},
		},
		{
			name: "empty body not found", quote: "甲",
			want: distill.EvidenceMatch{
				Status: distill.EvidenceNotFound, StartUTF16: -1, EndUTF16Exclusive: -1,
				StartCodePoint: -1, EndCodePointExclusive: -1,
				BodyHash: baselineSHA256(""), Reason: "正文中未找到逐字引文",
			},
		},
		{
			name: "ambiguous", body: "x x", quote: "x", revision: 3,
			want: distill.EvidenceMatch{
				Status: distill.EvidenceAmbiguous, StartUTF16: -1, EndUTF16Exclusive: -1,
				StartCodePoint: -1, EndCodePointExclusive: -1,
				BodyHash: baselineSHA256("x x"), BodyLengthUTF16: 3, BodyRevision: 3,
				Reason: "引文在正文中出现多次，不唯一",
			},
		},
		{
			name: "verified unicode coordinates", body: body, quote: "引文", revision: 7,
			want: distill.EvidenceMatch{
				Status: distill.EvidenceVerified, StartUTF16: 3, EndUTF16Exclusive: 5,
				StartCodePoint: 2, EndCodePointExclusive: 4,
				PrefixHash: baselineSHA256("前😀"), BodyHash: baselineSHA256(body),
				BodyLengthUTF16: 6, BodyRevision: 7,
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := distill.VerifyQuote(testCase.body, testCase.quote, testCase.revision)
			if got != testCase.want {
				t.Fatalf("VerifyQuote() = %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func TestVerifyFactsBaseline(t *testing.T) {
	body := "甲说乙来了"
	bodyHash := baselineSHA256(body)
	conflictBody := "甲到。乙走。"
	conflictHash := baselineSHA256(conflictBody)
	tests := []struct {
		name     string
		body     string
		revision int
		facts    []models.WorldEvidenceFact
		want     distill.VerifyReport
	}{
		{
			name: "nil facts",
			want: distill.VerifyReport{Facts: []models.WorldEvidenceFact{}},
		},
		{
			name: "verified with coords", body: body, revision: 2,
			facts: []models.WorldEvidenceFact{{
				ID: "f1", Summary: "到访", Quote: "乙来了",
				Knowers: []models.WorldEvidenceKnower{{Name: "乙"}},
			}},
			want: distill.VerifyReport{
				Facts: []models.WorldEvidenceFact{{
					ID: "f1", Summary: "到访", Quote: "乙来了",
					StartUTF16: 2, EndUTF16Exclusive: 5, StartCodePoint: 2, EndCodePointExclusive: 5,
					PrefixHash: baselineSHA256("甲说"), BodyHash: bodyHash,
					BodyLengthUTF16: 5, BodyRevision: 2,
					Knowers: []models.WorldEvidenceKnower{{Name: "乙"}}, Verified: true,
				}},
				VerifiedCount: 1,
			},
		},
		{
			name: "knower absent from quote", body: body, revision: 1,
			facts: []models.WorldEvidenceFact{{
				ID: "f1", Summary: "到访", Quote: "乙来了",
				Knowers: []models.WorldEvidenceKnower{{Name: "丙"}},
			}},
			want: distill.VerifyReport{
				Facts: []models.WorldEvidenceFact{{
					ID: "f1", Summary: "到访", Quote: "乙来了",
					StartUTF16: 2, EndUTF16Exclusive: 5, StartCodePoint: 2, EndCodePointExclusive: 5,
					PrefixHash: baselineSHA256("甲说"), BodyHash: bodyHash,
					BodyLengthUTF16: 5, BodyRevision: 1,
					Knowers: []models.WorldEvidenceKnower{{Name: "丙"}}, Verified: true, Gap: true,
				}},
				VerifiedCount: 1, GapCount: 1,
				Diagnostics: []string{"知情者未见于引文:f1(丙)", "仍有未解决缺口 1 项"},
			},
		},
		{
			name: "unverified quote", body: body, revision: 1,
			facts: []models.WorldEvidenceFact{{ID: "f2", Summary: "缺口", Quote: "丁来了"}},
			want: distill.VerifyReport{
				Facts: []models.WorldEvidenceFact{{
					ID: "f2", Summary: "缺口", Quote: "丁来了",
					BodyHash: bodyHash, BodyLengthUTF16: 5, BodyRevision: 1, Gap: true,
				}},
				UnverifiedCount: 1, GapCount: 1,
				Diagnostics: []string{"证据未通过:f2(not_found)", "证据未通过 1 项", "仍有未解决缺口 1 项"},
			},
		},
		{
			name: "supersede and revoke conflicts", body: conflictBody, revision: 3,
			facts: []models.WorldEvidenceFact{
				{ID: "f1", Summary: "到达", Quote: "甲到"},
				{ID: "f2", Summary: "离开", Quote: "乙走", Supersedes: "f1", Revokes: []string{"f1"}},
			},
			want: distill.VerifyReport{
				Facts: []models.WorldEvidenceFact{
					{
						ID: "f1", Summary: "到达", Quote: "甲到",
						StartUTF16: 0, EndUTF16Exclusive: 2, StartCodePoint: 0, EndCodePointExclusive: 2,
						PrefixHash: baselineSHA256(""), BodyHash: conflictHash,
						BodyLengthUTF16: 6, BodyRevision: 3, Verified: true, Conflict: true,
					},
					{
						ID: "f2", Summary: "离开", Quote: "乙走", Supersedes: "f1", Revokes: []string{"f1"},
						StartUTF16: 3, EndUTF16Exclusive: 5, StartCodePoint: 3, EndCodePointExclusive: 5,
						PrefixHash: baselineSHA256("甲到。"), BodyHash: conflictHash,
						BodyLengthUTF16: 6, BodyRevision: 3, Verified: true, Conflict: true,
					},
				},
				VerifiedCount: 2, HighConflictCount: 2,
				Diagnostics: []string{"存在未解决的高优先级冲突 2 项"},
			},
		},
		{
			name: "dependency gaps", body: conflictBody,
			facts: []models.WorldEvidenceFact{
				{ID: "f1", Summary: "缺失", Quote: "不存在"},
				{ID: "f2", Summary: "依赖", Quote: "乙走", DependsOn: []string{"f1", "missing", " "}},
			},
			want: distill.VerifyReport{
				Facts: []models.WorldEvidenceFact{
					{
						ID: "f1", Summary: "缺失", Quote: "不存在",
						BodyHash: conflictHash, BodyLengthUTF16: 6, Gap: true,
					},
					{
						ID: "f2", Summary: "依赖", Quote: "乙走", DependsOn: []string{"f1", "missing", " "},
						StartUTF16: 3, EndUTF16Exclusive: 5, StartCodePoint: 3, EndCodePointExclusive: 5,
						PrefixHash: baselineSHA256("甲到。"), BodyHash: conflictHash,
						BodyLengthUTF16: 6, Verified: true, Gap: true,
					},
				},
				VerifiedCount: 1, UnverifiedCount: 1, GapCount: 2,
				Diagnostics: []string{
					"证据未通过:f1(not_found)",
					"证据依赖未满足:f2(f1)",
					"证据依赖未满足:f2(missing)",
					"证据未通过 1 项",
					"仍有未解决缺口 2 项",
				},
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := distill.VerifyFacts(testCase.body, testCase.facts, testCase.revision)
			if !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("VerifyFacts() = %+v, want %+v", got, testCase.want)
			}
		})
	}
}

func baselineSHA256(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
