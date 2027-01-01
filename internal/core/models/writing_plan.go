package models

import (
	"cmp"
	"slices"
	"strings"
)

// Writing plan bounds and defaults aligned with Android v0.8.405.
const (
	WritingPlanMinStages          = 2
	WritingPlanMaxStages          = 20
	WritingPlanDefaultStages      = 4
	WritingPlanMinShare           = 5
	WritingPlanMaxShare           = 80
	WritingPlanDefaultShare       = 25
	WritingPlanDefaultTargetWords = 6000
	WritingPlanDefaultTitle       = "写作计划"
	WritingPlanUnnamedStageTitle  = "未命名阶段"
	WritingPlanDefaultOutline     = "请补充细纲"
)

// WritingPlanStageStatus is the lifecycle state of one stage in a WritingPlan.
type WritingPlanStageStatus string

// Stage statuses defined by v0.8.405 (plus skipped for explicit skip actions).
const (
	WritingPlanStagePending WritingPlanStageStatus = "pending"
	WritingPlanStageActive  WritingPlanStageStatus = "active"
	WritingPlanStageDone    WritingPlanStageStatus = "done"
	WritingPlanStageSkipped WritingPlanStageStatus = "skipped"
)

// WritingPlanStage represents a single ordered stage in a chapter writing plan.
type WritingPlanStage struct {
	ID               string                 `json:"id"`
	Title            string                 `json:"title"`
	Outline          string                 `json:"outline"`
	WordSharePercent int                    `json:"wordSharePercent"`
	Status           WritingPlanStageStatus `json:"status"`
}

// TargetWords returns the rounded target word count for this stage.
func (s WritingPlanStage) TargetWords(totalTargetWords int) int {
	if totalTargetWords <= 0 || s.WordSharePercent <= 0 {
		return 0
	}
	return (totalTargetWords*s.WordSharePercent + 50) / 100
}

// WritingPlan is a multi-stage chapter outline that constrains prose generation.
type WritingPlan struct {
	ID               string             `json:"id"`
	Title            string             `json:"title,omitempty"`
	Goal             string             `json:"goal"`
	TotalTargetWords int                `json:"totalTargetWords"`
	Stages           []WritingPlanStage `json:"stages"`
	ActiveStageIndex int                `json:"activeStageIndex"`
	Enabled          bool               `json:"enabled"`
	SourceMessageID  string             `json:"sourceMessageId,omitempty"`
	UpdatedAt        Date               `json:"updatedAt"`
}

// DisplayTitle returns Title or the fallback plan title when blank.
func (p WritingPlan) DisplayTitle() string {
	return cmp.Or(strings.TrimSpace(p.Title), WritingPlanDefaultTitle)
}

// CurrentStage returns a pointer to the active stage, or nil if completed/empty.
func (p *WritingPlan) CurrentStage() *WritingPlanStage {
	if p == nil || p.ActiveStageIndex < 0 || p.ActiveStageIndex >= len(p.Stages) {
		return nil
	}
	return &p.Stages[p.ActiveStageIndex]
}

// IsCompleted reports whether all stages have been passed.
func (p WritingPlan) IsCompleted() bool {
	return len(p.Stages) > 0 && p.ActiveStageIndex >= len(p.Stages)
}

// SetActiveStage clamps idx to [0, len(Stages)], recalculates stage statuses,
// and updates UpdatedAt.
func (p *WritingPlan) SetActiveStage(idx int) {
	if p == nil {
		return
	}
	idx = max(0, min(idx, len(p.Stages)))
	for i := range p.Stages {
		switch {
		case i < idx:
			p.Stages[i].Status = WritingPlanStageDone
		case i == idx:
			p.Stages[i].Status = WritingPlanStageActive
		default:
			p.Stages[i].Status = WritingPlanStagePending
		}
	}
	p.ActiveStageIndex = idx
	p.UpdatedAt = Now()
}

