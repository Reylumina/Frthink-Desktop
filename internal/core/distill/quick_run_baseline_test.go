package distill

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"frthink/internal/core/models"
)

type baselineQuickCaller struct {
	calls   []string
	replies map[string]string
	err     error
}

func (c *baselineQuickCaller) Call(
	ctx context.Context,
	role models.ModelRole,
	messages []models.LLMMessage,
	attemptID string,
) (string, error) {
	c.calls = append(c.calls, attemptID)
	if c.err != nil {
		return "", c.err
	}
	if reply, ok := c.replies[attemptID]; ok {
		return reply, nil
	}
	return "", fmt.Errorf("unexpected attempt %s", attemptID)
}

const baselineManuscript = "甲走进屋。乙抬头看他。甲说：今天下雨。"

func TestBaselineRunQuickFullPipeline(t *testing.T) {
	extractRaw := `{"candidates":[` +
		`{"id":"c1","kind":"character","name":"甲","summary":"进屋","quote":"甲走进屋。","claimStatus":"known"},` +
		`{"id":"c2","kind":"event","name":"雨","summary":"未出现","quote":"不存在的话"}],` +
		`"evidence_facts":[{"id":"ev1","summary":"甲进屋","quote":"甲走进屋。","knowers":["甲"]}]}`
	synthRaw := `{"summary":"总结","evidence_facts":[],"characters":[],"events":[],"imitationNotes":" "}`
	caller := &baselineQuickCaller{replies: map[string]string{
		"task-1-extract":    extractRaw,
		"task-1-synthesize": synthRaw,
	}}
	var progress []int
	result, err := RunQuick(
		t.Context(),
		caller,
		nil,
		QuickInput{TaskID: "task-1", Manuscript: baselineManuscript, BodyRevision: 7, BudgetRunes: 24000},
		func(cp *QuickCheckpoint) { progress = append(progress, cp.Stage) },
	)
	if err != nil {
		t.Fatalf("RunQuick: %v", err)
	}
	assertBaselineQuickFullCalls(t, caller.calls)
	assertBaselineQuickFullProgress(t, progress)
	assertBaselineQuickFullCheckpoint(t, result.Checkpoint, extractRaw, synthRaw)
	assertBaselineQuickFullResult(t, result)
}

func assertBaselineQuickFullCalls(t *testing.T, calls []string) {
	t.Helper()
	if len(calls) != 2 || calls[0] != "task-1-extract" || calls[1] != "task-1-synthesize" {
		t.Fatalf("calls = %v", calls)
	}
}

func assertBaselineQuickFullProgress(t *testing.T, progress []int) {
	t.Helper()
	if len(progress) != 4 || progress[0] != 1 || progress[1] != 2 ||
		progress[2] != 3 || progress[3] != 4 {
		t.Fatalf("progress stages = %v", progress)
	}
}

func assertBaselineQuickFullCheckpoint(t *testing.T, cp QuickCheckpoint, extractRaw, synthRaw string) {
	t.Helper()
	assertBaselineQuickFullRunState(t, cp)
	assertBaselineQuickFullHashes(t, cp, extractRaw, synthRaw)
	assertBaselineQuickFullFilter(t, cp)
	if cp.Draft == nil || cp.Validated == nil || cp.Validated.VerifiedCount != 1 {
		t.Fatalf("draft/validated = %+v / %+v", cp.Draft, cp.Validated)
	}
}

func assertBaselineQuickFullRunState(t *testing.T, cp QuickCheckpoint) {
	t.Helper()
	if cp.TaskID != "task-1" || cp.Status != "completed" || cp.Stage != 4 || cp.RequestCount != 2 {
		t.Fatalf("checkpoint = %+v", cp)
	}
	if cp.StartedAt == 0 || cp.UpdatedAt == 0 {
		t.Fatalf("timestamps = %d/%d", cp.StartedAt, cp.UpdatedAt)
	}
}

func assertBaselineQuickFullHashes(t *testing.T, cp QuickCheckpoint, extractRaw, synthRaw string) {
	t.Helper()
	if cp.ExtractionRawHash != models.SHA256Hex(extractRaw) || cp.SynthesisRawHash != models.SHA256Hex(synthRaw) {
		t.Fatalf("raw hashes = %q/%q", cp.ExtractionRawHash, cp.SynthesisRawHash)
	}
}

