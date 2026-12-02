package narrative

import (
	"fmt"
	"sort"
	"strings"

	"frthink/internal/core/models"
)

// DreamingIssueKind is one class of offline memory-audit finding.
type DreamingIssueKind string

const (
	DreamingStaleBelief     DreamingIssueKind = "staleBelief"
	DreamingEntityPageBloat DreamingIssueKind = "entityPageBloat"
	DreamingOverdueThread   DreamingIssueKind = "overdueThread"
	DreamingUngroundedFact  DreamingIssueKind = "ungroundedFact"
)

// DreamingIssueSeverity orders findings high to low.
type DreamingIssueSeverity int

const (
	DreamingSeverityLow    DreamingIssueSeverity = 1
	DreamingSeverityMedium DreamingIssueSeverity = 2
	DreamingSeverityHigh   DreamingIssueSeverity = 3
)

type DreamingFinding struct {
	ID              string                `json:"id"`
	Kind            DreamingIssueKind     `json:"kind"`
	Severity        DreamingIssueSeverity `json:"severity"`
	TargetID        string                `json:"targetID"`
	Title           string                `json:"title"`
	Detail          string                `json:"detail"`
	Anchor          *TextSpanAnchor       `json:"anchor,omitempty"`
	SuggestedAction string                `json:"suggestedAction"`
}

type DreamingAuditReport struct {
	Findings      []DreamingFinding `json:"findings"`
	AuditedNodeID string            `json:"auditedNodeID"`
	AuditedAt     models.Date       `json:"auditedAt"`
	Summary       string            `json:"summary"`
}

const (
	dreamingSummaryLengthLimit     = 400
	dreamingSummaryCompactTarget   = 360
	dreamingHardBoundaryCountLimit = 12
	dreamingActiveFactCountLimit   = 16
	dreamingConflictWarningTrim    = 2
	dreamingReadyThreadAge         = 6
	dreamingPendingThreadAge       = 12
)

// AuditDreaming compares the current materialized state with the branch
// lineage. It is offline and deterministic; manuscriptPages, when supplied,
// are used to detect belief quotes that no longer exist in the body.
func AuditDreaming(graph *StoryGraph, state MaterializedNarrativeState, manuscriptPages []string, now models.Date) (DreamingAuditReport, error) {
	if graph == nil {
		return DreamingAuditReport{}, fmt.Errorf("故事图为空")
	}
	if now.IsZero() {
		now = models.Now()
	}
	headID := graph.HeadNodeID
	lineage, err := graph.Lineage(headID)
	if err != nil {
		return DreamingAuditReport{}, err
	}
	depthByNodeID := make(map[string]int, len(lineage))
	for index, node := range lineage {
		depthByNodeID[node.ID] = index
	}
	headDepth := max(0, len(lineage)-1)

	findings := make([]DreamingFinding, 0, 3)
	findings = append(findings, auditDreamingBeliefs(state, depthByNodeID, manuscriptPages)...)
	findings = append(findings, auditDreamingEntityPages(state)...)
	findings = append(findings, auditDreamingThreads(state, depthByNodeID, headDepth)...)
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Severity != findings[j].Severity {
			return findings[i].Severity > findings[j].Severity
		}
		if findings[i].Kind != findings[j].Kind {
			return findings[i].Kind < findings[j].Kind
		}
		return findings[i].TargetID < findings[j].TargetID
	})
	return DreamingAuditReport{
		Findings: findings, AuditedNodeID: headID, AuditedAt: now,
		Summary: dreamingSummary(findings),
	}, nil
}

