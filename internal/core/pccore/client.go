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
	"time"

	"frthink/internal/core/models"
)

// ErrJobCancelled is returned when the server reports that a distillation
// job was cancelled.
var ErrJobCancelled = errors.New("PC Core 蒸馏任务已取消")

const (
	maxPollFailures        = 3
	maxClientResponseBytes = 64 << 20
	defaultClientTimeout   = 30 * time.Second
)

func normalizeBaseURL(raw string) string {
	return strings.TrimRight(strings.TrimSpace(raw), "/")
}

func defaultHTTPClient() *http.Client {
	return &http.Client{Timeout: defaultClientTimeout}
}

func newJSONRequest(ctx context.Context, method, url, token string, rawBody []byte, acceptJSON bool) (*http.Request, error) {
	var body io.Reader
	if rawBody != nil {
		body = bytes.NewReader(rawBody)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return nil, err
	}
	if acceptJSON {
		req.Header.Set("Accept", "application/json")
	}
	if rawBody != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req, nil
}

func readBoundedBody(resp *http.Response) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxClientResponseBytes))
	_ = resp.Body.Close()
	return raw, err
}

func decodeJSONIfPresent(raw []byte, out any) error {
	if out == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

// distillPollInterval paces job polling while heavy distillation runs on the
// local PC Core server.
var distillPollInterval = 500 * time.Millisecond

// DistillClient submits heavy distillation to the local PC Core server.
// The server owns the job, so progress and the finished patch stay available
// while the user navigates away from the book.
type DistillClient struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewDistillClient builds a loopback-friendly client from the address the
// server actually bound. A wildcard bind is reached through 127.0.0.1.
func NewDistillClient(addr, token string) *DistillClient {
	host := strings.TrimSpace(addr)
	if after, ok := strings.CutPrefix(host, "0.0.0.0:"); ok {
		host = "127.0.0.1:" + after
	} else if after, ok := strings.CutPrefix(host, "[::]:"); ok {
		host = "127.0.0.1:" + after
	}
	return &DistillClient{
		baseURL: "http://" + host,
		token:   strings.TrimSpace(token),
		http:    defaultHTTPClient(),
	}
}

// NewDistillClientURL builds a distillation client for a full http:// or https:// base URL.
func NewDistillClientURL(baseURL, token string) *DistillClient {
	return &DistillClient{
		baseURL: normalizeBaseURL(baseURL),
		token:   strings.TrimSpace(token),
		http:    defaultHTTPClient(),
	}
}

type rawResponse struct {
	header http.Header
	body   []byte
}

func coreHTTPError(method, path string, status int, raw []byte) error {
	var apiErr struct {
		Error  string `json:"error"`
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(raw, &apiErr)
	msg := strings.TrimSpace(apiErr.Detail)
	if msg == "" {
		msg = strings.TrimSpace(apiErr.Error)
	}
	if msg == "" {
		msg = strings.TrimSpace(string(raw))
	}
	return fmt.Errorf("PC Core %s %s 返回 %d：%s", method, path, status, msg)
}

func (c *DistillClient) doRaw(ctx context.Context, method, path string, in any) (rawResponse, error) {
	var rawReq []byte
	if in != nil {
		var err error
		rawReq, err = json.Marshal(in)
		if err != nil {
			return rawResponse{}, err
		}
	}
	req, err := newJSONRequest(ctx, method, c.baseURL+path, c.token, rawReq, false)
	if err != nil {
		return rawResponse{}, err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return rawResponse{}, err
	}
	raw, err := readBoundedBody(resp)
	if err != nil {
		return rawResponse{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return rawResponse{}, coreHTTPError(method, path, resp.StatusCode, raw)
	}
	return rawResponse{header: resp.Header.Clone(), body: raw}, nil
}

func (c *DistillClient) do(ctx context.Context, method, path string, in, out any) error {
	resp, err := c.doRaw(ctx, method, path, in)
	if err != nil {
		return err
	}
	return decodeJSONIfPresent(resp.body, out)
}

func (c *DistillClient) getPatch(ctx context.Context, jobID string) (models.VerifiedPatch, error) {
	resp, err := c.doRaw(ctx, http.MethodGet, "/v1/distillation/jobs/"+jobID+"/patch", nil)
	if err != nil {
		return models.VerifiedPatch{}, err
	}
	return decodePatch(patchTaskID(jobID), resp.header, resp.body)
}

// Capabilities fetches /v1/distillation/capabilities.
func (c *DistillClient) Capabilities(ctx context.Context) (models.DistillationCapabilities, error) {
	var caps models.DistillationCapabilities
	if err := c.do(ctx, http.MethodGet, "/v1/distillation/capabilities", nil, &caps); err != nil {
		return models.DistillationCapabilities{}, err
	}
	return caps, nil
}

// PauseJob requests pausing an active distillation job.
func (c *DistillClient) PauseJob(ctx context.Context, id string) (models.DistillationJob, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return models.DistillationJob{}, errors.New("invalid distillation job id")
	}
	var job models.DistillationJob
	if err := c.do(ctx, http.MethodPost, "/v1/distillation/jobs/"+id+"/pause", map[string]any{}, &job); err != nil {
		return models.DistillationJob{}, err
	}
	return job, nil
}

// ResumeJob requests resuming a paused distillation job.
func (c *DistillClient) ResumeJob(ctx context.Context, id string) (models.DistillationJob, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return models.DistillationJob{}, errors.New("invalid distillation job id")
	}
	var job models.DistillationJob
	if err := c.do(ctx, http.MethodPost, "/v1/distillation/jobs/"+id+"/resume", map[string]any{}, &job); err != nil {
		return models.DistillationJob{}, err
	}
	return job, nil
}

// DeleteJob removes a distillation job on the server.
func (c *DistillClient) DeleteJob(ctx context.Context, id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("invalid distillation job id")
	}
	return c.do(ctx, http.MethodDelete, "/v1/distillation/jobs/"+id, nil, nil)
}