func assertBaselineQuickFullFilter(t *testing.T, cp QuickCheckpoint) {
	t.Helper()
	if cp.ReadPlan != "full" || len(cp.Candidates) != 2 || cp.Filtered == nil {
		t.Fatalf("filter state = plan %q candidates %v filtered %+v", cp.ReadPlan, cp.Candidates, cp.Filtered)
	}
	filtered := cp.Filtered
	if len(filtered.Accepted) != 1 || len(filtered.Rejected) != 1 {
		t.Fatalf("filter = %+v", filtered)
	}
	if filtered.Accepted[0].ID != "c1" || !filtered.Accepted[0].Grounded {
		t.Fatalf("accepted = %+v", filtered.Accepted)
	}
	if filtered.Rejected[0].ID != "c2" || filtered.Rejected[0].Rejection != string(EvidenceNotFound) {
		t.Fatalf("rejected = %+v", filtered.Rejected)
	}
}

func assertBaselineQuickFullResult(t *testing.T, result QuickResult) {
	t.Helper()
	if len(result.Facts) != 1 || result.Facts[0].ID != "ev1" || !result.Facts[0].Verified {
		t.Fatalf("facts = %+v", result.Facts)
	}
	if result.Report.VerifiedCount != 1 || result.Report.UnverifiedCount != 0 {
		t.Fatalf("report = %+v", result.Report)
	}
}

func TestBaselineRunQuickRereadPipeline(t *testing.T) {
	extractRaw := `{"candidates":[],"evidence_facts":[` +
		`{"id":"ev-gap","summary":"待核","quote":"查无此句","knowers":["甲"]}]}`
	rereadRaw := `{"notes":["补读说明"],"resolvedCount":1}`
	synthRaw := `{"summary":"总结","evidence_facts":[` +
		`{"id":"ev2","summary":"甲说话","quote":"甲说：今天下雨。","knowers":["甲"]}],` +
		`"characters":[],"events":[],"imitationNotes":""}`
	caller := &baselineQuickCaller{replies: map[string]string{
		"task-2-extract":    extractRaw,
		"task-2-reread":     rereadRaw,
		"task-2-synthesize": synthRaw,
	}}
	var progress []int
	result, err := RunQuick(
		t.Context(),
		caller,
		nil,
		QuickInput{
			TaskID: "task-2", Manuscript: baselineManuscript, BodyRevision: 1,
			EnableReread: true, BudgetRunes: 24000,
		},
		func(cp *QuickCheckpoint) { progress = append(progress, cp.Stage) },
	)
	if err != nil {
		t.Fatalf("RunQuick: %v", err)
	}
	assertBaselineQuickRereadCalls(t, caller.calls)
	assertBaselineQuickRereadProgress(t, progress)
	assertBaselineQuickRereadCheckpoint(t, result.Checkpoint, rereadRaw)
	assertBaselineQuickRereadResult(t, result)
}

func assertBaselineQuickRereadCalls(t *testing.T, calls []string) {
	t.Helper()
	wantCalls := []string{"task-2-extract", "task-2-reread", "task-2-synthesize"}
	if len(calls) != len(wantCalls) {
		t.Fatalf("calls = %v", calls)
	}
	for i, want := range wantCalls {
		if calls[i] != want {
			t.Fatalf("calls[%d] = %q, want %q", i, calls[i], want)
		}
	}
}

func assertBaselineQuickRereadProgress(t *testing.T, progress []int) {
	t.Helper()
	if len(progress) != 4 || progress[0] != 1 || progress[1] != 2 || progress[2] != 3 || progress[3] != 4 {
		t.Fatalf("progress stages = %v", progress)
	}
}

func assertBaselineQuickRereadCheckpoint(t *testing.T, cp QuickCheckpoint, rereadRaw string) {
	t.Helper()
	if cp.Status != "completed" || cp.Stage != 4 || cp.RequestCount != MaxQuickRequests {
		t.Fatalf("checkpoint = %+v", cp)
	}
	if !cp.RereadAttempted || !cp.RereadUsed || cp.RereadResult == nil {
		t.Fatalf("reread state = %+v", cp.RereadResult)
	}
	if cp.RereadResult.RawHash != models.SHA256Hex(rereadRaw) ||
		len(cp.RereadResult.Notes) != 1 || cp.RereadResult.ResolvedCount != 1 {
		t.Fatalf("reread result = %+v", cp.RereadResult)
	}
}

func assertBaselineQuickRereadResult(t *testing.T, result QuickResult) {
	t.Helper()
	if len(result.Facts) != 1 || result.Facts[0].ID != "ev2" || result.Report.VerifiedCount != 1 {
		t.Fatalf("facts/report = %+v / %+v", result.Facts, result.Report)
	}
}

