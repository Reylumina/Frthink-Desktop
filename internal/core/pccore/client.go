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

const maxPollFailures = 3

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
		http:    &http.Client{Timeout: 30 * time.Second},
	}
}

func (c *DistillClient) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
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
		return fmt.Errorf("PC Core %s %s 返回 %d：%s", method, path, resp.StatusCode, msg)
	}
	if out != nil {
		return json.Unmarshal(raw, out)
	}
	return nil
}

// Run creates a source and a job, polls the job until it finishes and
// returns the verified patch.
func (c *DistillClient) Run(
	ctx context.Context,
	sourceText string,
	baseline *models.DistillationBaseline,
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
		SourceID:       source.ID,
		Mode:           "heavy",
		IdempotencyKey: idempotencyKey,
		Baseline:       baseline,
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
			var patch models.VerifiedPatch
			if err := c.do(ctx, http.MethodGet, "/v1/distillation/jobs/"+job.ID+"/patch", nil, &patch); err != nil {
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
