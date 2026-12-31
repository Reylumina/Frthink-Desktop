package settingsview

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestRenderModelRolesCardAllRolesAndWarning(t *testing.T) {
	descriptors := models.AllModelRoles()
	if len(descriptors) != 7 {
		t.Fatalf("len(AllModelRoles()) = %d, want 7", len(descriptors))
	}

	values := make(map[models.ModelRole]*string, len(descriptors))
	rows := make([]ModelRoleRowProps, 0, len(descriptors))
	var changed, reset int
	for _, desc := range descriptors {
		v := ""
		if desc.Role == models.ModelRoleSummary {
			v = "summary-override"
		}
		values[desc.Role] = &v
		rows = append(rows, ModelRoleRowProps{
			Role:            desc.Role,
			Title:           desc.Title,
			UsageSummary:    desc.UsageSummary,
			FallbackSummary: desc.FallbackSummary,
			Value:           &v,
			Resolved:        "fallback-model",
			OnChange:        func() { changed++ },
			OnReset: func() {
				*values[desc.Role] = ""
				reset++
			},
		})
	}

	transID := ""
	tt := ui.NewTester(func() {
		RenderModelRolesCard(ModelRolesCardProps{
			MissingPrimaryWarning: true,
			TranslationProviderID: &transID,
			ProviderIDs:           []string{"", "p1"},
			ProviderLabel: func(id string) string {
				if id == "" {
					return "跟随当前"
				}
				return "主服务商（gpt-5）"
			},
			Roles: rows,
		})
	}, 960, 900)
	t.Cleanup(tt.Close)
	tt.Frame()

	for _, want := range []string{
		"模型分配",
		"请先在设置 → 模型分配中配置模型",
		"翻译服务商",
	} {
		if !tt.HasText(want) {
			t.Fatalf("model roles card missing %q; texts=%q", want, tt.Texts())
		}
	}
	for _, desc := range descriptors {
		if !tt.HasText(desc.Title) {
			t.Fatalf("missing role title %q; texts=%q", desc.Title, tt.Texts())
		}
		if !tt.HasText(desc.UsageSummary) {
			t.Fatalf("missing usage summary %q; texts=%q", desc.UsageSummary, tt.Texts())
		}
		if !tt.HasText(desc.FallbackSummary) {
			t.Fatalf("missing fallback summary %q; texts=%q", desc.FallbackSummary, tt.Texts())
		}
	}

	if err := tt.Click("清空"); err != nil {
		t.Fatalf("click reset: %v", err)
	}
	tt.Frame()
	if reset != 1 {
		t.Fatalf("reset count = %d, want 1", reset)
	}
	if got := *values[models.ModelRoleSummary]; got != "" {
		t.Fatalf("summary override after reset = %q, want empty", got)
	}
	if changed != 0 {
		t.Fatalf("changed count = %d, want 0 (OnReset provided)", changed)
	}
}

func TestRenderModelRolesCardHidesWarningWhenPrimaryConfigured(t *testing.T) {
	primary := "gpt-5"
	tt := ui.NewTester(func() {
		RenderModelRolesCard(ModelRolesCardProps{
			MissingPrimaryWarning: false,
			Roles: []ModelRoleRowProps{
				{
					Role:            models.ModelRolePrimary,
					Title:           "作者模型",
					UsageSummary:    "正文续写",
					FallbackSummary: "回退至默认模型",
					Value:           &primary,
					Resolved:        "fallback-gpt",
				},
			},
		})
	}, 960, 480)
	t.Cleanup(tt.Close)
	tt.Frame()

	if tt.HasText("请先在设置 → 模型分配中配置模型") {
		t.Fatalf("unexpected missing-model warning; texts=%q", tt.Texts())
	}
	if !tt.HasText("作者模型") {
		t.Fatalf("missing primary role row; texts=%q", tt.Texts())
	}
}

func TestRenderModelRolesCardWithModelOptions(t *testing.T) {
	primary := ""
	var changed int
	tt := ui.NewTester(func() {
		RenderModelRolesCard(ModelRolesCardProps{
			ModelOptions: []string{"", "deepseek-flash", "claude-opus-5-5", "deepseek-flash"},
			Roles: []ModelRoleRowProps{
				{
					Role:            models.ModelRolePrimary,
					Title:           "作者模型",
					UsageSummary:    "正文续写",
					FallbackSummary: "回退至默认模型",
					Value:           &primary,
					Resolved:        "fallback-gpt",
					OnChange:        func() { changed++ },
				},
			},
		})
	}, 960, 480)
	t.Cleanup(tt.Close)
	tt.Frame()

	if !tt.HasText("跟随默认（留空回退）") {
		t.Fatalf("expected default dropdown label; texts=%q", tt.Texts())
	}
	if err := tt.Click("跟随默认（留空回退）"); err != nil {
		t.Fatalf("open model select: %v", err)
	}
	tt.Frame()
	if !tt.HasText("deepseek-flash") || !tt.HasText("claude-opus-5-5") {
		t.Fatalf("expected dropdown options; texts=%q", tt.Texts())
	}
	if err := tt.Click("claude-opus-5-5"); err != nil {
		t.Fatalf("select model option: %v", err)
	}
	tt.Frame()
	if primary != "claude-opus-5-5" || changed != 1 {
		t.Fatalf("primary=%q changed=%d, want (claude-opus-5-5, 1)", primary, changed)
	}
}
