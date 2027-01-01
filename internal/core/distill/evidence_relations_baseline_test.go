package distill_test

import (
	"reflect"
	"testing"

	"frthink/internal/core/distill"
	"frthink/internal/core/models"
)

type baselineFactFlags struct {
	verified bool
	gap      bool
	conflict bool
}

func TestBaselineVerifyFactsEdgeRelations(t *testing.T) {
	tests := []struct {
		name              string
		body              string
		facts             []models.WorldEvidenceFact
		wantFlags         []baselineFactFlags
		wantVerified      int
		wantUnverified    int
		wantGaps          int
		wantHighConflicts int
		wantDiagnostics   []string
	}{
		{
			name: "empty ID and blank knower",
			body: "甲到",
			facts: []models.WorldEvidenceFact{
				{},
				{
					ID: "valid", Quote: "甲到",
					Knowers: []models.WorldEvidenceKnower{{Name: " "}, {Name: "甲"}},
				},
			},
			wantFlags: []baselineFactFlags{
				{verified: false, gap: true, conflict: false},
				{verified: true, gap: false, conflict: false},
			},
			wantVerified:    1,
			wantUnverified:  1,
			wantGaps:        1,
			wantDiagnostics: []string{"证据未通过:(empty)", "证据未通过 1 项", "仍有未解决缺口 1 项"},
		},
		{
			name: "self and missing links are ignored",
			body: "甲到。乙走。",
			facts: []models.WorldEvidenceFact{{
				ID: " f1 ", Quote: "甲到",
				Supersedes: " f1 ",
				Revokes:    []string{"f1", "missing"},
				DependsOn:  []string{" f1 ", ""},
			}},
			wantFlags:       []baselineFactFlags{{verified: true, gap: false, conflict: false}},
			wantVerified:    1,
			wantDiagnostics: nil,
		},
		{
			name: "combined diagnostic ordering",
			body: "甲到。乙走。丙停。",
			facts: []models.WorldEvidenceFact{
				{
					ID: "f1", Quote: "甲到",
					Knowers: []models.WorldEvidenceKnower{{Name: "丁"}},
				},
				{ID: "f2", Quote: "不存在"},
				{
					ID: "f3", Quote: "丙停",
					Supersedes: "f1",
					DependsOn:  []string{"f2", "missing"},
				},
			},
			wantFlags: []baselineFactFlags{
				{verified: true, gap: true, conflict: true},
				{verified: false, gap: true, conflict: false},
				{verified: true, gap: true, conflict: true},
			},
			wantVerified:      2,
			wantUnverified:    1,
			wantGaps:          3,
			wantHighConflicts: 2,
			wantDiagnostics: []string{
				"知情者未见于引文:f1(丁)",
				"证据未通过:f2(not_found)",
				"证据依赖未满足:f3(f2)",
				"证据依赖未满足:f3(missing)",
				"证据未通过 1 项",
				"仍有未解决缺口 3 项",
				"存在未解决的高优先级冲突 2 项",
			},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			original := append([]models.WorldEvidenceFact(nil), testCase.facts...)
			got := distill.VerifyFacts(testCase.body, testCase.facts, 7)
			if !reflect.DeepEqual(testCase.facts, original) {
				t.Fatalf("VerifyFacts mutated input facts: %#v", testCase.facts)
			}
			assertBaselineVerifyReport(t, got, testCase)
		})
	}
}

func assertBaselineVerifyReport(
	t *testing.T,
	got distill.VerifyReport,
	testCase struct {
		name              string
		body              string
		facts             []models.WorldEvidenceFact
		wantFlags         []baselineFactFlags
		wantVerified      int
		wantUnverified    int
		wantGaps          int
		wantHighConflicts int
		wantDiagnostics   []string
	},
) {
	t.Helper()
	if len(got.Facts) != len(testCase.wantFlags) {
		t.Fatalf("facts length = %d, want %d", len(got.Facts), len(testCase.wantFlags))
	}
	for i, flag := range testCase.wantFlags {
		fact := got.Facts[i]
		if fact.Verified != flag.verified || fact.Gap != flag.gap || fact.Conflict != flag.conflict {
			t.Fatalf("fact %d flags = verified:%v gap:%v conflict:%v, want %+v",
				i, fact.Verified, fact.Gap, fact.Conflict, flag)
		}
	}
	if got.VerifiedCount != testCase.wantVerified || got.UnverifiedCount != testCase.wantUnverified ||
		got.GapCount != testCase.wantGaps || got.HighConflictCount != testCase.wantHighConflicts {
		t.Fatalf("counts = verified:%d unverified:%d gaps:%d conflicts:%d, want %d/%d/%d/%d",
			got.VerifiedCount, got.UnverifiedCount, got.GapCount, got.HighConflictCount,
			testCase.wantVerified, testCase.wantUnverified, testCase.wantGaps, testCase.wantHighConflicts)
	}
	if !reflect.DeepEqual(got.Diagnostics, testCase.wantDiagnostics) {
		t.Fatalf("diagnostics = %#v, want %#v", got.Diagnostics, testCase.wantDiagnostics)
	}
}
