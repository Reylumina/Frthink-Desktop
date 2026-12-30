package app

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func TestTypingWorldCharacterNameKeepsEditorMounted(t *testing.T) {
	a, tt := newBookTester(t, 1280, 820)

	a.session.Payload.World.Characters = []models.CharacterCard{models.NewCharacterCard("旧名")}
	a.world.setWorldSection("人物卡")
	a.world.setWorldCharacter(0)
	a.router.Replace("/world/" + a.session.Project.ID)
	settlePage(tt)
	if !tt.HasText("旧名") {
		t.Fatalf("initial character name missing: %q", tt.Texts())
	}
	mainContent := mainContentRemakeSites(t, tt, a.Invalidate)
	assertReactiveClean(t, tt)

	from := len(tt.Remakes())
	if err := tt.Focus("姓名"); err != nil {
		t.Fatalf("focus character name: %v; texts = %q", err, tt.Texts())
	}
	tt.Type("远")
	tt.Frame()

	if got := a.session.Payload.World.Characters[0].Name; got != "旧名远" {
		t.Fatalf("character name = %q, want %q", got, "旧名远")
	}
	if !tt.Focused("姓名") {
		t.Fatal("character name input lost focus while typing")
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "旧名远"); !ok {
		t.Fatalf("character index row did not update: %q", tt.Texts())
	}
	if !tt.HasExactText("旧名远") {
		t.Fatalf("character heading did not update: %q", tt.Texts())
	}
	assertNoMainContentRemakes(t, tt, from, mainContent, "typing in character name")
	assertReactiveClean(t, tt)
}

func TestTypingCorpusLibraryNameUpdatesSelectorWithoutMainRemake(t *testing.T) {
	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID:      "lib-ui",
		Name:    "旧库",
		Enabled: true,
		Entries: []models.CorpusEntry{{
			ID: "entry-ui", Title: "旧句", Category: "景物", Text: "雨落在铁皮屋顶上。", Tags: []string{},
		}},
	}}
	a.corpus.library = 0
	tt := newAppTester(t, a, 1280, 1400)
	tt.Frame()
	a.router.Push("/materials/corpus")
	settlePage(tt)
	if !tt.HasExactText("旧库") {
		t.Fatalf("initial library name missing: %q", tt.Texts())
	}
	mainContent := mainContentRemakeSites(t, tt, a.Invalidate)
	assertReactiveClean(t, tt)

	from := len(tt.Remakes())
	if err := tt.Focus("名称"); err != nil {
		t.Fatalf("focus library name: %v; texts = %q", err, tt.Texts())
	}
	tt.Type("改")
	tt.Frame()

	if got := a.settings.CorpusLibraries[0].Name; got != "旧库改" {
		t.Fatalf("library name = %q, want %q", got, "旧库改")
	}
	if !tt.Focused("名称") {
		t.Fatal("library name input lost focus while typing")
	}
	if !tt.HasExactText("旧库改") || tt.HasExactText("旧库") {
		t.Fatalf("library selector did not update: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "旧库改"); !ok {
		t.Fatalf("library selector row did not update: %q", tt.Texts())
	}
	assertNoMainContentRemakes(t, tt, from, mainContent, "typing in library name")
	assertReactiveClean(t, tt)
}

func TestTypingCorpusEntryTitleKeepsEditorMounted(t *testing.T) {
	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID:      "lib-ui",
		Name:    "描写库",
		Enabled: true,
		Entries: []models.CorpusEntry{{
			ID: "entry-ui", Title: "旧句", Category: "景物", Text: "雨落在铁皮屋顶上。", Tags: []string{},
		}},
	}}
	a.corpus.library = 0
	tt := newAppTester(t, a, 1280, 1400)
	tt.Frame()
	a.router.Push("/materials/corpus")
	settlePage(tt)

	findTitleField := func(value string) (ui.AccessInfo, bool) {
		for _, info := range tt.AccessAll() {
			if info.Role == ui.RoleTextField && info.Value == value && info.Bounds.W > 0 && info.Bounds.H > 0 {
				return info, true
			}
		}
		return ui.AccessInfo{}, false
	}
	field, ok := findTitleField("旧句")
	if !ok {
		t.Fatalf("active corpus entry title field missing: %q", tt.Texts())
	}
	mainContent := mainContentRemakeSites(t, tt, a.Invalidate)
	assertReactiveClean(t, tt)

	from := len(tt.Remakes())
	tt.ClickAt(ui.Point{X: field.Bounds.X + field.Bounds.W - 6, Y: field.Bounds.Y + field.Bounds.H/2})
	tt.Frame()
	tt.Type("改")
	tt.Frame()

	if got := a.settings.CorpusLibraries[0].Entries[0].Title; got != "旧句改" {
		t.Fatalf("corpus entry title = %q, want %q", got, "旧句改")
	}
	field, ok = findTitleField("旧句改")
	if !ok {
		t.Fatalf("corpus entry title field did not show the new value: %q", tt.Texts())
	}
	if !field.Focused {
		t.Fatal("corpus entry title input lost focus while typing")
	}
	assertNoMainContentRemakes(t, tt, from, mainContent, "typing in corpus entry title")
	assertReactiveClean(t, tt)
}

