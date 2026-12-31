package app

import (
	"context"
	"encoding/json"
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
	app          *App
	defaultMemo  *ui.Memo[string]
	selectedMemo *ui.Memo[string]
	rev          ui.Signal[uint64]

	styleStore       *ui.Store[[]models.StyleSkill]
	styleSelected    *ui.Signal[string]
	styleSearch      *ui.Signal[string]
	forbiddenDraft   *ui.Signal[string]
	bookStyleID      *ui.Signal[string]
	learnOpen        *ui.Signal[bool]
	learnBusy        *ui.Signal[bool]
	learnStage       *ui.Signal[string]
	learnSource      *ui.Signal[string]
	hasCheckpoint    *ui.Signal[bool]
	importOpen       *ui.Signal[bool]
	importMode       *ui.Signal[string]
	importText       *ui.Signal[string]
	importStripNames *ui.Signal[bool]
	importBusy       *ui.Signal[bool]
	importResult     *ui.Signal[*models.ImportedAsset]
	importError      *ui.Signal[string]
	learnTask        taskrun.Slot
}

func newSkillsController(a *App) *skillsController {
	c := &skillsController{
		app:              a,
		styleStore:       ui.NewStore([]models.StyleSkill{}),
		styleSelected:    ui.NewSignal(""),
		styleSearch:      ui.NewSignal(""),
		forbiddenDraft:   ui.NewSignal(""),
		bookStyleID:      ui.NewSignal(""),
		learnOpen:        ui.NewSignal(false),
		learnBusy:        ui.NewSignal(false),
		learnStage:       ui.NewSignal(""),
		learnSource:      ui.NewSignal(""),
		hasCheckpoint:    ui.NewSignal(false),
		importOpen:       ui.NewSignal(false),
		importMode:       ui.NewSignal(workflow.ImportModeStyle),
		importText:       ui.NewSignal(""),
		importStripNames: ui.NewSignal(true),
		importBusy:       ui.NewSignal(false),
		importResult:     ui.NewSignal[*models.ImportedAsset](nil),
		importError:      ui.NewSignal(""),
	}
	c.defaultMemo = ui.NewMemo(func() string {
		_ = c.rev.Get()
		if len(c.app.settings.Skills) > 0 {
			return c.app.settings.Skills[0].ID
		}
		return skillsview.PresetID
	})
	c.selectedMemo = ui.NewMemo(func() string {
		return c.defaultMemo.Get()
	})
	return c
}

func (c *skillsController) bumpRev() {
	if c == nil || c.app == nil || c.app.closed.Load() {
		return
	}
	postSignal(c.app, func() {
		c.rev.Set(c.rev.Peek() + 1)
	})
}

func (c *skillsController) workspace() {
	c.app.ensureGlobalPresetItems()
	c.app.ensureAIFlavorRuleItems()
	ui.Dynamic(func() {
		c.rev.Get()
		settings := &c.app.settings
		skillsview.Render(skillsview.Props{
			Skills:          settings.Skills,
			GlobalPresets:   c.app.globalPresets,
			AIFlavorRules:   c.app.aiFlavorRules,
			ForbiddenWords:  settings.ForbiddenWords,
			ForbiddenDraft:  c.forbiddenDraft,
			Selected:        c.selectedSignal(),
			Narrow:          isNarrow() || c.app.pageWidth() < 900,
			OnSelect:        c.setSelected,
			OnCreate:        c.newSkill,
			OnImportSkill:   c.openSkillImport,
			OnDelete:        c.deleteSkill,
			OnConfirmDelete: c.app.confirm.confirmDelete,
			OnAddPreset: func() {
				c.app.addGlobalPreset()
				c.app.scheduleSettingsSave()
			},
			OnDeletePreset: func(id string) {
				c.app.removeGlobalPreset(id)
				c.app.scheduleSettingsSave()
			},
			OnAddFlavorRule: func() {
				c.app.addAIFlavorRule()
				c.app.scheduleSettingsSave()
			},
			OnDeleteFlavorRule: func(id string) {
				c.app.removeAIFlavorRule(id)
				c.app.scheduleSettingsSave()
			},
			OnAddForbiddenWords:   c.addForbiddenWords,
			OnRemoveForbiddenWord: c.removeForbiddenWord,
			OnToggle: func(id string, enabled bool) {
				if saved := c.skillByID(id); saved != nil {
					saved.Enabled = enabled
				}
				c.app.universe.saveSettings()
				c.bumpRev()
			},
			OnSave:          c.app.universe.saveSettings,
			OnToast:         c.app.Toast,
			StyleLibContent: c.styleLibraryView,
			StyleLibCount:   len(settings.StyleLibrary.Skills),
		})
	})
}

