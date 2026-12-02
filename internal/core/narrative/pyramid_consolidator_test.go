package narrative

import (
	"strings"
	"testing"
)

func TestPyramidRollupConsumesAndAppends(t *testing.T) {
	state := NewMaterializedState("n1")
	for index := 0; index < 6; index++ {
		state.Pyramid.RecentSceneCards = append(state.Pyramid.RecentSceneCards, string(rune('A'+index)))
	}
	if !SceneRollupNeeded(state.Pyramid) {
		t.Fatal("scene threshold missed")
	}
	pending := PendingSceneCards(state.Pyramid)
	if len(pending) != 4 || pending[0] != "A" || pending[3] != "D" {
		t.Fatalf("pending = %+v", pending)
	}
	summary := DeterministicRollupSummary(pending, 120)
	patch := SceneRollupPatch(summary, len(pending))
	Apply(PlotNodeDelta{PyramidPatch: &patch}, "n2", &state)
	if len(state.Pyramid.RecentSceneCards) != 2 || state.Pyramid.RecentSceneCards[0] != "E" {
		t.Fatalf("scenes = %+v", state.Pyramid.RecentSceneCards)
	}
	if len(state.Pyramid.ClosedPlotlines) != 1 || !strings.Contains(state.Pyramid.ClosedPlotlines[0], "A；B") {
		t.Fatalf("plotlines = %+v", state.Pyramid.ClosedPlotlines)
	}
}

func TestVolumeRollupAndFallbackLimit(t *testing.T) {
	state := NewMaterializedState("n1")
	for index := 0; index < 10; index++ {
		state.Pyramid.ClosedPlotlines = append(state.Pyramid.ClosedPlotlines, strings.Repeat("段", index+1))
	}
	if !VolumeRollupNeeded(state.Pyramid) {
		t.Fatal("volume threshold missed")
	}
	pending := PendingPlotlines(state.Pyramid)
	if len(pending) != 8 {
		t.Fatalf("pending = %d", len(pending))
	}
	summary := DeterministicRollupSummary(pending, 20)
	if len([]rune(summary)) > 20 || !strings.HasSuffix(summary, "…") {
		t.Fatalf("summary = %q", summary)
	}
	patch := VolumeRollupPatch(summary, len(pending))
	Apply(PlotNodeDelta{PyramidPatch: &patch}, "n2", &state)
	if len(state.Pyramid.ClosedPlotlines) != 2 || len(state.Pyramid.VolumeOneLiners) != 1 {
		t.Fatalf("pyramid = %+v", state.Pyramid)
	}
}

func TestPyramidRollupPrompts(t *testing.T) {
	messages := BuildSceneRollupMessages([]string{"雨夜", "敲门"})
	if len(messages) != 2 || !strings.Contains(messages[1].Content, "1. 雨夜") {
		t.Fatalf("messages = %+v", messages)
	}
	volume := BuildVolumeRollupMessages([]string{"第一卷"})
	if !strings.Contains(volume[1].Content, "1. 第一卷") {
		t.Fatalf("volume = %+v", volume)
	}
}