// AdvanceStage moves ActiveStageIndex forward by one stage. It returns false
// when there is no active stage left to complete.
func (p *WritingPlan) AdvanceStage() bool {
	if p == nil || p.CurrentStage() == nil {
		return false
	}
	p.SetActiveStage(p.ActiveStageIndex + 1)
	return true
}

// Normalize clamps target words, normalizes stages to 2..20 with shares summing
// to 100, and syncs stage statuses to ActiveStageIndex.
func (p *WritingPlan) Normalize() {
	if p == nil {
		return
	}
	if p.ID == "" {
		p.ID = NewID()
	}
	if p.TotalTargetWords <= 0 {
		p.TotalTargetWords = WritingPlanDefaultTargetWords
	}
	p.Stages = NormalizePlanStages(p.Stages)
	idx := max(0, min(p.ActiveStageIndex, len(p.Stages)))
	for i := range p.Stages {
		if p.Stages[i].ID == "" {
			p.Stages[i].ID = NewID()
		}
		if p.Stages[i].Status == WritingPlanStageSkipped && i < idx {
			continue
		}
		switch {
		case i < idx:
			p.Stages[i].Status = WritingPlanStageDone
		case i == idx:
			p.Stages[i].Status = WritingPlanStageActive
		default:
			p.Stages[i].Status = WritingPlanStagePending
		}
	}
	p.ActiveStageIndex = idx
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = Now()
	}
}

// NormalizePlanStages enforces v0.8.405 stage bounds:
// 2..20 stages, each wordSharePercent clamped to 5..80, total exactly 100.
func NormalizePlanStages(stages []WritingPlanStage) []WritingPlanStage {
	out := slices.Clone(stages)
	if len(out) > WritingPlanMaxStages {
		out = out[:WritingPlanMaxStages]
	}
	out = ensureWritingPlanStageCount(out)
	normalizeWritingPlanStageFields(out)
	rebalanceWritingPlanShares(out)
	return out
}

func ensureWritingPlanStageCount(stages []WritingPlanStage) []WritingPlanStage {
	switch len(stages) {
	case 0:
		return append(stages,
			newDefaultWritingPlanStage("展开"),
			newDefaultWritingPlanStage("收束"),
		)
	case 1:
		return append(stages, newDefaultWritingPlanStage("收束"))
	default:
		return stages
	}
}

func normalizeWritingPlanStageFields(stages []WritingPlanStage) {
	for i := range stages {
		if stages[i].ID == "" {
			stages[i].ID = NewID()
		}
		if strings.TrimSpace(stages[i].Title) == "" && strings.TrimSpace(stages[i].Outline) != "" {
			stages[i].Title = WritingPlanUnnamedStageTitle
		}
		if strings.TrimSpace(stages[i].Outline) == "" {
			stages[i].Outline = WritingPlanDefaultOutline
		}
		if stages[i].Status == "" {
			stages[i].Status = WritingPlanStagePending
		}
		stages[i].WordSharePercent = normalizeWritingPlanStageShare(stages[i].WordSharePercent)
	}
}

func normalizeWritingPlanStageShare(share int) int {
	if share <= 0 {
		share = WritingPlanDefaultShare
	}
	return max(WritingPlanMinShare, min(WritingPlanMaxShare, share))
}

func rebalanceWritingPlanShares(stages []WritingPlanStage) {
	total := 0
	for _, stage := range stages {
		total += stage.WordSharePercent
	}
	for total < 100 && addWritingPlanShare(stages) {
		total++
	}
	for total > 100 && removeWritingPlanShare(stages) {
		total--
	}
}

func addWritingPlanShare(stages []WritingPlanStage) bool {
	best := -1
	bestRatio := -1.0
	for i, stage := range stages {
		if stage.WordSharePercent >= WritingPlanMaxShare {
			continue
		}
		ratio := float64(stage.WordSharePercent) / float64(stage.WordSharePercent+1)
		if best < 0 || ratio > bestRatio {
			best = i
			bestRatio = ratio
		}
	}
	if best < 0 {
		return false
	}
	stages[best].WordSharePercent++
	return true
}

