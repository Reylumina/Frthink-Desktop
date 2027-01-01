package app

import (
	"cmp"
	"context"
	"encoding/json"
	"reflect"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"frthink/internal/app/skillsview"
	"frthink/internal/app/stylelibview"
	"frthink/internal/core/models"
	"frthink/internal/core/taskrun"
	"frthink/internal/core/workflow"
	"frthink/internal/engine/runtime"
)

const styleLearningCheckpointID = "active"

type skillsController struct {
	host         skillsHost
	settingsSvc  *settingsService
	keys         providerKeySource
	confirm      *confirmController
	saver        settingsPersister
	defaultMemo  *ui.Memo[string]
	selectedMemo *ui.Memo[string]
	rev          ui.Signal[uint64]

	styleStore         *ui.Store[[]stylelibview.SkillView]
	stylePersisted     models.StyleLibrary
	styleSelected      *ui.Signal[string]
	styleSearch        *ui.Signal[string]
	pendingStyleDelete *styleDeleteRequest

	forbiddenDraft   *ui.Signal[string]
	bookStyleID      *ui.Signal[string]
	learnStage       *ui.Signal[string]
	learnSource      *ui.Signal[string]
	importMode       *ui.Signal[string]
	importText       *ui.Signal[string]
	importError      *ui.Signal[string]
	learnOpen        *ui.Signal[bool]
	learnBusy        *ui.Signal[bool]
	hasCheckpoint    *ui.Signal[bool]
	importOpen       *ui.Signal[bool]
	importBusy       *ui.Signal[bool]
	importStripNames *ui.Signal[bool]
	importResult     *ui.Signal[*stylelibview.ImportPreview]
	importAsset      *models.ImportedAsset
	learnTask        taskrun.Slot
}

type styleDeleteRequest struct {
	ID    string
	Title string
}

type skillsHost interface {
	controllerRuntimeHost
	controllerAsyncHost
	sessionPersistenceHost
	readyProvider(*models.ProviderSetting) (*models.ProviderSetting, string, bool)
	scheduleSettingsSave()
	pageWidth() float32
}

type settingsPersister interface {
	saveSettings() bool
}

func newSkillsController(host skillsHost, settingsSvc *settingsService, keys providerKeySource, confirm *confirmController, saver settingsPersister) *skillsController {
	persisted := settingsSvc.settings.StyleLibrary.Clone()
	drafts := styleViewsFromLibrary(persisted)
	selected := ""
	if len(drafts) > 0 {
		selected = drafts[0].ID
	}
	c := &skillsController{
		host:             host,
		settingsSvc:      settingsSvc,
		keys:             keys,
		confirm:          confirm,
		saver:            saver,
		styleStore:       ui.NewStore(drafts),
		stylePersisted:   persisted,
		styleSelected:    ui.NewSignal(selected),
		styleSearch:      ui.NewSignal(""),
		forbiddenDraft:   ui.NewSignal(""),
		bookStyleID:      ui.NewSignal(""),
		learnOpen:        ui.NewSignal(false),
		learnBusy:        ui.NewSignal(false),
		learnStage:       ui.NewSignal(""),
		learnSource:      ui.NewSignal(""),
		hasCheckpoint:    ui.NewSignal(false),
		importOpen:       ui.NewSignal(false),
		importMode:       ui.NewSignal(stylelibview.ImportModeStyle),
		importText:       ui.NewSignal(""),
		importStripNames: ui.NewSignal(true),
		importBusy:       ui.NewSignal(false),
		importResult:     ui.NewSignal[*stylelibview.ImportPreview](nil),
		importError:      ui.NewSignal(""),
	}
	c.defaultMemo = ui.NewMemo(func() string {
		_ = c.rev.Get()
		if len(c.settingsSvc.settings.Skills) > 0 {
			return c.settingsSvc.settings.Skills[0].ID
		}
		return skillsview.PresetID
	})
	c.selectedMemo = ui.NewMemo(func() string { return c.defaultMemo.Get() })
	return c
}

func (c *skillsController) bumpRev() {
	if c.host.isClosed() {
		return
	}
	c.host.postSignal(func() { c.rev.Set(c.rev.Peek() + 1) })
}

