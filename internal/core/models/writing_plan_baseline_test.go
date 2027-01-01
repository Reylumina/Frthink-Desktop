package models_test

import (
	"slices"
	"testing"

	"frthink/internal/core/models"
)

func TestBaselineNormalizePlanStages(t *testing.T) {
	tests := []struct {
		name         string
		input        []models.WritingPlanStage
		wantShares   []int
		wantIDs      []string
		wantTitles   []string
		wantOutlines []string
		wantStatuses []models.WritingPlanStageStatus
	}{
		{
			name:         "nil input uses defaults",
			wantShares:   []int{75, 25},
			wantIDs:      []string{"", ""},
			wantTitles:   []string{"展开", "收束"},
			wantOutlines: []string{models.WritingPlanDefaultOutline, models.WritingPlanDefaultOutline},
			wantStatuses: []models.WritingPlanStageStatus{models.WritingPlanStagePending, models.WritingPlanStagePending},
		},
		{
			name: "single stage is completed with defaults",
			input: []models.WritingPlanStage{{
				ID: "keep", Title: " ", Outline: " 细纲 ", WordSharePercent: -4, Status: models.WritingPlanStageDone,
			}},
			wantShares:   []int{75, 25},
			wantIDs:      []string{"keep", ""},
			wantTitles:   []string{models.WritingPlanUnnamedStageTitle, "收束"},
			wantOutlines: []string{" 细纲 ", models.WritingPlanDefaultOutline},
			wantStatuses: []models.WritingPlanStageStatus{models.WritingPlanStageDone, models.WritingPlanStagePending},
		},
		{
			name: "already balanced preserves fields",
			input: []models.WritingPlanStage{
				{ID: "a", Title: "上", Outline: "起", WordSharePercent: 80, Status: models.WritingPlanStageActive},
				{ID: "b", Title: "下", Outline: "收", WordSharePercent: 20, Status: models.WritingPlanStageSkipped},
			},
			wantShares:   []int{80, 20},
			wantIDs:      []string{"a", "b"},
			wantTitles:   []string{"上", "下"},
			wantOutlines: []string{"起", "收"},
			wantStatuses: []models.WritingPlanStageStatus{models.WritingPlanStageActive, models.WritingPlanStageSkipped},
		},
		{
			name: "shares are clamped and rebalanced",
			input: []models.WritingPlanStage{
				{ID: "a", WordSharePercent: -10},
				{ID: "b", WordSharePercent: 90},
			},
			wantShares:   []int{25, 75},
			wantIDs:      []string{"a", "b"},
			wantTitles:   []string{"", ""},
			wantOutlines: []string{models.WritingPlanDefaultOutline, models.WritingPlanDefaultOutline},
			wantStatuses: []models.WritingPlanStageStatus{models.WritingPlanStagePending, models.WritingPlanStagePending},
		},
		{
			name: "multiple high shares are reduced",
			input: []models.WritingPlanStage{
				{ID: "a", WordSharePercent: 90},
				{ID: "b", WordSharePercent: 90},
				{ID: "c", WordSharePercent: 5},
			},
			wantShares:   []int{47, 48, 5},
			wantIDs:      []string{"a", "b", "c"},
			wantTitles:   []string{"", "", ""},
			wantOutlines: []string{models.WritingPlanDefaultOutline, models.WritingPlanDefaultOutline, models.WritingPlanDefaultOutline},
			wantStatuses: []models.WritingPlanStageStatus{models.WritingPlanStagePending, models.WritingPlanStagePending, models.WritingPlanStagePending},
		},
		{
			name: "multiple low shares are increased",
			input: []models.WritingPlanStage{
				{ID: "a", WordSharePercent: 5},
				{ID: "b", WordSharePercent: 5},
				{ID: "c", WordSharePercent: 5},
			},
			wantShares:   []int{80, 15, 5},
			wantIDs:      []string{"a", "b", "c"},
			wantTitles:   []string{"", "", ""},
			wantOutlines: []string{models.WritingPlanDefaultOutline, models.WritingPlanDefaultOutline, models.WritingPlanDefaultOutline},
			wantStatuses: []models.WritingPlanStageStatus{models.WritingPlanStagePending, models.WritingPlanStagePending, models.WritingPlanStagePending},
		},
		{
			name: "blank title and outline are filled independently",
			input: []models.WritingPlanStage{
				{ID: "a", Title: "  ", Outline: "有纲", WordSharePercent: 40, Status: ""},
				{ID: "b", Title: "B", Outline: " \t", WordSharePercent: 60, Status: models.WritingPlanStageDone},
			},
			wantShares:   []int{40, 60},
			wantIDs:      []string{"a", "b"},
			wantTitles:   []string{models.WritingPlanUnnamedStageTitle, "B"},
			wantOutlines: []string{"有纲", models.WritingPlanDefaultOutline},
			wantStatuses: []models.WritingPlanStageStatus{models.WritingPlanStagePending, models.WritingPlanStageDone},
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			original := slices.Clone(testCase.input)
			got := models.NormalizePlanStages(testCase.input)
			if !slices.Equal(testCase.input, original) {
				t.Fatalf("NormalizePlanStages mutated its input: %#v", testCase.input)
			}
			assertBaselinePlanStages(t, got, testCase.wantShares, testCase.wantIDs, testCase.wantTitles, testCase.wantOutlines, testCase.wantStatuses)
		})
	}
}

func TestBaselineNormalizePlanStagesCapsLength(t *testing.T) {
	input := make([]models.WritingPlanStage, models.WritingPlanMaxStages+1)
	for i := range input {
		input[i] = models.WritingPlanStage{ID: string(rune('a' + i)), WordSharePercent: 5}
	}
	got := models.NormalizePlanStages(input)
	if len(got) != models.WritingPlanMaxStages || len(input) != models.WritingPlanMaxStages+1 {
		t.Fatalf("lengths = %d/%d, want %d/%d", len(got), len(input), models.WritingPlanMaxStages, models.WritingPlanMaxStages+1)
	}
	for i := range got {
		if got[i].ID != input[i].ID || got[i].WordSharePercent != 5 {
			t.Fatalf("stage %d = %+v, want ID %q share 5", i, got[i], input[i].ID)
		}
	}
}

func assertBaselinePlanStages(
	t *testing.T,
	got []models.WritingPlanStage,
	wantShares []int,
	wantIDs []string,
	wantTitles []string,
	wantOutlines []string,
	wantStatuses []models.WritingPlanStageStatus,
) {
	t.Helper()
	if len(got) != len(wantShares) {
		t.Fatalf("len = %d, want %d: %#v", len(got), len(wantShares), got)
	}
	for i, stage := range got {
		if stage.WordSharePercent != wantShares[i] || stage.Title != wantTitles[i] ||
			stage.Outline != wantOutlines[i] || stage.Status != wantStatuses[i] {
			t.Fatalf("stage %d = %+v, want share %d title %q outline %q status %q",
				i, stage, wantShares[i], wantTitles[i], wantOutlines[i], wantStatuses[i])
		}
		if wantIDs[i] == "" {
			if stage.ID == "" {
				t.Fatalf("stage %d has empty generated ID", i)
			}
		} else if stage.ID != wantIDs[i] {
			t.Fatalf("stage %d ID = %q, want %q", i, stage.ID, wantIDs[i])
		}
	}
}
