package pccore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"uuid"
)

const localLLMCompletionTimeout = 10 * time.Minute

// CoreLocalModelPrefix is prepended by clients to models served by PC Core.
const CoreLocalModelPrefix = "core-local/"

// LocalModelEntry describes one model returned by GET /v1/local-llm/v1/models.
type LocalModelEntry struct {
	ID                       string   `json:"id"`
	Object                   string   `json:"object,omitempty"`
	ContextWindow            int      `json:"context_window,omitempty"`
	ContextLength            int      `json:"context_length,omitempty"`
	MaxOutputTokens          int      `json:"max_output_tokens,omitempty"`
	MaxCompletionTokens      int      `json:"max_completion_tokens,omitempty"`
	SupportsStreaming        *bool    `json:"supports_streaming,omitempty"`
	SupportsStructuredOutput *bool    `json:"supports_structured_output,omitempty"`
	SupportedParameters      []string `json:"supported_parameters,omitempty"`
}

// LocalModelListResponse wraps GET /v1/local-llm/v1/models.
type LocalModelListResponse struct {
	Object string            `json:"object,omitempty"`
	Data   []LocalModelEntry `json:"data"`
}

// LocalCompletionStatus matches GET /v1/local-llm/completions/{id}.
type LocalCompletionStatus struct {
	Status   string          `json:"status"`
	Response json.RawMessage `json:"response"`
	Error    string          `json:"error"`
}

// LocalLLMBackend plugs a local inference provider into the PC Core local-LLM endpoints.
type LocalLLMBackend interface {
	ListModels(ctx context.Context) ([]LocalModelEntry, error)
	ChatCompletion(ctx context.Context, attemptID string, payload json.RawMessage) (json.RawMessage, error)
}

// StreamingLocalLLMBackend is optionally implemented by LocalLLMBackend
// providers that support OpenAI-compatible SSE streaming completions.
type StreamingLocalLLMBackend interface {
	StreamChatCompletion(ctx context.Context, attemptID string, payload json.RawMessage, onDelta func(delta string)) (json.RawMessage, error)
}

type localCompletionRecord struct {
	status LocalCompletionStatus
	cancel context.CancelFunc
	done   chan struct{}
}

func validAttemptID(id string) bool {
	if len(id) == 0 || len(id) > 160 {
		return false
	}
	for i := range len(id) {
		c := id[i]
		ok := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') ||
			(c >= '0' && c <= '9') || c == '_' || c == '-'
		if !ok {
			return false
		}
	}
	return true
}

// SetLocalLLMBackend configures the backend backing /v1/local-llm/* endpoints.
func (s *Server) SetLocalLLMBackend(backend LocalLLMBackend) {
	s.mu.Lock()
	s.localLLM = backend
	s.mu.Unlock()
}

// StoreLocalCompletion seeds or updates an async completion status record by ID.
// Useful for backends that push async state updates or tests inspecting recovery.
func (s *Server) StoreLocalCompletion(id string, status LocalCompletionStatus) {
	s.mu.Lock()
	if rec, ok := s.localCompletions[id]; ok {
		rec.status = status
	} else {
		s.localCompletions[id] = &localCompletionRecord{status: status}
		s.localCompOrder = append(s.localCompOrder, id)
		s.pruneLocalCompletionsLocked()
	}
	s.mu.Unlock()
}

func (s *Server) pruneLocalCompletionsLocked() {
	if len(s.localCompOrder) <= maxStoredJobs {
		return
	}
	excess := len(s.localCompOrder) - maxStoredJobs
	kept := make([]string, 0, len(s.localCompOrder))
	for _, id := range s.localCompOrder {
		if excess > 0 {
			if rec, ok := s.localCompletions[id]; ok && rec.cancel == nil {
				delete(s.localCompletions, id)
				excess--
				continue
			}
		}
		kept = append(kept, id)
	}
	s.localCompOrder = kept
}

func (s *Server) handleLocalListModels(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	backend := s.localLLM
	s.mu.RUnlock()
	if backend == nil {
		writeJSON(w, http.StatusOK, LocalModelListResponse{
			Object: "list",
			Data:   []LocalModelEntry{},
		})
		return
	}
	modelsList, err := backend.ListModels(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "local_llm_error", err.Error())
		return
	}
	if modelsList == nil {
		modelsList = []LocalModelEntry{}
	}
	writeJSON(w, http.StatusOK, LocalModelListResponse{
		Object: "list",
		Data:   modelsList,
	})
}