func auditDreamingBeliefs(state MaterializedNarrativeState, depthByNodeID map[string]int, manuscriptPages []string) []DreamingFinding {
	findings := make([]DreamingFinding, 0)
	beliefs := make([]EpistemicBelief, 0, len(state.EpistemicBeliefs))
	for _, belief := range state.EpistemicBeliefs {
		beliefs = append(beliefs, belief)
	}
	sort.SliceStable(beliefs, func(i, j int) bool { return beliefs[i].SlotKey() < beliefs[j].SlotKey() })
	for _, belief := range beliefs {
		characterName := belief.CharacterID
		if page, ok := state.EntityPages[belief.CharacterID]; ok && page.Name != "" {
			characterName = page.Name
		}
		beliefDepth := depthByNodeID[belief.UpdatedAtNodeID]
		if latestFact, ok := state.ActiveFacts[belief.SlotKey()]; ok && !latestFact.IsRetracted {
			if factDepth, known := depthByNodeID[latestFact.NodeID]; known && factDepth > beliefDepth &&
				latestFact.Value != belief.BelievedTruth {
				anchor := latestFact.QuoteAnchor
				if anchor == nil {
					anchor = belief.QuoteAnchor
				}
				findings = append(findings, DreamingFinding{
					ID: dreamingID("stale_conflict", belief.SlotKey()), Kind: DreamingStaleBelief,
					Severity: DreamingSeverityHigh, TargetID: belief.SlotKey(),
					Title:  fmt.Sprintf("「%s」认知与最新事实冲突（%s）", characterName, belief.Topic),
					Detail: fmt.Sprintf("认知停留在「%s」，后续正文已确立「%s」。", belief.BelievedTruth, latestFact.Value),
					Anchor: anchor, SuggestedAction: "同步角色认知至最新客观事实",
				})
				continue
			}
		}
		if len(manuscriptPages) > 0 && belief.QuoteAnchor != nil {
			quote := strings.TrimSpace(belief.QuoteAnchor.Quote)
			if quote != "" && !anyPageContains(manuscriptPages, quote) {
				findings = append(findings, DreamingFinding{
					ID: dreamingID("stale_quote", belief.SlotKey()), Kind: DreamingStaleBelief,
					Severity: DreamingSeverityMedium, TargetID: belief.SlotKey(),
					Title:  fmt.Sprintf("「%s」认知引用原文已失效（%s）", characterName, belief.Topic),
					Detail: fmt.Sprintf("原引用片段「%s」在当前正文中已不存在，角色知情状态可能失真。", quote),
					Anchor: belief.QuoteAnchor, SuggestedAction: "人工核对角色当前是否仍持有该认知",
				})
				continue
			}
		}
		if belief.Authority == AuthorityInferred && belief.QuoteAnchor == nil {
			findings = append(findings, DreamingFinding{
				ID: dreamingID("ungrounded_belief", belief.SlotKey()), Kind: DreamingUngroundedFact,
				Severity: DreamingSeverityLow, TargetID: belief.SlotKey(),
				Title:           fmt.Sprintf("「%s」存在缺少原文依据的记录（%s）", characterName, belief.Topic),
				Detail:          fmt.Sprintf("当前记录「%s」缺少正文原文依据。", belief.BelievedTruth),
				SuggestedAction: "确认是否保留该记录或在正文中补充依据",
			})
		}
	}
	return findings
}

func auditDreamingEntityPages(state MaterializedNarrativeState) []DreamingFinding {
	findings := make([]DreamingFinding, 0)
	pages := make([]EntityPage, 0, len(state.EntityPages))
	for _, page := range state.EntityPages {
		pages = append(pages, page)
	}
	sort.SliceStable(pages, func(i, j int) bool { return pages[i].ID < pages[j].ID })
	for _, page := range pages {
		activeFactCount := len(state.FactsFor(page.ID))
		reasons := make([]string, 0)
		if len([]rune(page.Summary)) > dreamingSummaryLengthLimit {
			reasons = append(reasons, fmt.Sprintf("摘要长度 %d 字（超过 %d）",
				len([]rune(page.Summary)), dreamingSummaryLengthLimit))
		}
		if len(page.ConflictWarnings) >= 3 {
			reasons = append(reasons, fmt.Sprintf("积压 %d 条冲突提示", len(page.ConflictWarnings)))
		}
		if hasDuplicateDreamingStrings(page.HardBoundaries) || len(page.HardBoundaries) > dreamingHardBoundaryCountLimit {
			reasons = append(reasons, fmt.Sprintf("行为底线冗余（共 %d 条）", len(page.HardBoundaries)))
		}
		if activeFactCount > dreamingActiveFactCountLimit {
			reasons = append(reasons, fmt.Sprintf("已知事实达到 %d 条（超过 %d）",
				activeFactCount, dreamingActiveFactCountLimit))
		}
		if len(reasons) == 0 {
			continue
		}
		findings = append(findings, DreamingFinding{
			ID: dreamingID("bloat", page.ID), Kind: DreamingEntityPageBloat,
			Severity: DreamingSeverityMedium, TargetID: page.ID,
			Title:           fmt.Sprintf("「%s」档案过长", page.Name),
			Detail:          strings.Join(reasons, "；") + "。",
			SuggestedAction: "精简摘要、合并重复底线并清理旧冲突提示",
		})
	}
	return findings
}

