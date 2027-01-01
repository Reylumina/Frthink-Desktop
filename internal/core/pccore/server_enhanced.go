package pccore

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"
	"uuid"

	"frthink/internal/core/enhance"
	"frthink/internal/core/models"
	"frthink/internal/textutil"
)

const (
	enhancedRecentContextMaxRunes = 35000
	enhancedCorpusItemMaxRunes    = 120000
	enhancedStyleExamplesMax      = 5
)

// EnhancedWorldbookItem carries one worldbook entry inside EnhancedJobRequest.
type EnhancedWorldbookItem struct {
	Title    string   `json:"title"`
	Content  string   `json:"content"`
	Keywords []string `json:"keywords"`
}

// EnhancedStyleSkill carries optional learned style rules in EnhancedJobRequest.
type EnhancedStyleSkill struct {
	Summary       string   `json:"summary"`
	SkillPrompt   string   `json:"skillPrompt"`
	Examples      []string `json:"examples"`
	AvoidPatterns []string `json:"avoidPatterns"`
}

// EnhancedJobRequest matches the v0.8.405 28-field POST /v1/writing/enhanced/jobs payload.
type EnhancedJobRequest struct {
	ClientRequestID     string                  `json:"clientRequestId"`
	ProjectID           string                  `json:"projectId"`
	UserPrompt          string                  `json:"userPrompt"`
	RecentContext       string                  `json:"recentContext"`
	GlobalPersona       string                  `json:"global_persona"`
	BookWorldbooks      []EnhancedWorldbookItem `json:"book_worldbooks"`
	Relationships       string                  `json:"relationships"`
	CurrentState        string                  `json:"current_state"`
	MaxOutputTokens     int                     `json:"max_output_tokens"`
	AIReviewEnabled     bool                    `json:"ai_review_enabled"`
	CharactersSummary   string                  `json:"charactersSummary"`
	PlotSummary         string                  `json:"plotSummary"`
	ImitationTemplate   string                  `json:"imitationTemplate"`
	ManuscriptBody      string                  `json:"manuscriptBody"`
	UniverseSkills      [][]string              `json:"universeSkills"`
	GlobalSkills        [][]string              `json:"globalSkills"`
	StyleSkill          *EnhancedStyleSkill     `json:"styleSkill,omitempty"`
	CorpusReferences    [][]string              `json:"corpusReferences"`
	AIFlavorRules       []string                `json:"aiFlavorRules"`
	ForbiddenWords      []string                `json:"forbiddenWords"`
	WritingModel        string                  `json:"writingModel"`
	ReviewModel         string                  `json:"reviewModel"`
	RerunMessageID      string                  `json:"rerunMessageId"`
	EditedUserMessageID string                  `json:"editedUserMessageId"`
	Mode                string                  `json:"mode"`
	MentionedNPCs       []string                `json:"mentioned_npcs"`
	MentionText         string                  `json:"mention_text"`
	ContextWindowTokens int                     `json:"contextWindowTokens"`
}

// EnhancedStep reports one progress step of a managed enhanced writing job.
type EnhancedStep struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

// EnhancedJob is the server/client representation of a managed enhanced writing job.
type EnhancedJob struct {
	ID              string         `json:"id"`
	State           string         `json:"state"`
	Steps           []EnhancedStep `json:"steps"`
	FinalText       string         `json:"finalText"`
	AdoptedRevision bool           `json:"adoptedRevision"`
	StatusNote      string         `json:"statusNote"`
	Error           string         `json:"error"`
	WritingModel    string         `json:"writingModel"`
	RerunMessageID  string         `json:"rerunMessageId"`
}

// EnhancedJobRunner executes a managed enhanced writing job on the server.
// Callbacks passed to onStep receive a snapshot of the current steps slice.
type EnhancedJobRunner func(ctx context.Context, req EnhancedJobRequest, onStep func([]EnhancedStep)) (EnhancedJob, error)