func TestReaderDisplaySlidersUpdateBodyWithoutMainRemake(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("阅读滑块")
	s := a.session
	s.Body.Set("第一章 夜航\n雨落在铁皮屋顶上。\n风从窗缝里钻进来。")
	s.Sync(a)
	a.SaveAll()
	a.router.Replace("/read/" + s.Project.ID)

	tt, builds := mountTrackedView(t, a, 1280, 820)
	settlePage(tt)
	if !tt.HasText("雨落在铁皮屋顶上。") {
		t.Fatalf("reader body did not render: %q", tt.Texts())
	}
	if err := tt.Click("阅读显示"); err != nil {
		t.Fatalf("open reader display popover: %v", err)
	}
	tt.Frame()
	if !tt.HasText("护眼深色纸张") {
		t.Fatalf("reader display popover did not open: %q", tt.Texts())
	}
	sliders := requireSliders(t, tt, 3)
	revBefore := a.rev.Peek()
	buildsBefore := builds()
	for _, slider := range sliders {
		bodyRev := s.reader.readerBodySignal().Peek()
		dragSliderToEnd(tt, slider)
		if got := s.reader.readerBodySignal().Peek(); got <= bodyRev {
			t.Fatalf("reader body revision = %d, want > %d", got, bodyRev)
		}
		if !tt.HasText("护眼深色纸张") {
			t.Fatalf("reader display popover closed during slider drag: %q", tt.Texts())
		}
	}
	assertNoPageRebuild(t, a, builds, revBefore, buildsBefore, "reader typography drag")
	if a.settings.ReaderDisplayFontSize != 20 ||
		math.Abs(a.settings.ReaderDisplayLineHeight-2) > 0.001 ||
		a.settings.ReaderDisplayParagraphGap != 24 {
		t.Fatalf("reader display settings = size %.1f, line %.2f, gap %.0f",
			a.settings.ReaderDisplayFontSize, a.settings.ReaderDisplayLineHeight, a.settings.ReaderDisplayParagraphGap)
	}
	for _, want := range []string{"20 pt", "2.0 倍", "24 pt"} {
		if !tt.HasExactText(want) {
			t.Fatalf("reader display readout %q missing: %q", want, tt.Texts())
		}
	}
	assertReactiveClean(t, tt)
}

func TestAppearanceSlidersUpdatePreviewWithoutFullRebuild(t *testing.T) {
	a := newTestApp(t)
	a.router.Replace("/settings")

	tt, builds := mountTrackedView(t, a, 1280, 820)
	settlePage(tt)
	if err := tt.Click("外观与交互"); err != nil {
		t.Fatalf("open appearance tab: %v", err)
	}
	tt.Frame()
	if !tt.HasText("明暗外观") || !tt.HasText("第一章 夜航船") {
		t.Fatalf("appearance page did not render: %q", tt.Texts())
	}
	sliders := requireSliders(t, tt, 3)
	revBefore := a.rev.Peek()
	buildsBefore := builds()
	for i, slider := range sliders {
		from := len(tt.Remakes())
		dragSliderToEnd(tt, slider)
		assertNoPageRebuild(t, a, builds, revBefore, buildsBefore, fmt.Sprintf("appearance slider %d", i))
		remadePreview := false
		for _, r := range remakesSince(tt, from) {
			if strings.Contains(r.At, "settingsview/appearance.go:") {
				remadePreview = true
				break
			}
		}
		if !remadePreview {
			t.Fatalf("appearance slider %d did not refresh the preview: %v", i, remakeLocations(remakesSince(tt, from)))
		}
	}
	if a.settings.BodyFontSize != 20 ||
		math.Abs(a.settings.ReaderLineHeight-2) > 0.001 ||
		a.settings.ParagraphGap != 24 {
		t.Fatalf("appearance settings = size %.1f, line %.2f, gap %.0f",
			a.settings.BodyFontSize, a.settings.ReaderLineHeight, a.settings.ParagraphGap)
	}
	for _, want := range []string{"20 pt", "2.0 倍", "24 pt"} {
		if !tt.HasExactText(want) {
			t.Fatalf("appearance readout %q missing: %q", want, tt.Texts())
		}
	}
	assertReactiveClean(t, tt)
}