func auditDreamingThreads(state MaterializedNarrativeState, depthByNodeID map[string]int, headDepth int) []DreamingFinding {
	findings := make([]DreamingFinding, 0)
	threads := make([]ProspectiveThread, 0, len(state.Threads))
	for _, thread := range state.Threads {
		if !thread.State.IsTerminal() {
			threads = append(threads, thread)
		}
	}
	sort.SliceStable(threads, func(i, j int) bool { return threads[i].ID < threads[j].ID })
	for _, thread := range threads {
		age := max(0, headDepth-depthByNodeID[thread.PlantedAtNodeID])
		var anchor *TextSpanAnchor
		if len(thread.EvidenceAnchors) > 0 {
			last := thread.EvidenceAnchors[len(thread.EvidenceAnchors)-1]
			anchor = &last
		}
		if thread.IntendedHorizonNodeOffset != nil && age > *thread.IntendedHorizonNodeOffset {
			findings = append(findings, DreamingFinding{
				ID: dreamingID("overdue_horizon", thread.ID), Kind: DreamingOverdueThread,
				Severity: DreamingSeverityHigh, TargetID: thread.ID,
				Title:  fmt.Sprintf("伏笔「%s」已超出预期回收跨度", thread.Goal),
				Detail: fmt.Sprintf("已推进 %d 幕，超过预设跨度（%d 幕）。", age, *thread.IntendedHorizonNodeOffset),
				Anchor: anchor, SuggestedAction: "尽快安排回收，或标记为可回收／放弃",
			})
			continue
		}
		var threshold int
		switch thread.State {
		case ThreadReady:
			threshold = dreamingReadyThreadAge
		case ThreadPending:
			threshold = dreamingPendingThreadAge
		}
		if threshold > 0 && age >= threshold {
			action := "建议在近期章节中安排回收"
			if thread.State == ThreadPending {
				action = "可先标为「可回收」以提示后续呼应"
			}
			findings = append(findings, DreamingFinding{
				ID: dreamingID("overdue_stalled", thread.ID), Kind: DreamingOverdueThread,
				Severity: DreamingSeverityMedium, TargetID: thread.ID,
				Title:  fmt.Sprintf("伏笔「%s」久未推进", thread.Goal),
				Detail: fmt.Sprintf("停留在当前状态已达 %d 幕（建议跨度 %d 幕）。", age, threshold),
				Anchor: anchor, SuggestedAction: action,
			})
		}
	}
	return findings
}

// CleanupDelta applies the safe subset of findings as one delta. Entity bloat
// is compacted, stale beliefs are aligned to the newest fact, and pending
// threads can be promoted to ready. Ungrounded records need a human decision
// and are left untouched.
// cleanupPlan accumulates the corrections one dreaming cleanup pass may apply.
// It holds the graph depth of each node so a stale belief can be told apart from
// one that was written after the fact that overrides it.
type cleanupPlan struct {
	state  MaterializedNarrativeState
	depth  map[string]int
	nodeID string
	now    models.Date

	replacements   map[string]EntityPage
	alignedBeliefs map[string]EpistemicBelief
	threadEvents   map[string]ProspectiveThreadEvent
	cleaned        int
}

