package workflow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

type stubLLMClient struct {
	completeFn func(ctx context.Context, req llm.Request) (string, error)
}

func (s *stubLLMClient) Stream(_ context.Context, _ llm.Request) <-chan llm.Event {
	ch := make(chan llm.Event)
	close(ch)
	return ch
}

func (s *stubLLMClient) Complete(ctx context.Context, req llm.Request) (string, error) {
	if s.completeFn != nil {
		return s.completeFn(ctx, req)
	}
	return "", nil
}

func (s *stubLLMClient) CompleteToolCall(_ context.Context, _ llm.Request) ([]models.LLMToolCall, error) {
	return nil, nil
}

func (s *stubLLMClient) ListModels(_ context.Context) ([]string, error) {
	return nil, nil
}

func (s *stubLLMClient) TestConnection(_ context.Context) error {
	return nil
}

func TestStripJSONFenceAndExtractFirstObject(t *testing.T) {
	fenced := "```json\n{\"characters\":[{\"name\":\"林渊\"}]}\n```"
	if got := StripJSONFence(fenced); got != `{"characters":[{"name":"林渊"}]}` {
		t.Fatalf("StripJSONFence() = %q", got)
	}
	if got := StripJSONFence("```json"); got != "" {
		t.Fatalf("StripJSONFence(single line) = %q, want empty", got)
	}

	raw := `说明文字 {"a":"brace } inside","b":{"c":1}} 尾部 {"ignored":true}`
	obj, ok := ExtractFirstJSONObject(raw)
	if !ok || obj != `{"a":"brace } inside","b":{"c":1}}` {
		t.Fatalf("ExtractFirstJSONObject() = (%q, %v)", obj, ok)
	}
	if _, ok := ExtractFirstJSONObject("no json here"); ok {
		t.Fatal("expected false for text without JSON object")
	}
}

func TestIsNoAdditionsAndSHA256Hex(t *testing.T) {
	if !IsNoAdditions("  " + strings.ToLower(prompts.NoAdditionsMarker) + "  ") {
		t.Fatal("expected sentinel marker to match case-insensitively")
	}
	if IsNoAdditions("新增人物林渊") {
		t.Fatal("did not expect normal text to match sentinel")
	}
	if got := SHA256Hex("hello"); len(got) != 64 || got != SHA256Hex("hello") {
		t.Fatalf("unexpected SHA256Hex = %q", got)
	}
}

func TestParseWorldRefresh(t *testing.T) {
	t.Run("no additions sentinel", func(t *testing.T) {
		p, err := ParseWorldRefresh(prompts.NoAdditionsMarker)
		if err != nil || !p.NoAdditions {
			t.Fatalf("ParseWorldRefresh sentinel = (%+v, %v)", p, err)
		}
	})

	t.Run("top-level character array", func(t *testing.T) {
		p, err := ParseWorldRefresh("```json\n[{\"name\":\"苏清\",\"identity\":\"剑修\"}]\n```")
		if err != nil || len(p.Characters) != 1 || p.Characters[0].Name != "苏清" {
			t.Fatalf("ParseWorldRefresh array = (%+v, %v)", p, err)
		}
	})

	t.Run("alias fields and no-additions filtering", func(t *testing.T) {
		raw := `{"characters_list":[{"name":"林渊"}],"styleNotes":"` + prompts.NoAdditionsMarker + `","plotEvents":"推开石门"}`
		p, err := ParseWorldRefresh(raw)
		if err != nil {
			t.Fatalf("ParseWorldRefresh alias err = %v", err)
		}
		if len(p.Characters) != 1 || p.Characters[0].Name != "林渊" {
			t.Fatalf("characters = %+v", p.Characters)
		}
		if p.StyleNotes != "" {
			t.Fatalf("expected sentinel style_notes cleared, got %q", p.StyleNotes)
		}
		if p.PlotEvents != "推开石门" {
			t.Fatalf("plotEvents = %q", p.PlotEvents)
		}
	})

	t.Run("missing expected keys fails", func(t *testing.T) {
		if _, err := ParseWorldRefresh(`{"unrelated":1}`); err == nil {
			t.Fatal("expected error when payload lacks known keys")
		}
	})
}