func TestBaselineRunQuickQuotaExhausted(t *testing.T) {
	cp := NewQuickCheckpoint("task-3")
	cp.RequestCount = MaxQuickRequests
	caller := &baselineQuickCaller{}
	result, err := RunQuick(
		t.Context(),
		caller,
		&cp,
		QuickInput{TaskID: "task-3", Manuscript: baselineManuscript},
		nil,
	)
	if !errors.Is(err, ErrQuickQuotaExhausted) {
		t.Fatalf("error = %v, want ErrQuickQuotaExhausted", err)
	}
	if len(caller.calls) != 0 {
		t.Fatalf("calls = %v", caller.calls)
	}
	if result.Checkpoint.Status != "failed" || result.Checkpoint.Error != ErrQuickQuotaExhausted.Error() {
		t.Fatalf("checkpoint = %+v", result.Checkpoint)
	}
}

func TestBaselineRunQuickCallerFailure(t *testing.T) {
	boom := errors.New("boom")
	caller := &baselineQuickCaller{err: boom}
	result, err := RunQuick(
		t.Context(),
		caller,
		nil,
		QuickInput{TaskID: "task-4", Manuscript: baselineManuscript},
		nil,
	)
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want boom", err)
	}
	if result.Checkpoint.Status != "failed" || result.Checkpoint.Error != "boom" {
		t.Fatalf("checkpoint = %+v", result.Checkpoint)
	}
	if result.Checkpoint.TaskID != "task-4" || result.Checkpoint.StartedAt == 0 {
		t.Fatalf("initialized checkpoint = %+v", result.Checkpoint)
	}
}

func TestBaselineRunQuickCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	caller := &baselineQuickCaller{err: context.Canceled}
	result, err := RunQuick(
		ctx,
		caller,
		nil,
		QuickInput{TaskID: "task-5", Manuscript: baselineManuscript},
		nil,
	)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if result.Checkpoint.Status != "paused" || result.Checkpoint.Error != "" {
		t.Fatalf("checkpoint = %+v", result.Checkpoint)
	}
}

func TestBaselineRunQuickResumeCompleted(t *testing.T) {
	cases := []struct {
		name     string
		filtered *QuickFilterResult
	}{
		{"with filter snapshot", &QuickFilterResult{}},
		{"without filter snapshot", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertBaselineQuickResumeCompleted(t, tc.filtered)
		})
	}
}

func assertBaselineQuickResumeCompleted(t *testing.T, filtered *QuickFilterResult) {
	t.Helper()
	cp := NewQuickCheckpoint("task-6")
	cp.Stage = 4
	cp.Status = "completed"
	cp.SynthesisRawHash = "already-done"
	cp.RequestCount = 2
	cp.Filtered = filtered
	cp.ExtractionEvidence = []models.WorldEvidenceFact{{ID: "ev-raw"}}
	cp.Validated = &QuickValidatedResult{
		Facts: []models.WorldEvidenceFact{
			{ID: "ev-final", Verified: true},
			{ID: "ev-gap", Gap: true},
			{ID: "ev-conflict", Conflict: true},
		},
		VerifiedCount:   1,
		UnverifiedCount: 2,
		Diagnostics:     []string{"diag"},
	}
	caller := &baselineQuickCaller{}
	progressCount := 0
	result, err := RunQuick(
		t.Context(),
		caller,
		&cp,
		QuickInput{TaskID: "task-6", Manuscript: baselineManuscript},
		func(*QuickCheckpoint) { progressCount++ },
	)
	if err != nil {
		t.Fatalf("RunQuick: %v", err)
	}
	if len(caller.calls) != 0 || progressCount != 0 {
		t.Fatalf("completed resume called %v / progress %d", caller.calls, progressCount)
	}
	if result.Checkpoint.Status != "completed" || result.Checkpoint.Stage != 4 ||
		result.Checkpoint.Filtered != filtered {
		t.Fatalf("checkpoint = %+v", result.Checkpoint)
	}
	if len(result.Facts) != 3 || result.Facts[1].ID != "ev-gap" {
		t.Fatalf("facts = %+v", result.Facts)
	}
	if result.Report.VerifiedCount != 1 || result.Report.UnverifiedCount != 2 ||
		result.Report.GapCount != 1 || result.Report.HighConflictCount != 1 ||
		len(result.Report.Diagnostics) != 1 {
		t.Fatalf("report = %+v", result.Report)
	}
}
