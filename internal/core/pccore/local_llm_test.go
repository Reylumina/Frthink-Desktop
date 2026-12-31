package pccore

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"frthink/internal/core/models"
)

func TestManagedTranslationTaskLifecycleAndPagination(t *testing.T) {
	srv, tok, ts := newTestServerWithToken(t)
	var gateMu sync.Mutex
	allowNext := make(chan struct{}, 30)
	for range 2 {
		allowNext <- struct{}{}
	}
	var seenTerm string
	srv.SetTranslationFunc(func(ctx context.Context, req TranslationTaskRequest, index int, chunk string) (string, error) {
		gateMu.Lock()
		if seenTerm == "" {
			seenTerm = req.TranslationTerms["林渊"]
		}
		gateMu.Unlock()
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-allowNext:
		}
		return fmt.Sprintf("T[%d]:%s", index, chunk), nil
	})

	client := NewClient(ts.URL, tok, ts.Client())
	clientID := strings.Repeat("a", 64)
	chunks := make([]string, 20)
	for i := range chunks {
		chunks[i] = fmt.Sprintf("c%d", i)
	}
	req := TranslationTaskRequest{
		ClientID:         clientID,
		ProjectID:        strings.Repeat("b", 64),
		Target:           "en",
		SourceHash:       strings.Repeat("c", 64),
		Model:            "core-local/qwen",
		Chunks:           chunks,
		StartIndex:       5,
		TranslationTerms: map[string]string{"林渊": "Lin Yuan"},
	}

	task, err := client.CreateTranslationTask(t.Context(), req)
	if err != nil {
		t.Fatalf("create translation task: %v", err)
	}
	if task.Total != 25 || task.ClientID != clientID {
		t.Fatalf("unexpected task header: %+v", task)
	}

	// Wait for first 2 chunks, then pause (Completed starts at StartIndex=5).
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		got, err := client.GetTranslationTask(t.Context(), clientID, 0)
		if err != nil {
			t.Fatalf("get translation task: %v", err)
		}
		if got.Completed >= 7 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	paused, err := client.PauseTranslationTask(t.Context(), clientID)
	if err != nil || paused.Status != "paused" {
		t.Fatalf("expected paused task, got %+v err=%v", paused, err)
	}

	// Release remaining chunks and resume.
	for range 18 {
		allowNext <- struct{}{}
	}
	resumed, err := client.ResumeTranslationTask(t.Context(), clientID)
	if err != nil {
		t.Fatalf("resume translation task: %v", err)
	}
	if resumed.Status != "running" && resumed.Status != "completed" {
		t.Fatalf("unexpected resumed status: %q", resumed.Status)
	}

	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		got, err := client.GetTranslationTask(t.Context(), clientID, 0)
		if err != nil {
			t.Fatalf("poll translation task: %v", err)
		}
		if got.Status == "completed" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Default page limit is 16; after filters by global segment Index >= after.
	page1, err := client.GetTranslationTask(t.Context(), clientID, 0)
	if err != nil || len(page1.Segments) != 16 || page1.Completed != 25 || page1.Total != 25 {
		t.Fatalf("page1 len=%d completed=%d total=%d err=%v, want 16/25/25", len(page1.Segments), page1.Completed, page1.Total, err)
	}
	page2, err := client.GetTranslationTask(t.Context(), clientID, 21)
	if err != nil || len(page2.Segments) != 4 || page2.Segments[0].Index != 21 {
		t.Fatalf("page2 unexpected: %+v err=%v", page2.Segments, err)
	}
	pageMid, err := client.GetTranslationTask(t.Context(), clientID, 16)
	if err != nil || len(pageMid.Segments) != 9 || pageMid.Segments[0].Index != 16 {
		t.Fatalf("pageMid unexpected: %+v err=%v", pageMid.Segments, err)
	}
	list, err := client.ListTranslationTasks(t.Context())
	if err != nil || len(list) != 1 {
		t.Fatalf("list tasks len = %d err=%v, want 1", len(list), err)
	}
	if seenTerm != "Lin Yuan" {
		t.Fatalf("glossary term not passed to chunk hook: %q", seenTerm)
	}

	// Pause timeout confirmation error uses v0.8.405 wording.
	synctest.Test(t, func(t *testing.T) {
		hanging := NewClient("http://core.local", "tok", &http.Client{
			Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				<-r.Context().Done()
				return nil, r.Context().Err()
			}),
		})
		_, err := hanging.PauseTranslationTask(t.Context(), clientID)
		if !errors.Is(err, ErrPauseUnconfirmed) || !strings.Contains(err.Error(), "未确认远端暂停，请在文档管理中查看") {
			t.Fatalf("expected ErrPauseUnconfirmed, got %v", err)
		}
	})
}

