package runtime

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"uuid"

	"frthink/internal/core/enhance"
	"frthink/internal/core/pccore"
)

// EnhancedPollInterval paces polling for remote PC Core enhanced writing jobs.
const EnhancedPollInterval = 2 * time.Second

// BuildRemoteEnhancedRequest maps a local enhance.Input into the PC Core
// POST /v1/writing/enhanced/jobs request payload.
func BuildRemoteEnhancedRequest(projectID string, in enhance.Input, writingModel, reviewModel string) pccore.EnhancedJobRequest {
	req := pccore.EnhancedJobRequest{
		ClientRequestID:   "enh-" + uuid.NewV7().String(),
		ProjectID:         strings.TrimSpace(projectID),
		UserPrompt:        in.UserPrompt,
		RecentContext:     in.RecentContext,
		GlobalPersona:     in.GlobalPersona,
		Relationships:     in.Relationships,
		CurrentState:      in.CurrentState,
		MaxOutputTokens:   in.MaxOutputTokens,
		AIReviewEnabled:   in.AIReviewEnabled,
		PlotSummary:       in.PlotSummary,
		ImitationTemplate: in.StyleTemplate,
		AIFlavorRules:     slices.Clone(in.AIFlavorRules),
		ForbiddenWords:    slices.Clone(in.ForbiddenWords),
		WritingModel:      strings.TrimSpace(writingModel),
		ReviewModel:       strings.TrimSpace(reviewModel),
		Mode:              string(enhance.NormalizeMode(in.Mode)),
		MentionText:       in.MentionText,
	}
	if req.WritingModel == "" {
		req.WritingModel = strings.TrimSpace(in.WritingModel)
	}
	if s := strings.TrimSpace(in.WorldSummary); s != "" {
		req.BookWorldbooks = []pccore.EnhancedWorldbookItem{{
			Title:   "世界观",
			Content: s,
		}}
	}
	if s := strings.TrimSpace(in.GlobalSkill); s != "" {
		req.GlobalSkills = [][]string{{s}}
	}
	if s := strings.TrimSpace(in.StyleSkillBlock); s != "" {
		req.StyleSkill = &pccore.EnhancedStyleSkill{
			SkillPrompt: s,
		}
	}
	if s := strings.TrimSpace(in.CorpusNotes); s != "" {
		req.CorpusReferences = [][]string{{s}}
	}
	if len(in.Characters) > 0 {
		names := make([]string, 0, len(in.Characters))
		for _, ch := range in.Characters {
			if name := strings.TrimSpace(ch.Name); name != "" {
				names = append(names, name)
			}
		}
		req.MentionedNPCs = names
	}
	return req
}

// CreateRemoteEnhancedJob submits a managed enhanced writing job to a remote PC Core.
func (r *ProviderRuntime) CreateRemoteEnhancedJob(
	ctx context.Context,
	baseURL, token string,
	req pccore.EnhancedJobRequest,
) (pccore.EnhancedJob, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return pccore.EnhancedJob{}, errors.New("请先填写远端 PC Core 地址")
	}
	client := pccore.NewClient(baseURL, token, remoteCoreHTTPClient())
	return client.CreateEnhancedJob(ctx, req)
}

// GetRemoteEnhancedJob fetches the current snapshot of a remote enhanced writing job.
func (r *ProviderRuntime) GetRemoteEnhancedJob(
	ctx context.Context,
	baseURL, token, jobID string,
) (pccore.EnhancedJob, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return pccore.EnhancedJob{}, errors.New("请先填写远端 PC Core 地址")
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return pccore.EnhancedJob{}, errors.New("invalid enhanced job id")
	}
	client := pccore.NewClient(baseURL, token, remoteCoreHTTPClient())
	return client.GetEnhancedJob(ctx, jobID)
}

// CancelRemoteEnhancedJob requests cancellation of a remote enhanced writing job.
func (r *ProviderRuntime) CancelRemoteEnhancedJob(
	ctx context.Context,
	baseURL, token, jobID string,
) error {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return errors.New("请先填写远端 PC Core 地址")
	}
	jobID = strings.TrimSpace(jobID)
	if jobID == "" {
		return errors.New("invalid enhanced job id")
	}
	client := pccore.NewClient(baseURL, token, remoteCoreHTTPClient())
	return client.CancelEnhancedJob(ctx, jobID)
}

