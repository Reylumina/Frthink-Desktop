package pccore

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"frthink/internal/core/models"
	"frthink/internal/core/store"
)

func newTestServerWithToken(t *testing.T) (*Server, string, *httptest.Server) {
	t.Helper()
	st, err := store.New(t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(st, nil, "0.8.405", nil)
	tok, err := GenerateDeviceToken()
	if err != nil {
		t.Fatal(err)
	}
	srv.token = tok
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		ts.Close()
		srv.Stop()
	})
	return srv, tok, ts
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func TestEnhancedWritingEndpointsAuthIdempotencyAndCancel(t *testing.T) {
	srv, tok, ts := newTestServerWithToken(t)
	started := make(chan struct{})
	release := make(chan struct{})
	var gotReq EnhancedJobRequest
	srv.SetEnhancedRunner(func(ctx context.Context, req EnhancedJobRequest, onStep func([]EnhancedStep)) (EnhancedJob, error) {
		gotReq = req
		onStep([]EnhancedStep{{ID: "draft", Label: "生成初稿", Status: "running"}})
		if req.ClientRequestID == "req-cancel" {
			close(started)
			<-ctx.Done()
			return EnhancedJob{StatusNote: "已取消"}, ctx.Err()
		}
		<-release
		return EnhancedJob{
			FinalText:       "定稿正文",
			AdoptedRevision: true,
			StatusNote:      "已完成",
			Steps: []EnhancedStep{
				{ID: "draft", Label: "生成初稿", Status: "done"},
				{ID: "vote", Label: "定稿", Status: "skipped"},
			},
		}, nil
	})

	// Unauthorized request rejected.
	noAuth := NewClient(ts.URL, "", ts.Client())
	if _, err := noAuth.CreateEnhancedJob(t.Context(), EnhancedJobRequest{ClientRequestID: "req-1"}); err == nil || !strings.Contains(err.Error(), "请检查连接凭据和权限") {
		t.Fatalf("expected 401 classification, got %v", err)
	}

	client := NewClient(ts.URL, tok, ts.Client())
	longCtx := strings.Repeat("甲", 36000)
	req := EnhancedJobRequest{
		ClientRequestID: "req-idem-1",
		ProjectID:       "p1",
		UserPrompt:      "继续写",
		RecentContext:   longCtx,
		Mode:            "creative",
		StyleSkill: &EnhancedStyleSkill{
			Examples: []string{"1", "2", "3", "4", "5", "6"},
		},
		MentionedNPCs:       []string{"林渊"},
		MentionText:         "林渊推门",
		ContextWindowTokens: 32768,
	}

	job1, err := client.CreateEnhancedJob(t.Context(), req)
	if err != nil {
		t.Fatalf("create enhanced job: %v", err)
	}
	job2, err := client.CreateEnhancedJob(t.Context(), req)
	if err != nil {
		t.Fatalf("idempotent create enhanced job: %v", err)
	}
	if job1.ID != job2.ID {
		t.Fatalf("idempotency mismatch: %q vs %q", job1.ID, job2.ID)
	}
	close(release)

	var done EnhancedJob
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		done, err = client.GetEnhancedJob(t.Context(), job1.ID)
		if err != nil {
			t.Fatalf("get enhanced job: %v", err)
		}
		if done.State == "completed" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if done.State != "completed" || done.FinalText != "定稿正文" || !done.AdoptedRevision {
		t.Fatalf("unexpected completed enhanced job: %+v", done)
	}
	if len(done.Steps) != 2 || done.Steps[0].Status != "DONE" || done.Steps[1].Status != "SKIPPED" {
		t.Fatalf("unexpected normalized steps: %+v", done.Steps)
	}
	if len([]rune(gotReq.RecentContext)) != 35000 {
		t.Fatalf("recentContext rune len = %d, want 35000", len([]rune(gotReq.RecentContext)))
	}
	if gotReq.StyleSkill == nil || len(gotReq.StyleSkill.Examples) != 5 {
		t.Fatalf("style examples not capped to 5: %+v", gotReq.StyleSkill)
	}

	// Cancel flow.
	cancelJob, err := client.CreateEnhancedJob(t.Context(), EnhancedJobRequest{ClientRequestID: "req-cancel"})
	if err != nil {
		t.Fatalf("create cancel job: %v", err)
	}
	<-started
	if err := client.CancelEnhancedJob(t.Context(), cancelJob.ID); err != nil {
		t.Fatalf("cancel job: %v", err)
	}
	gotCancel, err := client.GetEnhancedJob(t.Context(), cancelJob.ID)
	if err != nil || gotCancel.State != "cancelled" {
		t.Fatalf("expected cancelled state, got job=%+v err=%v", gotCancel, err)
	}
}

