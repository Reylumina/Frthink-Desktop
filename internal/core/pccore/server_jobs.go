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
	"unicode/utf8"

	"frthink/internal/core/distill"
	"frthink/internal/core/models"
)

const (
	maxStoredSources     = 200
	maxStoredSourceBytes = 64 << 20
	maxStoredJobs        = 200
	maxStoredPatches     = 200
	maxStoredPatchBytes  = 16 << 20
)

type distillationJobSpec struct {
	req    models.CreateJobRequest
	src    storedSource
	paused bool
}

func cloneJobBinding(b *models.DistillationJobBinding) *models.DistillationJobBinding {
	if b == nil {
		return nil
	}
	cp := *b
	return &cp
}

func validJobBinding(b *models.DistillationJobBinding) bool {
	if b == nil {
		return true
	}
	return strings.TrimSpace(b.ProjectKey) != "" &&
		strings.TrimSpace(b.VersionKey) != "" &&
		strings.TrimSpace(b.SelectionHash) != "" &&
		strings.TrimSpace(b.BaselineHash) != ""
}

func jobRequestsConflict(a, b models.CreateJobRequest) bool {
	if a.SourceID != b.SourceID ||
		a.ClientRequestID != b.ClientRequestID ||
		a.Mode != b.Mode ||
		a.ModelID != b.ModelID ||
		a.WorkspaceProtocol != b.WorkspaceProtocol {
		return true
	}
	if (a.Binding == nil) != (b.Binding == nil) {
		return true
	}
	if a.Binding != nil && *a.Binding != *b.Binding {
		return true
	}
	return false
}

func (s *Server) handleListSources(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	s.mu.RLock()
	out := make([]models.DistillationSource, 0, len(s.sources.items))
	for _, src := range s.sources.items {
		out = append(out, src.meta)
	}
	s.mu.RUnlock()
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	writeJSON(w, http.StatusOK, models.DistillationSourceListResponse{Sources: out})
}

func (s *Server) handleCreateSource(w http.ResponseWriter, r *http.Request) {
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
	for _, existing := range s.sources.items {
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
}

func (s *Server) addSourceLocked(src storedSource) {
	budget := s.sourceByteBudget
	if budget <= 0 {
		budget = maxStoredSourceBytes
	}
	s.sources.put(src.meta.ID, src, budget)
}

func (s *Server) handleSourceByID(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.RLock()
	src, ok := s.sources.items[id]
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "source not found")
		return
	}
	writeJSON(w, http.StatusOK, src.meta)
}

func (s *Server) handleDeleteSource(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	_, ok := s.sources.items[id]
	if ok {
		s.sources.remove(id)
	}
	s.mu.Unlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "source not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleListJobs(w http.ResponseWriter, r *http.Request) {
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
}

func (s *Server) handleCreateJob(w http.ResponseWriter, r *http.Request) {
	var req models.CreateJobRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if !validJobBinding(req.Binding) {
		writeJSONError(w, http.StatusBadRequest, "invalid_binding", "C5 任务创建参数无效")
		return
	}
	req.ClientRequestID = strings.TrimSpace(req.ClientRequestID)
	req.WorkspaceProtocol = strings.TrimSpace(req.WorkspaceProtocol)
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
				if prevSpec, specOK := s.jobSpecs[prevID]; specOK && jobRequestsConflict(prevSpec.req, req) {
					s.mu.Unlock()
					writeJSONError(w, http.StatusConflict, "idempotency_conflict", "任务参数与已有记录不一致（409）")
					return
				}
				s.mu.Unlock()
				writeJSON(w, http.StatusOK, prevJob)
				return
			}
		}
	}
	src, ok := s.sources.items[req.SourceID]
	if !ok {
		s.mu.Unlock()
		writeJSONError(w, http.StatusNotFound, "source_not_found", "unknown sourceId")
		return
	}
	jobID := models.NewID()
	now := time.Now().UTC().Format(time.RFC3339)
	job := models.DistillationJob{
		ID:                jobID,
		SourceID:          req.SourceID,
		State:             "queued",
		Stage:             0,
		ClientRequestID:   req.ClientRequestID,
		Binding:           cloneJobBinding(req.Binding),
		WorkspaceProtocol: req.WorkspaceProtocol,
		CreatedAt:         now,
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.jobs[jobID] = job
	s.jobSpecs[jobID] = distillationJobSpec{req: req, src: src}
	s.jobOrder = append(s.jobOrder, jobID)
	s.cancels[jobID] = cancel
	if key != "" {
		s.idempotency[key] = jobID
	}
	s.pruneJobsLocked()
	s.emitEventLocked("distillation.job.queued", jobID, req.SourceID, "queued", "已加入蒸馏队列")
	s.jobWG.Go(func() {
		defer cancel()
		s.runDistillationJob(ctx, jobID, src, req.Baseline)
	})
	s.mu.Unlock()

	writeJSON(w, http.StatusCreated, job)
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
				delete(s.jobSpecs, id)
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
				ProcessedUTF16: models.UTF16Length(src.text),
				PrefixHash:     src.sha,
			},
		}
	}

	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		s.mu.Lock()
		isPaused := false
		if spec, ok := s.jobSpecs[jobID]; ok && spec.paused {
			isPaused = true
		}
		if j, ok := s.jobs[jobID]; ok {
			if isPaused {
				j.State = "paused"
			} else {
				j.State = "cancelled"
				j.Stage = -1
				j.FinishedAt = time.Now().UTC().Format(time.RFC3339)
			}
			s.jobs[jobID] = j
		}
		s.mu.Unlock()
		if isPaused {
			s.emitEvent("distillation.job.paused", jobID, src.meta.ID, "paused", "任务已暂停")
		} else {
			s.emitEvent("distillation.job.cancelled", jobID, src.meta.ID, "cancelled", "任务已取消")
		}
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
	s.patches.put(jobID, patch, budget)
}