func (c *skillsController) syncStyleState() {
	c.styleStore.Set(models.CloneStyleLibrary(c.app.settings.StyleLibrary).Skills)
	if c.styleSelected.Peek() == "" && len(c.app.settings.StyleLibrary.Skills) > 0 {
		c.styleSelected.Set(c.app.settings.StyleLibrary.Skills[0].ID)
	}
	bookID := ""
	if c.app.session != nil {
		bookID = c.app.session.Payload.SelectedStyleSkillID
	}
	c.bookStyleID.Set(bookID)
	c.hasCheckpoint.Set(runtime.HasStyleCheckpoint(c.app.ws, styleLearningCheckpointID))
}

func (c *skillsController) styleLibraryView() {
	c.syncStyleState()
	stylelibview.Render(stylelibview.Props{
		Styles:           c.styleStore,
		Selected:         c.styleSelected,
		StyleSearch:      c.styleSearch,
		BookStyleID:      c.bookStyleID,
		HasSession:       c.app.session != nil,
		Narrow:           isNarrow() || c.app.pageWidth() < 900,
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
		OnSelect:         func(id string) { c.styleSelected.Set(id) },
		OnCreate:         c.createBlankStyle,
		OnToggle: func(id string, enabled bool) {
			if s := c.app.settings.StyleLibrary.Find(id); s != nil {
				s.Enabled = enabled
				s.UpdatedAt = models.Now()
			}
			c.app.universe.saveSettings()
		},
		OnMountForBook:  c.mountStyleForBook,
		OnDelete:        c.deleteStyleSkill,
		OnConfirmDelete: c.app.confirm.confirmDelete,
		OnSave: func() bool {
			c.app.settings.StyleLibrary.Skills = slices.Clone(c.styleStore.Peek())
			return c.app.universe.saveSettings()
		},
		OnUseCurrentBook: func() {
			if c.app.session == nil {
				return
			}
			c.learnSource.Set(c.app.session.Body.String())
		},
		OnStartLearn:  func(source string) { c.startStyleLearning(source, false) },
		OnResumeLearn: func() { c.startStyleLearning(c.learnSource.Peek(), true) },
		OnRunImport:   c.runImportConvert,
		OnApplyImport: c.applyImportedAsset,
		OnToast:       c.app.Toast,
	})
}

func (c *skillsController) mountStyleForBook(id string) {
	if c.app.session == nil {
		return
	}
	c.app.session.Payload.SelectedStyleSkillID = id
	c.app.session.scheduleSave(c.app)
	c.bookStyleID.Set(id)
	if id == "" {
		c.app.Toast("已取消当前书文风挂载")
	} else {
		c.app.Toast("已挂载文风到当前书")
	}
}

func (c *skillsController) deleteStyleSkill(id string) {
	lib := &c.app.settings.StyleLibrary
	lib.Skills = slices.DeleteFunc(lib.Skills, func(s models.StyleSkill) bool { return s.ID == id })
	if lib.Selected == id {
		lib.Selected = ""
	}
	if c.app.session != nil && c.app.session.Payload.SelectedStyleSkillID == id {
		c.app.session.Payload.SelectedStyleSkillID = ""
		c.app.session.scheduleSave(c.app)
		c.bookStyleID.Set("")
	}
	reconcileStore(c.styleStore, lib.Skills, func(s models.StyleSkill) string { return s.ID })
	if c.styleSelected.Peek() == id {
		next := ""
		if len(lib.Skills) > 0 {
			next = lib.Skills[0].ID
		}
		c.styleSelected.Set(next)
	}
	if c.app.universe.saveSettings() {
		c.app.Toast("已删除文风")
	}
}

