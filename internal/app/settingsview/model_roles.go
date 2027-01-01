package settingsview

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/design"
	"frthink/internal/kit"
)

// ModelRoleRowProps configures one logical model role row inside the
// Android v0.8.405 model allocation card.
type ModelRoleRowProps struct {
	Role            models.ModelRole
	Title           string
	UsageSummary    string
	FallbackSummary string
	Value           *string
	Resolved        string
	Actions         ModelRolesActions
}

// ModelRolesCardProps configures the 405 seven-role model allocation card.
type ModelRolesCardProps struct {
	MissingPrimaryWarning bool
	TranslationProviderID *string
	ProviderIDs           []string
	ModelOptions          []string
	Actions               ModelRolesActions
	Roles                 []ModelRoleRowProps
}

// RenderModelRolesCard renders the Android v0.8.405 "模型分配" card covering
// all seven logical model roles alongside the translation provider selector.
func RenderModelRolesCard(props ModelRolesCardProps) {
	options := normalizedModelOptions(props.ModelOptions)
	ModuleCard(ModuleHead{
		Title: "模型分配",
		Hint:  "按创作任务为七个模型角色指定专用模型；留空时自动沿回退链选择。",
	}, func() {
		if props.MissingPrimaryWarning {
			renderMissingModelWarning()
		}
		if props.TranslationProviderID != nil {
			renderTranslationProviderRow(props)
		}
		ui.Column().Style(style.Width(style.Fill), style.Gap(design.Space2)).Children(func() {
			for _, role := range props.Roles {
				renderModelRoleRow(role, options)
			}
		})
	})
}

func normalizedModelOptions(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(raw)+1)
	out := make([]string, 0, len(raw)+1)
	seen[""] = struct{}{}
	out = append(out, "")
	for _, item := range raw {
		name := strings.TrimSpace(item)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}

func renderMissingModelWarning() {
	c := ui.Current()
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusTight),
		style.Gap(design.Space2),
		style.Align(style.Center),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Warning.Alpha(0.10)),
				style.BorderWidth(1),
				style.BorderColor(p.Warning.Alpha(0.28)),
			)
		}),
	).Role(ui.RoleStatus).Children(func() {
		kit.StatusDot(kit.StatusWarning)
		ui.Text("请先在设置 → 模型分配中配置模型").Style(
			style.FontSize(design.TypeSmallSize),
			style.FontWeight(500),
			kit.DeskStyle(c, func(p design.Palette) style.Attr {
				return style.TextColor(p.Warning)
			}),
		)
	})
}

func renderTranslationProviderRow(props ModelRolesCardProps) {
	c := ui.Current()
	labelFor := func(id string) string {
		if props.Actions != nil {
			return props.Actions.ProviderLabel(id)
		}
		if id == "" {
			return "跟随当前"
		}
		return id
	}
	ui.Row().Style(kit.FormRowStyle).Children(func() {
		ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
			ui.Text("翻译服务商").Style(
				style.FontSize(design.TypeUISize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
			)
			ui.Text("指定用于翻译任务的默认服务商，未填写翻译模型时使用其模型。").Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		})
		kit.SelectField(props.TranslationProviderID, props.ProviderIDs, labelFor, 240, design.ControlHeightComfort, func() {
			if props.Actions != nil && props.TranslationProviderID != nil {
				props.Actions.TranslationProviderChanged(*props.TranslationProviderID)
			}
		})
	})
}

func renderModelRoleRow(row ModelRoleRowProps, modelOptions []string) {
	if row.Value == nil {
		return
	}
	c := ui.Current()
	overridden := ui.NewSignal(strings.TrimSpace(*row.Value) != "")
	placeholder := modelRolePlaceholder(row.Resolved)
	ui.Row().Style(
		style.Width(style.Fill),
		style.Padding(design.Space2, design.Space3),
		style.Radius(design.RadiusTight),
		style.Gap(design.Space3),
		style.Align(style.Center),
		kit.DeskStyle(c, func(p design.Palette) style.Attr {
			return style.Of(
				style.Background(p.Field),
				style.BorderWidth(1),
				style.BorderColor(p.Rule),
			)
		}),
	).Children(func() {
		modelRoleSummaryColumn(c, row)
		modelRoleControlRow(row, modelOptions, overridden, placeholder)
	})
}

func modelRolePlaceholder(resolved string) string {
	if resolved = strings.TrimSpace(resolved); resolved != "" {
		return "跟随回退（" + resolved + "）"
	}
	return "留空则按回退链选择"
}

func modelRoleSummaryColumn(c *ui.Context, row ModelRoleRowProps) {
	ui.Column().Style(style.Grow(1), style.MinWidth(0), style.Gap(2)).Children(func() {
		ui.Text(row.Title).Style(
			style.FontSize(design.TypeUISize),
			style.FontWeight(500),
			style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.Ink })),
		)
		if row.UsageSummary != "" {
			ui.Text(row.UsageSummary).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkMuted })),
			)
		}
		if row.FallbackSummary != "" {
			ui.Text(row.FallbackSummary).Style(
				style.FontSize(design.TypeCaptionSize),
				style.TextColor(kit.DeskColor(c, func(p design.Palette) style.Color { return p.InkTertiary })),
			)
		}
	})
}

func modelRoleControlRow(
	row ModelRoleRowProps,
	modelOptions []string,
	overridden *ui.Signal[bool],
	placeholder string,
) {
	ui.Row().Style(style.Gap(design.Space2), style.Align(style.Center), style.NoShrink(true)).Children(func() {
		if len(modelOptions) > 0 {
			modelRolePicker(row, modelOptions, overridden, placeholder)
		} else {
			ui.Column().Style(style.Width(240)).Children(func() {
				modelRoleInput(row, placeholder, overridden)
			})
		}
		ui.Show(overridden, func() {
			kit.TextAction("清空").Label("清空" + row.Title).OnClick(func() {
				*row.Value = ""
				notifyModelRoleChanged(row)
				overridden.Set(false)
			})
		})
	})
}

func modelRolePicker(
	row ModelRoleRowProps,
	modelOptions []string,
	overridden *ui.Signal[bool],
	placeholder string,
) {
	picked := new(strings.TrimSpace(*row.Value))
	kit.SelectField(picked, modelOptions, modelOptionLabel, 200, design.ControlHeightComfort, func() {
		if *picked == *row.Value {
			return
		}
		*row.Value = *picked
		overridden.Set(strings.TrimSpace(*row.Value) != "")
		notifyModelRoleChanged(row)
	})
	ui.Column().Style(style.Width(180)).Children(func() {
		modelRoleInput(row, placeholder, overridden)
	})
}

func modelRoleInput(row ModelRoleRowProps, placeholder string, overridden *ui.Signal[bool]) {
	TextInput(row.Value, row.Title, placeholder, false, func() {
		overridden.Set(strings.TrimSpace(*row.Value) != "")
		notifyModelRoleChanged(row)
	})
}

func notifyModelRoleChanged(row ModelRoleRowProps) {
	if row.Actions != nil {
		row.Actions.RoleChanged(row.Role)
	}
}

func modelOptionLabel(value string) string {
	if value == "" {
		return "跟随默认（留空回退）"
	}
	return value
}
