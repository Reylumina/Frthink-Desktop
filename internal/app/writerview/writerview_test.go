package writerview

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestStatsHelpersAndCapsuleLabel(t *testing.T) {
	if _, ok := (StatsSnapshot{Reported: false, PromptTokens: 100, CacheReadTokens: 50}).CacheRate(); ok {
		t.Fatal("expected CacheRate false when Reported is false")
	}
	if rate, ok := (StatsSnapshot{Reported: true, PromptTokens: 200, CacheReadTokens: 150}).CacheRate(); !ok || rate != 0.75 {
		t.Fatalf("CacheRate = %v, %v; want 0.75, true", rate, ok)
	}
	if rate, ok := (StatsSnapshot{Reported: true, PromptTokens: 100, CacheReadTokens: 150}).CacheRate(); !ok || rate != 1 {
		t.Fatalf("CacheRate clamp = %v, %v; want 1, true", rate, ok)
	}

	cases := []struct {
		name  string
		stats StatsSnapshot
		want  string
	}{
		{"idle empty", StatsSnapshot{}, "上一轮已结束"},
		{"live empty", StatsSnapshot{Live: true}, "生成中"},
		{"live agent", StatsSnapshot{Live: true, AgentMode: true}, "Agent 生成中"},
		{"finished with metrics", StatsSnapshot{Reported: true, PromptTokens: 100, CacheReadTokens: 80, TPS: 42}, "80%，42 tok/s"},
		{"live with metrics", StatsSnapshot{Live: true, Reported: true, PromptTokens: 100, CacheReadTokens: 50, TPS: 30}, "生成中，50%，30 tok/s"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CapsuleLabel(tc.stats); got != tc.want {
				t.Fatalf("CapsuleLabel() = %q, want %q", got, tc.want)
			}
		})
	}

	if got := RateLabel(0); got != "" {
		t.Fatalf("RateLabel(0) = %q", got)
	}
	if got := RateLabel(28.6); got != "29 tok/s" {
		t.Fatalf("RateLabel(28.6) = %q", got)
	}
	if got := DurationLabel(1250 * time.Millisecond); got != "1.25s" {
		t.Fatalf("DurationLabel(1.25s) = %q", got)
	}
	if got := DurationLabel(12340 * time.Millisecond); got != "12.3s" {
		t.Fatalf("DurationLabel(12.34s) = %q", got)
	}
	if got := TokenLabel(0); got != "" {
		t.Fatalf("TokenLabel(0) = %q", got)
	}
	if got := TokenLabel(1500); got != "1.5k token" {
		t.Fatalf("TokenLabel(1500) = %q", got)
	}
	if got := FormatTokens(850); got != "850" {
		t.Fatalf("FormatTokens(850) = %q", got)
	}
}

func TestRenderChipAndStatsPanel(t *testing.T) {
	closed := false
	stats := StatsSnapshot{
		Model:            "test-model",
		PromptTokens:     2000,
		CompletionTokens: 500,
		CacheReadTokens:  1200,
		Reported:         true,
		TTFT:             820 * time.Millisecond,
		Duration:         4500 * time.Millisecond,
		TPS:              55,
		ContextTokens:    18000,
		ContextBudget:    20000,
		Live:             false,
		Estimated:        true,
	}

	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			Chip(CapsuleLabel(stats), stats.Live)
			StatsPanel(ui.Box(), StatsPanelProps{
				Stats:   stats,
				OnClose: func() { closed = true },
			})
		})
	}, 400, 600)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"60%，55 tok/s",
		"本轮生成",
		"含估算",
		"test-model",
		"55 tok/s",
		"0.82s",
		"4.50s",
		"500 token",
		"2.0k token",
		"缓存命中",
		"60%",
		"上下文占用",
		"90%",
	} {
		if !tt.HasText(want) {
			t.Fatalf("StatsPanel missing %q; texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("收起"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	if !closed {
		t.Fatal("expected OnClose to fire")
	}
}