func TestPlanChunksAndResume(t *testing.T) {
	text := strings.Repeat("林渊行至北境。\n", 300) // 2400 runes
	chunks := PlanChunks(text, 0, 1000, 200)
	if len(chunks) < 3 {
		t.Fatalf("expected at least 3 chunks, got %d", len(chunks))
	}
	if chunks[0].Start != 0 || !strings.HasSuffix(chunks[0].TextFrom(text), "\n") {
		t.Fatalf("first chunk did not break on newline: start=%d end=%d", chunks[0].Start, chunks[0].End)
	}
	if chunks[1].Start != chunks[0].End-200 {
		t.Fatalf("expected 200-rune overlap, got prevEnd=%d nextStart=%d", chunks[0].End, chunks[1].Start)
	}

	resumed := PlanChunks(text, chunks[0].End, 1000, 200)
	if len(resumed) == 0 || resumed[0].Start != chunks[0].End {
		t.Fatalf("resumed chunks = %+v, want start=%d", resumed, chunks[0].End)
	}
	if done := PlanChunks(text, len([]rune(text)), 1000, 200); len(done) != 0 {
		t.Fatalf("expected nil chunks when already at end, got %d", len(done))
	}
}

func TestWindowSize(t *testing.T) {
	size, overlap, err := WindowSize(WindowParams{
		Settings: models.AppSettings{
			InputBudgetTokens:    16000,
			ReservedOutputTokens: 2048,
		},
		ContextWindow: 32000,
		Model:         "gpt-4o",
	})
	if err != nil {
		t.Fatalf("WindowSize() error = %v", err)
	}
	if size < 200 || size > 4000 || overlap <= 0 || overlap >= size/2 {
		t.Fatalf("unexpected 405 window size=%d overlap=%d", size, overlap)
	}

	_, _, err = WindowSize(WindowParams{
		Settings: models.AppSettings{
			InputBudgetTokens:    100,
			ReservedOutputTokens: 50,
		},
		ContextWindow: 100,
		Model:         "gpt-4o",
	})
	if err == nil {
		t.Fatal("expected error for insufficient input budget")
	}
}