func (s *Server) handleLocalChatCompletions(w http.ResponseWriter, r *http.Request) {
	var raw json.RawMessage
	if !decodeJSONBody(w, r, &raw) {
		return
	}
	stream := localRequestStream(raw)
	attemptID := localAttemptID(r)
	backend := s.localLLMBackend()
	if backend == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "local_llm_unavailable", "本地 Core 模型后端未配置")
		return
	}
	if streamBackend, canStream := backend.(StreamingLocalLLMBackend); stream && canStream {
		s.handleLocalChatCompletionsStream(w, r, attemptID, raw, streamBackend)
		return
	}

	s.mu.Lock()
	if cached, done, found := s.lookupLocalCompletionLocked(attemptID); found {
		s.mu.Unlock()
		if cached != nil {
			writeCachedLocalCompletion(w, cached)
			return
		}
		waitLocalCompletion(localCompletionWait{
			writer: w, request: r, server: s, attemptID: attemptID, done: done,
		})
		return
	}
	done := s.startLocalCompletionLocked(attemptID, backend, raw)
	s.mu.Unlock()
	waitLocalCompletion(localCompletionWait{
		writer: w, request: r, server: s, attemptID: attemptID, done: done,
	})
}

func localRequestStream(raw json.RawMessage) bool {
	var meta struct {
		Stream bool `json:"stream"`
	}
	_ = json.Unmarshal(raw, &meta)
	return meta.Stream
}

func localAttemptID(r *http.Request) string {
	if attemptID := strings.TrimSpace(r.Header.Get("Idempotency-Key")); attemptID != "" {
		return attemptID
	}
	return "chat-" + uuid.NewV7().String()
}

func (s *Server) localLLMBackend() LocalLLMBackend {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.localLLM
}

func (s *Server) lookupLocalCompletionLocked(attemptID string) ([]byte, chan struct{}, bool) {
	rec, ok := s.localCompletions[attemptID]
	if !ok {
		return nil, nil, false
	}
	if rec.status.Status == "completed" && len(rec.status.Response) > 0 {
		return rec.status.Response, nil, true
	}
	if rec.done != nil {
		return nil, rec.done, true
	}
	return nil, nil, false
}

func writeCachedLocalCompletion(w http.ResponseWriter, cached []byte) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(cached)
}

type localCompletionWait struct {
	writer    http.ResponseWriter
	request   *http.Request
	server    *Server
	attemptID string
	done      chan struct{}
}

func waitLocalCompletion(wait localCompletionWait) {
	select {
	case <-wait.done:
		wait.server.writeLocalCompletionResult(wait.writer, wait.attemptID)
	case <-wait.request.Context().Done():
		// Client disconnected; the background goroutine continues so the result
		// can be polled/recovered via GET /v1/local-llm/completions/{id}.
	}
}

func (s *Server) startLocalCompletionLocked(
	attemptID string,
	backend LocalLLMBackend,
	raw json.RawMessage,
) chan struct{} {
	ctx, cancel := context.WithTimeout(context.Background(), localLLMCompletionTimeout)
	done := make(chan struct{})
	s.localCompletions[attemptID] = &localCompletionRecord{
		status: LocalCompletionStatus{Status: "running"},
		cancel: cancel,
		done:   done,
	}
	s.localCompOrder = append(s.localCompOrder, attemptID)
	s.pruneLocalCompletionsLocked()
	task := localCompletionTask{
		server:    s,
		ctx:       ctx,
		cancel:    cancel,
		attemptID: attemptID,
		backend:   backend,
		raw:       raw,
		done:      done,
	}
	s.jobWG.Go(task.run)
	return done
}

type localCompletionTask struct {
	server    *Server
	ctx       context.Context
	cancel    context.CancelFunc
	attemptID string
	backend   LocalLLMBackend
	raw       json.RawMessage
	done      chan struct{}
}

func (t localCompletionTask) run() {
	defer t.finish()
	respBody, err := t.backend.ChatCompletion(t.ctx, t.attemptID, t.raw)
	if err != nil {
		t.server.StoreLocalCompletion(t.attemptID, LocalCompletionStatus{
			Status: "failed",
			Error:  err.Error(),
		})
		return
	}
	t.server.StoreLocalCompletion(t.attemptID, LocalCompletionStatus{
		Status:   "completed",
		Response: respBody,
	})
}

func (t localCompletionTask) finish() {
	t.cancel()
	t.server.mu.Lock()
	if rec, ok := t.server.localCompletions[t.attemptID]; ok {
		rec.cancel = nil
		rec.done = nil
	}
	t.server.mu.Unlock()
	close(t.done)
}

