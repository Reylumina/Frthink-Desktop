package narrative

import "strings"

// SceneTransitionSignal is the model's scene-shift report for one excerpt.
// The commit path uses it to move the body send range and to fold the earlier
// chat turns into a bridge summary.
type SceneTransitionSignal struct {
	Shifted       bool   `json:"shifted"`
	PreviousLayer string `json:"previousLayer"`
	TimeAnchor    string `json:"timeAnchor"`
	NeutralBridge string `json:"neutralBridge"`
}

// ShouldAutoPrune reports whether the shift is strong enough to collapse the
// previous scene's context.
func (s SceneTransitionSignal) ShouldAutoPrune() bool {
	return s.Shifted || (s.PreviousLayer != "" && s.PreviousLayer != "canon_ongoing")
}

// FormattedBridge is the one-line handover stored on the last pruned turn.
func (s SceneTransitionSignal) FormattedBridge() string {
	timeAnchor := strings.TrimSpace(s.TimeAnchor)
	bridge := strings.TrimSpace(s.NeutralBridge)
	if timeAnchor != "" && bridge != "" {
		return "[" + timeAnchor + "] " + bridge
	}
	if bridge == "" {
		return timeAnchor
	}
	return bridge
}

// parseSceneTransition reads the optional scene-shift report. A plain answer
// without the field is normal, not an error.
func (p *deltaParser) parseSceneTransition(object map[string]any) {
	raw, ok := object["scene_transition"].(map[string]any)
	if !ok {
		raw, ok = object["sceneTransition"].(map[string]any)
	}
	if !ok {
		return
	}
	shifted, _ := raw["shifted"].(bool)
	layer := strings.ToLower(firstString(raw, "previous_layer", "previousLayer"))
	if layer == "" {
		layer = "canon_ongoing"
	}
	anchor := firstString(raw, "time_anchor", "timeAnchor")
	bridge := firstString(raw, "neutral_bridge", "neutralBridge")
	if !shifted && layer == "canon_ongoing" && anchor == "" && bridge == "" {
		return
	}
	p.result.SceneTransition = &SceneTransitionSignal{
		Shifted:       shifted,
		PreviousLayer: layer,
		TimeAnchor:    anchor,
		NeutralBridge: bridge,
	}
}
