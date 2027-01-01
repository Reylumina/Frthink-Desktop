package pccore

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"frthink/internal/core/models"
)

const (
	enhancedRetryDelay     = 350 * time.Millisecond
	translationPauseTimout = 15 * time.Second
)

// ErrPauseUnconfirmed is returned when pause confirmation fails or times out.
var ErrPauseUnconfirmed = errors.New("未确认远端暂停，请在文档管理中查看")

// Client calls the v0.8.405 PC Core protocol extensions (enhanced writing,
// managed translations, and local-LLM discovery/completion recovery).
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewClient constructs a PC Core v0.8.405 client targeting baseURL with Bearer token.
func NewClient(baseURL, token string, httpClient *http.Client) *Client {
	if httpClient == nil {
		httpClient = defaultHTTPClient()
	}
	return &Client{
		baseURL: normalizeBaseURL(baseURL),
		token:   strings.TrimSpace(token),
		http:    httpClient,
	}
}

// ClassifyEnhancedHTTPError formats HTTP status codes according to v0.8.405 §3.5.
func ClassifyEnhancedHTTPError(status int) string {
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		return fmt.Sprintf("Core 任务请求失败 HTTP %d，请检查连接凭据和权限", status)
	case http.StatusNotFound, http.StatusGone:
		return fmt.Sprintf("Core 任务请求失败 HTTP %d，任务不存在或已过期，请重新发起", status)
	case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests:
		return fmt.Sprintf("Core 托管请求失败 HTTP %d", status)
	default:
		if status >= 400 && status < 500 {
			return fmt.Sprintf("Core 任务请求失败 HTTP %d，请检查请求配置", status)
		}
		return fmt.Sprintf("Core 托管请求失败 HTTP %d", status)
	}
}

func isRetryableIOError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "closed") ||
		strings.Contains(msg, "eof") ||
		strings.Contains(msg, "reset") ||
		strings.Contains(msg, "broken pipe")
}

type jsonAttemptResult struct {
	status    int
	body      []byte
	err       error
	retryable bool
}

func (c *Client) doJSON(ctx context.Context, method, path string, in, out any, retryIO bool, classifyHTTP func(int) string) (int, error) {
	rawReq, err := marshalOptionalJSON(in)
	if err != nil {
		return 0, err
	}
	attempts := 1
	if retryIO {
		attempts = 2
	}
	var lastErr error
	for attempt := range attempts {
		res := c.doJSONAttempt(ctx, method, path, rawReq)
		if res.err == nil {
			return finishJSONResponse(res, out, classifyHTTP)
		}
		lastErr = res.err
		if !shouldRetryJSONAttempt(ctx, res, retryIO, attempt) {
			return jsonAttemptError(res)
		}
		if err := sleepEnhancedRetry(ctx); err != nil {
			return 0, err
		}
	}
	if lastErr != nil {
		return 0, lastErr
	}
	return 0, errors.New("Core 增强托管连接中断") //nolint:staticcheck // exact v0.8.405 user-facing error text
}

func (c *Client) doJSONAttempt(ctx context.Context, method, path string, rawReq []byte) jsonAttemptResult {
	req, err := newJSONRequest(ctx, method, c.baseURL+path, c.token, rawReq, true)
	if err != nil {
		return jsonAttemptResult{err: err}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return jsonAttemptResult{err: err, retryable: true}
	}
	rawResp, readErr := readBoundedBody(resp)
	if readErr != nil {
		return jsonAttemptResult{status: resp.StatusCode, err: readErr, retryable: true}
	}
	return jsonAttemptResult{status: resp.StatusCode, body: rawResp}
}

func shouldRetryJSONAttempt(ctx context.Context, res jsonAttemptResult, retryIO bool, attempt int) bool {
	return res.retryable && retryIO && attempt == 0 && isRetryableIOError(res.err) && ctx.Err() == nil
}

