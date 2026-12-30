package app

import (
	"math"
	"strings"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/llm"
	"frthink/internal/core/models"
)

// The storage page keeps the lifetime figure and the current request as one
// visual: a tile per series for input, output and context, and a context meter
// with its budget.
func TestStoragePageVisualizesTokenUse(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.settings.TokenUsageTotal = 1248570
	a.session.lastGeneration = generationStats{
		PromptTokens: 12400, CompletionTokens: 820,
		ContextTokens: 12400, ContextBudget: 64000, Reported: true,
	}
	a.router.Replace(settingsRoute(settingsTabStorage))
	settlePage(tt)
	for _, want := range []string{"124.9 万", "用量概览", "上一次请求", "输入", "输出", "上下文"} {
		if !tt.HasText(want) {
			t.Fatalf("storage page is missing %q: %q", want, tt.Texts())
		}
	}
	if !tt.HasText("重新计算") {
		t.Fatalf("storage page lost the recalculate action: %q", tt.Texts())
	}
}

// Cache hits and misses form one breakdown: the ring carries the hit arc in
// the cache-hit color, the miss arc beside it, and the legend aligns both
// shares with the request count.
func TestStoragePageVisualizesTokenUseCacheBreakdown(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.settings.GlobalPromptCacheHitTokens = 800000
	a.settings.GlobalPromptCacheMissTokens = 200000
	a.settings.GlobalCacheMetricsRequests = 3
	a.router.Replace(settingsRoute(settingsTabStorage))
	settlePage(tt)

	for _, want := range []string{
		"KV Cache 命中 / 未命中", "缓存命中", "命中", "未命中",
		"80.0 万", "20.0 万", "80%", "20%", "3 次请求",
	} {
		if !tt.HasText(want) {
			t.Fatalf("cache breakdown is missing %q: %q", want, tt.Texts())
		}
	}

	// The right side of the ring is the hit arc and its upper-left side is the
	// miss arc; sampling both proves the donut is painted, not just labelled.
	rate, ok := tt.Find("80%")
	if !ok {
		t.Fatalf("the ring's hit-rate label is missing: %q", tt.Texts())
	}
	caption, ok := tt.Find("缓存命中")
	if !ok {
		t.Fatalf("the ring's caption is missing: %q", tt.Texts())
	}
	cx := rate.X + rate.W/2
	cy := (rate.Y + rate.H/2 + caption.Y + caption.H/2) / 2
	outer := cacheRingSize/2 - cacheRingInset
	middle := (outer + outer*cacheRingInner) / 2
	img := tt.Image()
	pal := deskPalette(a.themes.cachedTheme)
	for _, sample := range []struct {
		name  string
		angle float64
		want  style.Color
	}{
		{"hit", math.Pi / 2, cacheHitColor(pal)},
		{"miss", math.Pi * 1.84, pal.ChartInput},
	} {
		sx := int(math.Round(float64(cx + middle*float32(math.Sin(sample.angle)))))
		sy := int(math.Round(float64(cy - middle*float32(math.Cos(sample.angle)))))
		got := img.RGBAAt(sx, sy)
		if max(got.R, sample.want.R)-min(got.R, sample.want.R) > 6 ||
			max(got.G, sample.want.G)-min(got.G, sample.want.G) > 6 ||
			max(got.B, sample.want.B)-min(got.B, sample.want.B) > 6 {
			t.Fatalf("%s ring at (%d,%d) = %v, want %v", sample.name, sx, sy, got, sample.want)
		}
	}
}

// With no recorded usage the card explains how to populate it instead of
// drawing an empty ring or a last-request grid.
func TestStoragePageVisualizesTokenUseEmptyState(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.router.Replace(settingsRoute(settingsTabStorage))
	settlePage(tt)

	if !tt.HasText("在码字机里完成一次回复后，这里会显示本次会话的用量。") {
		t.Fatalf("empty usage hint is missing: %q", tt.Texts())
	}
	if tt.HasText("KV Cache 命中 / 未命中") || tt.HasText("上一次请求") {
		t.Fatalf("empty usage card shows populated sections: %q", tt.Texts())
	}
}

// Hovering the turn chart swaps the header for a one-turn readout while the
// count stays at the end of the row.
func TestSessionTurnUsageChartHoverReadout(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	first := models.NewChatMessage(models.RoleAssistant, strings.Repeat("正文", 20))
	first.SetReasoning(strings.Repeat("思考", 8), 0)
	second := models.NewChatMessage(models.RoleAssistant, strings.Repeat("正文", 40))
	second.SetReasoning(strings.Repeat("思考", 16), 0)
	a.session.Payload.Messages = append(a.session.Payload.Messages, first, second)
	a.settings.TokenUsageTotal = 5000
	a.router.Replace(settingsRoute(settingsTabStorage))
	settlePage(tt)

	const title = "本对话各轮输出（估算）"
	for _, want := range []string{title, "2 轮", "正文", "思考"} {
		if !tt.HasText(want) {
			t.Fatalf("turn chart is missing %q: %q", want, tt.Texts())
		}
	}
	heading, ok := tt.Find(title)
	if !ok {
		t.Fatalf("turn chart title is missing: %q", tt.Texts())
	}
	zero, ok := tt.Find("0")
	if !ok {
		t.Fatalf("turn axis zero label is missing: %q", tt.Texts())
	}
	badge, ok := tt.Find("2 轮")
	if !ok {
		t.Fatalf("turn count is missing: %q", tt.Texts())
	}
	plotTop := heading.Y + heading.H + Space4
	plotLeft := zero.X + zero.W + Space2
	plotRight := badge.X + badge.W
	tt.MoveTo(ui.Point{X: (plotLeft + plotRight) / 2, Y: plotTop + turnChartHeight/2})
	tt.Frame()

	if tt.HasText(title) {
		t.Fatalf("chart header did not switch to the hover readout: %q", tt.Texts())
	}
	if !tt.HasText("· 正文") || !tt.HasText("· 思考") || !tt.HasText("2 轮") {
		t.Fatalf("hover readout is missing its series split: %q", tt.Texts())
	}
}

// The card shows the newest 16 replies. The scan walks backwards and stops,
// so a long conversation does not estimate every turn on every frame.
func TestSessionTurnUsageKeepsTheNewestSixteenReplies(t *testing.T) {
	s := &Session{}
	for i := range 40 {
		s.Payload.Messages = append(s.Payload.Messages,
			models.NewChatMessage(models.RoleAssistant, strings.Repeat("字", i+1)))
	}
	bars := sessionTurnUsage(s)
	if len(bars) != 16 {
		t.Fatalf("bars = %d, want 16", len(bars))
	}
	if want := llm.Estimate(strings.Repeat("字", 25)); bars[0].body != want {
		t.Fatalf("first bar = %d, want the 25-rune reply %d", bars[0].body, want)
	}
	if want := llm.Estimate(strings.Repeat("字", 40)); bars[15].body != want {
		t.Fatalf("last bar = %d, want the 40-rune reply %d", bars[15].body, want)
	}

	s.usageFloor = 30
	if bars := sessionTurnUsage(s); len(bars) != 10 {
		t.Fatalf("bars after the floor = %d, want 10", len(bars))
	}
}
