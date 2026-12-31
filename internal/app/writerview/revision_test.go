package writerview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/revision"
)

func TestRenderRevisionDialogInteractions(t *testing.T) {
	var selectedMode revision.Mode
	started := false
	toggledID := ""
	applied := false
	closed := false

	res := &revision.Result{
		Sentences: revision.Split("他不由得握紧了刀柄。这一切都在命运的齿轮里。"),
		Diff: []revision.DiffEntry{
			{
				SentenceID: "S1",
				Action:     revision.ActionReplace,
				Original:   "他不由得握紧了刀柄。",
				Revised:    "他握紧了刀柄。",
				Reason:     "去套话",
				Selected:   true,
			},
			{
				SentenceID: "S2",
				Action:     revision.ActionDelete,
				Original:   "这一切都在命运的齿轮里。",
				Reason:     "空泛升华",
				Selected:   true,
			},
		},
		Issues: []revision.Issue{
			{Code: "duplicate_sentence", SentenceID: "S1", Message: "同一句存在重复建议，已保留首条"},
		},
		CheckpointNotice: "（已忽略 1 条无效建议）",
	}

	instrSig := ui.NewSignal("")
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			panel := ui.Column()
			RenderRevisionDialog(panel, RevisionDialogProps{
				Mode:           revision.ModeStyle,
				InstructionSig: instrSig,
				Result:         res,
				SelectedOps:    map[string]bool{"S1": true, "S2": true},
				OnSelectMode:   func(m revision.Mode) { selectedMode = m },
				OnStart:        func() { started = true },
				OnToggleOp:     func(id string) { toggledID = id },
				OnApply:        func() { applied = true },
				OnClose:        func() { closed = true },
			})
		})
	}, 760, 760)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{"气泡自修改", "文风自修改", "结构自修改", "开始自修改", "S1 · 替换", "S2 · 删除", "应用 2 处修改（生成新版本）"} {
		if !tt.HasText(want) {
			t.Fatalf("dialog missing %q; texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("结构自修改"); err != nil {
		t.Fatalf("click structure mode: %v", err)
	}
	if selectedMode != revision.ModeStructure {
		t.Fatalf("expected ModeStructure, got %q", selectedMode)
	}
	if err := tt.Click("开始自修改"); err != nil {
		t.Fatalf("click start: %v", err)
	}
	if !started {
		t.Fatal("expected OnStart fired")
	}
	if err := tt.Click("S1"); err != nil {
		t.Fatalf("click S1 diff card: %v", err)
	}
	if toggledID != "S1" {
		t.Fatalf("expected OnToggleOp(S1), got %q", toggledID)
	}
	if err := tt.Click("应用 2 处修改（生成新版本）"); err != nil {
		t.Fatalf("click apply: %v", err)
	}
	if !applied {
		t.Fatal("expected OnApply fired")
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	if !closed {
		t.Fatal("expected OnClose fired")
	}
}

func TestRenderRevisionBackgroundHint(t *testing.T) {
	opened := false
	tt := ui.NewTester(func() {
		ui.Row().Children(func() {
			RenderRevisionBackgroundHint(1, 3, "处理中", func() {
				opened = true
			})
		})
	}, 520, 120)
	t.Cleanup(tt.Close)
	tt.Frame()

	const want = "自修改已在后台运行 (2/3) · 查看"
	if !tt.HasText(want) {
		t.Fatalf("background hint missing %q; texts=%q", want, tt.Texts())
	}
	if err := tt.Click(want); err != nil {
		t.Fatalf("click background hint: %v", err)
	}
	if !opened {
		t.Fatal("expected onOpen callback fired")
	}
}
