package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"frthink/internal/core/models"
	"frthink/internal/core/workflow"
)

func TestEstimateAndRuneWeight(t *testing.T) {
	if got := EstimateText(""); got != 6 {
		t.Fatalf("EstimateText(\"\") = %d, want 6", got)
	}
	if got := EstimateText("你好世界"); got <= 6 {
		t.Fatalf("EstimateText(CJK) = %d, want > 6", got)
	}
	if w := RuneWeight('中'); w != 1.0 {
		t.Fatalf("RuneWeight('中') = %v, want 1.0", w)
	}
	if w := RuneWeight('a'); w != 0.28 {
		t.Fatalf("RuneWeight('a') = %v, want 0.28", w)
	}
	if w := RuneWeight(' '); w != 0.2 {
		t.Fatalf("RuneWeight(' ') = %v, want 0.2", w)
	}

	msgs := []models.LLMMessage{
		models.UserMessage("hello"),
		models.UserMessage("世界"),
	}
	want := EstimateText("hello") + EstimateText("世界")
	if got := EstimateMessages(msgs); got != want {
		t.Fatalf("EstimateMessages = %d, want %d", got, want)
	}
}

func TestMakeBudget(t *testing.T) {
	settings := models.AppSettings{
		InputBudgetTokens:    16000,
		ReservedOutputTokens: 4096,
	}
	budget, err := MakeBudget(settings, "deepseek-chat", 32000)
	if err != nil {
		t.Fatalf("MakeBudget returned error: %v", err)
	}
	if budget.ContextWindow != 32000 {
		t.Fatalf("ContextWindow = %d, want 32000", budget.ContextWindow)
	}
	if budget.ReservedOutput != 4096 {
		t.Fatalf("ReservedOutput = %d, want 4096", budget.ReservedOutput)
	}
	if budget.EffectiveInputBudget != 16000 {
		t.Fatalf("EffectiveInputBudget = %d, want 16000", budget.EffectiveInputBudget)
	}

	_, err = MakeBudget(models.AppSettings{ReservedOutputTokens: 4096}, "test-model", 2048)
	if err == nil {
		t.Fatal("expected error when context window is too small")
	}
}

func TestCheckpointStoreRoundTrip(t *testing.T) {
	type sampleState struct {
		Stage int      `json:"stage"`
		Notes []string `json:"notes"`
	}
	cs := NewCheckpointStore[sampleState](t.TempDir())

	_, ok, err := cs.Load("missing")
	if err != nil || ok {
		t.Fatalf("Load(missing) = ok:%v err:%v, want false, nil", ok, err)
	}

	want := sampleState{Stage: 2, Notes: []string{"a", "b"}}
	if err := cs.Save("job/1", want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, ok, err := cs.Load("job/1")
	if err != nil || !ok {
		t.Fatalf("Load: ok:%v err:%v", ok, err)
	}
	if got.Stage != want.Stage || strings.Join(got.Notes, ",") != "a,b" {
		t.Fatalf("Load = %+v, want %+v", got, want)
	}
	if err := cs.Delete("job/1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	_, ok, err = cs.Load("job/1")
	if err != nil || ok {
		t.Fatalf("Load after Delete = ok:%v err:%v, want false, nil", ok, err)
	}
}

func TestRunResumableStagesAndCancel(t *testing.T) {
	type pipeState struct {
		Log []string
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stages := []Stage[pipeState]{
		{Name: "one", Run: func(_ context.Context, s *pipeState) error {
			s.Log = append(s.Log, "one")
			return nil
		}},
		{Name: "two", Run: func(_ context.Context, s *pipeState) error {
			s.Log = append(s.Log, "two")
			cancel()
			return nil
		}},
		{Name: "three", Run: func(_ context.Context, s *pipeState) error {
			s.Log = append(s.Log, "three")
			return nil
		}},
	}

	var savedNext int
	var state pipeState
	next, err := RunResumableStages(ctx, stages, &state, 0, nil, func(n int, _ pipeState) error {
		savedNext = n
		return nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if next != 2 || savedNext != 2 {
		t.Fatalf("next=%d savedNext=%d, want 2", next, savedNext)
	}
	if strings.Join(state.Log, ",") != "one,two" {
		t.Fatalf("Log = %v, want [one two]", state.Log)
	}

	var reported []string
	next, err = RunResumableStages(context.Background(), stages, &state, next, func(done, total int, name string) {
		reported = append(reported, name)
	}, nil)
	if err != nil {
		t.Fatalf("resume err: %v", err)
	}
	if next != 3 {
		t.Fatalf("resume next = %d, want 3", next)
	}
	if strings.Join(state.Log, ",") != "one,two,three" {
		t.Fatalf("resumed Log = %v, want [one two three]", state.Log)
	}
	if strings.Join(reported, ",") != "three" {
		t.Fatalf("reported = %v, want [three]", reported)
	}
}

func TestPCCoreHostOnlineDistillationAndApplyPatch(t *testing.T) {
	payload := models.WorldRefreshPayload{
		Characters: []models.WorldRefreshCharacter{
			{Name: "林渊", Identity: "北境守夜人"},
		},
		PlotEvents: "林渊推开石门。",
		StyleNotes: "短句推进。",
	}
	rawJSON, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"id":    "chatcmpl-test",
			"model": "test-model",
			"choices": []map[string]any{
				{
					"index":         0,
					"finish_reason": "stop",
					"message": map[string]any{
						"role":    "assistant",
						"content": string(rawJSON),
					},
				},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer srv.Close()

	provider := models.NewProviderSetting(models.ProviderOpenAICompatible)
	provider.BaseURL = srv.URL
	provider.Model = "test-model"
	ai := NewProviderRuntime(nil)

	host := NewPCCoreHost(nil, nil, "test", func() (workflow.DistillConfig, error) {
		return workflow.DistillConfig{
			Provider:             provider,
			APIKey:               "test-key",
			SummaryModel:         "test-model",
			InputBudgetTokens:    16000,
			ReservedOutputTokens: 2048,
			ContextWindowTokens:  32000,
			NewClient:            ai.NewClient,
		}, nil
	})

	patch, err := host.RunDistillation(
		context.Background(),
		"online",
		"",
		"第一章 初遇\n林渊推开石门，寒风迎面而来。",
		&models.DistillationBaseline{SourceID: "book-1", BaselineRevision: 1},
		nil,
		nil,
	)
	if err != nil {
		t.Fatalf("RunDistillation: %v", err)
	}
	world := models.NewWorldBook()
	addedChars, addedEvents := ApplyVerifiedPatch(&world, patch, true)
	if addedChars != 1 || addedEvents != 1 {
		t.Fatalf("ApplyVerifiedPatch = (%d, %d), want (1, 1)", addedChars, addedEvents)
	}
	if len(world.Characters) != 1 || world.Characters[0].Name != "林渊" {
		t.Fatalf("unexpected characters: %+v", world.Characters)
	}
}
