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

	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = rev.Get()
			var addrs []PCCoreAddress
			if running {
				addrs = []PCCoreAddress{
					{Label: "局域网地址", URL: "http://192.168.1.10:19888"},
				}
			}
			RenderPCCoreCard(PCCoreCardProps{
				Running:     running,
				RunningAddr: addr,
				BackendLabels: []string{
					"在线蒸馏（当前模型）",
					"本地 PC Core 服务",
				},
				BackendChoice:    "本地 PC Core 服务",
				ShowFallbackNote: !running,
				Enabled:          enabled,
				OnToggleEnabled:  func(next bool) { enabled = next },
				BindOptions: []PCCoreBindOption{
					{Key: "lan", Label: "局域网 (0.0.0.0)"},
					{Key: "loopback", Label: "仅本机回环 (127.0.0.1)"},
				},
				BindChoice:       "局域网 (0.0.0.0)",
				PortDraft:        &port,
				DefaultPortLabel: "19888",
				Token:            &token,
				MinTokenLen:      32,
				ShowTokenWarning: len(token) < 32,
				OnGenerateToken:  func() { generated = true },
				OnCopyToken:      func() { copiedToken = true },
				OnApplyRestart:   func() { restarted = true },
				Addresses:        addrs,
				OnCopyAddress:    func(url string) { copiedAddr = url },
			})
		})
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