func TestEnhancedHTTPErrorClassificationAndRetry(t *testing.T) {
	cases := []struct {
		code int
		want string
	}{
		{401, "Core 任务请求失败 HTTP 401，请检查连接凭据和权限"},
		{403, "Core 任务请求失败 HTTP 403，请检查连接凭据和权限"},
		{404, "Core 任务请求失败 HTTP 404，任务不存在或已过期，请重新发起"},
		{410, "Core 任务请求失败 HTTP 410，任务不存在或已过期，请重新发起"},
		{400, "Core 任务请求失败 HTTP 400，请检查请求配置"},
		{422, "Core 任务请求失败 HTTP 422，请检查请求配置"},
		{408, "Core 托管请求失败 HTTP 408"},
		{425, "Core 托管请求失败 HTTP 425"},
		{429, "Core 托管请求失败 HTTP 429"},
		{502, "Core 托管请求失败 HTTP 502"},
	}
	for _, tc := range cases {
		if got := ClassifyEnhancedHTTPError(tc.code); got != tc.want {
			t.Errorf("status %d: got %q, want %q", tc.code, got, tc.want)
		}
	}

	// Missing state defaults to "running", and first EOF retries once after 350ms.
	synctest.Test(t, func(t *testing.T) {
		var calls atomic.Int32
		var firstTime, secondTime time.Time
		rt := roundTripFunc(func(r *http.Request) (*http.Response, error) {
			n := calls.Add(1)
			if n == 1 {
				firstTime = time.Now()
				return nil, errors.New("unexpected EOF")
			}
			secondTime = time.Now()
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"id":"j-1"}`)),
			}, nil
		})
		client := NewClient("http://core.local", "tok", &http.Client{Transport: rt})
		job, err := client.GetEnhancedJob(t.Context(), "j-1")
		if err != nil {
			t.Fatalf("expected retry success, got %v", err)
		}
		if job.State != "running" {
			t.Fatalf("expected missing state to default to running, got %q", job.State)
		}
		if calls.Load() != 2 {
			t.Fatalf("calls = %d, want 2", calls.Load())
		}
		if elapsed := secondTime.Sub(firstTime); elapsed != 350*time.Millisecond {
			t.Fatalf("retry delay = %v, want 350ms", elapsed)
		}
	})
}

type captureEnhanceCaller struct {
	mu       sync.Mutex
	messages []models.LLMMessage
}

func (c *captureEnhanceCaller) Call(_ context.Context, _ models.ModelRole, messages []models.LLMMessage, _ string) (string, error) {
	c.mu.Lock()
	c.messages = append(c.messages, messages...)
	c.mu.Unlock()
	return "输出正文", nil
}

func TestNewEnhancedRunnerFromCallerForwardsFieldsAndLabels(t *testing.T) {
	caller := &captureEnhanceCaller{}
	runner := NewEnhancedRunnerFromCaller(caller)
	req := EnhancedJobRequest{
		Mode:              "creative",
		UserPrompt:        "继续写",
		CharactersSummary: "林渊：北境守夜人",
		ManuscriptBody:    "风雪漫过北境城墙。",
		UniverseSkills:    [][]string{{"世界技能：冷峻白描"}},
		ForbiddenWords:    []string{"仿佛"},
		AIFlavorRules:     []string{"禁用总结句"},
		MentionedNPCs:     []string{"林渊"},
		MentionText:       "林渊拔刀",
		AIReviewEnabled:   false,
	}
	job, err := runner(t.Context(), req, nil)
	if err != nil {
		t.Fatalf("runner failed: %v", err)
	}
	if job.FinalText == "" {
		t.Fatal("expected non-empty final text")
	}
	var allText strings.Builder
	for _, m := range caller.messages {
		allText.WriteString(m.Content)
		allText.WriteByte('\n')
	}
	joined := allText.String()
	for _, want := range []string{"林渊：北境守夜人", "风雪漫过北境城墙。", "世界技能：冷峻白描"} {
		if !strings.Contains(joined, want) {
			t.Errorf("expected forwarded field %q in enhance caller messages", want)
		}
	}

	// Verify initial step labels on POST /v1/writing/enhanced/jobs match spec/08.
	srv, tok, ts := newTestServerWithToken(t)
	srv.SetEnhancedRunner(func(context.Context, EnhancedJobRequest, func([]EnhancedStep)) (EnhancedJob, error) {
		return EnhancedJob{FinalText: "ok"}, nil
	})
	client := NewClient(ts.URL, tok, ts.Client())
	created, err := client.CreateEnhancedJob(t.Context(), EnhancedJobRequest{ClientRequestID: "labels-check"})
	if err != nil {
		t.Fatal(err)
	}
	wantLabels := []string{
		"事前·检索资料与原文",
		"事前·构思场景提纲",
		"事中·满血文风生成初稿",
		"事后·事实校对与文风修订",
		"事后·双向盲评定稿",
	}
	if len(created.Steps) != len(wantLabels) {
		t.Fatalf("steps len=%d, want %d", len(created.Steps), len(wantLabels))
	}
	for i, want := range wantLabels {
		if created.Steps[i].Label != want {
			t.Errorf("step %d label = %q, want %q", i, created.Steps[i].Label, want)
		}
	}
}
