package models

import "strings"

// ModelRole identifies one logical LLM routing role matching Android v0.8.405.
type ModelRole string

// The seven logical model routing roles in Android v0.8.405.
const (
	ModelRolePrimary       ModelRole = "primary"
	ModelRoleStructureEdit ModelRole = "structure_edit"
	ModelRoleStyleEdit     ModelRole = "style_edit"
	ModelRoleWorld         ModelRole = "world"
	ModelRoleSummary       ModelRole = "summary"
	ModelRoleRoleplay      ModelRole = "roleplay"
	ModelRoleTranslation   ModelRole = "translation"
)

// ModelRoleDescriptor describes one model role for settings UI and documentation.
type ModelRoleDescriptor struct {
	Role            ModelRole
	Title           string
	UsageSummary    string
	FallbackSummary string
}

// AllModelRoles returns metadata for all seven model roles in Android v0.8.405 order.
func AllModelRoles() []ModelRoleDescriptor {
	return []ModelRoleDescriptor{
		{
			Role:            ModelRolePrimary,
			Title:           "作者模型",
			UsageSummary:    "正文续写、主要对话与默认写作任务",
			FallbackSummary: "回退至写作模型或当前服务商默认模型",
		},
		{
			Role:            ModelRoleStructureEdit,
			Title:           "结构编辑",
			UsageSummary:    "章节结构调整、情节编排与大纲修订",
			FallbackSummary: "回退至文体编辑、作者模型、写作模型或当前服务商默认模型",
		},
		{
			Role:            ModelRoleStyleEdit,
			Title:           "文体编辑",
			UsageSummary:    "润色改写、文风统一与表达打磨",
			FallbackSummary: "回退至作者模型、写作模型或当前服务商默认模型",
		},
		{
			Role:            ModelRoleWorld,
			Title:           "世界模型",
			UsageSummary:    "世界观抽取、设定维护与状态同步",
			FallbackSummary: "回退至摘要模型、作者模型、写作模型或当前服务商默认模型",
		},
		{
			Role:            ModelRoleSummary,
			Title:           "摘要模型",
			UsageSummary:    "对话摘要、章节总结与长期记忆压缩",
			FallbackSummary: "回退至作者模型、写作模型或当前服务商默认模型",
		},
		{
			Role:            ModelRoleRoleplay,
			Title:           "演绎模型",
			UsageSummary:    "角色演绎与互动推演",
			FallbackSummary: "回退至作者模型、写作模型或当前服务商默认模型",
		},
		{
			Role:            ModelRoleTranslation,
			Title:           "翻译模型",
			UsageSummary:    "译文生成与双语对照翻译",
			FallbackSummary: "回退至翻译服务商模型、作者模型或当前服务商默认模型",
		},
	}
}

// ResolveModel returns the trimmed model identifier for role following
// Android v0.8.405 fallback precedence.
func (s AppSettings) ResolveModel(role ModelRole) string {
	activeModel := ""
	if p := s.ActiveProvider(); p != nil {
		activeModel = p.ResolvedModel()
	}
	switch role {
	case ModelRolePrimary:
		return firstNonEmptyTrimmed(s.PrimaryModel, s.WritingModel, activeModel)
	case ModelRoleStructureEdit:
		return firstNonEmptyTrimmed(s.StructureEditModel, s.StyleEditModel, s.PrimaryModel, s.WritingModel, activeModel)
	case ModelRoleStyleEdit:
		return firstNonEmptyTrimmed(s.StyleEditModel, s.PrimaryModel, s.WritingModel, activeModel)
	case ModelRoleWorld:
		return firstNonEmptyTrimmed(s.WorldModel, s.SummaryModel, s.PrimaryModel, s.WritingModel, activeModel)
	case ModelRoleSummary:
		return firstNonEmptyTrimmed(s.SummaryModel, s.PrimaryModel, s.WritingModel, activeModel)
	case ModelRoleRoleplay:
		return firstNonEmptyTrimmed(s.RoleplayModel, s.PrimaryModel, s.WritingModel, activeModel)
	case ModelRoleTranslation:
		translationModel := ""
		if p := s.TranslationProvider(); p != nil {
			translationModel = p.ResolvedModel()
		}
		return firstNonEmptyTrimmed(s.TranslationModel, translationModel, s.PrimaryModel, activeModel)
	default:
		return firstNonEmptyTrimmed(s.PrimaryModel, s.WritingModel, activeModel)
	}
}

func firstNonEmptyTrimmed(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