func TestTranslationClientRejectsMismatchedEcho(t *testing.T) {
	clientID := strings.Repeat("d", 64)
	rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusCreated,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"client_id":"wrong","total":99}`)),
		}, nil
	})
	client := NewClient("http://core.local", "tok", &http.Client{Transport: rt})
	_, err := client.CreateTranslationTask(t.Context(), TranslationTaskRequest{
		ClientID:   clientID,
		StartIndex: 0,
		Chunks:     []string{"hello"},
	})
	if err == nil || !strings.Contains(err.Error(), "Core 翻译任务信息不匹配") {
		t.Fatalf("expected echo mismatch error, got %v", err)
	}
}

type stubLocalBackend struct {
	models []LocalModelEntry
}

func (b stubLocalBackend) ListModels(context.Context) ([]LocalModelEntry, error) {
	return b.models, nil
}

func (b stubLocalBackend) ChatCompletion(_ context.Context, attemptID string, _ json.RawMessage) (json.RawMessage, error) {
	return json.RawMessage(fmt.Sprintf(`{"id":%q,"choices":[{"message":{"content":"你好世界"}}]}`, attemptID)), nil
}

func TestLocalLLMProxyAndPrefixNormalization(t *testing.T) {
	srv, tok, ts := newTestServerWithToken(t)
	srv.SetLocalLLMBackend(stubLocalBackend{
		models: []LocalModelEntry{
			{ID: "qwen4-35b", ContextWindow: 32768},
			{ID: "core-local/qwen4-35b", ContextWindow: 32768},
			{ID: "core-local/gemma4", ContextWindow: 65536},
		},
	})

	client := NewClient(ts.URL, tok, ts.Client())
	modelsList, err := client.ListLocalModels(t.Context())
	if err != nil {
		t.Fatalf("list local models: %v", err)
	}
	if len(modelsList) != 2 || modelsList[0].ID != "core-local/qwen4-35b" || modelsList[1].ID != "core-local/gemma4" {
		t.Fatalf("unexpected normalized models: %+v", modelsList)
	}

	// Chat completion records status queryable at /v1/local-llm/completions/{id}.
	attemptID := "chat-test-123"
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, ts.URL+"/v1/local-llm/v1/chat/completions", bytes.NewReader([]byte(`{"model":"qwen4-35b","messages":[{"role":"user","content":"hi"}]}`)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", attemptID)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chat completion status = %d", resp.StatusCode)
	}

	text, err := client.PollLocalCompletion(t.Context(), attemptID, DefaultPollPolicy(), nil)
	if err != nil || text != "你好世界" {
		t.Fatalf("poll completed got %q err=%v", text, err)
	}
}

func TestExtractCompletionTextFormats(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{"message content", `{"choices":[{"message":{"content":"msg"}}]}`, "msg"},
		{"delta content", `{"choices":[{"delta":{"content":"dlt"}}]}`, "dlt"},
		{"output_text", `{"output_text":"out"}`, "out"},
		{"response.output_text", `{"response":{"output_text":"rout"}}`, "rout"},
		{"output array skips reasoning", `{"output":[{"type":"reasoning","text":"secret"},{"type":"message","content":[{"type":"output_text","text":"visible"}]}]}`, "visible"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ExtractCompletionText(json.RawMessage(tc.raw)); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestPollLocalCompletionBackoffAnd404ResendSynctest(t *testing.T) {
	t.Run("exponential backoff 600ms 1200ms 2400ms", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			statuses := []string{"queued", "pending", "starting", "running", "completed"}
			var times []time.Time
			idx := 0
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				times = append(times, time.Now())
				st := statuses[idx]
				idx++
				body := fmt.Sprintf(`{"status":%q}`, st)
				if st == "completed" {
					body = `{"status":"completed","response":{"output_text":"final"}}`
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(body)),
				}, nil
			})
			client := NewClient("http://core.local", "tok", &http.Client{Transport: rt})
			got, err := client.PollLocalCompletion(t.Context(), "chat-backoff-1", DefaultPollPolicy(), nil)
			if err != nil || got != "final" {
				t.Fatalf("got %q err=%v", got, err)
			}
			wantGaps := []time.Duration{
				600 * time.Millisecond,
				1200 * time.Millisecond,
				2400 * time.Millisecond,
				2400 * time.Millisecond,
			}
			if len(times) != len(wantGaps)+1 {
				t.Fatalf("poll count = %d, want %d", len(times), len(wantGaps)+1)
			}
			for i, want := range wantGaps {
				if gap := times[i+1].Sub(times[i]); gap != want {
					t.Errorf("gap %d = %v, want %v", i, gap, want)
				}
			}
		})
	})

	t.Run("three 404s trigger one resend then succeed", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var polls atomic.Int32
			var resends atomic.Int32
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if polls.Add(1) <= 3 {
					return &http.Response{
						StatusCode: http.StatusNotFound,
						Header:     make(http.Header),
						Body:       io.NopCloser(strings.NewReader(`{"error":"not_found"}`)),
					}, nil
				}
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"status":"completed","response":{"choices":[{"message":{"content":"recovered"}}]}}`)),
				}, nil
			})
			client := NewClient("http://core.local", "tok", &http.Client{Transport: rt})
			got, err := client.PollLocalCompletion(t.Context(), "chat-resend-1", DefaultPollPolicy(), func(context.Context) error {
				resends.Add(1)
				return nil
			})
			if err != nil || got != "recovered" {
				t.Fatalf("got %q err=%v", got, err)
			}
			if resends.Load() != 1 || polls.Load() != 4 {
				t.Fatalf("resends=%d polls=%d, want 1 and 4", resends.Load(), polls.Load())
			}
		})
	})

	t.Run("failed status reports error", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusOK,
					Header:     make(http.Header),
					Body:       io.NopCloser(strings.NewReader(`{"status":"cancelled","error":"boom"}`)),
				}, nil
			})
			client := NewClient("http://core.local", "tok", &http.Client{Transport: rt})
			if _, err := client.PollLocalCompletion(t.Context(), "chat-fail-1", DefaultPollPolicy(), nil); err == nil || err.Error() != "boom" {
				t.Fatalf("expected boom error, got %v", err)
			}
		})
	})
}