// apply carries out one finding. A finding that no longer matches the state is
// skipped without counting, because the state may have moved since the audit.
func (p *cleanupPlan) apply(finding DreamingFinding) {
	switch finding.Kind {
	case DreamingEntityPageBloat:
		p.compactPage(finding)
	case DreamingStaleBelief:
		p.alignStaleBelief(finding)
	case DreamingOverdueThread:
		p.promoteOverdueThread(finding)
	case DreamingUngroundedFact:
		// An ungrounded fact has no correction; the audit only reports it.
	}
}

func (p *cleanupPlan) compactPage(finding DreamingFinding) {
	page, ok := p.replacements[finding.TargetID]
	if !ok {
		page, ok = p.state.EntityPages[finding.TargetID]
	}
	if !ok {
		return
	}
	if compactDreamingEntityPage(&page, p.now) {
		p.replacements[page.ID] = page
		p.cleaned++
	}
}

// alignStaleBelief moves a belief to the value of the newest active fact, but
// only when that fact sits deeper in the lineage than the belief's own write.
func (p *cleanupPlan) alignStaleBelief(finding DreamingFinding) {
	belief, ok := p.state.EpistemicBeliefs[finding.TargetID]
	if !ok {
		return
	}
	latestFact, ok := p.state.ActiveFacts[belief.SlotKey()]
	if !ok || latestFact.IsRetracted || latestFact.Value == belief.BelievedTruth {
		return
	}
	if p.depth[latestFact.NodeID] <= p.depth[belief.UpdatedAtNodeID] {
		return
	}
	authority := belief.Authority
	if latestFact.Authority > authority {
		authority = latestFact.Authority
	}
	anchor := latestFact.QuoteAnchor
	if anchor == nil {
		anchor = belief.QuoteAnchor
	}
	p.alignedBeliefs[belief.SlotKey()] = EpistemicBelief{
		ID: belief.ID, CharacterID: belief.CharacterID, Topic: belief.Topic,
		BelievedTruth: latestFact.Value, KnowsSecret: true, Authority: authority,
		UpdatedAtNodeID: p.nodeID, QuoteAnchor: anchor, UpdatedAt: p.now,
	}
	p.cleaned++
}

func (p *cleanupPlan) promoteOverdueThread(finding DreamingFinding) {
	thread, ok := p.state.Threads[finding.TargetID]
	if !ok || thread.State != ThreadPending {
		return
	}
	if _, exists := p.threadEvents[thread.ID]; exists {
		return
	}
	authority := thread.Authority
	if AuthorityCanon > authority {
		authority = AuthorityCanon
	}
	p.threadEvents[thread.ID] = ProspectiveThreadEvent{
		ID:       p.nodeID + "_thread_" + thread.ID,
		ThreadID: thread.ID, Kind: ThreadPromoteReady, Authority: authority,
		NodeID: p.nodeID, CreatedAt: p.now,
	}
	p.cleaned++
}

func (p *cleanupPlan) empty() bool {
	return len(p.replacements) == 0 && len(p.alignedBeliefs) == 0 && len(p.threadEvents) == 0
}

// assemble turns the corrections into a delta with a stable order, so the same
// state and the same findings always produce the same bytes on disk.
func (p *cleanupPlan) assemble() (PlotNodeDelta, int) {
	delta := PlotNodeDelta{}
	for _, page := range p.replacements {
		delta.EntityPageReplacements = append(delta.EntityPageReplacements, page)
	}
	for _, belief := range p.alignedBeliefs {
		delta.EpistemicBeliefs = append(delta.EpistemicBeliefs, belief)
	}
	for _, event := range p.threadEvents {
		delta.ThreadEvents = append(delta.ThreadEvents, event)
	}
	sort.SliceStable(delta.EntityPageReplacements, func(i, j int) bool {
		return delta.EntityPageReplacements[i].ID < delta.EntityPageReplacements[j].ID
	})
	sort.SliceStable(delta.EpistemicBeliefs, func(i, j int) bool {
		return delta.EpistemicBeliefs[i].SlotKey() < delta.EpistemicBeliefs[j].SlotKey()
	})
	sort.SliceStable(delta.ThreadEvents, func(i, j int) bool {
		return delta.ThreadEvents[i].ThreadID < delta.ThreadEvents[j].ThreadID
	})
	return delta, p.cleaned
}