func (c *skillsController) workspace() {
	c.settingsSvc.ensureGlobalPresetItems()
	c.settingsSvc.ensureAIFlavorRuleItems()
	ui.Dynamic(func() {
		c.rev.Get()
		settings := &c.settingsSvc.settings
		skillsview.Render(skillsview.Props{
			Skills:         settings.Skills,
			GlobalPresets:  c.settingsSvc.globalPresets,
			AIFlavorRules:  c.settingsSvc.aiFlavorRules,
			ForbiddenWords: settings.ForbiddenWords,
			ForbiddenDraft: c.forbiddenDraft,
			Selected:       c.selectedMemo,
			Narrow:         isNarrow() || c.host.pageWidth() < 900,
			StyleLibCount:  len(settings.StyleLibrary.Skills),
			Actions:        c,
			Workspace:      c,
		})
	})
}

// syncExternalStyleState reloads the draft only when settings changed outside
// this controller (backup import or restore). Unrelated revisions keep the draft.
func (c *skillsController) syncExternalStyleState() {
	if !reflect.DeepEqual(c.settingsSvc.settings.StyleLibrary, c.stylePersisted) {
		c.stylePersisted = c.settingsSvc.settings.StyleLibrary.Clone()
		c.reconcileStyleDraft(c.stylePersisted)
	}
	bookID := ""
	if s := c.host.Session(); s != nil {
		bookID = s.Payload.SelectedStyleSkillID
	}
	if c.bookStyleID.Peek() != bookID {
		c.bookStyleID.Set(bookID)
	}
	if has := runtime.HasStyleCheckpoint(c.host.Workspace(), styleLearningCheckpointID); c.hasCheckpoint.Peek() != has {
		c.hasCheckpoint.Set(has)
	}
}

func (c *skillsController) reconcileStyleDraft(lib models.StyleLibrary) {
	drafts := styleViewsFromLibrary(lib)
	reconcileStore(c.styleStore, drafts, func(v stylelibview.SkillView) string { return v.ID })
	selected := c.styleSelected.Peek()
	if slices.ContainsFunc(drafts, func(v stylelibview.SkillView) bool { return v.ID == selected }) {
		return
	}
	next := ""
	if len(drafts) > 0 {
		next = drafts[0].ID
	}
	if selected != next {
		c.styleSelected.Set(next)
	}
}

func (c *skillsController) RenderStyleLibrary() {
	ui.Watch(c.rev.Get, func(uint64, uint64) { c.syncExternalStyleState() })
	stylelibview.Render(stylelibview.Props{
		Styles:           c.styleStore,
		Selected:         c.styleSelected,
		StyleSearch:      c.styleSearch,
		BookStyleID:      c.bookStyleID,
		HasSession:       c.host.Session() != nil,
		Narrow:           isNarrow() || c.host.pageWidth() < 900,
		LearnOpen:        c.learnOpen,
		LearningBusy:     c.learnBusy,
		LearningStage:    c.learnStage,
		LearningSource:   c.learnSource,
		HasCheckpoint:    c.hasCheckpoint,
		ImportOpen:       c.importOpen,
		ImportMode:       c.importMode,
		ImportText:       c.importText,
		ImportStripNames: c.importStripNames,
		ImportBusy:       c.importBusy,
		ImportResult:     c.importResult,
		ImportError:      c.importError,
		Library:          c,
		Learning:         c,
		Import:           c,
	})
}

func (c *skillsController) Select(id string) {
	if c.styleSelected.Peek() != id {
		c.styleSelected.Set(id)
	}
}

func (c *skillsController) AddExample(id string) {
	c.updateStyle(id, func(v *stylelibview.SkillView) {
		v.Examples = append(v.Examples, stylelibview.ExampleView{Title: "新范例"})
	})
}

func (c *skillsController) RemoveExample(id string, index int) {
	c.updateStyle(id, func(v *stylelibview.SkillView) {
		if index >= 0 && index < len(v.Examples) {
			v.Examples = slices.Delete(v.Examples, index, index+1)
		}
	})
}

func (c *skillsController) MountForBook(id string) {
	if c.host.Session() == nil {
		return
	}
	if s := c.host.Session(); s != nil {
		s.Payload.SelectedStyleSkillID = id
		s.scheduleSave(c.host)
	}
	if c.bookStyleID.Peek() != id {
		c.bookStyleID.Set(id)
	}
	msg := "已取消当前书文风挂载"
	if id != "" {
		msg = "已挂载文风到当前书"
	}
	c.host.Toast(msg)
}