func TestDistillationWireRoundTrip(t *testing.T) {
	caps := models.DistillationCapabilities{
		Schema:               models.DistillationPatchSchemaVersion,
		ContextTokens:        262144,
		ChunkChars:           5000,
		OverlapChars:         200,
		FTS:                  "trigram",
		Preemptible:          true,
		Model:                "Gemma 4 26B A4B",
		Backend:              "strata",
		TaskIsolationVersion: 2,
		WorkspaceProtocol:    "ws-v2",
	}
	rawCaps, err := json.Marshal(caps)
	if err != nil {
		t.Fatal(err)
	}
	var gotCaps models.DistillationCapabilities
	if err := json.Unmarshal(rawCaps, &gotCaps); err != nil || gotCaps != caps {
		t.Fatalf("capabilities round-trip mismatch: %+v err=%v", gotCaps, err)
	}

	binding := &models.DistillationJobBinding{
		ProjectKey:    "pk",
		VersionKey:    "vk",
		SelectionHash: "sh",
		BaselineHash:  "bh",
	}
	req := models.CreateJobRequest{
		SourceID:          "s1",
		ClientRequestID:   "cr-1",
		Binding:           binding,
		WorkspaceProtocol: "ws-v2",
		Baseline: &models.DistillationBaseline{
			SourceID:           "s1",
			MaxCharacters:      120,
			GlobalPersona:      "冷峻",
			DistillInstruction: "保留细节",
		},
	}
	rawReq, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var gotReq models.CreateJobRequest
	if err := json.Unmarshal(rawReq, &gotReq); err != nil {
		t.Fatal(err)
	}
	if gotReq.ClientRequestID != "cr-1" || gotReq.Binding == nil || gotReq.Binding.BaselineHash != "bh" || gotReq.Baseline.MaxCharacters != 120 {
		t.Fatalf("CreateJobRequest round-trip mismatch: %+v", gotReq)
	}

	job := models.DistillationJob{
		ID:                "j1",
		SourceID:          "s1",
		State:             "failed",
		ErrorHint:         "请从断点续跑",
		ClientRequestID:   "cr-1",
		Binding:           binding,
		WorkspaceProtocol: "ws-v2",
		WorkspaceAttempt:  3,
	}
	rawJob, err := json.Marshal(job)
	if err != nil {
		t.Fatal(err)
	}
	var gotJob models.DistillationJob
	if err := json.Unmarshal(rawJob, &gotJob); err != nil || gotJob.ErrorHint != "请从断点续跑" || gotJob.WorkspaceAttempt != 3 {
		t.Fatalf("DistillationJob round-trip mismatch: %+v err=%v", gotJob, err)
	}

	patch := models.VerifiedPatch{
		SchemaVersion: models.DistillationPatchSchemaVersion,
		PlotOverview:  "主线总览",
		Relationships: []string{"林渊-苏晴"},
		Stats: models.PatchStats{
			TotalChunkCount:        10,
			ValidChunkCount:        9,
			EmptyChunkCount:        1,
			TruncatedResponseCount: 2,
			InvalidSchemaCount:     1,
			EffectiveChunkCoverage: 0.9,
		},
	}
	rawPatch, err := json.Marshal(patch)
	if err != nil {
		t.Fatal(err)
	}
	var gotPatch models.VerifiedPatch
	if err := json.Unmarshal(rawPatch, &gotPatch); err != nil {
		t.Fatal(err)
	}
	if gotPatch.PlotOverview != "主线总览" || len(gotPatch.Relationships) != 1 || gotPatch.Stats.EffectiveChunkCoverage != 0.9 {
		t.Fatalf("VerifiedPatch round-trip mismatch: %+v", gotPatch)
	}
}

