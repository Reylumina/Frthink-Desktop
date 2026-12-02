package narrative

import (
	"testing"

	"frthink/internal/core/models"
)

func TestParseDeltaReadsSceneTransitionSnakeCase(t *testing.T) {
	raw := `{"facts":[],"scene_transition":{"shifted":true,"previous_layer":"canon_closed","time_anchor":"三日后","neutral_bridge":"船已离港。"}}`
	result, err := ParseDelta(raw, "船已离港。", "n1", 0, 0, nil, models.DateFromMillis(1000))
	if err != nil {
		t.Fatal(err)
	}
	signal := result.SceneTransition
	if signal == nil {
		t.Fatal("the scene transition was dropped")
	}
	if !signal.Shifted || signal.PreviousLayer != "canon_closed" {
		t.Fatalf("signal = %+v", signal)
	}
	if !signal.ShouldAutoPrune() {
		t.Fatal("a closed previous scene did not ask for pruning")
	}
	if got := signal.FormattedBridge(); got != "[三日后] 船已离港。" {
		t.Fatalf("bridge = %q", got)
	}
}

func TestParseDeltaReadsSceneTransitionCamelCase(t *testing.T) {
	raw := `{"scene_card":"码头","sceneTransition":{"shifted":false,"previousLayer":"SUBJECTIVE_INSERT","neutralBridge":"他想起旧事。"}}`
	result, err := ParseDelta(raw, "他想起旧事。", "n1", 0, 0, nil, models.DateFromMillis(1000))
	if err != nil {
		t.Fatal(err)
	}
	signal := result.SceneTransition
	if signal == nil {
		t.Fatal("the camelCase report was dropped")
	}
	if signal.PreviousLayer != "subjective_insert" {
		t.Fatalf("layer = %q", signal.PreviousLayer)
	}
	if !signal.ShouldAutoPrune() {
		t.Fatal("a subjective insert did not ask for pruning")
	}
	if got := signal.FormattedBridge(); got != "他想起旧事。" {
		t.Fatalf("bridge = %q", got)
	}
}

func TestParseDeltaWithoutSceneTransitionStaysQuiet(t *testing.T) {
	result, err := ParseDelta(`{"scene_card":"码头"}`, "码头。", "n1", 0, 0, nil, models.DateFromMillis(1000))
	if err != nil {
		t.Fatal(err)
	}
	if result.SceneTransition != nil {
		t.Fatalf("signal = %+v", result.SceneTransition)
	}
	empty := `{"facts":[],"scene_transition":{"shifted":false,"previous_layer":"canon_ongoing"}}`
	result, err = ParseDelta(empty, "码头。", "n1", 0, 0, nil, models.DateFromMillis(1000))
	if err != nil {
		t.Fatal(err)
	}
	if result.SceneTransition != nil {
		t.Fatalf("an empty report became a signal: %+v", result.SceneTransition)
	}
}
