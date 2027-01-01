package pccore

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"frthink/internal/core/models"
)

func (s *Server) runDistillationPatch(ctx context.Context, jobID string, src storedSource, baseline *models.DistillationBaseline) (models.VerifiedPatch, error) {
	if s.distillFn == nil {
		return models.VerifiedPatch{
			SchemaVersion:  models.DistillationPatchSchemaVersion,
			SourceID:       src.meta.ID,
			BaselineSHA256: src.sha,
			Cursor: models.DistillationCursor{
				ProcessedUTF16: models.UTF16Length(src.text),
				PrefixHash:     src.sha,
			},
		}, nil
	}
	reporter := distillationProgressReporter{server: s, jobID: jobID, sourceID: src.meta.ID}
	return s.distillFn(ctx, src.text, baseline, reporter.onProgress)
}

type distillationProgressReporter struct {
	server   *Server
	jobID    string
	sourceID string
}

func (r distillationProgressReporter) onProgress(done, total int, stage string) {
	prog := 0.0
	if total > 0 {
		prog = float64(done) / float64(total)
	}
	stageNum := 1
	if stage == "merging" {
		stageNum = 2
	}
	update := distillationProgressUpdate{done: done, total: total, stage: stageNum, progress: prog}
	r.server.updateJob(r.jobID, update.apply)
	r.server.emitEvent("distillation.job.stage_changed", r.jobID, r.sourceID, stage, fmt.Sprintf("%d/%d", done, total))
}

type distillationProgressUpdate struct {
	done     int
	total    int
	stage    int
	progress float64
}

func (u distillationProgressUpdate) apply(j *models.DistillationJob) {
	j.ChunksDone = u.done
	j.ChunksTotal = u.total
	j.Stage = u.stage
	j.Progress = u.progress
}

func (s *Server) handleDistillationCancel(jobID, sourceID string) {
	s.mu.Lock()
	isPaused := s.jobPausedLocked(jobID)
	s.markJobStoppedLocked(jobID, isPaused)
	s.mu.Unlock()
	if isPaused {
		s.emitEvent("distillation.job.paused", jobID, sourceID, "paused", "任务已暂停")
		return
	}
	s.emitEvent("distillation.job.cancelled", jobID, sourceID, "cancelled", "任务已取消")
}

func (s *Server) jobPausedLocked(jobID string) bool {
	spec, ok := s.jobSpecs[jobID]
	return ok && spec.paused
}

func (s *Server) markJobStoppedLocked(jobID string, paused bool) {
	j, ok := s.jobs[jobID]
	if !ok {
		return
	}
	if paused {
		j.State = "paused"
	} else {
		j.State = "cancelled"
		j.Stage = -1
		j.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	}
	s.jobs[jobID] = j
}

func (s *Server) failDistillationJob(jobID, sourceID string, runErr error, started int64) {
	finishedISO := time.Now().UTC().Format(time.RFC3339)
	s.updateJob(jobID, func(j *models.DistillationJob) {
		j.State = "failed"
		j.Stage = -1
		j.ErrorCode = runErr.Error()
		j.FinishedAt = finishedISO
	})
	s.emitEvent("distillation.job.failed", jobID, sourceID, "failed", runErr.Error())
	if s.diagnostics == nil {
		return
	}
	s.diagnostics.Record(models.DiagnosticEvent{
		TaskRef:   jobID,
		Operation: "distillation",
		Stage:     "extract",
		Result:    "error",
		Failure:   runErr.Error(),
		ElapsedMs: time.Now().UnixMilli() - started,
	})
}

func finalizeDistillationPatch(src storedSource, patch models.VerifiedPatch) models.VerifiedPatch {
	if patch.SchemaVersion == "" {
		patch.SchemaVersion = models.DistillationPatchSchemaVersion
	}
	patch.SourceID = src.meta.ID
	if patch.BaselineSHA256 == "" {
		patch.BaselineSHA256 = src.sha
	}
	return patch
}

func (s *Server) completeDistillationJob(jobID, sourceID string, patch models.VerifiedPatch) {
	highConflicts := s.storeDistillationPatch(jobID, patch)
	s.updateJob(jobID, func(j *models.DistillationJob) {
		j.State = "completed"
		j.Stage = 3
		j.Progress = 1.0
		j.Coverage = 1.0
		j.HighConflicts = highConflicts
		j.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	})
	s.emitEvent("distillation.job.completed", jobID, sourceID, "completed", "重型蒸馏完成")
}

func (s *Server) storeDistillationPatch(jobID string, patch models.VerifiedPatch) int {
	highConflicts := 0
	s.mu.Lock()
	defer s.mu.Unlock()
	s.storePatchLocked(jobID, patch)
	if len(patch.Conflicts) > 0 {
		jobConflicts := make(map[string]models.ConflictCase, len(patch.Conflicts))
		for _, c := range patch.Conflicts {
			jobConflicts[c.ConflictID] = c
			if strings.EqualFold(c.Priority, "high") {
				highConflicts++
			}
		}
		s.conflicts[jobID] = jobConflicts
	}
	delete(s.cancels, jobID)
	return highConflicts
}

func (s *Server) resolveConflict(jobID, conflictID, resolution string) (models.ConflictCase, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if jobID != "" {
		return resolveConflictInJob(s.conflicts[jobID], conflictID, resolution)
	}
	for _, jid := range slices.Backward(s.jobOrder) {
		if resolved, ok := resolveConflictInJob(s.conflicts[jid], conflictID, resolution); ok {
			return resolved, true
		}
	}
	return models.ConflictCase{}, false
}

func resolveConflictInJob(conflicts map[string]models.ConflictCase, conflictID, resolution string) (models.ConflictCase, bool) {
	if conflicts == nil {
		return models.ConflictCase{}, false
	}
	c, found := conflicts[conflictID]
	if !found {
		return models.ConflictCase{}, false
	}
	c.Resolution = resolution
	conflicts[conflictID] = c
	return c, true
}
