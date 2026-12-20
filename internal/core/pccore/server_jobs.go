package pccore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"frthink/internal/core/models"
)

const (
	maxStoredSources     = 200
	maxStoredSourceBytes = 64 << 20
	maxStoredJobs        = 200
	maxStoredPatches     = 200
	maxStoredPatchBytes  = 16 << 20
)

func (s *Server) handleSources(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		s.mu.RLock()
		out := make([]models.DistillationSource, 0, len(s.sources))
		for _, src := range s.sources {
			out = append(out, src.meta)
		}
		s.mu.RUnlock()
		if limit > 0 && len(out) > limit {
			out = out[:limit]
		}
		writeJSON(w, http.StatusOK, models.DistillationSourceListResponse{Sources: out})
	case http.MethodPost:
		var req models.CreateSourceRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		if strings.TrimSpace(req.Text) == "" {
			writeJSONError(w, http.StatusBadRequest, "empty_source", "text is required")
			return
		}
		digest := sha256.New()
		_, _ = io.WriteString(digest, req.Text)
		var sum [sha256.Size]byte
		digest.Sum(sum[:0])
		sha := hex.EncodeToString(sum[:])

		s.mu.Lock()
		for _, existing := range s.sources {
			if existing.sha == sha {
				dup := existing.meta
				dup.Duplicate = true
				s.mu.Unlock()
				writeJSON(w, http.StatusOK, dup)
				return
			}
		}
		id := models.NewID()
		meta := models.DistillationSource{
			ID:        id,
			Title:     req.Title,
			CharCount: utf8.RuneCountInString(req.Text),
			State:     "ready",
			CreatedAt: time.Now().UTC().Format(time.RFC3339),
		}
		s.addSourceLocked(storedSource{meta: meta, text: req.Text, sha: sha})
		s.mu.Unlock()
		writeJSON(w, http.StatusCreated, meta)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET or POST required")
	}
}

func (s *Server) addSourceLocked(src storedSource) {
	s.sources[src.meta.ID] = src
	s.sourceOrder = append(s.sourceOrder, src.meta.ID)
	s.sourceBytes += len(src.text)
	budget := s.sourceByteBudget
	if budget <= 0 {
		budget = maxStoredSourceBytes
	}
	for len(s.sources) > maxStoredSources ||
		(s.sourceBytes > budget && len(s.sources) > 1) {
		if len(s.sourceOrder) == 0 {
			break
		}
		oldest := s.sourceOrder[0]
		s.sourceOrder = slices.Delete(s.sourceOrder, 0, 1)
		if existing, ok := s.sources[oldest]; ok {
			s.sourceBytes -= len(existing.text)
			delete(s.sources, oldest)
		}
	}
}

func (s *Server) handleSourceByID(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/v1/distillation/sources/")
	s.mu.RLock()
	src, ok := s.sources[id]
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "source not found")
		return
	}
	writeJSON(w, http.StatusOK, src.meta)
}

func (s *Server) handleJobs(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		s.mu.RLock()
		out := make([]models.DistillationJob, 0, len(s.jobOrder))
		for _, id := range slices.Backward(s.jobOrder) {
			if job, ok := s.jobs[id]; ok {
				out = append(out, job)
			}
		}
		s.mu.RUnlock()
		if limit > 0 && len(out) > limit {
			out = out[:limit]
		}
		writeJSON(w, http.StatusOK, models.DistillationJobListResponse{Jobs: out})
	case http.MethodPost:
		var req models.CreateJobRequest
		if !decodeJSONBody(w, r, &req) {
			return
		}
		key := strings.TrimSpace(req.IdempotencyKey)
		s.mu.Lock()
		if s.stopping {
			s.mu.Unlock()
			writeJSONError(w, http.StatusServiceUnavailable, "stopping", "PC Core 正在停止")
			return
		}
		if key != "" {
			if prevID, found := s.idempotency[key]; found {
				if prevJob, jobOK := s.jobs[prevID]; jobOK {
					s.mu.Unlock()
					writeJSON(w, http.StatusOK, prevJob)
					return
				}
			}
		}
		src, ok := s.sources[req.SourceID]
		if !ok {
			s.mu.Unlock()
			writeJSONError(w, http.StatusNotFound, "source_not_found", "unknown sourceId")
			return
		}
		jobID := models.NewID()
		now := time.Now().UTC().Format(time.RFC3339)
		job := models.DistillationJob{
			ID:        jobID,
			SourceID:  req.SourceID,
			State:     "queued",
			Stage:     0,
			CreatedAt: now,
		}
		ctx, cancel := context.WithCancel(context.Background())
		s.jobs[jobID] = job
		s.jobOrder = append(s.jobOrder, jobID)
		s.cancels[jobID] = cancel
		if key != "" {
			s.idempotency[key] = jobID
		}
		s.pruneJobsLocked()
		s.jobWG.Add(1)
		s.mu.Unlock()

		s.emitEvent("distillation.job.queued", jobID, req.SourceID, "queued", "已加入蒸馏队列")
		go func() {
			defer cancel()
			s.runDistillationJob(ctx, jobID, src, req.Baseline)
		}()
		writeJSON(w, http.StatusCreated, job)
	default:
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET or POST required")
	}
}

