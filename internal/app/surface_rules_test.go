package app

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/app/settingsview"
	"frthink/internal/core/models"
	"frthink/internal/kit"
)

// A page header puts its actions on one compact workbench-control height so the
// primary and secondary capsules share a baseline inside the 44 DIP bar.
func TestPageHeaderActionsShareOneHeight(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	a.router.Replace("/world/" + a.session.Project.ID)
	a.world.worldOverviewExpanded = true
	a.Invalidate()
	tt.Frame()
	settlePage(tt)

	save := byRole(tt, ui.RoleButton, "保存")
	if len(save) == 0 {
		t.Fatalf("the save action is missing: %q", tt.Texts())
	}
	back := byRole(tt, ui.RoleButton, "返回创作")
	if len(back) == 0 {
		t.Fatalf("the back action is missing: %q", tt.Texts())
	}
	if save[0].Bounds.H != back[0].Bounds.H {
		t.Fatalf("header actions are %.1f and %.1f DIP high", save[0].Bounds.H, back[0].Bounds.H)
	}
	if save[0].Bounds.H != ControlHeight {
		t.Fatalf("header action height = %.1f, want %.1f", save[0].Bounds.H, ControlHeight)
	}
}

// The world area cards print their heading once. The field keeps the heading as its
// accessible name, but a second visible copy was the most common noise on the page.
func TestWorldAreaCardsNameTheirFieldOnce(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	a.router.Replace("/world/" + a.session.Project.ID)
	a.world.worldOverviewExpanded = true
	a.Invalidate()
	tt.Frame()
	settlePage(tt)

	for _, heading := range []string{"世界设定", "当前局势", "剧情大纲", "本书补充指令"} {
		labels := byRole(tt, ui.RoleText, heading)
		if len(labels) != 1 {
			t.Fatalf("%q is drawn %d times as visible text; want once", heading, len(labels))
		}
		fields := byRole(tt, ui.RoleTextField, heading)
		if len(fields) != 1 {
			t.Fatalf("%q names %d fields; want one", heading, len(fields))
		}
		if fields[0].Bounds.Y < labels[0].Bounds.Y+labels[0].Bounds.H {
			t.Fatalf("%q: the field starts before its heading ends", heading)
		}
	}
}

// The provider strip and the two provider modules share one content column, so the
// strip's label and the module card's left border share the same left edge. The card's
// border is read from the frame because the accessibility tree exposes the heading, not
// the surface it sits on.
func TestSettingsProviderModulesShareTheStripEdge(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	a.router.Replace("/settings")
	tt.Frame()
	settlePage(tt)

	strip := byRole(tt, ui.RoleText, "AI 服务商")
	// DeepSeek names both the provider tab and the module heading; the module is the
	// lower one.
	titles := byRole(tt, ui.RoleText, "DeepSeek")
	title := ui.AccessInfo{}
	for _, candidate := range titles {
		if candidate.Bounds.Y > title.Bounds.Y {
			title = candidate
		}
	}
	if len(strip) == 0 || title.Bounds.W == 0 {
		t.Fatalf("settings masthead or provider module missing: %q", tt.Texts())
	}
	y := int(title.Bounds.Y + title.Bounds.H/2)
	img := tt.Image()
	outside := img.RGBAAt(int(strip[0].Bounds.X-Space6), y)
	// Scan for the card border/surface transition (ignoring soft outer shadow pixels
	// whose alpha blends only slightly away from the paper backdrop).
	edge := -1
	for x := int(strip[0].Bounds.X) - 8; x < int(title.Bounds.X); x++ {
		c := img.RGBAAt(x, y)
		dr := int(c.R) - int(outside.R)
		dg := int(c.G) - int(outside.G)
		db := int(c.B) - int(outside.B)
		if dr*dr+dg*dg+db*db > 100 {
			edge = x
			break
		}
	}
	if edge < 0 {
		t.Fatalf("no module edge between x=%0.0f and x=%0.0f", strip[0].Bounds.X-8, title.Bounds.X)
	}
	if diff := float32(edge) - strip[0].Bounds.X; diff > 1.5 || diff < -1.5 {
		t.Fatalf("provider module edge at x=%d, strip text at x=%.1f", edge, strip[0].Bounds.X)
	}
}

