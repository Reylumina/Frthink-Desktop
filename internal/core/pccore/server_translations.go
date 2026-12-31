package pccore

import (
	"cmp"
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

const defaultTranslationPageLimit = 16

// TranslationSegment is one translated chunk returned by /v1/translations/tasks/{id}.
type TranslationSegment struct {
	Index int    `json:"index"`
	Text  string `json:"text"`
}

// TranslationTaskRequest matches POST /v1/translations/tasks in v0.8.405.
type TranslationTaskRequest struct {
	ClientID         string            `json:"client_id"`
	ProjectID        string            `json:"project_id"`
	Target           string            `json:"target"`
	SourceHash       string            `json:"source_hash"`
	Model            string            `json:"model"`
	Chunks           []string          `json:"chunks"`
	StartIndex       int               `json:"start_index"`
	TranslationTerms map[string]string `json:"translation_terms,omitempty"`
	ContextWindow    *int              `json:"context_window,omitempty"`
	OutputLimit      *int              `json:"output_limit,omitempty"`
}

// TranslationTask matches the v0.8.405 hosted translation task response.
type TranslationTask struct {
	ID         string               `json:"id,omitempty"`
	ClientID   string               `json:"client_id"`
	ProjectID  string               `json:"project_id"`
	Target     string               `json:"target"`
	SourceHash string               `json:"source_hash"`
	Model      string               `json:"model"`
	Status     string               `json:"status"`
	Completed  int                  `json:"completed"`
	Total      int                  `json:"total"`
	Error      string               `json:"error"`
	Segments   []TranslationSegment `json:"segments"`
}

// TranslationTaskListResponse wraps GET /v1/translations/tasks.
type TranslationTaskListResponse struct {
	Tasks []TranslationTask `json:"tasks"`
}

// TranslationChunkFunc translates a single chunk using the task's target
// language, model, and glossary terms.
type TranslationChunkFunc func(ctx context.Context, req TranslationTaskRequest, index int, chunk string) (string, error)

type managedTranslationState struct {
	task   TranslationTask
	req    TranslationTaskRequest
	paused bool
	next   int
	cancel context.CancelFunc
}

func isLowerHex64(s string) bool {
	if len(s) != 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isHex := c >= 'a' && c <= 'f'
		if !isDigit && !isHex {
			return false
		}
	}
	return true
}

func validateTranslationRequest(req TranslationTaskRequest) error {
	if !isLowerHex64(req.ClientID) {
		return errors.New("client_id must be 64 lowercase hex characters")
	}
	if req.StartIndex < 0 {
		return errors.New("start_index must be >= 0")
	}
	if len(req.Chunks) > math.MaxInt-req.StartIndex {
		return errors.New("start_index + len(chunks) overflows int")
	}
	return nil
}

// SetTranslationFunc configures the chunk translator invoked for managed translation tasks.
func (s *Server) SetTranslationFunc(fn TranslationChunkFunc) {
	s.mu.Lock()
	s.translateFn = fn
	s.mu.Unlock()
}

func (s *Server) handleCreateTranslationTask(w http.ResponseWriter, r *http.Request) {
	var req TranslationTaskRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	if err := validateTranslationRequest(req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}

	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		writeJSONError(w, http.StatusServiceUnavailable, "stopping", "PC Core 正在停止")
		return
	}
	if existing, ok := s.translationTasks[req.ClientID]; ok {
		snap := snapshotTranslationTask(existing.task, 0, defaultTranslationPageLimit)
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, snap)
		return
	}

	total := req.StartIndex + len(req.Chunks)
	status := "queued"
	if len(req.Chunks) == 0 {
		status = "completed"
	}
	task := TranslationTask{
		ID:         req.ClientID,
		ClientID:   req.ClientID,
		ProjectID:  req.ProjectID,
		Target:     req.Target,
		SourceHash: req.SourceHash,
		Model:      req.Model,
		Status:     status,
		Completed:  req.StartIndex,
		Total:      total,
		Segments:   []TranslationSegment{},
	}
	st := &managedTranslationState{
		task: task,
		req:  req,
	}
	s.translationTasks[req.ClientID] = st
	s.translationOrder = append(s.translationOrder, req.ClientID)
	s.pruneTranslationTasksLocked()

	if len(req.Chunks) > 0 && s.translateFn != nil {
		s.startTranslationWorkerLocked(st)
	}
	snap := snapshotTranslationTask(st.task, 0, defaultTranslationPageLimit)
	s.mu.Unlock()

	writeJSON(w, http.StatusCreated, snap)
}

func (s *Server) pruneTranslationTasksLocked() {
	if len(s.translationOrder) <= maxStoredJobs {
		return
	}
	excess := len(s.translationOrder) - maxStoredJobs
	kept := make([]string, 0, len(s.translationOrder))
	for _, id := range s.translationOrder {
		if excess > 0 {
			if st, ok := s.translationTasks[id]; ok && st.cancel == nil {
				delete(s.translationTasks, id)
				excess--
				continue
			}
		}
		kept = append(kept, id)
	}
	s.translationOrder = kept
}