func TestProviderSlidersUpdateWithoutProviderRebuild(t *testing.T) {
	a := newTestApp(t)
	a.router.Replace("/settings")

	tt, builds := mountTrackedView(t, a, 1280, 1600)
	settlePage(tt)
	if !tt.HasText("长上下文预算") || !tt.HasText("生成参数") {
		t.Fatalf("provider settings did not render: %q", tt.Texts())
	}
	sliders := requireSliders(t, tt, 4)
	revBefore := a.rev.Peek()
	providerRevBefore := a.providerCtrl.providerRev.Peek()
	buildsBefore := builds()
	for i, slider := range sliders {
		dragSliderToEnd(tt, slider)
		if a.rev.Peek() != revBefore || a.providerCtrl.providerRev.Peek() != providerRevBefore || builds() != buildsBefore {
			t.Fatalf("provider slider %d rebuilt a region (rev %d -> %d, providerRev %d -> %d, builds %d -> %d)",
				i, revBefore, a.rev.Peek(), providerRevBefore, a.providerCtrl.providerRev.Peek(), buildsBefore, builds())
		}
		after := visibleSliders(tt)
		if len(after) != len(sliders) {
			t.Fatalf("provider sliders after drag %d = %d, want %d", i, len(after), len(sliders))
		}
		for j := range sliders {
			if math.Abs(float64(after[j].Bounds.X-sliders[j].Bounds.X)) > 0.5 ||
				math.Abs(float64(after[j].Bounds.Y-sliders[j].Bounds.Y)) > 0.5 ||
				math.Abs(float64(after[j].Bounds.W-sliders[j].Bounds.W)) > 0.5 {
				t.Fatalf("provider slider %d shifted slider %d bounds from %+v to %+v",
					i, j, sliders[j].Bounds, after[j].Bounds)
			}
		}
	}
	provider := a.settings.ActiveProvider()
	if provider == nil {
		t.Fatal("no active provider")
	}
	if math.Abs(provider.Temperature-2) > 0.001 {
		t.Fatalf("temperature = %.2f, want 2.00", provider.Temperature)
	}
	if provider.MaxTokens == 32768 {
		t.Fatalf("maximum output slider did not change MaxTokens: %d", provider.MaxTokens)
	}
	if a.settings.InputBudgetTokens != 524288 {
		t.Fatalf("input budget = %d, want 524288", a.settings.InputBudgetTokens)
	}
	if a.settings.ReservedOutputTokens != 65536 {
		t.Fatalf("reserved output = %d, want 65536", a.settings.ReservedOutputTokens)
	}
	for _, want := range []string{
		"2.00",
		fmt.Sprintf("%d", provider.MaxTokens),
		"512K（524288 token）",
		"64K（65536 token）",
		"448K（458752 token）",
	} {
		if !tt.HasExactText(want) {
			t.Fatalf("provider readout %q missing: %q", want, tt.Texts())
		}
	}
	assertReactiveClean(t, tt)
}

func TestProviderSliderSaveKeepsScrollPosition(t *testing.T) {
	previous := settingsSaveDelay
	settingsSaveDelay = time.Millisecond
	t.Cleanup(func() { settingsSaveDelay = previous })

	a := newTestApp(t)
	a.router.Replace("/settings")

	tt, builds := mountTrackedView(t, a, 1280, 720)
	settlePage(tt)

	tt.Wheel(ui.Point{X: 800, Y: 400}, 0, 700, false, 0)
	settlePage(tt)

	before := visibleSliders(tt)
	if len(before) == 0 {
		t.Fatalf("expected visible sliders after scrolling")
	}
	revBefore := a.rev.Peek()
	buildsBefore := builds()
	targetInput := 524288
	dragSliderToEnd(tt, before[0])

	waitFor(t, "the provider slider change to persist", func() bool {
		tt.Frame()
		settings, err := a.ws.Store().LoadSettings()
		return err == nil && settings.InputBudgetTokens == targetInput
	})
	settlePage(tt)

	if a.rev.Peek() != revBefore || builds() != buildsBefore {
		t.Fatalf("debounced settings save rebuilt the settings page (rev %d -> %d, builds %d -> %d)",
			revBefore, a.rev.Peek(), buildsBefore, builds())
	}
	after := visibleSliders(tt)
	if len(after) != len(before) {
		t.Fatalf("visible sliders after save = %d, want %d", len(after), len(before))
	}
	for i := range before {
		if math.Abs(float64(after[i].Bounds.Y-before[i].Bounds.Y)) > 0.5 {
			t.Fatalf("slider %d jumped vertically after settings save: Y %.2f -> %.2f",
				i, before[i].Bounds.Y, after[i].Bounds.Y)
		}
	}
	assertReactiveClean(t, tt)
}