func (c *skillsController) RequestDelete(id string) {
	drafts := c.styleStore.Peek()
	idx := slices.IndexFunc(drafts, func(v stylelibview.SkillView) bool { return v.ID == id })
	if idx < 0 {
		return
	}
	title := strings.TrimSpace(drafts[idx].Name)
	c.pendingStyleDelete = &styleDeleteRequest{ID: id, Title: title}
	prompt := "删除这个文风？"
	if title != "" {
		prompt = "删除「" + title + "」？"
	}
	c.confirm.confirmDelete(prompt, func() {
		pending := c.pendingStyleDelete
		c.pendingStyleDelete = nil
		if pending != nil && pending.ID == id {
			c.deleteStyleSkill(id)
		}
	})
}

func (c *skillsController) UseCurrentBook() {
	if s := c.host.Session(); s != nil {
		c.learnSource.Set(s.Body.String())
	}
}

func (c *skillsController) StartLearn(source string) {
	c.startStyleLearning(source, false)
}

func (c *skillsController) ResumeLearn() {
	c.startStyleLearning(c.learnSource.Peek(), true)
}

func (c *skillsController) deleteStyleSkill(id string) {
	c.styleStore.Update(func(list *[]stylelibview.SkillView) {
		*list = slices.DeleteFunc(*list, func(v stylelibview.SkillView) bool { return v.ID == id })
	})
	next := c.stylePersisted.Clone()
	next.Skills = slices.DeleteFunc(next.Skills, func(s models.StyleSkill) bool { return s.ID == id })
	if next.Selected == id {
		next.Selected = ""
	}
	if s := c.host.Session(); s != nil && s.Payload.SelectedStyleSkillID == id {
		s.Payload.SelectedStyleSkillID = ""
		s.scheduleSave(c.host)
		if c.bookStyleID.Peek() != "" {
			c.bookStyleID.Set("")
		}
	}
	if c.styleSelected.Peek() == id {
		nextSelected := ""
		if drafts := c.styleStore.Peek(); len(drafts) > 0 {
			nextSelected = drafts[0].ID
		}
		c.styleSelected.Set(nextSelected)
	}
	if c.writeStyleLibrary(next) {
		c.host.Toast("已删除文风")
	}
}

func (c *skillsController) updateStyle(id string, fn func(*stylelibview.SkillView)) {
	if id != "" && fn != nil {
		c.styleStore.Update(func(list *[]stylelibview.SkillView) {
			if idx := slices.IndexFunc(*list, func(v stylelibview.SkillView) bool { return v.ID == id }); idx >= 0 {
				fn(&(*list)[idx])
			}
		})
	}
}

func (c *skillsController) Toggle(id string, enabled bool) {
	c.updateStyle(id, func(v *stylelibview.SkillView) { v.Enabled = enabled })
	next := c.stylePersisted.Clone()
	if s := next.Find(id); s != nil {
		s.Enabled, s.UpdatedAt = enabled, models.Now()
	}
	c.writeStyleLibrary(next)
}

func (c *skillsController) writeStyleLibrary(next models.StyleLibrary) bool {
	c.settingsSvc.settings.StyleLibrary = next.Clone()
	ok := c.saver.saveSettings()
	c.stylePersisted = c.settingsSvc.settings.StyleLibrary.Clone()
	return ok
}

func (c *skillsController) Save() {
	next := c.stylePersisted.Clone()
	next.Skills = c.styleDraftModels()
	if !c.writeStyleLibrary(next) {
		return
	}
	c.reconcileStyleDraft(c.stylePersisted)
	c.host.Toast("已保存文风")
}

func (c *skillsController) styleDraftModels() []models.StyleSkill {
	drafts := c.styleStore.Peek()
	now := models.Now()
	out := make([]models.StyleSkill, len(drafts))
	for i, draft := range drafts {
		model := styleSkillFromView(draft)
		model.CreatedAt, model.UpdatedAt = now, now
		if prev := c.stylePersisted.Find(draft.ID); prev != nil {
			model.CreatedAt, model.SourceText, model.SourceHash = prev.CreatedAt, prev.SourceText, prev.SourceHash
			if reflect.DeepEqual(styleViewFromSkill(*prev), draft) {
				model.UpdatedAt = prev.UpdatedAt
			}
		}
		out[i] = model
	}
	return out
}

func styleViewsFromLibrary(lib models.StyleLibrary) []stylelibview.SkillView {
	views := make([]stylelibview.SkillView, len(lib.Skills))
	for i, skill := range lib.Skills {
		views[i] = styleViewFromSkill(skill)
	}
	return views
}

