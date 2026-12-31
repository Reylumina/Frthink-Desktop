package settingsview

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestWorldBuildSectionRendersAllExtractionEditors(t *testing.T) {
	worldInst := "世界设定自定义指令"
	plotInst := "剧情事件自定义指令"
	imitationInst := "仿写模板自定义指令"
	var resetAll, resetPlot, resetImitation bool

	tt := ui.NewTester(func() {
		WorldBuildSection(WorldBuildProps{
			Instruction:            &worldInst,
			PlotOutlineInstruction: &plotInst,
			ImitationInstruction:   &imitationInst,
			OnReset:                func() { resetAll = true },
			OnResetPlotOutline:     func() { resetPlot = true },
			OnResetImitation:       func() { resetImitation = true },
		})
	}, 960, 1400)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"世界设定提取指令",
		"剧情事件提取指令",
		"仿写模板提取指令",
		"恢复出厂值",
		"恢复剧情默认",
		"恢复仿写默认",
	} {
		if !tt.HasText(want) {
			t.Fatalf("WorldBuildSection missing %q; texts=%q", want, tt.Texts())
		}
	}

	if err := tt.Click("恢复剧情默认"); err != nil {
		t.Fatalf("click reset plot: %v", err)
	}
	if err := tt.Click("恢复仿写默认"); err != nil {
		t.Fatalf("click reset imitation: %v", err)
	}
	if err := tt.Click("恢复出厂值"); err != nil {
		t.Fatalf("click reset all: %v", err)
	}
	if !resetPlot || !resetImitation || !resetAll {
		t.Fatalf("resetPlot=%v resetImitation=%v resetAll=%v", resetPlot, resetImitation, resetAll)
	}
}