func removeWritingPlanShare(stages []WritingPlanStage) bool {
	best := -1
	bestRatio := 2.0
	for i, stage := range stages {
		if stage.WordSharePercent <= WritingPlanMinShare {
			continue
		}
		ratio := float64(stage.WordSharePercent) / float64(stage.WordSharePercent-1)
		if best < 0 || ratio < bestRatio {
			best = i
			bestRatio = ratio
		}
	}
	if best < 0 {
		return false
	}
	stages[best].WordSharePercent--
	return true
}

func newDefaultWritingPlanStage(title string) WritingPlanStage {
	return WritingPlanStage{
		ID:               NewID(),
		Title:            title,
		Outline:          WritingPlanDefaultOutline,
		WordSharePercent: WritingPlanDefaultShare,
		Status:           WritingPlanStagePending,
	}
}

// ActiveWritingPlan returns the active enabled writing plan per v0.8.405 §2.2.1:
// the last enabled plan in WritingPlans, falling back to WritingPlan if enabled.
func (p *ProjectPayload) ActiveWritingPlan() *WritingPlan {
	if p == nil {
		return nil
	}
	if len(p.WritingPlans) > 0 {
		for i := range slices.Backward(p.WritingPlans) {
			if p.WritingPlans[i].Enabled {
				return &p.WritingPlans[i]
			}
		}
		return nil
	}
	if p.WritingPlan != nil && p.WritingPlan.Enabled {
		return p.WritingPlan
	}
	return nil
}

// SingleEnabledPlan keeps at most one plan enabled (the last one
// marked enabled), matching v0.8.405 §2.2.2.
func SingleEnabledPlan(plans []WritingPlan, fallback *WritingPlan) []WritingPlan {
	if len(plans) == 0 {
		if fallback == nil {
			return nil
		}
		return []WritingPlan{*ClonePlan(fallback)}
	}
	out := ClonePlans(plans)
	lastEnabled := -1
	for i := range slices.Backward(out) {
		if out[i].Enabled {
			lastEnabled = i
			break
		}
	}
	if lastEnabled < 0 {
		return out
	}
	for i := range out {
		if i != lastEnabled && out[i].Enabled {
			out[i].Enabled = false
		}
	}
	return out
}

// LatestCompletedPlan returns the most recently updated completed plan
// excluding excludeID, used for previous-plan handoff context (§2.4.1).
func LatestCompletedPlan(plans []WritingPlan, excludeID string) *WritingPlan {
	var best *WritingPlan
	for i := range plans {
		cand := &plans[i]
		if excludeID != "" && cand.ID == excludeID {
			continue
		}
		if !cand.IsCompleted() {
			continue
		}
		if best == nil || cand.UpdatedAt.After(best.UpdatedAt.Time) {
			best = cand
		}
	}
	return best
}

// AdvancePlanInList updates the plan matching planID in place: if
// optionalIndex != nil it jumps to that stage index; otherwise it advances by 1.
func AdvancePlanInList(plans []WritingPlan, planID string, optionalIndex *int) ([]WritingPlan, bool) {
	out := ClonePlans(plans)
	for i := range out {
		if out[i].ID != planID {
			continue
		}
		if optionalIndex != nil {
			out[i].SetActiveStage(*optionalIndex)
			return out, true
		}
		if !out[i].AdvanceStage() {
			return out, false
		}
		return out, true
	}
	return out, false
}

// ClonePlan deep-copies a single WritingPlan pointer.
func ClonePlan(src *WritingPlan) *WritingPlan {
	if src == nil {
		return nil
	}
	cp := src.Clone()
	return &cp
}

// ClonePlans deep-copies a slice of WritingPlan values.
func ClonePlans(src []WritingPlan) []WritingPlan {
	return cloneSlice(src, func(p WritingPlan) WritingPlan { return p.Clone() })
}
