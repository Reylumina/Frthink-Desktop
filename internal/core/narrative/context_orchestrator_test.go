package narrative

import (
	"strings"
	"testing"

	"frthink/internal/core/models"
)

func TestEffectiveTailTextStrictAnchor(t *testing.T) {
	text := "😀第一幕。" + strings.Repeat("后文", 10)
	anchor := utf16Length("😀第一幕。")
	causal, cutoff, tail := EffectiveTailText(text, &anchor, TailShort, nil)
	if cutoff == nil || *cutoff != anchor || causal != "😀第一幕。" {
		t.Fatalf("causal=%q cutoff=%v", causal, cutoff)
	}
	if tail != causal || len([]rune(tail)) > 2000 {
		t.Fatalf("tail=%q", tail)
	}
	limit := 2
	_, _, tail = EffectiveTailText(causal, nil, TailShort, &limit)
	if tail != "幕。" {
		t.Fatalf("override tail=%q", tail)
	}
}

func TestQueryConePOVAndRelations(t *testing.T) {
	state := NewMaterializedState("c1")
	pov := NewEntityPage("c1", EntityCharacter, "某人")
	pov.Identity = "守夜人"
	pov.VoiceProfile = "低沉"
	pov.HardBoundaries = []string{"不杀人"}
	state.EntityPages["c1"] = pov
	guard := NewEntityPage("c2", EntityCharacter, "顾沉")
	state.EntityPages["c2"] = guard
	gate := NewEntityPage("l1", EntityLocation, "某门")
	state.EntityPages["l1"] = gate
	state.ActiveFacts["c1\x1frelation"] = WorldFactEvent{
		ID: "f1", EntityID: "c1", Attribute: "relation", Value: "与顾沉对立",
	}
	state.EpistemicBeliefs["c1\x1f密信"] = EpistemicBelief{
		ID: "b1", CharacterID: "c1", Topic: "密信", BelievedTruth: "在城楼", KnowsSecret: true,
	}
	state.EpistemicBeliefs["c2\x1f密信"] = EpistemicBelief{
		ID: "b2", CharacterID: "c2", Topic: "密信", BelievedTruth: "在井里", KnowsSecret: true,
	}
	state.Threads["t1"] = ProspectiveThread{
		ID: "t1", Goal: "交出密信", State: ThreadReady, ActivationCue: "城门关闭",
		RelatedEntityIDs: []string{"c2"},
	}
	state.Pyramid.ClosedPlotlines = []string{"阶段一"}
	state.Pyramid.RecentSceneCards = []string{"雨夜"}
	block, onStage := BuildQueryConeBlock(state, "某人在某门", &pov.ID, []string{"根节点"}, "推进密信")
	if !onStage["c1"] || !onStage["l1"] || onStage["c2"] {
		t.Fatalf("onStage=%v block=%s", onStage, block)
	}
	for _, want := range []string{"守夜人", "某门", "已知[密信]", "顾沉", "交出密信", "根节点", "推进密信", "阶段一", "雨夜"} {
		if !strings.Contains(block, want) {
			t.Fatalf("block missing %q:\n%s", want, block)
		}
	}
	if strings.Contains(block, "在井里") {
		t.Fatalf("POV leaked another character's secret:\n%s", block)
	}
}

func TestQueryConeFallbackCharacters(t *testing.T) {
	state := NewMaterializedState("c1")
	for _, id := range []string{"c1", "c2", "c3"} {
		page := NewEntityPage(id, EntityCharacter, id)
		state.EntityPages[id] = page
	}
	block, onStage := BuildQueryConeBlock(state, "无命中", nil, nil, "")
	if len(onStage) != 3 || !strings.Contains(block, "c1") {
		t.Fatalf("onStage=%v block=%s", onStage, block)
	}
}

func TestMergeConsecutiveNonSystemRoles(t *testing.T) {
	messages := []models.LLMMessage{
		models.SystemMessage("规则"),
		models.UserMessage("甲"),
		models.UserMessage("乙"),
		models.AssistantMessage("丙"),
	}
	merged := MergeConsecutiveNonSystemRoles(messages)
	if len(merged) != 3 || merged[1].Content != "甲\n\n乙" {
		t.Fatalf("merged=%+v", merged)
	}
}