func styleViewFromSkill(skill models.StyleSkill) stylelibview.SkillView {
	var examples []stylelibview.ExampleView
	for _, e := range skill.Examples {
		examples = append(examples, stylelibview.ExampleView{
			Title: e.Title, Original: e.Original, Styled: cmp.Or(e.Styled, e.EffectiveText()),
			Text: e.Text, Features: slices.Clone(e.Features), Note: e.Note, Detail: e.EffectiveNote(),
		})
	}
	return stylelibview.SkillView{
		ID: skill.ID, Name: skill.Name, Enabled: skill.Enabled, Summary: skill.Summary,
		Tags: strings.Join(skill.Tags, "、"), Analysis: stylelibview.AnalysisView(skill.Analysis),
		SkillPrompt: skill.SkillPrompt, AvoidPatterns: strings.Join(skill.AvoidPatterns, "\n"),
		Examples: examples,
	}
}

func styleSkillFromView(view stylelibview.SkillView) models.StyleSkill {
	var examples []models.StyleExample
	for _, e := range view.Examples {
		examples = append(examples, models.StyleExample{
			Title: e.Title, Original: e.Original, Styled: e.Styled,
			Features: slices.Clone(e.Features), Text: e.Text, Note: e.Note,
		})
	}
	return models.StyleSkill{
		ID: view.ID, Name: view.Name, Enabled: view.Enabled, Summary: view.Summary,
		Tags: splitStyleTags(view.Tags), Analysis: models.StyleAnalysis(view.Analysis),
		SkillPrompt: view.SkillPrompt, AvoidPatterns: splitStyleLines(view.AvoidPatterns),
		Examples: examples,
	}
}

func (c *skillsController) startStyleLearning(source string, resume bool) {
	if c.learnTask.Active() {
		return
	}
	if !resume && strings.TrimSpace(source) == "" {
		c.host.Toast("请先粘贴样本正文")
		return
	}
	provider := c.settingsSvc.settings.ActiveProvider()
	if provider == nil {
		c.host.Toast("先在设置里添加 AI 服务商")
		return
	}
	key := c.keys.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		c.host.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}
	cpStore := runtime.StyleCheckpointStore(c.host.Workspace())
	if !resume {
		runtime.DeleteStyleCheckpoint(c.host.Workspace(), styleLearningCheckpointID)
		c.hasCheckpoint.Set(false)
	} else if strings.TrimSpace(source) == "" && cpStore != nil {
		if cp, ok, err := cpStore.Load(styleLearningCheckpointID); err == nil && ok {
			if raw, exists := cp.Parts["source_text"]; exists {
				var savedSource string
				if json.Unmarshal(raw, &savedSource) == nil && strings.TrimSpace(savedSource) != "" {
					source = savedSource
					c.learnSource.Set(savedSource)
				}
			}
		}
	}
	c.learnBusy.Set(true)
	c.learnStage.Set("准备提炼文风…")
	settingsCopy := c.settingsSvc.settings.Clone()
	providerCopy := provider.Clone()
	runSlotTask(c.host, &c.learnTask, taskrun.KindStyleLearning, "文风学习", 0, func(ctx context.Context, run uint64) (models.StyleSkill, error) {
		skill, _, err := c.host.providerRuntime().RunStyleLearning(ctx, settingsCopy, providerCopy, key, styleLearningCheckpointID, source, cpStore, func(stage string, done, total int, _ models.StyleCheckpoint) {
			c.host.Update(func() {
				if !c.learnTask.Current(run) {
					return
				}
				c.host.taskRegistry().Progress(taskrun.KindStyleLearning, run, done, total, stage, stage)
				c.learnStage.Set("已完成阶段：" + stage)
				c.hasCheckpoint.Set(done < total)
			})
		})
		return skill, err
	}, func(res slotTaskResult[models.StyleSkill]) {
		if !res.Current {
			return
		}
		c.learnBusy.Set(false)
		if res.Canceled {
			c.host.taskRegistry().Cancel(taskrun.KindStyleLearning, res.Run)
			return
		}
		if res.Err != nil {
			c.learnStage.Set("提炼失败：" + res.Err.Error())
			c.host.taskRegistry().Fail(taskrun.KindStyleLearning, res.Run, res.Err.Error())
			c.host.Toast("文风学习失败：" + res.Err.Error())
			c.hasCheckpoint.Set(runtime.HasStyleCheckpoint(c.host.Workspace(), styleLearningCheckpointID))
			return
		}
		skill := res.Value.Clone()
		skill.Normalize()
		next := c.stylePersisted.Clone()
		next.Skills = append(next.Skills, skill)
		c.styleStore.Update(func(list *[]stylelibview.SkillView) { *list = append(*list, styleViewFromSkill(skill)) })
		c.styleSelected.Set(skill.ID)
		c.hasCheckpoint.Set(false)
		c.learnStage.Set("提炼完成：" + skill.Name)
		c.writeStyleLibrary(next)
		c.host.taskRegistry().Complete(taskrun.KindStyleLearning, res.Run, "已生成文风："+skill.Name)
		c.host.Toast("已生成文风：" + skill.Name)
	})
}