func (s *Server) pruneJobsLocked() {
	if len(s.jobOrder) <= maxStoredJobs {
		return
	}
	excess := len(s.jobOrder) - maxStoredJobs
	kept := make([]string, 0, len(s.jobOrder))
	for _, id := range s.jobOrder {
		if excess > 0 {
			if _, active := s.cancels[id]; !active {
				delete(s.jobs, id)
				s.removePatchLocked(id)
				delete(s.conflicts, id)
				for k, v := range s.idempotency {
					if v == id {
						delete(s.idempotency, k)
					}
				}
				excess--
				continue
			}
		}
		kept = append(kept, id)
	}
	s.jobOrder = kept
}

func (s *Server) runDistillationJob(ctx context.Context, jobID string, src storedSource, baseline *models.DistillationBaseline) {
	defer s.jobWG.Done()
	defer func() {
		s.mu.Lock()
		if cancel, ok := s.cancels[jobID]; ok {
			cancel()
			delete(s.cancels, jobID)
		}
		s.mu.Unlock()
	}()
	started := time.Now().UnixMilli()
	startedISO := time.Now().UTC().Format(time.RFC3339)
	s.updateJob(jobID, func(j *models.DistillationJob) {
		j.State = "running"
		j.Stage = 1
		j.StartedAt = startedISO
		j.Rounds = 1
	})
	s.emitEvent("distillation.job.started", jobID, src.meta.ID, "extracting", "开始重型蒸馏")

	var patch models.VerifiedPatch
	var err error
	if s.distillFn != nil {
		patch, err = s.distillFn(ctx, src.text, baseline, func(done, total int, stage string) {
			prog := 0.0
			if total > 0 {
				prog = float64(done) / float64(total)
			}
			stageNum := 1
			if stage == "merging" {
				stageNum = 2
			}
			s.updateJob(jobID, func(j *models.DistillationJob) {
				j.ChunksDone = done
				j.ChunksTotal = total
				j.Stage = stageNum
				j.Progress = prog
			})
			s.emitEvent("distillation.job.stage_changed", jobID, src.meta.ID, stage, fmt.Sprintf("%d/%d", done, total))
		})
	} else {
		patch = models.VerifiedPatch{
			SchemaVersion:  models.DistillationPatchSchemaVersion,
			SourceID:       src.meta.ID,
			BaselineSHA256: src.sha,
			Cursor: models.DistillationCursor{
				ProcessedUTF16: len(utf16.Encode([]rune(src.text))),
				PrefixHash:     src.sha,
			},
		}
	}

	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		finishedISO := time.Now().UTC().Format(time.RFC3339)
		s.updateJob(jobID, func(j *models.DistillationJob) {
			j.State = "cancelled"
			j.Stage = -1
			j.FinishedAt = finishedISO
		})
		s.emitEvent("distillation.job.cancelled", jobID, src.meta.ID, "cancelled", "任务已取消")
		return
	}
	if err != nil {
		finishedISO := time.Now().UTC().Format(time.RFC3339)
		s.updateJob(jobID, func(j *models.DistillationJob) {
			j.State = "failed"
			j.Stage = -1
			j.ErrorCode = err.Error()
			j.FinishedAt = finishedISO
		})
		s.emitEvent("distillation.job.failed", jobID, src.meta.ID, "failed", err.Error())
		if s.diagnostics != nil {
			s.diagnostics.Record(models.DiagnosticEvent{
				TaskRef:   jobID,
				Operation: "distillation",
				Stage:     "extract",
				Result:    "error",
				Failure:   err.Error(),
				ElapsedMs: time.Now().UnixMilli() - started,
			})
		}
		return
	}

	if patch.SchemaVersion == "" {
		patch.SchemaVersion = models.DistillationPatchSchemaVersion
	}
	patch.SourceID = src.meta.ID
	if patch.BaselineSHA256 == "" {
		patch.BaselineSHA256 = src.sha
	}

	highConflicts := 0
	s.mu.Lock()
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
	s.mu.Unlock()

	s.updateJob(jobID, func(j *models.DistillationJob) {
		j.State = "completed"
		j.Stage = 3
		j.Progress = 1.0
		j.Coverage = 1.0
		j.HighConflicts = highConflicts
		j.FinishedAt = time.Now().UTC().Format(time.RFC3339)
	})
	s.emitEvent("distillation.job.completed", jobID, src.meta.ID, "completed", "重型蒸馏完成")
}

