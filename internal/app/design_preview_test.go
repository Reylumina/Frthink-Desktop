package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
	"frthink/internal/core/narrative"
)

// previewEvent builds one ledger entry for the preview renders, so the key-event
// section shows a full row instead of an empty state.
func previewEvent(now models.Date, title, arc string, status narrative.EpisodicEventStatus, entityID string) narrative.EpisodicEvent {
	event := narrative.NewEpisodicEvent(title)
	event.ArcTitle = arc
	event.Scene = "花果山山顶"
	event.Status = status
	event.Authority = narrative.AuthorityAuthor
	event.NodeID = "manual"
	event.ParticipantEntityIDs = []string{entityID}
	event.Cause = "账册被人换过。"
	event.Outcome = "石猴出世，山中百兽都朝山顶看。"
	event.UpdatedAt = now
	return event
}

// TestDesignPreview writes screenshots for manual design review. It is skipped
// unless FRTHINK_PREVIEW is set, so normal test runs never touch the workspace.
func TestDesignPreview(t *testing.T) {
	if os.Getenv("FRTHINK_PREVIEW") == "" {
		t.Skip("set FRTHINK_PREVIEW=1 to write design previews")
	}
	a := newTestApp(t)
	// The shipping mark, so the render shows what the title bar shows on a real run.
	if data, err := os.ReadFile(filepath.Join("..", "..", "assets", "icon-1024.png")); err == nil {
		if icon, err := ui.DecodeImage(data); err == nil {
			a.SetIcon(icon)
		}
	}
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	body, err := os.ReadFile(filepath.Join("testdata", "xiyouji.txt"))
	if err != nil {
		t.Fatal(err)
	}
	a.session.Draft = "接着原文写石猴出世后的第一段。"
	a.session.Editor.Set(string(body))
	a.session.Sync(a)
	a.session.Payload.Messages = []models.ChatMessage{
		models.NewChatMessage(models.RoleUser, "接着仙石迸裂这一段往下写，保留原文的节奏。"),
		models.NewChatMessage(models.RoleAssistant, "便就学爬学走，拜了四方。目运两道金光，射冲斗府。"),
	}
	a.session.Payload.Messages[1].SetReasoning("原文已经写完仙石迸裂，下一句直接写石猴的行动。\n\n保留原句，不加解释，也不补环境描写。", 0)
	a.SaveSession()
	// The preview should show the inspector with real structure rather than
	// empty states, so the chapter list and a small plot tree are seeded here.
	a.session.Payload.Chapters = models.ScanChapters(a.session.Editor.String())
	root, first, second := "root", "n1", "n2"
	graph := narrative.NewStoryGraph(root, "主线", "花果山顶的仙石迸裂，石猴出世。", models.Now())
	graph.Nodes["n1"] = narrative.PlotNode{
		ID: "n1", ParentID: &root, BranchLabel: "主线",
		Summary: "石卵见风，化作石猴。", Delta: narrative.PlotNodeDelta{},
		CreatedAt: models.Now(),
	}
	graph.Nodes["n2"] = narrative.PlotNode{
		ID: "n2", ParentID: &first, BranchLabel: "主线",
		Summary: "石猴睁眼，先看见海上的光。", Delta: narrative.PlotNodeDelta{},
		CreatedAt: models.Now(),
	}
	graph.Nodes["n3"] = narrative.PlotNode{
		ID: "n3", ParentID: &second, BranchLabel: "支线",
		Summary: "群猴听说山顶有仙石，结队来寻。", Delta: narrative.PlotNodeDelta{},
		CreatedAt: models.Now(),
	}
	a.session.NarrativeGraph = graph
	a.RefreshProjects()
	tt.Frame()
	writePreview(t, tt, "writer.png")
	// The secondary actions of a turn rest hidden; hovering the turn brings them
	// back, which is the state this render records.
	tt.Move(520, 660)
	tt.Frame()
	writePreview(t, tt, "writer-hover.png")
	tt.Move(4, 4)
	tt.Frame()

	// The composer status capsule and its panel are part of the harness shape;
	// seed one finished turn so the render shows them with real proportions.
	a.session.lastGeneration = generationStats{
		Started: time.Now().Add(-20 * time.Second),
		Model:   "deepseek-flash", PromptTokens: 12400, CompletionTokens: 820,
		CacheReadTokens: 10600, Reported: true, TTFT: 620 * time.Millisecond,
		Duration: 18 * time.Second, TPS: 52,
		ContextTokens: 12400, ContextBudget: 64000,
		Samples: []float32{18, 32, 41, 48, 52, 51, 49, 55, 53, 50, 47, 46},
	}
	tt.Frame()
	writePreview(t, tt, "writer-stats.png")
	a.chatStatsOpen = true
	tt.Frame()
	writePreview(t, tt, "writer-stats-panel.png")
	a.chatStatsOpen = false
	if provider := a.settings.ActiveProvider(); provider != nil {
		a.apiKeys[provider.ID] = "preview-key"
		a.chatModelOptions = map[string][]string{
			provider.ID: {"deepseek-flash", "deepseek-reasoner", "deepseek-v4.1-flash"},
		}
		a.chatModelErr = map[string]string{}
		a.chatModelBusy = map[string]bool{}
		provider.Temperature = 0.7
	}
	a.modelMenuOpen = true
	tt.Frame()
	writePreview(t, tt, "writer-model-panel.png")
	a.modelMenuOpen = false
	a.router.Push("/manuscript/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "manuscript.png")
	a.router.Replace("/write/" + a.session.Project.ID)
	tt.Frame()

	a.storyChoicesOpen = true
	a.storyChoices = []narrative.StoryChoice{
		{ID: "choice-a", Title: "先写风声", Direction: "让石猴先听见风，再看见海。", TensionHook: "风里有咸味"},
		{ID: "choice-b", Title: "让群猴先到", Direction: "群猴赶到山顶时，石卵刚落，谁先伸手成了问题。", TensionHook: "谁先伸手"},
	}
	tt.Frame()
	writePreview(t, tt, "writer-choices.png")
	a.storyChoicesOpen = false
	a.storyChoices = nil
	a.router.Replace("/branches/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "branches.png")
	a.router.Replace("/write/" + a.session.Project.ID)

	a.router.Replace("/library")
	tt.Frame()
	writePreview(t, tt, "library.png")

	a.settings.UniverseEntries = []models.UniverseEntry{
		{ID: "preview-preset", Title: "花果山视角", Kind: models.UniversePreset, Enabled: true, Body: "第三人称限知，只写石猴看得见、听得见的东西。", UpdatedAt: models.Now()},
		{ID: "preview-worldbook", Title: "花果山", Kind: models.UniverseWorldbook, Enabled: true, Body: "花果山临海，山顶有一块仙石，四面无树。", UpdatedAt: models.Now()},
	}
	a.universeSelected = "preview-preset"
	a.router.Replace("/universe")
	tt.Frame()
	writePreview(t, tt, "universe.png")

	a.skillsSelected = ""
	a.router.Replace("/materials/skills")
	tt.Frame()
	writePreview(t, tt, "skills.png")

	a.router.Replace("/settings")
	tt.Frame()
	writePreview(t, tt, "settings.png")
	a.settings.TokenUsageTotal = 1248570
	a.session.lastGeneration = generationStats{
		Started: time.Now().Add(-20 * time.Second), Model: "deepseek-flash",
		PromptTokens: 12400, CompletionTokens: 820, ContextTokens: 12400,
		ContextBudget: 64000, Reported: true,
	}
	a.router.Replace("/storage")
	tt.Frame()
	writePreview(t, tt, "settings-storage.png")
	if err := tt.Click("外观与交互"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	writePreview(t, tt, "settings-appearance.png")
	a.router.Replace("/settings")
	tt.Frame()

	a.router.Replace("/world/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "world.png")
	a.worldRefreshing = true
	a.worldRefresh = "正在刷新世界 1/3…"
	tt.Frame()
	writePreview(t, tt, "world-refreshing.png")
	a.worldRefreshing = false
	a.worldRefresh = ""
	tt.Frame()

	a.router.Replace("/narrative/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "narrative.png")

	now := models.Now()
	entityID := "preview-entity"
	goal := "让石猴在水帘洞前停住"
	a.session.ApplyNarrative(a, narrative.PlotNodeDelta{
		DirectiveAdds: []narrative.AuthorDirective{{
			ID: "preview-rule", VerbatimRule: "不要出现现代科技",
			Scope: narrative.GlobalScope(), Status: narrative.DirectiveActive,
			CreatedAt: now, UpdatedAt: now,
		}},
		EntityPageUpserts: []narrative.EntityPage{
			narrative.NewEntityPage(entityID, narrative.EntityCharacter, "石猴"),
		},
		FactEvents: []narrative.WorldFactEvent{{
			ID: "preview-fact", EntityID: entityID, Attribute: "location", Value: "花果山山顶",
			NodeID: "manual", Authority: narrative.AuthorityAuthor, CreatedAt: now,
		}},
		ThreadEvents: []narrative.ProspectiveThreadEvent{{
			ID: "preview-thread-event", ThreadID: "preview-thread", Kind: narrative.ThreadPlant,
			Goal: &goal, Authority: narrative.AuthorityAuthor, NodeID: "manual", CreatedAt: now,
		}},
		EpisodicEvents: []narrative.EpisodicEvent{previewEvent(now, "石猴出世", "灵根育孕", narrative.EpisodicOngoing, entityID),
			previewEvent(now, "仙石迸裂", "", narrative.EpisodicResolved, entityID)},
	})
	a.narrativeEntity = 0
	tt.Frame()
	writePreview(t, tt, "narrative-filled.png")

	// The key-event ledger sits below the folds above it, so it gets its own render at
	// the scroll position where an author would see it.
	tt.Scroll(900, 500, 0, 720)
	tt.Frame()
	writePreview(t, tt, "narrative-events.png")

	a.worldSection = "剧情线"
	a.router.Replace("/world/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "world-narrative.png")
	a.worldSection = "故事设定"

	a.router.Replace("/materials")
	tt.Frame()
	settlePage(tt)
	writePreview(t, tt, "settings-writing.png")
	tt.Scroll(900, 500, 0, 900)
	tt.Frame()
	writePreview(t, tt, "settings-writing-lower.png")
	tt.Scroll(900, 500, 0, -900)
	tt.Frame()
	a.session.Payload.World.LongTermRules = "1. 环境描写不超过两句。\n2. 对白不用解释性副词。\n3. 每章结尾留一个未解的动静。"
	a.session.Payload.World.SummaryUpdatedAt = models.Now().Millis()
	a.settings.AutoConversationSummary = true
	a.router.Replace("/materials/rules")
	tt.Frame()
	settlePage(tt)
	writePreview(t, tt, "settings-rules.png")
	a.settings.AutoConversationSummary = false
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID: "preview-corpus", Name: "短句", Enabled: true,
		Entries: []models.CorpusEntry{{
			ID: "preview-entry", Title: "见风", Category: "环境",
			Text: "因见风，化作一个石猴，五官俱备，四肢皆全。",
		}},
	}}
	a.corpusLibrary = 0
	a.router.Replace("/materials/corpus")
	tt.Frame()
	writePreview(t, tt, "corpus-filled.png")
	a.router.Replace("/materials")
	tt.Frame()
	a.settings.CorpusLibraries = nil
	a.session.Payload.RequestSnapshots = []models.RequestSnapshot{{
		ID: "preview-request", CreatedAt: models.Now(), ModelID: "deepseek-flash",
		SourceIDs: []string{"worldbook/花果山", "narrative/on-stage"},
		Messages: []models.LLMMessage{
			models.SystemMessage("你是 Frthink 的码字机作者。只写这一章，不解释创作过程。"),
			{Role: "user", Content: "【叙事上下文】\n石猴站在花果山顶，海风还没停。\n\n把风压低，接一段石猴第一次睁眼的描写。"},
		},
		EstimatedInputTokens: 812, InputBudgetTokens: 32768,
		ModelContextWindowTokens: 65536, OutputReserveTokens: 30000,
	}}
	a.selectedPrompt = 0
	a.router.Replace("/prompts/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "prompts.png")

	character := models.NewCharacterCard("石猴")
	character.Identity = "花果山仙石所生"
	character.Voice = "话快，爱学人，先看海再看人"
	a.session.Payload.World.Characters = []models.CharacterCard{character}
	a.worldSection = "人物"
	a.router.Replace("/world/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "world-characters.png")
	a.worldSection = "故事设定"

	a.settings.Theme = models.ThemeDark
	a.router.Replace("/write/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "writer-dark.png")
	a.router.Replace("/settings")
	tt.Frame()
	writePreview(t, tt, "settings-dark.png")

	a.settings.Theme = models.ThemeLight
	a.router.Replace("/read/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "reader.png")
	a.session.SourceEditor.Set("The rain found the tin roof first.\n\nLin Zhao turned the wick down and listened.")
	a.session.RebuildTranslationPlan()
	a.router.Replace("/translate/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "translation.png")

	tt.SetSize(640, 430)
	// A pointer left over from the desktop-size clicks would hover a header
	// control and leave a clipped tooltip in these renders.
	tt.Move(4, 4)
	a.router.Replace("/library")
	tt.Frame()
	writePreview(t, tt, "library-narrow.png")
	a.router.Replace("/write/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "writer-narrow.png")
	a.storyChoicesOpen = true
	a.storyChoices = []narrative.StoryChoice{
		{ID: "narrow-choice-a", Title: "先写风声", Direction: "让石猴先听见风，再看见海。", TensionHook: "风里有咸味"},
		{ID: "narrow-choice-b", Title: "让群猴先到", Direction: "群猴赶到山顶时，石卵刚落，谁先伸手成了问题。", TensionHook: "谁先伸手"},
		{ID: "narrow-choice-c", Title: "跟着水声走", Direction: "让石猴循着水声下山，直到水帘洞前。", TensionHook: "水声后面还有声音"},
	}
	a.router.Replace("/write/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "writer-choices-narrow.png")
	a.storyChoicesOpen = false
	a.storyChoices = nil
	a.router.Replace("/universe")
	tt.Frame()
	writePreview(t, tt, "universe-narrow.png")
	a.router.Replace("/materials/skills")
	tt.Frame()
	writePreview(t, tt, "skills-narrow.png")
	a.router.Replace("/settings")
	tt.Frame()
	writePreview(t, tt, "settings-narrow.png")
	tt.Scroll(400, 400, 0, 1200)
	tt.Frame()
	writePreview(t, tt, "settings-narrow-bottom.png")
	a.router.Replace("/materials")
	settlePage(tt)
	writePreview(t, tt, "settings-writing-narrow.png")
	a.router.Replace("/world/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "world-narrow.png")
	a.worldRefreshing = true
	a.worldRefresh = "正在刷新世界 1/3…"
	tt.Frame()
	writePreview(t, tt, "world-refreshing-narrow.png")
	a.worldRefreshing = false
	a.worldRefresh = ""
	a.router.Replace("/narrative/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "narrative-narrow.png")
	a.router.Replace("/read/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "reader-narrow.png")
	a.router.Replace("/translate/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "translation-narrow.png")

	tt.SetSize(1440, 900)
	for _, preview := range []struct {
		scale float32
		name  string
	}{
		{1.25, "settings-125.png"},
		{1.5, "settings-150.png"},
		{2, "settings-200.png"},
	} {
		tt.SetScale(preview.scale)
		a.router.Replace("/settings")
		tt.Frame()
		writePreview(t, tt, preview.name)
	}
	tt.SetScale(1)

	tt.SetSize(1440, 900)
	tt.SetScale(2)
	for _, preview := range []struct {
		path string
		name string
	}{
		{"/library", "library-200.png"},
		{"/write/" + a.session.Project.ID, "writer-200.png"},
		{"/read/" + a.session.Project.ID, "reader-200.png"},
		{"/translate/" + a.session.Project.ID, "translation-200.png"},
		{"/materials/skills", "skills-200.png"},
	} {
		a.router.Replace(preview.path)
		tt.Frame()
		writePreview(t, tt, preview.name)
	}
	a.worldSection = "剧情线"
	a.router.Replace("/world/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "world-narrative-200.png")
	a.worldSection = "故事设定"
	tt.SetScale(1)

	tt.SetSize(1260, 840)
	tt.SetScale(2)
	a.router.Replace("/read/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "reader-1260-200.png")
	a.router.Replace("/settings")
	tt.Frame()
	writePreview(t, tt, "settings-1260-200.png")
	a.router.Replace("/library")
	tt.Frame()
	writePreview(t, tt, "library-1260-200.png")
	a.router.Replace("/translate/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "translation-1260-200.png")
	a.router.Replace("/materials/skills")
	tt.Frame()
	writePreview(t, tt, "skills-1260-200.png")
	a.worldSection = "剧情线"
	a.router.Replace("/world/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "world-narrative-1260-200.png")
	a.worldSection = "故事设定"
	tt.SetScale(1)

	// Wide-tier comparison: 1680 and 1440 DIPs are both above the fluid band,
	// so the page title stays at 28 pt and the reader chapter at 22 pt.
	tt.SetSize(1680, 1000)
	tt.SetScale(2)
	a.router.Replace("/settings")
	tt.Frame()
	writePreview(t, tt, "settings-1680-200.png")
	a.router.Replace("/read/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "reader-1680-200.png")

	tt.SetSize(1440, 900)
	a.router.Replace("/settings")
	tt.Frame()
	writePreview(t, tt, "settings-1440-200.png")
	a.router.Replace("/read/" + a.session.Project.ID)
	tt.Frame()
	writePreview(t, tt, "reader-1440-200.png")
	tt.SetScale(1)
}

func writePreview(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	tt.Advance(600 * time.Millisecond)
	path := filepath.Join("tmp", "preview-"+name)
	if err := os.MkdirAll("tmp", 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if err := png.Encode(file, tt.Image()); err != nil {
		t.Fatal(err)
	}
}