func (s *Server) startTranslationWorkerLocked(st *managedTranslationState) {
	if st.cancel != nil || st.next >= len(st.req.Chunks) || s.translateFn == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	st.cancel = cancel
	st.paused = false
	st.task.Status = "running"
	fn := s.translateFn
	id := st.task.ClientID
	s.jobWG.Go(func() {
		defer cancel()
		s.runTranslationWorker(ctx, id, fn)
	})
}

func (s *Server) runTranslationWorker(ctx context.Context, id string, fn TranslationChunkFunc) {
	defer func() {
		s.mu.Lock()
		if st, ok := s.translationTasks[id]; ok {
			st.cancel = nil
		}
		s.mu.Unlock()
	}()

	for {
		s.mu.RLock()
		st, ok := s.translationTasks[id]
		if !ok || st.paused || st.next >= len(st.req.Chunks) {
			s.mu.RUnlock()
			return
		}
		req := st.req
		offset := st.next
		chunk := req.Chunks[offset]
		idx := req.StartIndex + offset
		s.mu.RUnlock()

		translated, err := fn(ctx, req, idx, chunk)
		if errors.Is(err, context.Canceled) || ctx.Err() != nil {
			return
		}
		if err != nil {
			s.mu.Lock()
			if cur, exists := s.translationTasks[id]; exists {
				cur.task.Status = "failed"
				cur.task.Error = err.Error()
			}
			s.mu.Unlock()
			return
		}

		s.mu.Lock()
		cur, exists := s.translationTasks[id]
		if !exists {
			s.mu.Unlock()
			return
		}
		cur.task.Segments = append(cur.task.Segments, TranslationSegment{
			Index: idx,
			Text:  translated,
		})
		cur.next++
		cur.task.Completed = cur.req.StartIndex + cur.next
		if cur.next >= len(cur.req.Chunks) {
			cur.task.Status = "completed"
			s.mu.Unlock()
			return
		}
		if cur.paused {
			cur.task.Status = "paused"
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
	}
}

func snapshotTranslationTask(task TranslationTask, after, limit int) TranslationTask {
	out := task
	if after < 0 {
		after = 0
	}
	if limit <= 0 {
		limit = defaultTranslationPageLimit
	}
	filtered := make([]TranslationSegment, 0, min(limit, len(task.Segments)))
	for _, seg := range task.Segments {
		if seg.Index < after {
			continue
		}
		filtered = append(filtered, seg)
		if len(filtered) >= limit {
			break
		}
	}
	out.Segments = filtered
	return out
}

func (s *Server) handleListTranslationTasks(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	out := make([]TranslationTask, 0, len(s.translationOrder))
	for _, id := range slices.Backward(s.translationOrder) {
		if st, ok := s.translationTasks[id]; ok {
			out = append(out, snapshotTranslationTask(st.task, 0, defaultTranslationPageLimit))
		}
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, TranslationTaskListResponse{Tasks: out})
}

func (s *Server) handleGetTranslationTask(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !isLowerHex64(id) {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid translation task id")
		return
	}
	afterStr := cmp.Or(r.URL.Query().Get("after"), "0")
	after, err := strconv.Atoi(afterStr)
	if err != nil || after < 0 {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "after must be a non-negative integer")
		return
	}
	limit := defaultTranslationPageLimit
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed <= 0 {
			writeJSONError(w, http.StatusBadRequest, "bad_request", "limit must be a positive integer")
			return
		}
		limit = parsed
	}

	s.mu.RLock()
	st, ok := s.translationTasks[id]
	if !ok {
		s.mu.RUnlock()
		writeJSONError(w, http.StatusNotFound, "not_found", "translation task not found")
		return
	}
	snap := snapshotTranslationTask(st.task, after, limit)
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handlePauseTranslationTask(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !isLowerHex64(id) {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid translation task id")
		return
	}
	var ignore map[string]any
	if r.ContentLength != 0 && !decodeJSONBody(w, r, &ignore) {
		return
	}

	s.mu.Lock()
	st, ok := s.translationTasks[id]
	if !ok {
		s.mu.Unlock()
		writeJSONError(w, http.StatusNotFound, "not_found", "translation task not found")
		return
	}
	cancel := st.cancel
	if st.task.Status != "completed" && st.task.Status != "failed" {
		st.paused = true
		st.task.Status = "paused"
	}
	snap := snapshotTranslationTask(st.task, 0, defaultTranslationPageLimit)
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, snap)
}

func (s *Server) handleResumeTranslationTask(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !isLowerHex64(id) {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid translation task id")
		return
	}
	var ignore map[string]any
	if r.ContentLength != 0 && !decodeJSONBody(w, r, &ignore) {
		return
	}

	s.mu.Lock()
	st, ok := s.translationTasks[id]
	if !ok {
		s.mu.Unlock()
		writeJSONError(w, http.StatusNotFound, "not_found", "translation task not found")
		return
	}
	if st.task.Status == "paused" || st.task.Status == "queued" {
		st.paused = false
		switch {
		case st.next >= len(st.req.Chunks):
			st.task.Status = "completed"
		case s.translateFn != nil:
			s.startTranslationWorkerLocked(st)
		default:
			st.task.Status = "queued"
		}
	}
	snap := snapshotTranslationTask(st.task, 0, defaultTranslationPageLimit)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, snap)
}