func (c *skillsController) RunImport(mode, raw string, stripNames bool) {
	if strings.TrimSpace(raw) == "" {
		c.importError.Set("请先粘贴待转换资料")
		return
	}
	provider := c.settingsSvc.settings.ActiveProvider()
	if provider == nil {
		c.importError.Set("先在设置里添加 AI 服务商")
		return
	}
	key := c.keys.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		c.importError.Set("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}
	c.importBusy.Set(true)
	c.importError.Set("")
	c.importResult.Set(nil)
	c.importAsset = nil
	settingsCopy := c.settingsSvc.settings.Clone()
	providerCopy := provider.Clone()
	ctx := c.host.lifecycleContext()
	go func() {
		asset, err := c.host.providerRuntime().ConvertImportedAsset(ctx, settingsCopy, providerCopy, key, mode, raw, stripNames)
		c.host.Update(func() {
			c.importBusy.Set(false)
			if err != nil {
				c.importError.Set(err.Error())
				return
			}
			c.importAsset = &asset
			c.importResult.Set(importPreviewFromAsset(asset))
		})
	}()
}

func importPreviewFromAsset(asset models.ImportedAsset) *stylelibview.ImportPreview {
	preview := &stylelibview.ImportPreview{Name: asset.Name, SkillPrompt: asset.SkillPrompt, Instruction: asset.Instruction}
	for _, rep := range asset.Replacements {
		preview.Replacements = append(preview.Replacements, stylelibview.ReplacementView{From: rep.From, To: rep.To})
	}
	return preview
}

func (c *skillsController) ApplyImport() {
	if c.importAsset == nil {
		return
	}
	asset := *c.importAsset
	c.importAsset = nil
	mode := c.importMode.Peek()
	name := cmp.Or(strings.TrimSpace(asset.Name), "导入条目")
	tags := trimmedStrings(asset.Tags)
	avoids := trimmedStrings(asset.AvoidPatterns)
	summary := strings.TrimSpace(asset.Summary)
	if mode == workflow.ImportModeSkill {
		skill := models.Skill{
			ID: models.NewID(), Name: name, Enabled: true,
			Content: formatImportedSkillContent(summary, asset.SkillPrompt, tags, avoids),
		}
		c.settingsSvc.settings.Skills = append(c.settingsSvc.settings.Skills, skill)
		c.SelectSkill(skill.ID)
		c.bumpRev()
		c.saver.saveSettings()
		c.importResult.Set(nil)
		c.importOpen.Set(false)
		c.host.Toast("已导入技能：" + name)
		return
	}
	styleSkill := models.StyleSkill{
		ID: models.NewID(), Name: name, Enabled: true,
		Summary: cmp.Or(summary, strings.TrimSpace(asset.Category)), Tags: tags,
		SkillPrompt:   cmp.Or(strings.TrimSpace(asset.Instruction), strings.TrimSpace(asset.SkillPrompt)),
		AvoidPatterns: avoids, CreatedAt: models.Now(), UpdatedAt: models.Now(),
	}
	styleSkill.Normalize()
	next := c.stylePersisted.Clone()
	next.Skills = append(next.Skills, styleSkill.Clone())
	c.styleStore.Update(func(list *[]stylelibview.SkillView) { *list = append(*list, styleViewFromSkill(styleSkill)) })
	c.styleSelected.Set(styleSkill.ID)
	c.writeStyleLibrary(next)
	c.importResult.Set(nil)
	c.importOpen.Set(false)
	c.host.Toast("已导入文风：" + name)
}

func formatImportedSkillContent(summary, rawPrompt string, tags, avoids []string) string {
	header := make([]string, 0, 2)
	if summary != "" {
		header = append(header, "摘要："+summary)
	}
	if len(tags) > 0 {
		header = append(header, "标签："+strings.Join(tags, "、"))
	}
	sections := make([]string, 0, 3)
	if len(header) > 0 {
		sections = append(sections, strings.Join(header, "\n"))
	}
	if prompt := strings.TrimSpace(rawPrompt); prompt != "" {
		sections = append(sections, prompt)
	}
	if len(avoids) > 0 {
		sections = append(sections, "避免：\n- "+strings.Join(avoids, "\n- "))
	}
	return strings.Join(sections, "\n\n")
}

func (c *skillsController) SelectSkill(id string) {
	if c.selectedMemo.Peek() != id {
		c.host.postSignal(func() { c.selectedMemo.Set(id) })
	}
}

func (c *skillsController) Create() {
	now := models.Now()
	skill := stylelibview.SkillView{ID: models.NewID(), Name: "新文风", Enabled: true}
	c.styleStore.Update(func(list *[]stylelibview.SkillView) { *list = append(*list, skill) })
	if c.styleSelected.Peek() != skill.ID {
		c.styleSelected.Set(skill.ID)
	}
	next := c.stylePersisted.Clone()
	next.Skills = append(next.Skills, models.StyleSkill{
		ID: skill.ID, Name: skill.Name, Enabled: skill.Enabled, CreatedAt: now, UpdatedAt: now,
	})
	c.writeStyleLibrary(next)
}

func (c *skillsController) ImportSkill() {
	c.importMode.Set(stylelibview.ImportModeSkill)
	c.importOpen.Set(true)
	c.SelectSkill(skillsview.StyleLibID)
	c.bumpRev()
}

func (c *skillsController) AddForbiddenWords(raw string) {
	added := models.ParseForbiddenWords(raw)
	if len(added) == 0 {
		return
	}
	for _, w := range added {
		if !slices.Contains(c.settingsSvc.settings.ForbiddenWords, w) {
			c.settingsSvc.settings.ForbiddenWords = append(c.settingsSvc.settings.ForbiddenWords, w)
		}
	}
	c.saver.saveSettings()
	c.bumpRev()
}

func (c *skillsController) RemoveForbiddenWord(word string) {
	c.settingsSvc.settings.ForbiddenWords = slices.DeleteFunc(c.settingsSvc.settings.ForbiddenWords, func(w string) bool { return w == word })
	c.saver.saveSettings()
	c.bumpRev()
}

func (c *skillsController) CreateSkill() {
	settings := &c.settingsSvc.settings
	skill := models.Skill{ID: models.NewID(), Enabled: true}
	settings.Skills = append(settings.Skills, skill)
	c.SelectSkill(skill.ID)
	c.bumpRev()
}

func (c *skillsController) skillByID(id string) *models.Skill {
	if i := slices.IndexFunc(c.settingsSvc.settings.Skills, func(s models.Skill) bool { return s.ID == id }); i >= 0 {
		return &c.settingsSvc.settings.Skills[i]
	}
	return nil
}

func (c *skillsController) DeleteSkill(id string) {
	settings := &c.settingsSvc.settings
	if i := slices.IndexFunc(settings.Skills, func(skill models.Skill) bool { return skill.ID == id }); i >= 0 {
		settings.Skills = slices.Delete(settings.Skills, i, i+1)
	}
	if c.selectedMemo.Peek() == id {
		next := skillsview.PresetID
		if len(settings.Skills) > 0 {
			next = settings.Skills[0].ID
		}
		c.SelectSkill(next)
	}
	if c.saver.saveSettings() {
		c.host.Toast("已删除技能")
	}
	c.bumpRev()
}

func (c *skillsController) ConfirmDelete(prompt string, accept func()) {
	c.confirm.confirmDelete(prompt, accept)
}

func (c *skillsController) ToggleSkill(id string, enabled bool) {
	if saved := c.skillByID(id); saved != nil {
		saved.Enabled = enabled
	}
	c.saver.saveSettings()
	c.bumpRev()
}

func (c *skillsController) AddPreset() {
	c.settingsSvc.addGlobalPreset()
	c.host.scheduleSettingsSave()
}

func (c *skillsController) DeletePreset(id string) {
	c.settingsSvc.removeGlobalPreset(id)
	c.host.scheduleSettingsSave()
}

func (c *skillsController) AddFlavorRule() {
	c.settingsSvc.addAIFlavorRule()
	c.host.scheduleSettingsSave()
}

func (c *skillsController) DeleteFlavorRule(id string) {
	c.settingsSvc.removeAIFlavorRule(id)
	c.host.scheduleSettingsSave()
}

func (c *skillsController) SaveSkills() bool {
	return c.saver.saveSettings()
}

func (c *skillsController) Notify(text string) {
	c.host.Toast(text)
}
