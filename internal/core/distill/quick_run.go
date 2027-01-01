package distill

import (
	"context"
	"slices"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

func prepareQuickCheckpoint(cp *QuickCheckpoint, taskID string) bool {
	if cp.TaskID == "" {
		cp.TaskID = taskID
	}
	if cp.StartedAt == 0 {
		cp.StartedAt = time.Now().UnixMilli()
	}
	return cp.Stage >= 4 && cp.SynthesisRawHash != ""
}

func quickCompletedResult(cp *QuickCheckpoint) QuickResult {
	facts := cp.ExtractionEvidence
	report := VerifyReport{Facts: facts}
	if cp.Validated != nil {
		facts = cp.Validated.Facts
		report = VerifyReport{
			Facts:           facts,
			VerifiedCount:   cp.Validated.VerifiedCount,
			UnverifiedCount: cp.Validated.UnverifiedCount,
			Diagnostics:     slices.Clone(cp.Validated.Diagnostics),
		}
	}
	for _, fact := range facts {
		if fact.Gap {
			report.GapCount++
		}
		if fact.Conflict {
			report.HighConflictCount++
		}
	}
	return QuickResult{Checkpoint: *cp, Report: report, Facts: facts}
}

func runQuickExtract(
	ctx context.Context,
	caller QuickCaller,
	cp *QuickCheckpoint,
	in QuickInput,
	onProgress func(*QuickCheckpoint),
) error {
	if err := ConsumeRequestSlot(cp); err != nil {
		return err
	}
	sampled, planSummary, _ := BuildQuickReadPlan(in.Manuscript, in.BudgetRunes)
	cp.ReadPlan = planSummary
	msgs := buildQuickExtractMessages(sampled, in.DistillInstruction, in.IncludeEvidence)
	raw, err := caller.Call(ctx, models.ModelRoleWorld, msgs, cp.TaskID+"-extract")
	if err != nil {
		return err
	}
	cp.ExtractionRawHash = models.SHA256Hex(raw)
	cands, facts := parseExtractOutput(raw)
	cp.Candidates = cands
	cp.ExtractionEvidence = facts
	cp.Stage = 1
	notifyQuick(cp, onProgress)
	return nil
}

func runQuickFilter(
	cp *QuickCheckpoint,
	in QuickInput,
	onProgress func(*QuickCheckpoint),
) VerifyReport {
	report := VerifyFacts(in.Manuscript, cp.ExtractionEvidence, in.BodyRevision)
	cp.ExtractionEvidence = report.Facts
	filtered := &QuickFilterResult{}
	for _, candidate := range cp.Candidates {
		match := VerifyQuote(in.Manuscript, candidate.Quote, in.BodyRevision)
		candidate.Grounded = match.OK()
		if match.OK() {
			filtered.Accepted = append(filtered.Accepted, candidate)
		} else {
			candidate.Rejection = string(match.Status)
			filtered.Rejected = append(filtered.Rejected, candidate)
		}
	}
	cp.Filtered = filtered
	cp.Diagnostics = append(cp.Diagnostics, report.Diagnostics...)
	cp.Stage = 2
	notifyQuick(cp, onProgress)
	return report
}

func quickNeedsReread(cp *QuickCheckpoint, in QuickInput, report VerifyReport) bool {
	return in.EnableReread &&
		!cp.RereadUsed &&
		!cp.RereadAttempted &&
		cp.RequestCount < MaxQuickRequests-1 &&
		(report.UnverifiedCount > 0 || report.GapCount > 0 || report.HighConflictCount > 0)
}

func runQuickReread(
	ctx context.Context,
	caller QuickCaller,
	cp *QuickCheckpoint,
	in QuickInput,
	report VerifyReport,
	onProgress func(*QuickCheckpoint),
) error {
	if quickNeedsReread(cp, in, report) {
		cp.RereadAttempted = true
		if err := ConsumeRequestSlot(cp); err != nil {
			return err
		}
		raw, err := caller.Call(
			ctx, models.ModelRoleWorld, buildRereadPrompt(in.Manuscript, report), cp.TaskID+"-reread",
		)
		if err != nil {
			return err
		}
		cp.RereadUsed = true
		cp.RereadResult = parseRereadOutput(raw)
	}
	cp.Stage = 3
	notifyQuick(cp, onProgress)
	return nil
}

func runQuickSynthesize(
	ctx context.Context,
	caller QuickCaller,
	cp *QuickCheckpoint,
	in QuickInput,
	onProgress func(*QuickCheckpoint),
) (VerifyReport, error) {
	if err := ConsumeRequestSlot(cp); err != nil {
		return VerifyReport{}, err
	}
	accepted := cp.Candidates
	if cp.Filtered != nil && len(cp.Filtered.Accepted) > 0 {
		accepted = cp.Filtered.Accepted
	}
	msgs := BuildQuickSynthesizePrompt(
		accepted, cp.ExtractionEvidence, in.DistillInstruction, in.IncludeEvidence, cp.RereadResult,
	)
	raw, err := caller.Call(ctx, models.ModelRoleWorld, msgs, cp.TaskID+"-synthesize")
	if err != nil {
		return VerifyReport{}, err
	}
	cp.SynthesisRawHash = models.SHA256Hex(raw)
	draft := parseSynthesizeOutput(raw)
	cp.Draft = &draft
	allFacts := draft.EvidenceFacts
	if len(allFacts) == 0 {
		allFacts = cp.ExtractionEvidence
	}
	report := VerifyFacts(in.Manuscript, allFacts, in.BodyRevision)
	cp.Validated = &QuickValidatedResult{
		Facts:           report.Facts,
		VerifiedCount:   report.VerifiedCount,
		UnverifiedCount: report.UnverifiedCount,
		Diagnostics:     slices.Clone(report.Diagnostics),
	}
	cp.Stage = 4
	cp.Status = "completed"
	notifyQuick(cp, onProgress)
	return report, nil
}

func notifyQuick(cp *QuickCheckpoint, onProgress func(*QuickCheckpoint)) {
	cp.UpdatedAt = time.Now().UnixMilli()
	if onProgress != nil {
		onProgress(cp)
	}
}

func failQuickRun(
	ctx context.Context,
	cp *QuickCheckpoint,
	onProgress func(*QuickCheckpoint),
	err error,
) (QuickResult, error) {
	if ctx.Err() == context.Canceled {
		cp.Status = "paused"
		cp.Error = ""
	} else {
		cp.Status = "failed"
		cp.Error = textutil.HeadRunes(err.Error(), 180)
	}
	notifyQuick(cp, onProgress)
	return QuickResult{Checkpoint: *cp}, err
}