// NewEnhancedRunnerFromCaller adapts an enhance.Caller into an EnhancedJobRunner
// backed by the local v0.8.405 5-stage pipeline in internal/core/enhance.
func NewEnhancedRunnerFromCaller(caller enhance.Caller) EnhancedJobRunner {
	return func(ctx context.Context, req EnhancedJobRequest, onStep func([]EnhancedStep)) (EnhancedJob, error) {
		var emit func([]enhance.Step)
		if onStep != nil {
			emit = func(steps []enhance.Step) {
				onStep(enhancedStepsFromPipeline(steps))
			}
		}
		res, err := enhance.Run(ctx, caller, enhancedInputFromRequest(req), emit)
		return EnhancedJob{
			FinalText:       res.FinalText,
			AdoptedRevision: res.AdoptedRevision,
			StatusNote:      res.StatusNote,
			WritingModel:    res.WritingModel,
			RerunMessageID:  req.RerunMessageID,
			Steps:           enhancedStepsFromPipeline(res.Steps),
		}, err
	}
}

func enhancedInputFromRequest(req EnhancedJobRequest) enhance.Input {
	in := enhance.Input{
		Mode:            enhance.NormalizeMode(enhance.Mode(req.Mode)),
		UserPrompt:      req.UserPrompt,
		RecentContext:   enhancedRecentContext(req),
		GlobalPersona:   req.GlobalPersona,
		Relationships:   req.Relationships,
		CurrentState:    req.CurrentState,
		MentionText:     req.MentionText,
		PlotSummary:     req.PlotSummary,
		StyleTemplate:   req.ImitationTemplate,
		WorldSummary:    enhancedWorldSummary(req),
		AIFlavorRules:   slices.Clone(req.AIFlavorRules),
		ForbiddenWords:  slices.Clone(req.ForbiddenWords),
		AIReviewEnabled: req.AIReviewEnabled,
		MaxOutputTokens: req.MaxOutputTokens,
		WritingModel:    req.WritingModel,
		GlobalSkill:     enhancedJoinedGroups(req.GlobalSkills),
		CorpusNotes:     enhancedJoinedGroups(req.CorpusReferences),
		Characters:      enhancedMentionedCharacters(req.MentionedNPCs),
	}
	if req.StyleSkill != nil {
		in.StyleSkillBlock = strings.TrimSpace(req.StyleSkill.Summary + "\n" + req.StyleSkill.SkillPrompt)
	}
	return in
}

func enhancedRecentContext(req EnhancedJobRequest) string {
	if strings.TrimSpace(req.RecentContext) != "" || strings.TrimSpace(req.ManuscriptBody) == "" {
		return req.RecentContext
	}
	return textutil.TailRunes(req.ManuscriptBody, enhancedRecentContextMaxRunes)
}

func enhancedWorldSummary(req EnhancedJobRequest) string {
	var parts []string
	if text := enhancedWorldbookText(req.BookWorldbooks); text != "" {
		parts = append(parts, text)
	}
	if text := strings.TrimSpace(req.CharactersSummary); text != "" {
		parts = append(parts, text)
	}
	if text := enhancedUniverseSkills(req.UniverseSkills); text != "" {
		parts = append(parts, text)
	}
	return strings.Join(parts, "\n\n")
}

func enhancedWorldbookText(items []EnhancedWorldbookItem) string {
	if len(items) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, item := range items {
		if item.Title != "" {
			sb.WriteString(item.Title)
			sb.WriteString(": ")
		}
		sb.WriteString(item.Content)
		sb.WriteByte('\n')
	}
	return strings.TrimSpace(sb.String())
}

func enhancedUniverseSkills(groups [][]string) string {
	parts := make([]string, 0, len(groups))
	for _, group := range groups {
		if joined := strings.TrimSpace(strings.Join(group, "\n")); joined != "" {
			parts = append(parts, joined)
		}
	}
	return strings.Join(parts, "\n\n")
}

func enhancedJoinedGroups(groups [][]string) string {
	if len(groups) == 0 {
		return ""
	}
	parts := make([]string, 0, len(groups))
	for _, group := range groups {
		parts = append(parts, strings.Join(group, "\n"))
	}
	return strings.TrimSpace(strings.Join(parts, "\n\n"))
}

func enhancedMentionedCharacters(names []string) []models.CharacterCard {
	var cards []models.CharacterCard
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		cards = append(cards, models.CharacterCard{ID: name, Name: name})
	}
	return cards
}

func enhancedStepsFromPipeline(steps []enhance.Step) []EnhancedStep {
	out := make([]EnhancedStep, len(steps))
	for i, step := range steps {
		out[i] = EnhancedStep{
			ID:     step.ID,
			Label:  step.Label,
			Status: normalizeEnhancedStepStatus(string(step.Status)),
		}
	}
	return out
}