func (s *Server) handleLocalChatCompletionsStream(
	w http.ResponseWriter,
	r *http.Request,
	attemptID string,
	raw json.RawMessage,
	backend StreamingLocalLLMBackend,
) {
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.WriteHeader(http.StatusOK)
	if flusher != nil {
		flusher.Flush()
	}

	sse := &localChatSSE{w: w, flusher: flusher}
	ctx, cancel := context.WithTimeout(context.Background(), localLLMCompletionTimeout)
	done := make(chan struct{})
	run := &localStreamRun{
		server:    s,
		attemptID: attemptID,
		cancel:    cancel,
		done:      done,
		ctx:       ctx,
		raw:       raw,
		backend:   backend,
		sse:       sse,
	}
	s.mu.Lock()
	s.localCompletions[attemptID] = &localCompletionRecord{
		status: LocalCompletionStatus{Status: "running"},
		cancel: cancel,
		done:   done,
	}
	s.localCompOrder = append(s.localCompOrder, attemptID)
	s.pruneLocalCompletionsLocked()
	s.jobWG.Go(run.execute)
	s.mu.Unlock()

	select {
	case <-done:
		s.writeLocalStreamResult(sse, attemptID)
	case <-r.Context().Done():
		sse.markClientGone()
	}
}

type localChatSSE struct {
	w       http.ResponseWriter
	flusher http.Flusher
	mu      sync.Mutex
	closed  bool
}

func (s *localChatSSE) write(payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	_, _ = fmt.Fprintf(s.w, "data: %s\n\n", data)
	if s.flusher != nil {
		s.flusher.Flush()
	}
}

func (s *localChatSSE) writeDone() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	_, _ = fmt.Fprint(s.w, "data: [DONE]\n\n")
	if s.flusher != nil {
		s.flusher.Flush()
	}
}

func (s *localChatSSE) markClientGone() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

type localStreamRun struct {
	server    *Server
	attemptID string
	cancel    context.CancelFunc
	done      chan struct{}
	ctx       context.Context
	raw       json.RawMessage
	backend   StreamingLocalLLMBackend
	sse       *localChatSSE
}

func (r *localStreamRun) execute() {
	defer r.finish()
	respBody, err := r.backend.StreamChatCompletion(r.ctx, r.attemptID, r.raw, func(delta string) {
		if delta == "" {
			return
		}
		r.sse.write(localChatDeltaChunk(r.attemptID, delta))
	})
	if err != nil {
		r.server.StoreLocalCompletion(r.attemptID, LocalCompletionStatus{
			Status: "failed",
			Error:  err.Error(),
		})
		return
	}
	r.server.StoreLocalCompletion(r.attemptID, LocalCompletionStatus{
		Status:   "completed",
		Response: respBody,
	})
}

func (r *localStreamRun) finish() {
	r.cancel()
	r.server.mu.Lock()
	if rec, ok := r.server.localCompletions[r.attemptID]; ok {
		rec.cancel = nil
		rec.done = nil
	}
	r.server.mu.Unlock()
	close(r.done)
}

func (s *Server) writeLocalStreamResult(sse *localChatSSE, attemptID string) {
	s.mu.RLock()
	rec, ok := s.localCompletions[attemptID]
	var status LocalCompletionStatus
	if ok {
		status = rec.status
	}
	s.mu.RUnlock()
	if status.Status == "completed" {
		sse.write(localChatStopChunk(attemptID))
	} else {
		sse.write(localChatErrorChunk(status.Error))
	}
	sse.writeDone()
}

func localChatDeltaChunk(attemptID, delta string) map[string]any {
	return map[string]any{
		"id":     attemptID,
		"object": "chat.completion.chunk",
		"choices": []map[string]any{
			{
				"index": 0,
				"delta": map[string]any{"content": delta},
			},
		},
	}
}

func localChatStopChunk(attemptID string) map[string]any {
	return map[string]any{
		"id":     attemptID,
		"object": "chat.completion.chunk",
		"choices": []map[string]any{
			{
				"index":         0,
				"delta":         map[string]any{},
				"finish_reason": "stop",
			},
		},
	}
}

func localChatErrorChunk(message string) map[string]any {
	return map[string]any{
		"error": map[string]any{
			"message": message,
		},
	}
}

func (s *Server) writeLocalCompletionResult(w http.ResponseWriter, attemptID string) {
	s.mu.RLock()
	rec, ok := s.localCompletions[attemptID]
	var status LocalCompletionStatus
	if ok {
		status = rec.status
	}
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "completion not found")
		return
	}
	if status.Status == "completed" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(status.Response)
		return
	}
	writeJSONError(w, http.StatusBadGateway, "local_llm_error", status.Error)
}

func (s *Server) handleGetLocalCompletion(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !validAttemptID(id) {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "invalid completion id")
		return
	}
	s.mu.RLock()
	rec, ok := s.localCompletions[id]
	var status LocalCompletionStatus
	if ok {
		status = rec.status
	}
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "completion not found")
		return
	}
	writeJSON(w, http.StatusOK, status)
}