func (c *skillsController) startStyleLearning(source string, resume bool) {
	if c.learnTask.Active() {
		return
	}
	if !resume && strings.TrimSpace(source) == "" {
		c.app.Toast("请先粘贴样本正文")
		return
	}
	provider := c.app.settings.ActiveProvider()
	if provider == nil {
		c.app.Toast("先在设置里添加 AI 服务商")
		return
	}
	key := c.app.providerCtrl.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		c.app.Toast("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}
	cpStore := runtime.StyleCheckpointStore(c.app.ws)
	if !resume {
		runtime.DeleteStyleCheckpoint(c.app.ws, styleLearningCheckpointID)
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
	settingsCopy := models.CloneAppSettings(c.app.settings)
	providerCopy := *provider
	runSlotTask(c.app, &c.learnTask, taskrun.KindStyleLearning, "文风学习", 0, func(ctx context.Context, run uint64) (models.StyleSkill, error) {
		skill, _, err := c.app.ai.RunStyleLearning(ctx, settingsCopy, providerCopy, key, styleLearningCheckpointID, source, cpStore, func(stage string, done, total int, _ models.StyleCheckpoint) {
			c.app.Update(func() {
				if !c.learnTask.Current(run) {
					return
				}
				c.app.tasks.Progress(taskrun.KindStyleLearning, run, done, total, stage, stage)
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
			c.app.tasks.Cancel(taskrun.KindStyleLearning, res.Run)
			return
		}
		if res.Err != nil {
			c.learnStage.Set("提炼失败：" + res.Err.Error())
			c.app.tasks.Fail(taskrun.KindStyleLearning, res.Run, res.Err.Error())
			c.app.Toast("文风学习失败：" + res.Err.Error())
			c.hasCheckpoint.Set(runtime.HasStyleCheckpoint(c.app.ws, styleLearningCheckpointID))
			return
		}
		skill := res.Value
		c.app.settings.StyleLibrary.Skills = append(c.app.settings.StyleLibrary.Skills, skill)
		reconcileStore(c.styleStore, c.app.settings.StyleLibrary.Skills, func(s models.StyleSkill) string { return s.ID })
		c.styleSelected.Set(skill.ID)
		c.hasCheckpoint.Set(false)
		c.learnStage.Set("提炼完成：" + skill.Name)
		c.app.universe.saveSettings()
		c.app.tasks.Complete(taskrun.KindStyleLearning, res.Run, "已生成文风："+skill.Name)
		c.app.Toast("已生成文风：" + skill.Name)
	})
}

func (c *skillsController) runImportConvert(mode, raw string, stripNames bool) {
	if strings.TrimSpace(raw) == "" {
		c.importError.Set("请先粘贴待转换资料")
		return
	}
	provider := c.app.settings.ActiveProvider()
	if provider == nil {
		c.importError.Set("先在设置里添加 AI 服务商")
		return
	}
	key := c.app.providerCtrl.providerAPIKey(provider)
	if key == "" && !workflow.IsLoopbackBaseURL(provider.BaseURLForDisplay()) {
		c.importError.Set("先在设置里填写 " + provider.DisplayTitle() + " 的 API Key")
		return
	}
	c.importBusy.Set(true)
	c.importError.Set("")
	c.importResult.Set(nil)
	settingsCopy := models.CloneAppSettings(c.app.settings)
	providerCopy := *provider
	ctx := c.app.lifecycleContext()
	go func() {
		asset, err := c.app.ai.ConvertImportedAsset(ctx, settingsCopy, providerCopy, key, mode, raw, stripNames)
		c.app.Update(func() {
			c.importBusy.Set(false)
			if err != nil {
				c.importError.Set(err.Error())
				return
			}
			c.importResult.Set(&asset)
		})
	}()
}

func (c *skillsController) applyImportedAsset(mode string, asset models.ImportedAsset) {
	name := strings.TrimSpace(asset.Name)
	if name == "" {
		name = "导入条目"
	}
	tags := compactTrimmed(asset.Tags)
	avoids := compactTrimmed(asset.AvoidPatterns)
	summary := strings.TrimSpace(asset.Summary)
	if mode == workflow.ImportModeSkill {
		skill := models.Skill{
			ID:      models.NewID(),
			Name:    name,
			Content: formatImportedSkillContent(summary, asset.SkillPrompt, tags, avoids),
			Enabled: true,
		}
		c.app.settings.Skills = append(c.app.settings.Skills, skill)
		c.setSelected(skill.ID)
		c.bumpRev()
		c.app.universe.saveSettings()
		c.importResult.Set(nil)
		c.importOpen.Set(false)
		c.app.Toast("已导入技能：" + name)
		return
	}
	if summary == "" {
		summary = strings.TrimSpace(asset.Category)
	}
	styleSkill := models.StyleSkill{
		ID:            models.NewID(),
		Name:          name,
		Enabled:       true,
		Summary:       summary,
		Tags:          tags,
		SkillPrompt:   strings.TrimSpace(asset.Instruction),
		AvoidPatterns: avoids,
		CreatedAt:     models.Now(),
		UpdatedAt:     models.Now(),
	}
	if styleSkill.SkillPrompt == "" {
		styleSkill.SkillPrompt = strings.TrimSpace(asset.SkillPrompt)
	}
	styleSkill.Normalize()
	c.app.settings.StyleLibrary.Skills = append(c.app.settings.StyleLibrary.Skills, styleSkill)
	reconcileStore(c.styleStore, c.app.settings.StyleLibrary.Skills, func(s models.StyleSkill) string { return s.ID })
	c.styleSelected.Set(styleSkill.ID)
	c.app.universe.saveSettings()
	c.importResult.Set(nil)
	c.importOpen.Set(false)
	c.app.Toast("已导入文风：" + name)
}

func formatImportedSkillContent(summary, rawPrompt string, tags, avoids []string) string {
	var b strings.Builder
	if summary != "" {
		b.WriteString("摘要：" + summary + "\n")
	}
	if len(tags) > 0 {
		b.WriteString("标签：" + strings.Join(tags, "、") + "\n")
	}
	if prompt := strings.TrimSpace(rawPrompt); prompt != "" {
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(prompt)
	}
	if len(avoids) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		b.WriteString("避免：\n- " + strings.Join(avoids, "\n- "))
	}
	return b.String()
}

func compactTrimmed(items []string) []string {
	out := make([]string, 0, len(items))
	for _, item := range items {
		if t := strings.TrimSpace(item); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func (c *skillsController) selectedSignal() *ui.Memo[string] { return c.selectedMemo }

func (c *skillsController) setSelected(id string) {
	if c.selectedMemo.Peek() != id {
		postSignal(c.app, func() {
			c.selectedMemo.Set(id)
		})
	}
}

func (c *skillsController) createBlankStyle() {
	skill := models.StyleSkill{
		ID:        models.NewID(),
		Name:      "新文风",
		Enabled:   true,
		CreatedAt: models.Now(),
		UpdatedAt: models.Now(),
	}
	c.app.settings.StyleLibrary.Skills = append(c.app.settings.StyleLibrary.Skills, skill)
	reconcileStore(c.styleStore, c.app.settings.StyleLibrary.Skills, func(s models.StyleSkill) string { return s.ID })
	c.styleSelected.Set(skill.ID)
	c.app.universe.saveSettings()
}

func (c *skillsController) openSkillImport() {
	c.importMode.Set(workflow.ImportModeSkill)
	c.importOpen.Set(true)
	c.setSelected(skillsview.StyleLibID)
	c.bumpRev()
}

func (c *skillsController) addForbiddenWords(raw string) {
	added := models.ParseForbiddenWords(raw)
	if len(added) == 0 {
		return
	}
	seen := make(map[string]struct{}, len(c.app.settings.ForbiddenWords))
	for _, w := range c.app.settings.ForbiddenWords {
		seen[w] = struct{}{}
	}
	for _, w := range added {
		if _, dup := seen[w]; dup {
			continue
		}
		seen[w] = struct{}{}
		c.app.settings.ForbiddenWords = append(c.app.settings.ForbiddenWords, w)
	}
	c.app.universe.saveSettings()
	c.bumpRev()
}

func (c *skillsController) removeForbiddenWord(word string) {
	c.app.settings.ForbiddenWords = slices.DeleteFunc(c.app.settings.ForbiddenWords, func(w string) bool {
		return w == word
	})
	c.app.universe.saveSettings()
	c.bumpRev()
}

func (c *skillsController) newSkill() {
	settings := &c.app.settings
	skill := models.Skill{ID: models.NewID(), Enabled: true}
	settings.Skills = append(settings.Skills, skill)
	c.setSelected(skill.ID)
	c.bumpRev()
}

func (c *skillsController) skillByID(id string) *models.Skill {
	settings := &c.app.settings
	for i := range settings.Skills {
		if settings.Skills[i].ID == id {
			return &settings.Skills[i]
		}
	}
	return nil
}

func (c *skillsController) deleteSkill(id string) {
	settings := &c.app.settings
	if i := slices.IndexFunc(settings.Skills, func(skill models.Skill) bool { return skill.ID == id }); i >= 0 {
		settings.Skills = slices.Delete(settings.Skills, i, i+1)
	}
	if c.selectedSignal().Peek() == id {
		next := skillsview.PresetID
		if len(settings.Skills) > 0 {
			next = settings.Skills[0].ID
		}
		c.setSelected(next)
	}
	if c.app.universe.saveSettings() {
		c.app.Toast("已删除技能")
	}
	c.bumpRev()
}