type disconnectLocalBackend struct {
	started chan struct{}
	release chan struct{}
}

func (b disconnectLocalBackend) ListModels(context.Context) ([]LocalModelEntry, error) {
	return nil, nil
}

func (b disconnectLocalBackend) ChatCompletion(ctx context.Context, attemptID string, _ json.RawMessage) (json.RawMessage, error) {
	close(b.started)
	<-b.release
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return json.RawMessage(fmt.Sprintf(`{"id":%q,"choices":[{"message":{"content":"后台完成"}}]}`, attemptID)), nil
}

func TestLocalLLMDisconnectRecovery(t *testing.T) {
	srv, tok, ts := newTestServerWithToken(t)
	backend := disconnectLocalBackend{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	srv.SetLocalLLMBackend(backend)

	reqCtx, cancel := context.WithCancel(t.Context())
	attemptID := "chat-disconnect-1"
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, ts.URL+"/v1/local-llm/v1/chat/completions", bytes.NewReader([]byte(`{"model":"qwen","messages":[{"role":"user","content":"hi"}]}`)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", attemptID)

	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := ts.Client().Do(req)
		if err == nil {
			_ = resp.Body.Close()
		}
	}()

	<-backend.started
	cancel()
	<-reqDone
	close(backend.release)

	client := NewClient(ts.URL, tok, ts.Client())
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		text, err := client.PollLocalCompletion(t.Context(), attemptID, DefaultPollPolicy(), nil)
		if err == nil && text == "后台完成" {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("expected disconnected completion to finish and be recoverable")
}
