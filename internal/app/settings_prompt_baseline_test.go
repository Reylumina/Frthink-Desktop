package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/prompts"
)

func TestBaselineSettingsPromptWorldBuildState(t *testing.T) {
	cases := []struct {
		name     string
		settings models.AppSettings
		want     string
		unwanted string
	}{
		{name: "empty defaults", want: "出厂默认", unwanted: "已自定义"},
		{
			name: "explicit defaults",
			settings: models.AppSettings{
				WorldBuildInstruction:  prompts.WorldBuildInstructionDefault,
				PlotOutlineInstruction: prompts.PlotOutlineInstructionDefault,
				ImitationInstruction:   prompts.ImitationInstructionDefault,
			},
			want: "出厂默认", unwanted: "已自定义",
		},
		{
			name:     "whitespace world build",
			settings: models.AppSettings{WorldBuildInstruction: " \t "},
			want:     "出厂默认", unwanted: "已自定义",
		},
		{
			name:     "custom world build",
			settings: models.AppSettings{WorldBuildInstruction: "自定义世界建立指令"},
			want:     "已自定义", unwanted: "出厂默认",
		},
		{
			name:     "custom plot outline",
			settings: models.AppSettings{PlotOutlineInstruction: "自定义剧情事件提取指令"},
			want:     "已自定义", unwanted: "出厂默认",
		},
		{
			name:     "custom imitation",
			settings: models.AppSettings{ImitationInstruction: "自定义仿写模板提取指令"},
			want:     "已自定义", unwanted: "出厂默认",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tt := renderBaselineSettingsPrompt(t, tc.settings)
			if !tt.HasExactText("世界建立要求") {
				t.Fatalf("prompt overview missing world-build row: %v", tt.Texts())
			}
			if !tt.HasExactText(tc.want) {
				t.Fatalf("rendered texts = %v, want %q", tt.Texts(), tc.want)
			}
			if tt.HasExactText(tc.unwanted) {
				t.Fatalf("rendered texts = %v, must not contain %q", tt.Texts(), tc.unwanted)
			}
		})
	}
}

func renderBaselineSettingsPrompt(t *testing.T, settings models.AppSettings) *ui.Tester {
	t.Helper()
	app := &App{router: ui.NewRouter("/materials/prompts")}
	app.settingsService = newSettings(settings)
	controller := newSettingsController(&settingsPort{
		appLifecycleState: &app.appLifecycleState,
		appSessionState:   &app.appSessionState,
		settingsService:   app.settingsService,
		router:            app.router,
		toast:             app.Toast,
		schedule:          app.scheduleSettingsSave,
		save:              app.saveNow,
		fnReplace:         app.replacePage,
		fnGoBack:          app.goBack,
		fnPush:            app.pushPage,
		fnPageWidth:       app.pageWidth,
		fnContent:         app.contentWidth,
		fnUIFont:          app.uiFontFamily,
	})
	tt := ui.NewTester(func() {
		controller.settingsPromptPage()
	}, 800, 700)
	t.Cleanup(tt.Close)
	t.Cleanup(func() { assertBaselineNoUntrackedReads(t, tt) })
	tt.Frame()
	return tt
}