// RunRemoteEnhancedWriting executes an enhanced writing job on the configured
// remote PC Core, polling progress via EnhancedPollInterval until completion
// or cancellation.
func (r *ProviderRuntime) RunRemoteEnhancedWriting(
	ctx context.Context,
	projectID string,
	in enhance.Input,
	writingModel, reviewModel string,
	onStep func([]enhance.Step),
) (enhance.Result, error) {
	baseURL, token, enabled := r.RemoteCore()
	if !enabled || strings.TrimSpace(baseURL) == "" {
		return enhance.Result{}, errors.New("远端 PC Core 未启用")
	}
	req := BuildRemoteEnhancedRequest(projectID, in, writingModel, reviewModel)
	job, err := r.CreateRemoteEnhancedJob(ctx, baseURL, token, req)
	if err != nil {
		return enhance.Result{}, err
	}
	if onStep != nil {
		onStep(convertEnhancedSteps(job.Steps))
	}
	ticker := time.NewTicker(EnhancedPollInterval)
	defer ticker.Stop()

	for {
		if result, done, err := remoteEnhancedOutcome(job); done {
			return result, err
		}
		if err := waitEnhancedPoll(ctx, ticker); err != nil {
			r.cancelRemoteEnhancedJob(baseURL, token, job.ID)
			return enhance.Result{}, err
		}
		next, err := r.GetRemoteEnhancedJob(ctx, baseURL, token, job.ID)
		if err != nil {
			return r.failRemoteEnhancedPoll(ctx, baseURL, token, job.ID, err)
		}
		job = next
		if onStep != nil {
			onStep(convertEnhancedSteps(job.Steps))
		}
	}
}

func waitEnhancedPoll(ctx context.Context, ticker *time.Ticker) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-ticker.C:
		return nil
	}
}

func (r *ProviderRuntime) failRemoteEnhancedPoll(
	ctx context.Context,
	baseURL, token, jobID string,
	pollErr error,
) (enhance.Result, error) {
	if ctx.Err() != nil {
		r.cancelRemoteEnhancedJob(baseURL, token, jobID)
		return enhance.Result{}, ctx.Err()
	}
	return enhance.Result{}, pollErr
}

func (r *ProviderRuntime) cancelRemoteEnhancedJob(baseURL, token, jobID string) {
	cancelCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = r.CancelRemoteEnhancedJob(cancelCtx, baseURL, token, jobID)
}

func remoteEnhancedOutcome(job pccore.EnhancedJob) (enhance.Result, bool, error) {
	switch strings.ToLower(strings.TrimSpace(job.State)) {
	case "completed":
		return enhance.Result{
			FinalText:       job.FinalText,
			AdoptedRevision: job.AdoptedRevision,
			StatusNote:      job.StatusNote,
			WritingModel:    job.WritingModel,
			Steps:           convertEnhancedSteps(job.Steps),
		}, true, nil
	case "cancelled", "canceled":
		return enhance.Result{
			StatusNote: job.StatusNote,
			Steps:      convertEnhancedSteps(job.Steps),
		}, true, context.Canceled
	case "failed", "error":
		msg := strings.TrimSpace(job.Error)
		if msg == "" {
			msg = fmt.Sprintf("远端增强写作失败（状态：%s）", job.State)
		}
		return enhance.Result{Steps: convertEnhancedSteps(job.Steps)}, true, errors.New(msg)
	default:
		return enhance.Result{}, false, nil
	}
}

func convertEnhancedSteps(steps []pccore.EnhancedStep) []enhance.Step {
	if len(steps) == 0 {
		return nil
	}
	out := make([]enhance.Step, len(steps))
	for i, st := range steps {
		status := enhance.StepPending
		switch strings.ToUpper(strings.TrimSpace(st.Status)) {
		case "RUNNING":
			status = enhance.StepRunning
		case "DONE":
			status = enhance.StepDone
		case "SKIPPED":
			status = enhance.StepSkipped
		}
		out[i] = enhance.Step{
			ID:     st.ID,
			Label:  st.Label,
			Status: status,
		}
	}
	return out
}