func sleepEnhancedRetry(ctx context.Context) error {
	timer := time.NewTimer(enhancedRetryDelay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func finishJSONResponse(res jsonAttemptResult, out any, classifyHTTP func(int) string) (int, error) {
	if res.status < 200 || res.status >= 300 {
		return res.status, jsonHTTPError(res.status, classifyHTTP)
	}
	if err := decodeJSONIfPresent(res.body, out); err != nil {
		return res.status, err
	}
	return res.status, nil
}

func jsonHTTPError(status int, classifyHTTP func(int) string) error {
	if classifyHTTP != nil {
		return errors.New(classifyHTTP(status))
	}
	return fmt.Errorf("Core 请求失败 HTTP %d", status) //nolint:staticcheck // exact v0.8.405 user-facing error prefix
}

func jsonAttemptError(res jsonAttemptResult) (int, error) {
	if res.status != 0 {
		return res.status, res.err
	}
	return 0, res.err
}

// CreateEnhancedJob submits POST /v1/writing/enhanced/jobs.
func (c *Client) CreateEnhancedJob(ctx context.Context, req EnhancedJobRequest) (EnhancedJob, error) {
	req = sanitizeEnhancedRequest(req)
	var job EnhancedJob
	if _, err := c.doJSON(ctx, http.MethodPost, "/v1/writing/enhanced/jobs", req, &job, true, ClassifyEnhancedHTTPError); err != nil {
		return EnhancedJob{}, err
	}
	if strings.TrimSpace(job.ID) == "" {
		return EnhancedJob{}, errors.New("Core 未返回任务编号") //nolint:staticcheck // exact v0.8.405 user-facing error text
	}
	job.State = cmp.Or(strings.TrimSpace(job.State), "running")
	job.Steps = normalizeEnhancedSteps(job.Steps)
	return job, nil
}

// GetEnhancedJob queries GET /v1/writing/enhanced/jobs/{id}.
func (c *Client) GetEnhancedJob(ctx context.Context, id string) (EnhancedJob, error) {
	var job EnhancedJob
	if _, err := c.doJSON(ctx, http.MethodGet, "/v1/writing/enhanced/jobs/"+id, nil, &job, true, ClassifyEnhancedHTTPError); err != nil {
		return EnhancedJob{}, err
	}
	job.ID = cmp.Or(strings.TrimSpace(job.ID), id)
	job.State = cmp.Or(strings.TrimSpace(job.State), "running")
	job.Steps = normalizeEnhancedSteps(job.Steps)
	return job, nil
}

// CancelEnhancedJob sends POST /v1/writing/enhanced/jobs/{id}/cancel with an empty JSON object.
func (c *Client) CancelEnhancedJob(ctx context.Context, id string) error {
	_, err := c.doJSON(ctx, http.MethodPost, "/v1/writing/enhanced/jobs/"+id+"/cancel", struct{}{}, nil, true, ClassifyEnhancedHTTPError)
	return err
}

// CreateTranslationTask submits POST /v1/translations/tasks and validates echoed fields.
func (c *Client) CreateTranslationTask(ctx context.Context, req TranslationTaskRequest) (models.ManagedTranslationTask, error) {
	if err := validateTranslationRequest(req); err != nil {
		return models.ManagedTranslationTask{}, err
	}
	var task models.ManagedTranslationTask
	if _, err := c.doJSON(ctx, http.MethodPost, "/v1/translations/tasks", req, &task, false, nil); err != nil {
		return models.ManagedTranslationTask{}, err
	}
	if task.ClientID != req.ClientID || task.Total != req.StartIndex+len(req.Chunks) {
		return models.ManagedTranslationTask{}, errors.New("Core 翻译任务信息不匹配") //nolint:staticcheck // exact v0.8.405 error text
	}
	if task.Segments == nil {
		task.Segments = []models.ManagedTranslationSegment{}
	}
	return task, nil
}

// ListTranslationTasks calls GET /v1/translations/tasks.
func (c *Client) ListTranslationTasks(ctx context.Context) ([]models.ManagedTranslationTask, error) {
	var resp TranslationTaskListResponse
	if _, err := c.doJSON(ctx, http.MethodGet, "/v1/translations/tasks", nil, &resp, false, nil); err != nil {
		return nil, err
	}
	if resp.Tasks == nil {
		resp.Tasks = []models.ManagedTranslationTask{}
	}
	return resp.Tasks, nil
}

// PauseTranslationTask calls POST /v1/translations/tasks/{id}/pause with a 15s timeout.
func (c *Client) PauseTranslationTask(ctx context.Context, id string) (models.ManagedTranslationTask, error) {
	if !isLowerHex64(id) {
		return models.ManagedTranslationTask{}, errors.New("invalid translation task id")
	}
	pauseCtx, cancel := context.WithTimeout(ctx, translationPauseTimout)
	defer cancel()
	var task models.ManagedTranslationTask
	if _, err := c.doJSON(pauseCtx, http.MethodPost, "/v1/translations/tasks/"+id+"/pause", struct{}{}, &task, false, nil); err != nil {
		return models.ManagedTranslationTask{}, ErrPauseUnconfirmed
	}
	return task, nil
}

// ResumeTranslationTask calls POST /v1/translations/tasks/{id}/resume.
func (c *Client) ResumeTranslationTask(ctx context.Context, id string) (models.ManagedTranslationTask, error) {
	if !isLowerHex64(id) {
		return models.ManagedTranslationTask{}, errors.New("invalid translation task id")
	}
	var task models.ManagedTranslationTask
	if _, err := c.doJSON(ctx, http.MethodPost, "/v1/translations/tasks/"+id+"/resume", struct{}{}, &task, false, nil); err != nil {
		return models.ManagedTranslationTask{}, err
	}
	return task, nil
}

// ListLocalModels calls GET /v1/local-llm/v1/models and ensures every model ID
// has the "core-local/" prefix, deduplicating while preserving first occurrence.
func (c *Client) ListLocalModels(ctx context.Context) ([]LocalModelEntry, error) {
	var resp LocalModelListResponse
	if _, err := c.doJSON(ctx, http.MethodGet, "/v1/local-llm/v1/models", nil, &resp, false, nil); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(resp.Data))
	out := make([]LocalModelEntry, 0, len(resp.Data))
	for _, entry := range resp.Data {
		id := strings.TrimSpace(entry.ID)
		if id == "" {
			continue
		}
		if !strings.HasPrefix(id, CoreLocalModelPrefix) {
			id = CoreLocalModelPrefix + id
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		entry.ID = id
		out = append(out, entry)
	}
	return out, nil
}

// PollPolicy configures local completion polling and 404 resend recovery.
type PollPolicy struct {
	InitialPollDelay       time.Duration
	MaxPollDelay           time.Duration
	MaxConsecutiveNotFound int
	MaxResendCount         int
}

// DefaultPollPolicy returns the v0.8.405 recovery policy defaults.
func DefaultPollPolicy() PollPolicy {
	return PollPolicy{
		InitialPollDelay:       600 * time.Millisecond,
		MaxPollDelay:           2400 * time.Millisecond,
		MaxConsecutiveNotFound: 3,
		MaxResendCount:         1,
	}
}

func (p PollPolicy) normalized() PollPolicy {
	def := DefaultPollPolicy()
	if p.InitialPollDelay <= 0 {
		p.InitialPollDelay = def.InitialPollDelay
	}
	if p.MaxPollDelay <= 0 {
		p.MaxPollDelay = def.MaxPollDelay
	}
	if p.MaxConsecutiveNotFound <= 0 {
		p.MaxConsecutiveNotFound = def.MaxConsecutiveNotFound
	}
	if p.MaxResendCount < 0 {
		p.MaxResendCount = 0
	}
	return p
}

func isTransientPollStatus(code int) bool {
	return code == http.StatusRequestTimeout ||
		code == http.StatusBadGateway ||
		code == http.StatusServiceUnavailable ||
		code == http.StatusGatewayTimeout
}

func (c *Client) handlePollError(
	ctx context.Context,
	attemptID string,
	statusCode int,
	policy PollPolicy,
	notFoundCount *int,
	resends *int,
	resendFn func(context.Context) error,
	sleepBackoff func() error,
) error {
	if statusCode == http.StatusNotFound {
		*notFoundCount++
		if *notFoundCount < policy.MaxConsecutiveNotFound {
			return sleepBackoff()
		}
		if resendFn != nil && *resends < policy.MaxResendCount {
			*resends++
			*notFoundCount = 0
			if err := resendFn(ctx); err != nil {
				return err
			}
			return sleepBackoff()
		}
		return fmt.Errorf("Core 返回 HTTP 404: completion %s not found", attemptID) //nolint:staticcheck // exact v0.8.405 error prefix
	}
	if statusCode > 0 && !isTransientPollStatus(statusCode) {
		return fmt.Errorf("Core 返回 HTTP %d", statusCode) //nolint:staticcheck // exact v0.8.405 error prefix
	}
	*notFoundCount = 0
	return sleepBackoff()
}

type localPollState struct {
	ctx           context.Context
	policy        PollPolicy
	delay         time.Duration
	notFoundCount int
	resends       int
}

func (st *localPollState) sleepBackoff() error {
	timer := time.NewTimer(st.delay)
	defer timer.Stop()
	select {
	case <-st.ctx.Done():
		return st.ctx.Err()
	case <-timer.C:
	}
	st.delay = min(st.delay*2, st.policy.MaxPollDelay)
	return nil
}

func (st *localPollState) handleStatus(status LocalCompletionStatus) (string, bool, error) {
	switch strings.ToLower(strings.TrimSpace(status.Status)) {
	case "queued", "pending", "starting", "running":
		return "", false, st.sleepBackoff()
	case "completed":
		text, err := completedLocalText(status.Response)
		return text, true, err
	case "failed", "error", "canceled", "cancelled":
		msg := cmp.Or(strings.TrimSpace(status.Error), fmt.Sprintf("Core 任务状态：%s", status.Status))
		return "", true, errors.New(msg)
	default:
		return "", true, fmt.Errorf("未知的 Core 任务状态：%s", status.Status)
	}
}

func completedLocalText(raw json.RawMessage) (string, error) {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return "", errors.New("Core 已返回完成但缺少正文") //nolint:staticcheck // exact v0.8.405 error text
	}
	text := ExtractCompletionText(raw)
	if strings.TrimSpace(text) == "" {
		return "", errors.New("Core 已完成但正文为空") //nolint:staticcheck // exact v0.8.405 error text
	}
	return text, nil
}

// PollLocalCompletion polls GET /v1/local-llm/completions/{id} with exponential
// backoff (600ms -> 1200ms -> 2400ms) and resends once via resendFn after
// MaxConsecutiveNotFound consecutive 404 responses.
func (c *Client) PollLocalCompletion(
	ctx context.Context,
	attemptID string,
	policy PollPolicy,
	resendFn func(context.Context) error,
) (string, error) {
	if !validAttemptID(attemptID) {
		return "", errors.New("invalid completion attempt id")
	}
	p := policy.normalized()
	state := localPollState{
		ctx:    ctx,
		policy: p,
		delay:  p.InitialPollDelay,
	}
	for {
		var st LocalCompletionStatus
		statusCode, err := c.doJSON(ctx, http.MethodGet, "/v1/local-llm/completions/"+attemptID, nil, &st, false, nil)
		if err != nil {
			if pollErr := c.handlePollError(ctx, attemptID, statusCode, p, &state.notFoundCount, &state.resends, resendFn, state.sleepBackoff); pollErr != nil {
				return "", pollErr
			}
			continue
		}
		state.notFoundCount = 0
		text, done, err := state.handleStatus(st)
		if err != nil {
			return "", err
		}
		if done {
			return text, nil
		}
	}
}

type completionChoice struct {
	Delta struct {
		Content    string `json:"content"`
		Text       string `json:"text"`
		OutputText string `json:"output_text"`
	} `json:"delta"`
	Message struct {
		Content string `json:"content"`
		Text    string `json:"text"`
	} `json:"message"`
}

type completionResponse struct {
	Text       string `json:"text"`
	OutputText string `json:"output_text"`
	Output     any    `json:"output"`
}

type completionPayload struct {
	Choices    []completionChoice  `json:"choices"`
	OutputText string              `json:"output_text"`
	Output     any                 `json:"output"`
	Response   *completionResponse `json:"response"`
}

// ExtractCompletionText extracts visible assistant text from a local completion
// response payload across OpenAI chat, streaming delta, and Responses API shapes.
func ExtractCompletionText(raw json.RawMessage) string {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	if trimmed[0] == '"' {
		return extractQuotedCompletion(trimmed)
	}
	var payload completionPayload
	if err := json.Unmarshal(trimmed, &payload); err != nil {
		return ""
	}
	return payload.text()
}

func extractQuotedCompletion(trimmed []byte) string {
	var s string
	if err := json.Unmarshal(trimmed, &s); err != nil {
		return ""
	}
	// If the string wraps nested JSON, try parsing it as an object once.
	inner := strings.TrimSpace(s)
	if !strings.HasPrefix(inner, "{") {
		return s
	}
	if extracted := ExtractCompletionText(json.RawMessage(inner)); extracted != "" {
		return extracted
	}
	return s
}

func (p completionPayload) text() string {
	if v := p.choiceText(); v != "" {
		return v
	}
	if v := p.responseText(); v != "" {
		return v
	}
	if p.OutputText != "" {
		return p.OutputText
	}
	if p.Response != nil {
		if v := extractOutputAny(p.Response.Output); v != "" {
			return v
		}
	}
	return extractOutputAny(p.Output)
}

func (p completionPayload) choiceText() string {
	if len(p.Choices) == 0 {
		return ""
	}
	ch := p.Choices[0]
	if v := cmp.Or(ch.Delta.Content, ch.Delta.Text, ch.Delta.OutputText); v != "" {
		return v
	}
	return cmp.Or(ch.Message.Content, ch.Message.Text)
}

func (p completionPayload) responseText() string {
	if p.Response == nil {
		return ""
	}
	return cmp.Or(p.Response.Text, p.Response.OutputText)
}

func extractOutputAny(v any) string {
	switch val := v.(type) {
	case string:
		return val
	case []any:
		return extractOutputItems(val)
	default:
		return ""
	}
}

func extractOutputItems(items []any) string {
	var sb strings.Builder
	for _, item := range items {
		m, ok := item.(map[string]any)
		if !ok || isReasoningOutputItem(m) {
			continue
		}
		sb.WriteString(outputItemText(m))
	}
	return sb.String()
}

func isReasoningOutputItem(m map[string]any) bool {
	typ, _ := m["type"].(string)
	if typ == "" {
		return false
	}
	low := strings.ToLower(typ)
	return strings.Contains(low, "analysis") || strings.Contains(low, "reasoning") || strings.Contains(low, "thinking")
}

func outputItemText(m map[string]any) string {
	if text, _ := m["text"].(string); text != "" {
		return text
	}
	if content, ok := m["content"].(string); ok && content != "" {
		return content
	}
	if parts, ok := m["content"].([]any); ok {
		return outputPartsText(parts)
	}
	return ""
}

func outputPartsText(parts []any) string {
	var sb strings.Builder
	for _, part := range parts {
		pm, ok := part.(map[string]any)
		if !ok {
			continue
		}
		if text, _ := pm["text"].(string); text != "" {
			sb.WriteString(text)
		}
	}
	return sb.String()
}
