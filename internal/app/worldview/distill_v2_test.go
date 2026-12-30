package worldview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestRenderDistillV2Panel(t *testing.T) {
	inst := "优先提取关键承诺与冲突。"
	facts := []models.WorldEvidenceFact{
		{
			ID:                    "e1",
			Summary:               "林渊立誓守护石桥",
			Quote:                 "林渊在石桥立下誓言。",
			StartCodePoint:        0,
			EndCodePointExclusive: 10,
			StartUTF16:            0,
			EndUTF16Exclusive:     10,
			Verified:              true,
		},
		{
			ID:       "e2",
			Summary:  "未证实传闻",
			Quote:    "虚构引文",
			Verified: false,
			Gap:      true,
			Conflict: true,
		},
	}
	var ranQuick, verified, applied bool
	tt := ui.NewTester(func() {
		RenderDistillV2Panel(DistillV2Props{
			DistillInstruction: &inst,
			Facts:              facts,
			RequestCount:       2,
			MaxRequests:        3,
			StageLabel:         "正在筛选候选",
			HasCheckpoint:      true,
			OnRunQuick:         func() { ranQuick = true },
			OnVerifyFacts:      func() { verified = true },
			OnApplyVerified:    func() { applied = true },
		})
	}, 960, 760)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"证据优先蒸馏 v2",
		"本书蒸馏指令",
		"名额 2/3",
		"正在筛选候选",
		"已核验 1",
		"证据未通过 1",
		"缺口 1",
		"冲突 1",
		"林渊立誓守护石桥",
		"字符 [0, 10) · UTF-16 [0, 10)",
		"继续快速蒸馏",
		"核验证据",
		"应用已核验事实",
	} {
		if !tt.HasText(want) {
			t.Fatalf("RenderDistillV2Panel missing %q; texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("继续快速蒸馏"); err != nil {
		t.Fatalf("click quick distill: %v", err)
	}
	if err := tt.Click("核验证据"); err != nil {
		t.Fatalf("click verify facts: %v", err)
	}
	if err := tt.Click("应用已核验事实"); err != nil {
		t.Fatalf("click apply verified: %v", err)
	}
	if !ranQuick || !verified || !applied {
		t.Fatalf("ranQuick=%v verified=%v applied=%v", ranQuick, verified, applied)
	}
}