func normalizeEnhancedStepStatus(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "DONE":
		return "DONE"
	case "SKIPPED":
		return "SKIPPED"
	case "RUNNING":
		return "RUNNING"
	default:
		return "PENDING"
	}
}

func normalizeEnhancedSteps(steps []EnhancedStep) []EnhancedStep {
	out := make([]EnhancedStep, 0, len(steps))
	for _, st := range steps {
		id := strings.TrimSpace(st.ID)
		if id == "" {
			continue
		}
		out = append(out, EnhancedStep{
			ID:     id,
			Label:  st.Label,
			Status: normalizeEnhancedStepStatus(st.Status),
		})
	}
	return out
}

func sanitizeEnhancedRequest(req EnhancedJobRequest) EnhancedJobRequest {
	req.RecentContext = textutil.TailRunes(req.RecentContext, enhancedRecentContextMaxRunes)
	if req.StyleSkill != nil && len(req.StyleSkill.Examples) > enhancedStyleExamplesMax {
		cp := *req.StyleSkill
		cp.Examples = slices.Clone(req.StyleSkill.Examples[:enhancedStyleExamplesMax])
		req.StyleSkill = &cp
	}
	if len(req.CorpusReferences) > 0 {
		refs := make([][]string, len(req.CorpusReferences))
		for i, group := range req.CorpusReferences {
			out := make([]string, len(group))
			for j, item := range group {
				out[j] = textutil.HeadRunes(item, enhancedCorpusItemMaxRunes)
			}
			refs[i] = out
		}
		req.CorpusReferences = refs
	}
	return req
}

// SetEnhancedRunner configures the runner invoked for managed enhanced writing jobs.
func (s *Server) SetEnhancedRunner(runner EnhancedJobRunner) {
	s.mu.Lock()
	s.enhancedRunner = runner
	s.mu.Unlock()
}

func (s *Server) handleCreateEnhancedJob(w http.ResponseWriter, r *http.Request) {
	var req EnhancedJobRequest
	if !decodeJSONBody(w, r, &req) {
		return
	}
	req = sanitizeEnhancedRequest(req)
	clientReqID := strings.TrimSpace(req.ClientRequestID)

	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		writeJSONError(w, http.StatusServiceUnavailable, "stopping", "PC Core 正在停止")
		return
	}
	if clientReqID != "" {
		if prevID, ok := s.enhancedIdem[clientReqID]; ok {
			if prev, exists := s.enhancedJobs[prevID]; exists {
				s.mu.Unlock()
				writeJSON(w, http.StatusOK, prev)
				return
			}
		}
	}

	id := uuid.NewV7().String()
	initialSteps := []EnhancedStep{
		{ID: "lookup", Label: "事前·检索资料与原文", Status: "PENDING"},
		{ID: "plan", Label: "事前·构思场景提纲", Status: "PENDING"},
		{ID: "draft", Label: "事中·满血文风生成初稿", Status: "PENDING"},
		{ID: "revise", Label: "事后·事实校对与文风修订", Status: "PENDING"},
		{ID: "vote", Label: "事后·双向盲评定稿", Status: "PENDING"},
	}
	job := EnhancedJob{
		ID:             id,
		State:          "running",
		Steps:          initialSteps,
		WritingModel:   req.WritingModel,
		RerunMessageID: req.RerunMessageID,
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.enhancedJobs[id] = job
	s.enhancedOrder = append(s.enhancedOrder, id)
	s.enhancedCancels[id] = cancel
	if clientReqID != "" {
		s.enhancedIdem[clientReqID] = id
	}
	s.pruneEnhancedJobsLocked()
	runner := s.enhancedRunner
	s.jobWG.Go(func() {
		defer cancel()
		s.runEnhancedJob(ctx, id, req, runner)
	})
	s.mu.Unlock()

	writeJSON(w, http.StatusCreated, job)
}

func (s *Server) pruneEnhancedJobsLocked() {
	if len(s.enhancedOrder) <= maxStoredJobs {
		return
	}
	excess := len(s.enhancedOrder) - maxStoredJobs
	kept := make([]string, 0, len(s.enhancedOrder))
	for _, id := range s.enhancedOrder {
		if excess > 0 {
			if _, active := s.enhancedCancels[id]; !active {
				delete(s.enhancedJobs, id)
				maps.DeleteFunc(s.enhancedIdem, func(_ string, jobID string) bool { return jobID == id })
				excess--
				continue
			}
		}
		kept = append(kept, id)
	}
	s.enhancedOrder = kept
}