func (s *Server) storePatchLocked(jobID string, patch models.VerifiedPatch) {
	s.removePatchLocked(jobID)
	size := patchStorageSize(patch)
	budget := s.patchByteBudget
	if budget <= 0 {
		budget = maxStoredPatchBytes
	}
	if size > budget {
		return
	}
	s.patches[jobID] = patch
	s.patchBytes += size
	s.patchOrder = append(s.patchOrder, jobID)
	for len(s.patches) > maxStoredPatches || s.patchBytes > budget {
		evict := ""
		for _, id := range s.patchOrder {
			if _, ok := s.patches[id]; ok && id != jobID {
				evict = id
				break
			}
		}
		if evict == "" {
			break
		}
		s.removePatchLocked(evict)
	}
}

func (s *Server) removePatchLocked(jobID string) {
	patch, ok := s.patches[jobID]
	if !ok {
		return
	}
	s.patchBytes = max(0, s.patchBytes-patchStorageSize(patch))
	delete(s.patches, jobID)
	s.patchOrder = slices.DeleteFunc(s.patchOrder, func(id string) bool {
		return id == jobID
	})
}

func stringSliceBytes(values []string) int {
	size := 0
	for _, value := range values {
		size += len(value)
	}
	return size
}

func patchStorageSize(patch models.VerifiedPatch) int {
	size := 192 + len(patch.SchemaVersion) + len(patch.SourceID) + len(patch.BaselineSHA256) +
		len(patch.Cursor.PrefixHash) + len(patch.Cursor.PromptHash)
	for _, card := range patch.Characters {
		size += 160 + len(card.ID) + len(card.Name) + len(card.Identity) + len(card.Personality) +
			len(card.Voice) + len(card.Goals) + len(card.Boundaries) + len(card.PersonalMemory) +
			len(card.RelationshipAttitudes) + stringSliceBytes(card.Aliases) + stringSliceBytes(card.EvidenceIDs)
	}
	if patch.Imitation != nil {
		size += 64 + len(patch.Imitation.TemplateAppend)
		for _, section := range patch.Imitation.Sections {
			size += 64 + len(section.Key) + len(section.Title) + len(section.Content) + stringSliceBytes(section.EvidenceIDs)
		}
	}
	for _, event := range patch.PlotEvents {
		size += 160 + len(event.ID) + len(event.Title) + len(event.Scene) + len(event.Cause) +
			len(event.Development) + len(event.Consequence) + stringSliceBytes(event.Characters) + stringSliceBytes(event.EvidenceIDs)
	}
	for _, conflict := range patch.Conflicts {
		size += 128 + len(conflict.ConflictID) + len(conflict.Kind) + len(conflict.Priority) +
			len(conflict.Subject) + len(conflict.Detail) + len(conflict.Resolution) +
			stringSliceBytes(conflict.AtomIDs) + stringSliceBytes(conflict.EvidenceIDs)
	}
	for _, question := range patch.OpenQuestions {
		size += 96 + len(question.QuestionID) + len(question.Question) + stringSliceBytes(question.ChunkIDs) +
			stringSliceBytes(question.EvidenceIDs)
	}
	for _, evidence := range patch.Evidences {
		size += 96 + len(evidence.EvidenceID) + len(evidence.ChunkID) + len(evidence.QuoteSHA256) + len(evidence.Quote)
	}
	return size
}

