package usagechart_test

import (
	"math"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/usagechart"
	"frthink/internal/design"
)

func assertReactiveClean(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if got := tt.Untracked(); len(got) > 0 {
		t.Fatalf("untracked signal reads: %v", got)
	}
	if got := tt.StaticEffects(); len(got) > 0 {
		t.Fatalf("static effects: %v", got)
	}
}

func TestEmptyStateRendersHintAndStaysReactiveClean(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(480), style.Padding(design.Space4)).Children(func() {
			usagechart.EmptyState("本次会话还没有用量", "在码字机里完成一次回复后，这里会显示本次会话的用量。")
		})
	}, 560, 360)
	tt.Frame()

	for _, want := range []string{
		"本次会话还没有用量",
		"在码字机里完成一次回复后，这里会显示本次会话的用量。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("empty state is missing %q: %q", want, tt.Texts())
		}
	}
	assertReactiveClean(t, tt)
}

func TestEmptyChartDataDrawsNothing(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			usagechart.CacheBreakdown(0, 0, 0, 0)
			usagechart.TurnUsageChart(nil, 0)
			usagechart.ContextMeter(0, 0)
		})
	}, 520, 360)
	tt.Frame()

	if texts := tt.Texts(); len(texts) > 0 {
		t.Fatalf("empty chart data rendered text: %q", texts)
	}
	assertReactiveClean(t, tt)
}

func TestCacheBreakdownDrawsHitRingAndLegend(t *testing.T) {
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Width(520), style.Padding(design.Space4)).Children(func() {
			usagechart.CacheBreakdown(800000, 200000, 3, 1000000)
		})
	}, 600, 360)
	tt.SetDark(false)
	tt.Frame()

	for _, want := range []string{
		"KV Cache 命中 / 未命中", "3 次请求", "80%", "缓存命中",
		"命中", "未命中", "80.0 万", "20.0 万", "20%",
	} {
		if !tt.HasText(want) {
			t.Fatalf("cache breakdown is missing %q: %q", want, tt.Texts())
		}
	}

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
	outer := usagechart.CacheRingSize/2 - usagechart.CacheRingInset
	middle := (outer + outer*usagechart.CacheRingInner) / 2
	img := tt.Image()
	pal := design.Light()
	for _, sample := range []struct {
		name  string
		angle float64
		want  style.Color
	}{
		{"hit", math.Pi / 2, usagechart.CacheHitColor(pal)},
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
	assertReactiveClean(t, tt)
}

func TestTurnUsageChartDrawsBarsAndHoverReadout(t *testing.T) {
	bars := []usagechart.TurnBar{
		{Body: 156, Reasoning: 71},
		{Body: 300, Reasoning: 120},
	}
	total := usagechart.TurnUsageTotal(bars)
	tt := ui.NewTester(func() {
		ui.Column().Style(
			style.Width(520),
			style.Padding(design.Space4),
			style.Gap(design.Space4),
		).Children(func() {
			usagechart.TurnUsageChart(bars, total)
		})
	}, 600, 360)
	tt.Frame()

	const title = "本对话各轮输出（估算）"
	for _, want := range []string{
		title, "2 轮", "500", "250", "0", "1", "2",
		"正文", "思考", "456", "191", "70%", "30%",
	} {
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
	plotTop := heading.Y + heading.H + design.Space4
	plotLeft := zero.X + zero.W + design.Space2
	plotRight := badge.X + badge.W
	tt.MoveTo(ui.Point{X: (plotLeft + plotRight) / 2, Y: plotTop + usagechart.TurnChartHeight/2})
	tt.Frame()

	if tt.HasText(title) {
		t.Fatalf("chart header did not switch to the hover readout: %q", tt.Texts())
	}
	if !tt.HasText("第 2 轮 · 正文 300 · 思考 120") {
		t.Fatalf("hover readout is missing its series split: %q", tt.Texts())
	}
	if !tt.HasText("2 轮") {
		t.Fatalf("hover readout dropped the turn count: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)
}

func TestTurnUsageCeilingKeepsEvenMidpoint(t *testing.T) {
	for _, tc := range []struct {
		name string
		bars []usagechart.TurnBar
		want int
	}{
		{"empty", nil, 2},
		{"small", []usagechart.TurnBar{{Body: 1}}, 2},
		{"round", []usagechart.TurnBar{{Body: 120, Reasoning: 80}}, 200},
		{"odd-rounded", []usagechart.TurnBar{{Body: 300, Reasoning: 120}}, 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := usagechart.TurnUsageCeiling(tc.bars)
			if got != tc.want {
				t.Fatalf("ceiling = %d, want %d", got, tc.want)
			}
			if got%2 != 0 {
				t.Fatalf("ceiling = %d is odd; midpoint %d would not round", got, got/2)
			}
		})
	}
}