// A library row puts its switch beside the row button, not inside it. Nested inside the
// button the switch disappeared from the accessibility tree and could not take focus,
// while the pointer could still reach it; the row and the switch are now two controls.
func TestLibraryRowsExposeTheirTrailingSwitch(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	a.settings.UniverseEntries = []models.UniverseEntry{
		{ID: "switch-a", Title: "第一条", Kind: models.UniversePreset, Enabled: true},
		{ID: "switch-b", Title: "第二条", Kind: models.UniversePreset, Enabled: true},
	}
	a.session.Payload.EnabledUniverseEntryIDs = []string{"switch-a", "switch-b"}
	a.universe.setSelected("switch-b")
	a.universe.invalidate()
	a.router.Replace("/universe")
	tt.Frame()
	settlePage(tt)

	label := "本书启用「第一条」"
	if len(byRole(tt, ui.RoleSwitch, label)) != 1 {
		t.Fatalf("the row switch is not one switch control: %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, id := range a.session.Payload.EnabledUniverseEntryIDs {
		if id == "switch-a" {
			t.Fatalf("the switch did not turn the entry off: %v", a.session.Payload.EnabledUniverseEntryIDs)
		}
	}
	if selected := a.universe.selectedSignal().Peek(); selected != "switch-b" {
		t.Fatalf("turning a switch selected its row: %q", selected)
	}
}

// The provider strip's add action is a menu, so the mapping from its label to the
// service kind is the one path a new provider takes.
func TestProviderAddKindSelectsTheNewService(t *testing.T) {
	a := newTestApp(t)
	before := len(a.settings.Providers)
	a.providerCtrl.addProviderKind("Claude")
	if len(a.settings.Providers) != before+1 {
		t.Fatalf("providers = %d, want %d", len(a.settings.Providers), before+1)
	}
	added := a.settings.Providers[len(a.settings.Providers)-1]
	if added.Kind != models.ProviderAnthropic {
		t.Fatalf("kind = %q, want %q", added.Kind, models.ProviderAnthropic)
	}
	if a.providerCtrl.settingsProvider != len(a.settings.Providers)-1 {
		t.Fatalf("the new provider is not selected")
	}
}

// The desktop rail uses one horizontal 34 DIP row per workbench destination:
// a 16 DIP glyph and a 14 DIP label on one baseline. The vertical icon-over-label
// tile belongs to the compact icon rail.
func TestRailWorkbenchRowGeometry(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	settlePage(tt)
	rows := byRole(tt, ui.RoleButton, "创作")
	if len(rows) == 0 {
		t.Fatalf("the workbench row is missing: %q", tt.Texts())
	}
	if rows[0].Bounds.H != 34 {
		t.Fatalf("workbench row height = %.1f, want 34", rows[0].Bounds.H)
	}
	if want := SidebarWidthWide - Space4*2; rows[0].Bounds.W < want-0.5 {
		t.Fatalf("workbench row width = %.1f, want at least %.1f", rows[0].Bounds.W, want)
	}
}

// A world index row is a button, not a clickable Column inside MyGo's List: the List
// gives it a row and keeps its place, and the button gives it focus, an Enter activation
// and a name in the accessibility tree.
func TestWorldIndexRowsAreFocusableButtons(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	first := models.NewCharacterCard("某人")
	second := models.NewCharacterCard("配角甲")
	a.session.Payload.World.Characters = []models.CharacterCard{first, second}
	a.world.setWorldSection("人物卡")
	a.world.setWorldCharacter(1)
	a.router.Replace("/world/" + a.session.Project.ID)
	a.world.worldOverviewExpanded = true
	tt.Frame()
	settlePage(tt)

	rows := byRole(tt, ui.RoleButton, "某人")
	if len(rows) == 0 {
		t.Fatalf("the world index row is not a button: %q", tt.Texts())
	}
	if err := tt.Click("某人"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if selected := a.world.worldCharacterSignal().Peek(); selected != 0 {
		t.Fatalf("the row click left the detail on %d", selected)
	}
}

// The corpus add row and every entry use the same column widths, so the placeholders
// above the first row keep pointing at the fields under them.
func TestCorpusEntryColumnsMatchTheAddRow(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	a.settings.CorpusLibraries = []models.CorpusLibrary{{
		ID: "corpus-columns", Name: "浓雾对白", Enabled: true,
		Entries: []models.CorpusEntry{{
			ID: "entry-columns", Title: "短句", Category: "对白",
			Text: "海上没有路，只有雾散开后留下的一道白。",
		}},
	}}
	a.corpus.library = 0
	a.router.Replace("/materials/corpus")
	tt.Frame()
	settlePage(tt)
	// The corpus entries card follows the library card, so the add row and its entry
	// need one scroll before both are inside the clipped view.
	tt.Scroll(ui.Point{X: 640, Y: 500}, 0, 260)
	tt.Frame()

	addTitle, addCategory := ui.Rect{}, ui.Rect{}
	entryTitle, entryCategory := ui.Rect{}, ui.Rect{}
	for _, info := range tt.AccessAll() {
		if info.Role != ui.RoleTextField {
			continue
		}
		switch {
		case info.Placeholder == "标题":
			addTitle = info.Bounds
		case info.Placeholder == "环境描写":
			addCategory = info.Bounds
		case info.Value == "短句":
			entryTitle = info.Bounds
		case info.Value == "对白":
			entryCategory = info.Bounds
		}
	}
	if addTitle.W == 0 || addCategory.W == 0 || entryTitle.W == 0 || entryCategory.W == 0 {
		t.Fatalf("corpus fields missing: %q", tt.Texts())
	}
	for _, pair := range []struct {
		name     string
		add, row ui.Rect
	}{
		{"title", addTitle, entryTitle},
		{"category", addCategory, entryCategory},
	} {
		if pair.add.X != pair.row.X || pair.add.W != pair.row.W {
			t.Fatalf("%s column: add row at x=%.1f w=%.1f, entry at x=%.1f w=%.1f",
				pair.name, pair.add.X, pair.add.W, pair.row.X, pair.row.W)
		}
	}
}

func TestWorkbenchBar(t *testing.T) {
	tt := ui.NewTester(func() {
		workbenchTopBar(func() {
			ui.Button("顶栏探针").Style(style.Height(style.Fill))
		})
	}, 640, 120)
	tt.Frame()

	probes := byRole(tt, ui.RoleButton, "顶栏探针")
	if len(probes) != 1 {
		t.Fatalf("top bar probe count = %d, want 1", len(probes))
	}
	if probes[0].Bounds.H != ControlHeightRow {
		t.Fatalf("top bar content height = %.1f, want %.1f", probes[0].Bounds.H, ControlHeightRow)
	}
	if probes[0].Bounds.X != Space6 {
		t.Fatalf("top bar inset = %.1f, want %.1f", probes[0].Bounds.X, Space6)
	}
}

func TestBooleanControls(t *testing.T) {
	inlineOn, settingOn, boxOn := false, true, false
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(Space3), style.Gap(Space3)).Children(func() {
			settingsview.CompactSwitch(&inlineOn, "行内开关")
			settingsview.Switch(&settingOn, "设置开关")
			kit.Checkbox(&boxOn, "复选框")
		})
	}, 420, 260)
	tt.Frame()

	inline := byRole(tt, ui.RoleSwitch, "行内开关")
	if len(inline) != 1 {
		t.Fatalf("inline switch count = %d, want 1", len(inline))
	}
	if inline[0].Bounds.W != kit.SwitchWidth || inline[0].Bounds.H != kit.SwitchHitHeight {
		t.Fatalf("inline switch = %.0fx%.0f, want %.0fx%.0f",
			inline[0].Bounds.W, inline[0].Bounds.H, kit.SwitchWidth, kit.SwitchHitHeight)
	}
	if inline[0].Checked {
		t.Fatal("inline switch starts checked")
	}

	setting := byRole(tt, ui.RoleSwitch, "设置开关")
	if len(setting) != 1 {
		t.Fatalf("setting switch count = %d, want 1", len(setting))
	}
	if setting[0].Bounds.H != ControlHeightComfort {
		t.Fatalf("setting switch row height = %.1f, want %.1f", setting[0].Bounds.H, ControlHeightComfort)
	}
	if !setting[0].Checked {
		t.Fatal("setting switch does not expose its checked state")
	}

	box := byRole(tt, ui.RoleCheckBox, "复选框")
	if len(box) != 1 {
		t.Fatalf("checkbox count = %d, want 1", len(box))
	}
	if box[0].Bounds.H < kit.CheckboxHitHeight {
		t.Fatalf("checkbox row height = %.1f, want at least %.1f", box[0].Bounds.H, kit.CheckboxHitHeight)
	}
	if box[0].Checked {
		t.Fatal("checkbox starts checked")
	}

	if err := tt.Click("行内开关"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !inlineOn {
		t.Fatal("inline switch did not toggle")
	}
	if err := tt.Click("复选框"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !boxOn {
		t.Fatal("checkbox did not toggle")
	}
}

// The settings switch uses the native switch base, so Space toggles it while
// focused without a pointer.
func TestSettingSwitchTogglesWithKeyboard(t *testing.T) {
	on := false
	changes := 0
	tt := ui.NewTester(func() {
		settingsview.Switch(&on, "键盘开关", func() { changes++ })
	}, 420, 120)
	tt.Frame()
	if err := tt.Focus("键盘开关"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !on || changes != 1 {
		t.Fatalf("Space did not toggle: on=%v changes=%d", on, changes)
	}
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if on || changes != 2 {
		t.Fatalf("second Space did not toggle back: on=%v changes=%d", on, changes)
	}
}

func TestTranslationBar(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	a.router.Replace("/translate/" + a.session.Project.ID)
	tt.Frame()

	translationTitleX := func(tester *ui.Tester) (float32, bool) {
		for _, info := range tester.AccessAll() {
			if info.Name == "翻译工作台" && info.Bounds.W > 0 {
				return info.Bounds.X, true
			}
		}
		return 0, false
	}
	title, ok := translationTitleX(tt)
	if !ok {
		t.Fatalf("wide translation top bar has no title: %v", tt.Texts())
	}
	wantWide := SidebarWidthWide + Space1 + Space6
	if title < wantWide-1 || title > wantWide+1 {
		t.Fatalf("wide translation title x = %.1f, want %.1f", title, wantWide)
	}

	narrow := ui.NewTester(a.View, 800, 700)
	narrow.Frame()
	title, ok = translationTitleX(narrow)
	if !ok {
		t.Fatalf("narrow translation top bar has no title: %v", narrow.Texts())
	}
	wantNarrow := SidebarWidthNarrow + 1 + Space6
	if title < wantNarrow-1 || title > wantNarrow+1 {
		t.Fatalf("narrow translation title x = %.1f, want %.1f", title, wantNarrow)
	}
}
