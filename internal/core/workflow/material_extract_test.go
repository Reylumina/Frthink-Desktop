package workflow

import (
	"context"
	"strings"
	"testing"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

func TestRunMaterialExtractPlot(t *testing.T) {
	world := models.NewWorldBook()
	world.PlotOutline = "原始梗概不可覆盖"
	manuscript := "第一章\n林渊在石桥遇到苏清，二人结伴北行。"
	calls := 0
	client := &stubLLMClient{
		completeFn: func(_ context.Context, req llm.Request) (string, error) {
			calls++
			if req.Temperature != MaterialExtractTemperature {
				t.Fatalf("temperature = %v, want %v", req.Temperature, MaterialExtractTemperature)
			}
			if !strings.Contains(req.Messages[0].Content, "只提取重要转折") {
				t.Fatalf("missing plot instruction in system prompt: %s", req.Messages[0].Content)
			}
			return `[{"title":"石桥初遇","scene":"石桥","characters":["林渊","苏清"],"cause":"赴北境","development":"交谈","consequence":"结伴"}]`, nil
		},
	}

	res := RunMaterialExtract(MaterialExtractJob{
		Ctx:         t.Context(),
		Client:      client,
		Request:     llm.NewRequest("world-m", nil),
		Mode:        MaterialExtractPlot,
		World:       &world,
		Manuscript:  manuscript,
		Instruction: "只提取重要转折",
	})
	if res.Failure != nil || res.AddedEvents != 1 || res.Processed != 1 || calls != 1 {
		t.Fatalf("unexpected res=%+v calls=%d", res, calls)
	}
	if world.PlotOutline != "原始梗概不可覆盖" {
		t.Fatalf("world.PlotOutline was overwritten: %q", world.PlotOutline)
	}
	if len(world.MaterialChunkHashes) != 1 || world.MaterialSourceProgress[string(MaterialExtractPlot)].ProcessedUTF16 <= 0 {
		t.Fatalf("material progress not recorded: hashes=%v progress=%v", world.MaterialChunkHashes, world.MaterialSourceProgress)
	}

	// Second run with same manuscript and instruction skips cached chunk.
	res2 := RunMaterialExtract(MaterialExtractJob{
		Ctx:         t.Context(),
		Client:      client,
		Request:     llm.NewRequest("world-m", nil),
		Mode:        MaterialExtractPlot,
		World:       &world,
		Manuscript:  manuscript,
		Instruction: "只提取重要转折",
	})
	if res2.Skipped != 1 || res2.Processed != 0 || calls != 1 {
		t.Fatalf("expected cached chunk skipped: res2=%+v calls=%d", res2, calls)
	}
}

func TestRunMaterialExtractImitation(t *testing.T) {
	world := models.NewWorldBook()
	world.StyleTemplate = "保持第三人称限知视角"
	manuscript := "夜风掠过屋檐，他没有回头。"
	client := &stubLLMClient{
		completeFn: func(_ context.Context, req llm.Request) (string, error) {
			if !strings.Contains(req.Messages[0].Content, "注重景物克制") {
				t.Fatalf("missing imitation instruction: %s", req.Messages[0].Content)
			}
			return "保持第三人称限知视角\n以环境动作收束情绪\n" + prompts.NoAdditionsMarker, nil
		},
	}

	res := RunMaterialExtract(MaterialExtractJob{
		Ctx:         t.Context(),
		Client:      client,
		Request:     llm.NewRequest("world-m", nil),
		Mode:        MaterialExtractImitation,
		World:       &world,
		Manuscript:  manuscript,
		Instruction: "注重景物克制",
	})
	if res.Failure != nil || res.AddedRules != 1 {
		t.Fatalf("unexpected res=%+v", res)
	}
	if got := world.StyleTemplate; got != "保持第三人称限知视角\n以环境动作收束情绪" {
		t.Fatalf("StyleTemplate = %q", got)
	}
}
