package app

import (
	"testing"
	"testing/synctest"

	"frthink/internal/core/models"
)

func TestBaselineErrorBannerShowsAndClears(t *testing.T) {
	synctest.Test(t, testBaselineErrorBannerShowsAndClears)
}

func testBaselineErrorBannerShowsAndClears(t *testing.T) {
	app := newBaselineApp(t, newBaselineStore(t))
	tt := renderBaselinePage(t, app, app.bannerRegion)
	tt.Frame()

	app.Error("测试错误")
	waitForBaselineText(t, tt, "测试错误", true)
	if err := tt.Click("关闭"); err != nil {
		t.Fatalf("click close: %v", err)
	}
	waitForBaselineText(t, tt, "测试错误", false)
}

func TestBaselineRouteSwitchUpdatesPage(t *testing.T) {
	synctest.Test(t, testBaselineRouteSwitchUpdatesPage)
}

func testBaselineRouteSwitchUpdatesPage(t *testing.T) {
	app := newBaselineApp(t, newBaselineStore(t))
	tt := renderBaselinePage(t, app, app.routedPage)

	waitForBaselineText(t, tt, "书架", true)
	app.switchPage("/settings")
	waitForBaselineText(t, tt, "设置", true)
}

func TestBaselineCloseProjectReturnsToLibrary(t *testing.T) {
	synctest.Test(t, testBaselineCloseProjectReturnsToLibrary)
}

func testBaselineCloseProjectReturnsToLibrary(t *testing.T) {
	app := newBaselineApp(t, newBaselineStore(t))
	tt := renderBaselinePage(t, app, app.routedPage)

	app.switchPage("/settings")
	waitForBaselineText(t, tt, "设置", true)
	app.shelf.CloseProject()
	waitForBaselineText(t, tt, "书架", true)
}

func TestBaselineRefreshProjectsUpdatesLibrary(t *testing.T) {
	synctest.Test(t, testBaselineRefreshProjectsUpdatesLibrary)
}

func testBaselineRefreshProjectsUpdatesLibrary(t *testing.T) {
	app := newBaselineApp(t, newBaselineStore(t))
	tt := renderBaselinePage(t, app, app.routedPage)

	waitForBaselineText(t, tt, "还没有书项目", true)
	if _, err := app.ws.CreateProject("新书"); err != nil {
		t.Fatalf("CreateProject: %v", err)
	}
	app.shelf.RefreshProjects()
	waitForBaselineText(t, tt, "新书", true)
}

func TestBaselineTokenUsageCardRenders(t *testing.T) {
	synctest.Test(t, testBaselineTokenUsageCardRenders)
}

func testBaselineTokenUsageCardRenders(t *testing.T) {
	app := newBaselineApp(t, newBaselineStore(t))
	tt := renderBaselinePage(t, app, app.settingsCtrl.tokenUsageCard)

	waitForBaselineText(t, tt, "用量概览", true)
	waitForBaselineText(t, tt, "累计消耗 token", true)
	waitForBaselineText(t, tt, "还没有打开的书", true)
}

func TestBaselineFontChangePublishesSignals(t *testing.T) {
	synctest.Test(t, testBaselineFontChangePublishesSignals)
}

func testBaselineFontChangePublishesSignals(t *testing.T) {
	app := newBaselineApp(t, newBaselineStore(t))
	defer app.saver.stop()
	s := NewSession(models.Project{ID: "font-book", Title: "字体"}, models.ProjectPayload{}, "", nil)
	app.session = s
	rev := app.rev.Peek()
	previewRev := app.appearance.previewRev.Peek()
	bodyRev := s.reader.readerBodySignal().Peek()
	fontRev := s.reader.readerFontSignal().Peek()

	app.settings.UIFont = models.ReaderFontSerif
	app.appearance.FontChanged(true)
	if got, want := app.uiFontSignal().Peek(), app.uiFontFamily(); got != want {
		t.Fatalf("uiFont signal = %q, want %q", got, want)
	}
	if s.reader.readerBodySignal().Peek() != bodyRev || s.reader.readerFontSignal().Peek() != fontRev {
		t.Fatalf("UI font change bumped reader signals")
	}
	if app.rev.Peek() != rev {
		t.Fatalf("UI font change bumped page rev")
	}
	if app.appearance.previewRev.Peek() != previewRev {
		t.Fatalf("UI font change bumped preview")
	}

	app.appearance.FontChanged(false)
	if s.reader.readerBodySignal().Peek() == bodyRev || s.reader.readerFontSignal().Peek() == fontRev {
		t.Fatalf("reader font change did not bump reader signals")
	}
	if app.appearance.previewRev.Peek() == previewRev {
		t.Fatalf("reader font change did not bump preview")
	}
	if app.rev.Peek() != rev {
		t.Fatalf("reader font change bumped page rev")
	}
}
