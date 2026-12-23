package app

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"frthink/internal/design"
	"frthink/internal/kit"
)

func TestReaderDarkThemeUsesSingleInkSource(t *testing.T) {
	light := design.PaletteFor(design.ThemeEditorial, false)
	dark := readerDarkTheme(&ui.Theme{Text: light.Ink, Background: light.Shell})
	if dark.Text != design.ReaderDarkInk {
		t.Fatalf("reader dark Text = %v, want ReaderDarkInk %v", dark.Text, design.ReaderDarkInk)
	}

	var got style.Color
	tt := ui.NewTester(func() {
		ui.Themed(dark).Children(func() {
			got = (&App{}).readerInk()
		})
	}, 200, 100)
	tt.Frame()
	if got != design.ReaderDarkInk {
		t.Fatalf("readerInk inside dark theme = %v, want %v", got, design.ReaderDarkInk)
	}
}

func TestWorkbenchTopBarUsesSharedHeightAndInset(t *testing.T) {
	tt := ui.NewTester(func() {
		workbenchTopBar(func() {
			ui.Button("顶栏探针").Style(style.Height(style.Fill))
		})
	}, 640, 120)
	tt.Frame()

	probes := accessWithRoleAndName(tt, ui.RoleButton, "顶栏探针")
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

func TestBooleanControlsShareUnifiedGeometryAndSemantics(t *testing.T) {
	inlineOn, settingOn, boxOn := false, true, false
	tt := ui.NewTester(func() {
		ui.Column().Style(style.Padding(Space3), style.Gap(Space3)).Children(func() {
			compactSwitch(&inlineOn, "行内开关")
			settingSwitch(&settingOn, "设置开关")
			checkBox(&boxOn, "复选框")
		})
	}, 420, 260)
	tt.Frame()

	inline := accessWithRoleAndName(tt, ui.RoleSwitch, "行内开关")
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

	setting := accessWithRoleAndName(tt, ui.RoleSwitch, "设置开关")
	if len(setting) != 1 {
		t.Fatalf("setting switch count = %d, want 1", len(setting))
	}
	if setting[0].Bounds.H != ControlHeightComfort {
		t.Fatalf("setting switch row height = %.1f, want %.1f", setting[0].Bounds.H, ControlHeightComfort)
	}
	if !setting[0].Checked {
		t.Fatal("setting switch does not expose its checked state")
	}

	box := accessWithRoleAndName(tt, ui.RoleCheckBox, "复选框")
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
		settingSwitch(&on, "键盘开关", func() { changes++ })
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

func TestChapterTitleTokensStayOnSharedScale(t *testing.T) {
	if ChapterTitleSize != 20 {
		t.Fatalf("ChapterTitleSize = %.1f, want 20", ChapterTitleSize)
	}
	if TypeSubtitleSize != 20 {
		t.Fatalf("TypeSubtitleSize = %.1f, want 20", TypeSubtitleSize)
	}
	if ChapterTitleLine != 1.25 {
		t.Fatalf("ChapterTitleLine = %.2f, want 1.25", ChapterTitleLine)
	}
	if TypeSubtitleLine != 1.25 {
		t.Fatalf("TypeSubtitleLine = %.2f, want 1.25", TypeSubtitleLine)
	}
}

func TestTranslationTopBarUsesSharedInset(t *testing.T) {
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