// ResolveConflict resolves a conflict case on the server.
func (c *DistillClient) ResolveConflict(ctx context.Context, conflictID, resolution, note string) (models.ConflictCase, error) {
	conflictID = strings.TrimSpace(conflictID)
	if conflictID == "" || strings.Contains(conflictID, "/") {
		return models.ConflictCase{}, errors.New("invalid conflict id")
	}
	var resolved models.ConflictCase
	if err := c.do(ctx, http.MethodPost, "/v1/distillation/conflicts/"+conflictID+"/resolve", models.ResolveConflictRequest{
		Resolution: strings.TrimSpace(resolution),
		Note:       strings.TrimSpace(note),
	}, &resolved); err != nil {
		return models.ConflictCase{}, err
	}
	return resolved, nil
}

// Run creates a source and a job, polls the job until it finishes and
// returns the verified patch.
func (c *DistillClient) Run(
	ctx context.Context,
	sourceText string,
	baseline *models.DistillationBaseline,
	onProgress func(done, total int, stage string),
) (models.VerifiedPatch, error) {
	return c.RunWithBinding(ctx, sourceText, baseline, nil, onProgress)
}

// RunWithBinding creates a source and a job with v0.8.405 workspace protocol
// metadata and an optional binding, polls until completion, and returns the patch.
func (c *DistillClient) RunWithBinding(
	ctx context.Context,
	sourceText string,
	baseline *models.DistillationBaseline,
	binding *models.DistillationJobBinding,
	onProgress func(done, total int, stage string),
) (models.VerifiedPatch, error) {
	title := "重型蒸馏"
	idempotencyKey := ""
	if baseline != nil {
		if baseline.SourceID != "" {
			title = baseline.SourceID
		}
		if baseline.SourceSHA256 != "" {
			idempotencyKey = fmt.Sprintf("%s:%d", baseline.SourceSHA256, baseline.BaselineRevision)
		}
	}
	var source models.DistillationSource
	if err := c.do(ctx, http.MethodPost, "/v1/distillation/sources", models.CreateSourceRequest{
		Title:  title,
		Text:   sourceText,
		Origin: "desktop",
	}, &source); err != nil {
		return models.VerifiedPatch{}, err
	}
	var job models.DistillationJob
	if err := c.do(ctx, http.MethodPost, "/v1/distillation/jobs", models.CreateJobRequest{
		SourceID:          source.ID,
		Mode:              "heavy",
		IdempotencyKey:    idempotencyKey,
		ClientRequestID:   models.NewID(),
		Binding:           binding,
		WorkspaceProtocol: "distill-edit-v1",
		Baseline:          baseline,
	}, &job); err != nil {
		return models.VerifiedPatch{}, err
	}

	lastDone, lastTotal, lastStage := -1, -1, ""
	cancelJob := func() {
		// The job lives in the server; leaving it running after a local
		// failure would keep spending tokens for a patch nobody reads.
		cancelCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		_ = c.do(cancelCtx, http.MethodPost, "/v1/distillation/jobs/"+job.ID+"/cancel", nil, nil)
		cancel()
	}
	report := func() {
		stage := "extracting"
		if job.Stage >= 2 {
			stage = "merging"
		}
		if job.ChunksDone == lastDone && job.ChunksTotal == lastTotal && stage == lastStage {
			return
		}
		lastDone, lastTotal, lastStage = job.ChunksDone, job.ChunksTotal, stage
		if onProgress != nil {
			onProgress(job.ChunksDone, job.ChunksTotal, stage)
		}
	}
	report()
	pollFailures := 0

	for {
		switch job.State {
		case "completed":
			patch, err := c.getPatch(ctx, job.ID)
			if err != nil {
				cancelJob()
				return models.VerifiedPatch{}, err
			}
			return patch, nil
		case "failed":
			detail := strings.TrimSpace(job.ErrorCode)
			if detail == "" {
				detail = "未知错误"
			}
			return models.VerifiedPatch{}, errors.New("PC Core 蒸馏失败：" + detail)
		case "cancelled":
			return models.VerifiedPatch{}, ErrJobCancelled
		}
		select {
		case <-ctx.Done():
			// The job lives in the server, so stopping the local poll must also
			// cancel the server task or it would keep spending tokens.
			cancelJob()
			return models.VerifiedPatch{}, ctx.Err()
		case <-time.After(distillPollInterval):
		}
		if err := c.do(ctx, http.MethodGet, "/v1/distillation/jobs/"+job.ID, nil, &job); err != nil {
			pollFailures++
			if pollFailures < maxPollFailures {
				continue
			}
			cancelJob()
			return models.VerifiedPatch{}, err
		}
		pollFailures = 0
		report()
	}
}