func (s *Server) updateJob(jobID string, fn func(*models.DistillationJob)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.jobs[jobID]; ok {
		fn(&j)
		s.jobs[jobID] = j
	}
}

func (s *Server) handleJobByID(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/v1/distillation/jobs/")
	if strings.HasSuffix(rest, "/cancel") && r.Method == http.MethodPost {
		id := strings.TrimSuffix(rest, "/cancel")
		s.mu.RLock()
		cancel, ok := s.cancels[id]
		s.mu.RUnlock()
		if !ok {
			writeJSONError(w, http.StatusNotFound, "not_found", "active job not found")
			return
		}
		cancel()
		writeJSON(w, http.StatusOK, map[string]any{"cancelled": true, "id": id})
		return
	}
	if strings.HasSuffix(rest, "/metrics") && r.Method == http.MethodGet {
		id := strings.TrimSuffix(rest, "/metrics")
		s.mu.RLock()
		job, ok := s.jobs[id]
		s.mu.RUnlock()
		if !ok {
			writeJSONError(w, http.StatusNotFound, "not_found", "job not found")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"metrics": []map[string]any{
				{"metric": "chunks_done", "value": strconv.Itoa(job.ChunksDone)},
				{"metric": "chunks_total", "value": strconv.Itoa(job.ChunksTotal)},
				{"metric": "rounds", "value": strconv.Itoa(job.Rounds)},
				{"metric": "high_open_conflicts", "value": strconv.Itoa(job.HighConflicts)},
				{"metric": "evidence_coverage", "value": fmt.Sprintf("%.4f", job.Coverage)},
			},
		})
		return
	}
	if strings.HasSuffix(rest, "/patch") && r.Method == http.MethodGet {
		id := strings.TrimSuffix(rest, "/patch")
		s.mu.RLock()
		patch, ok := s.patches[id]
		s.mu.RUnlock()
		if !ok {
			writeJSONError(w, http.StatusNotFound, "not_found", "patch not ready")
			return
		}
		writeJSON(w, http.StatusOK, patch)
		return
	}
	if r.Method != http.MethodGet {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "GET required")
		return
	}
	s.mu.RLock()
	job, ok := s.jobs[rest]
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "job not found")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleResolveConflict(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST required")
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, "/v1/distillation/conflicts/")
	if !strings.HasSuffix(rest, "/resolve") {
		writeJSONError(w, http.StatusNotFound, "not_found", "conflict resolve path required")
		return
	}
	id := strings.TrimSuffix(rest, "/resolve")
	if id == "" || strings.Contains(id, "/") {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid conflict id")
		return
	}
	var req models.ResolveConflictRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	jobID := strings.TrimSpace(r.URL.Query().Get("jobId"))
	var resolved models.ConflictCase
	ok := false
	s.mu.Lock()
	if jobID != "" {
		if jc := s.conflicts[jobID]; jc != nil {
			if c, found := jc[id]; found {
				c.Resolution = req.Resolution
				jc[id] = c
				resolved = c
				ok = true
			}
		}
	} else {
		for _, jid := range slices.Backward(s.jobOrder) {
			if jc := s.conflicts[jid]; jc != nil {
				if c, found := jc[id]; found {
					c.Resolution = req.Resolution
					jc[id] = c
					resolved = c
					ok = true
					break
				}
			}
		}
	}
	s.mu.Unlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "conflict not found")
		return
	}
	writeJSON(w, http.StatusOK, resolved)
}