func TestRenderDiagnosticsCardExpandAndCopyError(t *testing.T) {
	rev := ui.NewSignal[uint64](0)
	expanded := ui.NewSignal(false)
	copied := ""
	events := []DiagnosticItem{
		{
			Timestamp:       1735600000000,
			Operation:       "distill",
			Stage:           "extract",
			Model:           "deepseek-flash",
			Result:          "failed",
			FailureCategory: "timeout",
			ElapsedMs:       1234,
			ErrorDetail:     "context deadline exceeded",
		},
	}
	tt := ui.NewTester(func() {
		RenderDiagnosticsCard(DiagnosticsCardProps{
			Rev:         rev,
			Expanded:    expanded,
			Count:       func() int { return len(events) },
			Events:      func() []DiagnosticItem { return events },
			OnCopyError: func(text string) { copied = text },
		})
	}, 720, 480)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("查看记录") {
		t.Fatalf("expected toggle button '查看记录'; texts=%q", tt.Texts())
	}
	if tt.HasText("context deadline exceeded") {
		t.Fatalf("event detail should be hidden when collapsed; texts=%q", tt.Texts())
	}

	if err := tt.Click("查看记录"); err != nil {
		t.Fatalf("click expand: %v", err)
	}
	tt.Frame()
	for _, want := range []string{"收起记录", "deepseek-flash", "failed", "timeout", "1234 ms", "context deadline exceeded", "复制报错"} {
		if !tt.HasText(want) {
			t.Fatalf("expanded diagnostics card missing %q; texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("复制报错"); err != nil {
		t.Fatalf("click copy error: %v", err)
	}
	if copied != "context deadline exceeded" {
		t.Fatalf("copied = %q, want 'context deadline exceeded'", copied)
	}

	if err := tt.Click("收起记录"); err != nil {
		t.Fatalf("click collapse: %v", err)
	}
	tt.Frame()
	if tt.HasText("context deadline exceeded") {
		t.Fatalf("event detail should be hidden after collapse; texts=%q", tt.Texts())
	}
}

func TestRenderPCCoreCardRemotePairingAndTasks(t *testing.T) {
	remoteURL := "http://192.168.1.20:19888"
	remoteToken := "remote-token"
	var saved, tested, refreshedModels, refreshedTasks bool
	var copiedModel, pausedID, resumedID string

	tt := ui.NewTester(func() {
		RenderPCCoreCard(PCCoreCardProps{
			BackendLabels:         []string{"在线蒸馏（当前模型）"},
			BackendChoice:         "在线蒸馏（当前模型）",
			BindOptions:           []PCCoreBindOption{{Key: "loopback", Label: "仅本机回环 (127.0.0.1)"}},
			BindChoice:            "仅本机回环 (127.0.0.1)",
			RemoteURL:             &remoteURL,
			RemoteToken:           &remoteToken,
			RemoteStatus:          "已连接 v0.5.46",
			RemoteModels:          []string{"core-local/qwen2.5-14b"},
			RemoteTasks:           []RemoteTaskItem{{ID: "abcdef1234567890", Status: "running", Completed: 2, Total: 5}, {ID: "1234567890abcdef", Status: "paused", Completed: 1, Total: 4}},
			OnRemoteSave:          func() { saved = true },
			OnRemoteTest:          func() { tested = true },
			OnRemoteRefreshModels: func() { refreshedModels = true },
			OnRemoteCopyModel:     func(id string) { copiedModel = id },
			OnRemoteRefreshTasks:  func() { refreshedTasks = true },
			OnRemotePauseTask:     func(id string) { pausedID = id },
			OnRemoteResumeTask:    func(id string) { resumedID = id },
		})
	}, 960, 1200)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"连接远端 PC Core",
		"已连接 v0.5.46",
		"保存连接",
		"测试连接",
		"刷新本地模型",
		"刷新托管任务",
		"core-local/qwen2.5-14b",
		"2/5",
		"1/4",
	} {
		if !tt.HasText(want) {
			t.Fatalf("remote PC Core card missing %q; texts=%q", want, tt.Texts())
		}
	}

	for _, btn := range []string{"保存连接", "测试连接", "刷新本地模型", "刷新托管任务", "复制模型", "暂停", "继续"} {
		if err := tt.Click(btn); err != nil {
			t.Fatalf("click %s: %v", btn, err)
		}
	}
	if !saved || !tested || !refreshedModels || !refreshedTasks {
		t.Fatalf("callbacks saved=%v tested=%v models=%v tasks=%v", saved, tested, refreshedModels, refreshedTasks)
	}
	if copiedModel != "core-local/qwen2.5-14b" {
		t.Fatalf("copiedModel=%q", copiedModel)
	}
	if pausedID != "abcdef1234567890" || resumedID != "1234567890abcdef" {
		t.Fatalf("pausedID=%q resumedID=%q", pausedID, resumedID)
	}
}

func TestRenderPCCoreCardRemoteModesAndLANProfiles(t *testing.T) {
	rev := ui.NewSignal[uint64](0)
	mode := "lan"
	lanURL := "http://192.168.1.10:19888"
	tsURL := "http://100.64.0.1:19888"
	relayURL := "https://relay.example.com"
	var added bool
	var selectedID, deletedID string

	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			_ = rev.Get()
			RenderPCCoreCard(PCCoreCardProps{
				BackendLabels:      []string{"在线蒸馏（当前模型）"},
				BackendChoice:      "在线蒸馏（当前模型）",
				BindOptions:        []PCCoreBindOption{{Key: "loopback", Label: "仅本机回环 (127.0.0.1)"}},
				BindChoice:         "仅本机回环 (127.0.0.1)",
				RemoteMode:         mode,
				OnRemoteModeChange: func(next string) { mode = next; rev.Set(rev.Peek() + 1) },
				RemoteURL:          &lanURL,
				RemoteTailscaleURL: &tsURL,
				RemoteRelayURL:     &relayURL,
				RemoteLANProfiles: []RemoteLANProfileItem{
					{ID: "p1", Name: "家里", BaseURL: "http://192.168.1.10:19888", Active: true},
					{ID: "p2", Name: "工作室", BaseURL: "http://192.168.2.20:19888", Active: false},
				},
				OnRemoteAddLAN:    func() { added = true },
				OnRemoteSelectLAN: func(id string) { selectedID = id },
				OnRemoteDeleteLAN: func(id string) { deletedID = id },
			})
		})
	}, 960, 1200)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"局域网", "Tailscale", "中继", "局域网地址组", "添加地址", "家里", "工作室", "选用", "删除地址"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts=%q", want, tt.Texts())
		}
	}
	if err := tt.Click("添加地址"); err != nil {
		t.Fatalf("click 添加地址: %v", err)
	}
	if err := tt.Click("选用"); err != nil {
		t.Fatalf("click 选用: %v", err)
	}
	if err := tt.Click("删除地址"); err != nil {
		t.Fatalf("click 删除地址: %v", err)
	}
	if !added || selectedID != "p2" || deletedID == "" {
		t.Fatalf("added=%v selectedID=%q deletedID=%q", added, selectedID, deletedID)
	}

	if err := tt.Click("Tailscale"); err != nil {
		t.Fatalf("click Tailscale: %v", err)
	}
	tt.Frame()
	if !tt.HasText("Tailscale 地址") {
		t.Fatalf("expected Tailscale 地址; texts=%q", tt.Texts())
	}

	if err := tt.Click("中继"); err != nil {
		t.Fatalf("click 中继: %v", err)
	}
	tt.Frame()
	if !tt.HasText("中继地址") {
		t.Fatalf("expected 中继地址; texts=%q", tt.Texts())
	}
}