func CleanupDelta(findings []DreamingFinding, state MaterializedNarrativeState, graph *StoryGraph, nodeID string, now models.Date) (PlotNodeDelta, int) {
	if len(findings) == 0 || graph == nil {
		return PlotNodeDelta{}, 0
	}
	if now.IsZero() {
		now = models.Now()
	}
	if nodeID == "" {
		nodeID = "cleanup_" + models.NewID()
	}
	lineage, err := graph.Lineage(graph.HeadNodeID)
	if err != nil {
		return PlotNodeDelta{}, 0
	}
	plan := &cleanupPlan{
		state:          state,
		depth:          make(map[string]int, len(lineage)),
		nodeID:         nodeID,
		now:            now,
		replacements:   make(map[string]EntityPage),
		alignedBeliefs: make(map[string]EpistemicBelief),
		threadEvents:   make(map[string]ProspectiveThreadEvent),
	}
	for index, node := range lineage {
		plan.depth[node.ID] = index
	}
	for _, finding := range findings {
		plan.apply(finding)
	}
	if plan.empty() {
		return PlotNodeDelta{}, 0
	}
	return plan.assemble()
}

func compactDreamingEntityPage(page *EntityPage, now models.Date) bool {
	changed := false
	if runes := []rune(page.Summary); len(runes) > dreamingSummaryCompactTarget {
		page.Summary = string(runes[:dreamingSummaryCompactTarget])
		changed = true
	}
	boundaries := deduplicateDreamingStrings(page.HardBoundaries)
	if len(boundaries) > dreamingHardBoundaryCountLimit {
		boundaries = boundaries[:dreamingHardBoundaryCountLimit]
	}
	if !sameStrings(boundaries, page.HardBoundaries) {
		page.HardBoundaries = boundaries
		changed = true
	}
	warnings := deduplicateDreamingStrings(page.ConflictWarnings)
	if len(warnings) > dreamingConflictWarningTrim {
		warnings = warnings[len(warnings)-dreamingConflictWarningTrim:]
	}
	if !sameStrings(warnings, page.ConflictWarnings) {
		page.ConflictWarnings = warnings
		changed = true
	}
	if changed {
		page.UpdatedAt = now
	}
	return changed
}

func hasDuplicateDreamingStrings(items []string) bool {
	seen := make(map[string]bool, len(items))
	for _, raw := range items {
		clean := strings.TrimSpace(raw)
		if clean == "" || seen[clean] {
			return true
		}
		seen[clean] = true
	}
	return false
}

func deduplicateDreamingStrings(items []string) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		clean := strings.TrimSpace(raw)
		if clean == "" || seen[clean] {
			continue
		}
		seen[clean] = true
		out = append(out, clean)
	}
	return out
}

func anyPageContains(pages []string, quote string) bool {
	for _, page := range pages {
		if strings.Contains(page, quote) {
			return true
		}
	}
	return false
}

func dreamingID(prefix, key string) string {
	return prefix + "_" + models.ContentHash(key)[:12]
}

func dreamingSummary(findings []DreamingFinding) string {
	if len(findings) == 0 {
		return "核查完成，设定、角色认知与伏笔均无异常。"
	}
	high, medium, low := 0, 0, 0
	for _, finding := range findings {
		switch finding.Severity {
		case DreamingSeverityHigh:
			high++
		case DreamingSeverityMedium:
			medium++
		default:
			low++
		}
	}
	return fmt.Sprintf("发现 %d 项待处理（高 %d / 中 %d / 低 %d）。", len(findings), high, medium, low)
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}