func TestRunWorldRefreshLongTextPrefixMode(t *testing.T) {
	longText := strings.Repeat("林渊行至北境雪原。\n", 50000) // 500,000 runes
	world := models.NewWorldBook()
	world.Characters = []models.CharacterCard{{ID: "c1", Name: "林渊", Identity: "剑修"}}
	chunks := PlanChunks(longText, 0, 20000, 100)
	client := &stubLLMClient{
		completeFn: func(_ context.Context, _ llm.Request) (string, error) {
			return `{"characters":[]}`, nil
		},
	}
	res := RunWorldRefreshChunks(WorldRefreshJob{
		Ctx:        t.Context(),
		Client:     client,
		Request:    llm.NewRequest("world-model", nil),
		World:      &world,
		Manuscript: longText,
		Chunks:     chunks,
		TotalRunes: 500000,
	})
	if res.Failure != nil || res.Canceled {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !res.PrefixLimited || res.AnalyzedRunes <= 0 || res.AnalyzedRunes >= 500000 {
		t.Fatalf("expected prefix limited mode, got %+v", res)
	}
	if !strings.Contains(res.StatusNote, "已分析正文前") || !strings.Contains(res.StatusNote, "其余未分析") {
		t.Fatalf("unexpected status note: %q", res.StatusNote)
	}
}

func TestRunWorldRefreshChunks(t *testing.T) {
	text := "第一章\n林渊推开石门。\n苏清在门后等他。"
	chunks := PlanChunks(text, 0, 1000, 200)

	t.Run("success merge and progress", func(t *testing.T) {
		world := models.NewWorldBook()
		var progress []int
		client := &stubLLMClient{
			completeFn: func(_ context.Context, _ llm.Request) (string, error) {
				return `{"characters":[{"name":"林渊","identity":"守夜人"}],"plot_events":"推开石门"}`, nil
			},
		}
		res := RunWorldRefreshChunks(WorldRefreshJob{
			Ctx:        t.Context(),
			Client:     client,
			Request:    llm.NewRequest("test-model", nil),
			World:      &world,
			Manuscript: text,
			Chunks:     chunks,
			TotalRunes: len([]rune(text)),
			SourceHash: SHA256Hex(text),
			OnProgress: func(done, total int) {
				progress = append(progress, done, total)
			},
		})
		if res.Failure != nil || res.Canceled || res.Processed != 1 || res.Added != 1 {
			t.Fatalf("unexpected result = %+v", res)
		}
		if len(world.Characters) != 1 || !world.AnalysisWorldRefreshComplete {
			t.Fatalf("world not updated: chars=%d complete=%v", len(world.Characters), world.AnalysisWorldRefreshComplete)
		}
		if len(progress) != 2 || progress[0] != 1 || progress[1] != 1 {
			t.Fatalf("unexpected progress = %v", progress)
		}
		if got := WorldRefreshSummary(res.Added, res.Updated); !strings.Contains(got, "新增 1 张人物卡") {
			t.Fatalf("WorldRefreshSummary() = %q", got)
		}

		ResetWorldAnalysisState(&world)
		if world.RefreshedUpTo != 0 || world.AnalysisWorldRefreshComplete || len(world.AnalysisSegments) != 0 {
			t.Fatalf("ResetWorldAnalysisState did not clear tracking fields: %+v", world)
		}
	})

	t.Run("canceled context", func(t *testing.T) {
		world := models.NewWorldBook()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		res := RunWorldRefreshChunks(WorldRefreshJob{
			Ctx:        ctx,
			Client:     &stubLLMClient{},
			World:      &world,
			Manuscript: text,
			Chunks:     chunks,
			TotalRunes: len([]rune(text)),
		})
		if !res.Canceled || res.Processed != 0 {
			t.Fatalf("expected canceled result, got %+v", res)
		}
	})

	t.Run("parse error and client error", func(t *testing.T) {
		world := models.NewWorldBook()
		res := RunWorldRefreshChunks(WorldRefreshJob{
			Ctx:        t.Context(),
			Client:     &stubLLMClient{completeFn: func(_ context.Context, _ llm.Request) (string, error) { return "not json", nil }},
			World:      &world,
			Manuscript: text,
			Chunks:     chunks,
			TotalRunes: len([]rune(text)),
		})
		if res.Failure == nil || !strings.Contains(res.Failure.Error(), "解析失败") {
			t.Fatalf("expected parse failure, got %+v", res)
		}

		res = RunWorldRefreshChunks(WorldRefreshJob{
			Ctx:        t.Context(),
			Client:     &stubLLMClient{completeFn: func(_ context.Context, _ llm.Request) (string, error) { return "", errors.New("boom") }},
			World:      &world,
			Manuscript: text,
			Chunks:     chunks,
			TotalRunes: len([]rune(text)),
		})
		if res.Failure == nil || !strings.Contains(res.Failure.Error(), "请求失败") {
			t.Fatalf("expected request failure, got %+v", res)
		}
	})

	t.Run("deduplicates extracted characters via DedupeMessages", func(t *testing.T) {
		world := models.NewWorldBook()
		call := 0
		client := &stubLLMClient{
			completeFn: func(_ context.Context, req llm.Request) (string, error) {
				call++
				if call == 1 {
					return `{"characters":[{"name":"林渊","identity":"剑修"},{"name":"林公子","personality":"沉稳"}]}`, nil
				}
				if !strings.Contains(req.Messages[1].Content, prompts.DedupeCandidatesTitle) {
					t.Fatalf("expected dedupe prompt, got %s", req.Messages[1].Content)
				}
				return `{"groups":[{"candidate_indexes":[0,1],"existing_id":"","canonical_name":"林渊","aliases":["林公子"]}]}`, nil
			},
		}
		res := RunWorldRefreshChunks(WorldRefreshJob{
			Ctx:        t.Context(),
			Client:     client,
			Request:    llm.NewRequest("world-model", nil),
			World:      &world,
			Manuscript: text,
			Chunks:     chunks,
			TotalRunes: len([]rune(text)),
		})
		if res.Failure != nil || call != 2 {
			t.Fatalf("res=%+v calls=%d", res, call)
		}
		if len(world.Characters) != 1 || world.Characters[0].Name != "林渊" {
			t.Fatalf("expected merged single character, got %+v", world.Characters)
		}
		if world.Characters[0].Personality != "沉稳" || len(world.Characters[0].Aliases) == 0 {
			t.Fatalf("merged fields missing: %+v", world.Characters[0])
		}
	})
}
