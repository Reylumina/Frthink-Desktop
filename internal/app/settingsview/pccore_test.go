package settingsview

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRenderPCCoreCardStoppedAndRunning(t *testing.T) {
	rev := ui.NewSignal[uint64](0)
	running := false
	addr := ""
	enabled := false
	port := "19888"
	token := "short"
	var generated, copiedToken, restarted bool
	copiedAddr := ""

	props := PCCoreCardProps{
		Rev:     rev,
		Running: func() (bool, string) { return running, addr },
		BackendLabels: []string{
			"在线蒸馏（当前模型）",
			"本地 PC Core 服务",
		},
		BackendChoice:    func() string { return "本地 PC Core 服务" },
		ShowFallbackNote: func(isRunning bool) bool { return !isRunning },
		Enabled:          func() bool { return enabled },
		OnToggleEnabled:  func(next bool) { enabled = next },
		BindOptions: []PCCoreBindOption{
			{Key: "lan", Label: "局域网 (0.0.0.0)"},
			{Key: "loopback", Label: "仅本机回环 (127.0.0.1)"},
		},
		BindChoice:       func() string { return "局域网 (0.0.0.0)" },
		PortDraft:        &port,
		DefaultPortLabel: "19888",
		Token:            &token,
		MinTokenLen:      32,
		ShowTokenWarning: func() bool { return len(token) < 32 },
		OnGenerateToken:  func() { generated = true },
		OnCopyToken:      func() { copiedToken = true },
		OnApplyRestart:   func() { restarted = true },
		Addresses: func() []PCCoreAddress {
			if !running {
				return nil
			}
			return []PCCoreAddress{
				{Label: "局域网地址", URL: "http://192.168.1.10:19888"},
			}
		},
		OnCopyAddress: func(url string) { copiedAddr = url },
	}

	tt := ui.NewTester(func() {
		RenderPCCoreCard(props)
	}, 960, 720)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"PC Core 联动",
		"未启动",
		"本地服务未运行，重型蒸馏将回退在线模式。",
		"非本机回环监听需要至少 32 位设备令牌。",
		"生成新令牌",
		"复制令牌",
		"应用并重启服务",
	} {
		if !tt.HasText(want) {
			t.Fatalf("stopped PC Core card missing %q; texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("生成新令牌"); err != nil {
		t.Fatalf("click generate: %v", err)
	}
	if err := tt.Click("复制令牌"); err != nil {
		t.Fatalf("click copy token: %v", err)
	}
	if err := tt.Click("应用并重启服务"); err != nil {
		t.Fatalf("click restart: %v", err)
	}
	if !generated || !copiedToken || !restarted {
		t.Fatalf("actions generated=%v copiedToken=%v restarted=%v", generated, copiedToken, restarted)
	}

	running = true
	addr = "127.0.0.1:19888"
	token = "0123456789abcdef0123456789abcdef"
	rev.Set(1)
	tt.Frame()

	for _, want := range []string{"运行中（127.0.0.1:19888）", "局域网地址", "http://192.168.1.10:19888"} {
		if !tt.HasText(want) {
			t.Fatalf("running PC Core card missing %q; texts=%q", want, tt.Texts())
		}
	}
	if tt.HasText("本地服务未运行，重型蒸馏将回退在线模式。") {
		t.Fatalf("fallback note should be hidden when running")
	}
	if tt.HasText("非本机回环监听需要至少 32 位设备令牌。") {
		t.Fatalf("token warning should be hidden when token is long enough")
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("click copy address: %v", err)
	}
	if copiedAddr != "http://192.168.1.10:19888" {
		t.Fatalf("copiedAddr = %q", copiedAddr)
	}
}

func TestRenderDiagnosticsCardAndFormatBytes(t *testing.T) {
	rev := ui.NewSignal[uint64](0)
	count := 3
	var exported, cleared bool
	tt := ui.NewTester(func() {
		RenderDiagnosticsCard(DiagnosticsCardProps{
			Rev:      rev,
			Count:    func() int { return count },
			OnExport: func() { exported = true },
			OnClear: func() {
				cleared = true
				count = 0
				rev.Set(rev.Peek() + 1)
			},
		})
	}, 640, 240)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("任务诊断") || !tt.HasText("3 条") {
		t.Fatalf("diagnostics card texts=%q", tt.Texts())
	}
	if err := tt.Click("导出诊断报告"); err != nil {
		t.Fatalf("click export: %v", err)
	}
	if err := tt.Click("清空记录"); err != nil {
		t.Fatalf("click clear: %v", err)
	}
	tt.Frame()
	if !exported || !cleared || !tt.HasText("0 条") {
		t.Fatalf("exported=%v cleared=%v texts=%q", exported, cleared, tt.Texts())
	}

	cases := []struct {
		bytes int64
		want  string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.0 KB"},
		{1536, "1.5 KB"},
		{2 * 1024 * 1024, "2.0 MB"},
	}
	for _, tc := range cases {
		if got := FormatBytes(tc.bytes); got != tc.want {
			t.Fatalf("FormatBytes(%d) = %q, want %q", tc.bytes, got, tc.want)
		}
	}
}
