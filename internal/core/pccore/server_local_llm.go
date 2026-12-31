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
	var reqMeta struct {
		Stream bool `json:"stream"`
	}
	_ = json.Unmarshal(raw, &reqMeta)
	attemptID := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if attemptID == "" {
		attemptID = "chat-" + uuid.NewV7().String()
	}

	s.mu.RLock()
	backend := s.localLLM
	s.mu.RUnlock()
	if backend == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "local_llm_unavailable", "本地 Core 模型后端未配置")
		return
	}

	streamBackend, canStream := backend.(StreamingLocalLLMBackend)
	if reqMeta.Stream && canStream {
		s.handleLocalChatCompletionsStream(w, r, attemptID, raw, streamBackend)
		return
	}

	s.mu.Lock()
	if rec, ok := s.localCompletions[attemptID]; ok && rec.status.Status == "completed" && len(rec.status.Response) > 0 {
		cached := rec.status.Response
		s.mu.Unlock()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(cached)
		return
	}
	if rec, ok := s.localCompletions[attemptID]; ok && rec.done != nil {
		done := rec.done
		s.mu.Unlock()
		select {
		case <-done:
			s.writeLocalCompletionResult(w, attemptID)
		case <-r.Context().Done():
		}
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), localLLMCompletionTimeout)
	done := make(chan struct{})
	s.localCompletions[attemptID] = &localCompletionRecord{
		status: LocalCompletionStatus{Status: "running"},
		cancel: cancel,
		done:   done,
	}
	s.localCompOrder = append(s.localCompOrder, attemptID)
	s.pruneLocalCompletionsLocked()
	s.jobWG.Go(func() {
		defer func() {
			cancel()
			s.mu.Lock()
			if rec, ok := s.localCompletions[attemptID]; ok {
				rec.cancel = nil
				rec.done = nil
			}
			s.mu.Unlock()
			close(done)
		}()
		respBody, err := backend.ChatCompletion(ctx, attemptID, raw)
		if err != nil {
			s.StoreLocalCompletion(attemptID, LocalCompletionStatus{
				Status: "failed",
				Error:  err.Error(),
			})
			return
		}
		s.StoreLocalCompletion(attemptID, LocalCompletionStatus{
			Status:   "completed",
			Response: respBody,
		})
	})
	s.mu.Unlock()

	select {
	case <-done:
		s.writeLocalCompletionResult(w, attemptID)
	case <-r.Context().Done():
		// Client disconnected; background goroutine continues so the result
		// can be polled/recovered via GET /v1/local-llm/completions/{id}.
	}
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

	var sseMu sync.Mutex
	clientGone := false
	writeSSE := func(payload any) {
		data, err := json.Marshal(payload)
		if err != nil {
			return
		}
		sseMu.Lock()
		defer sseMu.Unlock()
		if clientGone {
			return
		}
		_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
		if flusher != nil {
			flusher.Flush()
		}
	}
	writeDone := func() {
		sseMu.Lock()
		defer sseMu.Unlock()
		if clientGone {
			return
		}
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
		if flusher != nil {
			flusher.Flush()
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), localLLMCompletionTimeout)
	done := make(chan struct{})
	s.mu.Lock()
	s.localCompletions[attemptID] = &localCompletionRecord{
		status: LocalCompletionStatus{Status: "running"},
		cancel: cancel,
		done:   done,
	}
	s.localCompOrder = append(s.localCompOrder, attemptID)
	s.pruneLocalCompletionsLocked()
	s.jobWG.Go(func() {
		defer func() {
			cancel()
			s.mu.Lock()
			if rec, ok := s.localCompletions[attemptID]; ok {
				rec.cancel = nil
				rec.done = nil
			}
			s.mu.Unlock()
			close(done)
		}()
		respBody, err := backend.StreamChatCompletion(ctx, attemptID, raw, func(delta string) {
			if delta == "" {
				return
			}
			writeSSE(map[string]any{
				"id":     attemptID,
				"object": "chat.completion.chunk",
				"choices": []map[string]any{
					{
						"index": 0,
						"delta": map[string]any{"content": delta},
					},
				},
			})
		})
		if err != nil {
			s.StoreLocalCompletion(attemptID, LocalCompletionStatus{
				Status: "failed",
				Error:  err.Error(),
			})
			return
		}
		s.StoreLocalCompletion(attemptID, LocalCompletionStatus{
			Status:   "completed",
			Response: respBody,
		})
	})
	s.mu.Unlock()

	select {
	case <-done:
		s.mu.RLock()
		rec, ok := s.localCompletions[attemptID]
		var status LocalCompletionStatus
		if ok {
			status = rec.status
		}
		s.mu.RUnlock()
		if status.Status == "completed" {
			writeSSE(map[string]any{
				"id":     attemptID,
				"object": "chat.completion.chunk",
				"choices": []map[string]any{
					{
						"index":         0,
						"delta":         map[string]any{},
						"finish_reason": "stop",
					},
				},
			})
		} else {
			writeSSE(map[string]any{
				"error": map[string]any{
					"message": status.Error,
				},
			})
		}
		writeDone()
	case <-r.Context().Done():
		sseMu.Lock()
		clientGone = true
		sseMu.Unlock()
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