func (s *Server) removePatchLocked(jobID string) {
	s.patches.remove(jobID)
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

func (s *Server) handleJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.RLock()
	job, ok := s.jobs[id]
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "job not found")
		return
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handlePauseJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var ignore map[string]any
	if r.ContentLength != 0 && !decodeJSONBody(w, r, &ignore) {
		return
	}
	s.mu.Lock()
	job, ok := s.jobs[id]
	if !ok {
		s.mu.Unlock()
		writeJSONError(w, http.StatusNotFound, "not_found", "job not found")
		return
	}
	cancel := s.cancels[id]
	if job.State == "queued" || job.State == "running" {
		if spec, exists := s.jobSpecs[id]; exists {
			spec.paused = true
			s.jobSpecs[id] = spec
		}
		job.State = "pause_requested"
		s.jobs[id] = job
		s.emitEventLocked("distillation.job.pause_requested", id, job.SourceID, "pause_requested", "已请求暂停")
	}
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleResumeJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var ignore map[string]any
	if r.ContentLength != 0 && !decodeJSONBody(w, r, &ignore) {
		return
	}
	s.mu.Lock()
	job, ok := s.jobs[id]
	if !ok {
		s.mu.Unlock()
		writeJSONError(w, http.StatusNotFound, "not_found", "job not found")
		return
	}
	if job.WorkspaceProtocol != "" && job.WorkspaceProtocol != distill.WorkspaceProtocolV1 {
		s.mu.Unlock()
		writeJSONError(w, http.StatusConflict, "legacy_workspace", "旧任务仅可查询")
		return
	}
	spec, hasSpec := s.jobSpecs[id]
	_, active := s.cancels[id]
	if !active && hasSpec && (job.State == "paused" || job.State == "pause_requested" || job.State == "queued") {
		spec.paused = false
		s.jobSpecs[id] = spec
		job.State = "queued"
		s.jobs[id] = job
		ctx, cancel := context.WithCancel(context.Background())
		s.cancels[id] = cancel
		s.emitEventLocked("distillation.job.resumed", id, job.SourceID, "queued", "已恢复蒸馏任务")
		s.jobWG.Go(func() {
			defer cancel()
			s.runDistillationJob(ctx, id, spec.src, spec.req.Baseline)
		})
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleDeleteJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	_, ok := s.jobs[id]
	if !ok {
		s.mu.Unlock()
		writeJSONError(w, http.StatusNotFound, "not_found", "job not found")
		return
	}
	cancel := s.cancels[id]
	delete(s.cancels, id)
	delete(s.jobs, id)
	delete(s.jobSpecs, id)
	s.removePatchLocked(id)
	delete(s.conflicts, id)
	for k, v := range s.idempotency {
		if v == id {
			delete(s.idempotency, k)
		}
	}
	s.jobOrder = slices.DeleteFunc(s.jobOrder, func(jid string) bool { return jid == id })
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleCancelJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.RLock()
	cancel, ok := s.cancels[id]
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "active job not found")
		return
	}
	cancel()
	writeJSON(w, http.StatusOK, map[string]any{"cancelled": true, "id": id})
}

func (s *Server) handleJobMetrics(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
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
}

func (s *Server) handleJobPatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.RLock()
	patch, ok := s.patches.items[id]
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "patch not ready")
		return
	}
	wroteHeader, err := writePatch(w, patchTaskID(id), patch)
	if err != nil && !wroteHeader {
		writeJSONError(w, http.StatusInternalServerError, "encode_failed", err.Error())
	}
}

func (s *Server) handleResolveConflict(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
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