func (s *Server) runEnhancedJob(ctx context.Context, id string, req EnhancedJobRequest, runner EnhancedJobRunner) {
	defer s.clearEnhancedCancel(id)

	if runner == nil {
		s.failEnhancedWithoutRunner(ctx, id)
		return
	}

	res, err := runner(ctx, req, s.enhancedStepReporter(id))
	s.recordEnhancedResult(ctx, id, res, err)
}

func (s *Server) clearEnhancedCancel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cancel, ok := s.enhancedCancels[id]; ok {
		cancel()
		delete(s.enhancedCancels, id)
	}
}

func (s *Server) failEnhancedWithoutRunner(ctx context.Context, id string) {
	if ctx.Err() != nil {
		s.updateEnhancedJob(id, func(j *EnhancedJob) {
			j.State = "cancelled"
		})
		return
	}
	s.updateEnhancedJob(id, func(j *EnhancedJob) {
		j.State = "failed"
		j.Error = "增强写作执行器未配置"
	})
}

func (s *Server) enhancedStepReporter(id string) func([]EnhancedStep) {
	return func(steps []EnhancedStep) {
		norm := normalizeEnhancedSteps(steps)
		s.updateEnhancedJob(id, func(j *EnhancedJob) {
			j.Steps = norm
		})
	}
}

func (s *Server) recordEnhancedResult(ctx context.Context, id string, res EnhancedJob, err error) {
	if errors.Is(err, context.Canceled) || ctx.Err() != nil {
		s.cancelEnhancedJob(id, res.StatusNote)
		return
	}
	if err != nil {
		s.failEnhancedJob(id, res, err)
		return
	}
	s.completeEnhancedJob(id, res)
}

func (s *Server) cancelEnhancedJob(id, statusNote string) {
	s.updateEnhancedJob(id, func(j *EnhancedJob) {
		j.State = "cancelled"
		if statusNote != "" {
			j.StatusNote = statusNote
		}
	})
}

func (s *Server) failEnhancedJob(id string, res EnhancedJob, err error) {
	s.updateEnhancedJob(id, func(j *EnhancedJob) {
		j.State = "failed"
		j.Error = err.Error()
		if len(res.Steps) > 0 {
			j.Steps = normalizeEnhancedSteps(res.Steps)
		}
	})
}

func (s *Server) completeEnhancedJob(id string, res EnhancedJob) {
	s.updateEnhancedJob(id, func(j *EnhancedJob) {
		j.State = "completed"
		if len(res.Steps) > 0 {
			j.Steps = normalizeEnhancedSteps(res.Steps)
		}
		j.FinalText = res.FinalText
		j.AdoptedRevision = res.AdoptedRevision
		j.StatusNote = res.StatusNote
		if res.WritingModel != "" {
			j.WritingModel = res.WritingModel
		}
		if res.RerunMessageID != "" {
			j.RerunMessageID = res.RerunMessageID
		}
	})
}

func (s *Server) updateEnhancedJob(id string, fn func(*EnhancedJob)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if j, ok := s.enhancedJobs[id]; ok {
		fn(&j)
		s.enhancedJobs[id] = j
	}
}

func (s *Server) handleGetEnhancedJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.RLock()
	job, ok := s.enhancedJobs[id]
	s.mu.RUnlock()
	if !ok {
		writeJSONError(w, http.StatusNotFound, "not_found", "enhanced job not found")
		return
	}
	if job.State == "" {
		job.State = "running"
	}
	if job.Steps == nil {
		job.Steps = []EnhancedStep{}
	}
	writeJSON(w, http.StatusOK, job)
}

func (s *Server) handleCancelEnhancedJob(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var ignore map[string]any
	if r.ContentLength != 0 && !decodeJSONBody(w, r, &ignore) {
		return
	}
	s.mu.Lock()
	job, exists := s.enhancedJobs[id]
	if !exists {
		s.mu.Unlock()
		writeJSONError(w, http.StatusNotFound, "not_found", "enhanced job not found")
		return
	}
	cancel := s.enhancedCancels[id]
	if cancel != nil {
		job.State = "cancelled"
		s.enhancedJobs[id] = job
	}
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"cancelled": true,
		"id":        id,
		"state":     job.State,
		"timestamp": time.Now().UnixMilli(),
	})
}