func TestBodyRangeSliderUpdatesReadoutWithoutFullRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("正文范围滑块")
	s := a.session
	s.Body.Set("雨落在铁皮屋顶上。")
	s.Sync(a)
	a.SaveAll()
	a.router.Replace("/write/" + s.Project.ID)

	tt, builds := mountTrackedView(t, a, 1280, 820)
	settlePage(tt)
	if err := tt.Click("范围"); err != nil {
		t.Fatalf("open body range popover: %v", err)
	}
	tt.Frame()
	if !tt.HasText("发送范围") {
		t.Fatalf("body range popover did not open: %q", tt.Texts())
	}
	sliders := requireSliders(t, tt, 1)
	revBefore := a.rev.Peek()
	buildsBefore := builds()
	dragSliderToEnd(tt, sliders[0])
	assertNoPageRebuild(t, a, builds, revBefore, buildsBefore, "body range drag")
	if s.Payload.BodyPromptSendWhole || s.Payload.BodyPromptTailCodePoints != 1_000_000 {
		t.Fatalf("body range payload = whole %v, tail %d", s.Payload.BodyPromptSendWhole, s.Payload.BodyPromptTailCodePoints)
	}
	if !tt.HasText("发送范围") {
		t.Fatalf("body range popover closed during drag: %q", tt.Texts())
	}
	if !tt.HasText("末尾 1M 字 / 正文") {
		t.Fatalf("body range readout did not update: %q", tt.Texts())
	}
	assertReactiveClean(t, tt)

	a.writer.setBodyRange(s, 0)
	tt.Frame()
	if !s.Payload.BodyPromptSendWhole {
		t.Fatal("setBodyRange did not restore the whole-manuscript range")
	}
	if a.rev.Peek() == revBefore {
		t.Fatal("setBodyRange did not invalidate the page for non-drag callers")
	}
}

func TestThinkingSliderUpdatesComposerPillWithoutFullRebuild(t *testing.T) {
	a := newTestApp(t)
	a.NewProject("思考图标")
	provider := a.settings.ActiveProvider()
	if provider == nil {
		t.Fatal("no active provider")
	}
	off := models.ThinkingOff
	provider.ThinkingLevel = &off
	if len(provider.SupportedThinkingLevels()) < 2 {
		t.Fatalf("active provider has no thinking levels: %v", provider.SupportedThinkingLevels())
	}
	a.router.Replace("/write/" + a.session.Project.ID)

	tt, builds := mountTrackedView(t, a, 1280, 820)
	tt.Frame()
	pill, ok := tt.AccessByRole(ui.RoleButton, "模型与思考")
	if !ok {
		t.Fatalf("composer model pill missing: %q", tt.Texts())
	}
	if err := tt.Click("模型与思考"); err != nil {
		t.Fatalf("open model panel: %v", err)
	}
	tt.Frame()
	tt.MoveTo(ui.Point{X: 4, Y: 4})
	tt.Frame()
	before := tt.Image()
	slider, ok := tt.AccessByRole(ui.RoleSlider, "思考")
	if !ok {
		t.Fatalf("thinking slider missing: %q", tt.Texts())
	}
	revBefore := a.rev.Peek()
	providerRevBefore := a.providerCtrl.providerRev.Peek()
	buildsBefore := builds()
	pillRevBefore := a.writer.composerPillRev.Peek()
	dragSliderToEnd(tt, slider)
	if a.rev.Peek() != revBefore || a.providerCtrl.providerRev.Peek() != providerRevBefore || builds() != buildsBefore {
		t.Fatalf("thinking slider rebuilt a region (rev %d -> %d, providerRev %d -> %d, builds %d -> %d)",
			revBefore, a.rev.Peek(), providerRevBefore, a.providerCtrl.providerRev.Peek(), buildsBefore, builds())
	}
	if a.writer.composerPillRev.Peek() <= pillRevBefore {
		t.Fatalf("composer pill revision = %d, want > %d", a.writer.composerPillRev.Peek(), pillRevBefore)
	}
	if got := provider.EffectiveThinkingLevel(); got == models.ThinkingOff {
		t.Fatalf("thinking level stayed off after slider drag")
	}
	tt.MoveTo(ui.Point{X: 4, Y: 4})
	tt.Frame()
	after := tt.Image()
	if diff := imageRegionDiff(before, after, pill.Bounds, 1280, 820); diff <= 0 {
		t.Fatalf("composer pill indicator changed %d pixels, want > 0", diff)
	}
	assertReactiveClean(t, tt)
}
