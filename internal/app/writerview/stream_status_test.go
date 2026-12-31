package writerview

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRenderRecoveryBanner(t *testing.T) {
	notice := "连接中断，正在恢复（2/5） · 等待 1s"
	tt := ui.NewTester(func() {
		RenderRecoveryBanner(notice)
	}, 640, 120)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText(notice) {
		t.Fatalf("recovery banner missing %q; texts=%q", notice, tt.Texts())
	}
}

func TestRenderFaultBannerCauseChainAndActions(t *testing.T) {
	var retried, dismissed bool
	var copied string
	tt := ui.NewTester(func() {
		RenderFaultBanner(FaultBannerProps{
			Category:    "network",
			Summary:     "网络连接中断",
			Detail:      "stream read failed",
			CauseChain:  "stream read failed → EOF",
			OnRetry:     func() { retried = true },
			OnCopyError: func(detail string) { copied = detail },
			OnDismiss:   func() { dismissed = true },
		})
	}, 720, 260)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"网络中断", "网络连接中断", "stream read failed", "查看原因链", "复制报错", "重试", "关闭"} {
		if !tt.HasText(want) {
			t.Fatalf("fault banner missing %q; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText("stream read failed → EOF") {
		t.Fatalf("cause chain should start collapsed; texts=%q", tt.Texts())
	}

	if err := tt.Click("查看原因链"); err != nil {
		t.Fatalf("click expand cause chain: %v", err)
	}
	tt.Frame()
	if !tt.HasText("stream read failed → EOF") || !tt.HasText("收起原因链") {
		t.Fatalf("cause chain did not expand; texts=%q", tt.Texts())
	}

	if err := tt.Click("收起原因链"); err != nil {
		t.Fatalf("click collapse cause chain: %v", err)
	}
	tt.Frame()
	if tt.HasText("stream read failed → EOF") {
		t.Fatalf("cause chain did not collapse; texts=%q", tt.Texts())
	}

	if err := tt.Click("复制报错"); err != nil {
		t.Fatalf("click copy error: %v", err)
	}
	if copied == "" {
		t.Fatal("expected OnCopyError to receive error detail")
	}
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("click retry: %v", err)
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click dismiss: %v", err)
	}
	if !retried || !dismissed {
		t.Fatalf("actions retried=%v dismissed=%v", retried, dismissed)
	}
}

func TestRenderFaultBannerHidesCauseToggleWhenEqualToDetail(t *testing.T) {
	tt := ui.NewTester(func() {
		RenderFaultBanner(FaultBannerProps{
			Category:   "timeout",
			Summary:    "请求超时",
			Detail:     "context deadline exceeded",
			CauseChain: "context deadline exceeded",
		})
	}, 720, 200)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("请求超时") {
		t.Fatalf("missing timeout category badge; texts=%q", tt.Texts())
	}
	if tt.HasText("查看原因链") {
		t.Fatalf("cause toggle should be hidden when CauseChain == Detail; texts=%q", tt.Texts())
	}
}

func TestFaultCategoryLabelMapsAllTaxonomyCategories(t *testing.T) {
	cases := map[string]string{
		"CONTEXT_LIMIT":  "上下文超限",
		"context_length": "上下文超限",
		"INCOMPLETE":     "响应未完成",
		"SAVE":           "保存失败",
		"UNKNOWN":        "未知错误",
		"TIMEOUT":        "请求超时",
		"NETWORK":        "网络中断",
		"AUTH":           "鉴权失败",
		"RATE_LIMIT":     "频率受限",
		"BAD_REQUEST":    "请求无效",
		"PROVIDER":       "服务异常",
	}
	for in, want := range cases {
		if got := faultCategoryLabel(in); got != want {
			t.Errorf("faultCategoryLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
