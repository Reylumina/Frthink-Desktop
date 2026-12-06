package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

// settlePage lets a routed page finish its panel transition before the test reads a
// frame. The transition is a spring of about a third of a second; a single Frame after
// Replace captures the first frame, where the page is still invisible.
func settlePage(tt *ui.Tester) {
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
}

// accessWithRoleAndName returns the accessibility entries with one role and name, so a
// test can tell the card's heading from the text field it names.
func accessWithRoleAndName(tt *ui.Tester, role ui.Role, name string) []ui.AccessInfo {
	matches := make([]ui.AccessInfo, 0, 1)
	for _, info := range tt.AccessAll() {
		if info.Role == role && info.Name == name {
			matches = append(matches, info)
		}
	}
	return matches
}

// A page header puts a 36 DIP primary beside a secondary control. The two used to be 36
// and 32, which left the row sitting on two baselines; the secondary now uses the same
// height whenever it shares a row with the primary.
func TestPageHeaderActionsShareOneHeight(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	a.router.Replace("/world/" + a.session.Project.ID)
	a.worldOverviewExpanded = true
	tt.Frame()
	settlePage(tt)

	save := accessWithRoleAndName(tt, ui.RoleButton, "保存")
	if len(save) == 0 {
		t.Fatalf("the save action is missing: %q", tt.Texts())
	}
	back := accessWithRoleAndName(tt, ui.RoleButton, "返回创作")
	if len(back) == 0 {
		t.Fatalf("the back action is missing: %q", tt.Texts())
	}
	if save[0].Bounds.H != back[0].Bounds.H {
		t.Fatalf("header actions are %.1f and %.1f DIP high", save[0].Bounds.H, back[0].Bounds.H)
	}
	if save[0].Bounds.H != ControlHeightLarge {
		t.Fatalf("header action height = %.1f, want %.1f", save[0].Bounds.H, ControlHeightLarge)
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
	a.worldOverviewExpanded = true
	tt.Frame()
	settlePage(tt)

	for _, heading := range []string{"世界设定", "当前局势", "剧情大纲", "本书补充指令"} {
		labels := accessWithRoleAndName(tt, ui.RoleText, heading)
		if len(labels) != 1 {
			t.Fatalf("%q is drawn %d times as visible text; want once", heading, len(labels))
		}
		fields := accessWithRoleAndName(tt, ui.RoleTextField, heading)
		if len(fields) != 1 {
			t.Fatalf("%q names %d fields; want one", heading, len(fields))
		}
		if fields[0].Bounds.Y < labels[0].Bounds.Y+labels[0].Bounds.H {
			t.Fatalf("%q: the field starts before its heading ends", heading)
		}
	}
}

// The provider strip and the two provider modules are one content column. A wrapper
// card used to inset the modules by another 24 DIP, so the strip's label and the module
// card's left border did not share a left edge. The card's border is read from the frame
// because the accessibility tree exposes the heading, not the surface it sits on.
func TestSettingsProviderModulesShareTheStripEdge(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1440, 900)
	newBook(t, tt)
	tt.Frame()
	a.router.Replace("/settings")
	tt.Frame()
	settlePage(tt)

	strip := accessWithRoleAndName(tt, ui.RoleText, "AI 服务商")
	// DeepSeek names both the provider tab and the module heading; the module is the
	// lower one.
	titles := accessWithRoleAndName(tt, ui.RoleText, "DeepSeek")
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
	a.universeSelected = "switch-b"
	a.router.Replace("/universe")
	tt.Frame()
	settlePage(tt)

	label := "本书启用「第一条」"
	if len(accessWithRoleAndName(tt, ui.RoleSwitch, label)) != 1 {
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
	if a.universeSelected != "switch-b" {
		t.Fatalf("turning a switch selected its row: %q", a.universeSelected)
	}
}

// The provider strip's add action is a menu, so the mapping from its label to the
// service kind is the one path a new provider takes.
func TestProviderAddKindSelectsTheNewService(t *testing.T) {
	a := newTestApp(t)
	before := len(a.settings.Providers)
	a.addProviderKind("Claude")
	if len(a.settings.Providers) != before+1 {
		t.Fatalf("providers = %d, want %d", len(a.settings.Providers), before+1)
	}
	added := a.settings.Providers[len(a.settings.Providers)-1]
	if added.Kind != models.ProviderAnthropic {
		t.Fatalf("kind = %q, want %q", added.Kind, models.ProviderAnthropic)
	}
	if a.settingsProvider != len(a.settings.Providers)-1 {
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
	rows := accessWithRoleAndName(tt, ui.RoleButton, "创作")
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
	a.worldSection = "人物卡"
	a.worldCharacter = 1
	a.router.Replace("/world/" + a.session.Project.ID)
	a.worldOverviewExpanded = true
	tt.Frame()
	settlePage(tt)

	rows := accessWithRoleAndName(tt, ui.RoleButton, "某人")
	if len(rows) == 0 {
		t.Fatalf("the world index row is not a button: %q", tt.Texts())
	}
	if err := tt.Click("某人"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.worldCharacter != 0 {
		t.Fatalf("the row click left the detail on %d", a.worldCharacter)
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
	a.corpusLibrary = 0
	a.router.Replace("/materials/corpus")
	tt.Frame()
	settlePage(tt)
	// The corpus entries card follows the library card, so the add row and its entry
	// need one scroll before both are inside the clipped view.
	tt.Scroll(640, 500, 0, 260)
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
