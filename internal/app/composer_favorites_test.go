package app

import (
	"slices"
	"testing"

	"frthink/internal/core/backup"
	"frthink/internal/core/models"
)

func TestComposerFavoriteModels(t *testing.T) {
	a := newTestApp(t)
	a.settings.Providers = []models.ProviderSetting{models.NewProviderSetting(models.ProviderDeepSeek)}
	active := &a.settings.Providers[0]
	active.Model = "deepseek-chat"
	a.settings.ActiveProviderID = active.ID
	a.providerCtrl.apiKeys = map[string]string{active.ID: "k"}
	a.providerCtrl.chatModelOptions = map[string][]string{
		active.ID: {"deepseek-chat", "deepseek-reasoner"},
	}
	a.pcCoreCtrl.remoteLoaded = true
	a.pcCoreCtrl.remoteEnabled = true
	a.pcCoreCtrl.remoteModels = []string{"core-local/qwen2.5-14b"}

	tt := newAppTester(t, a, 1280, 820)
	newBook(t, tt)
	tt.Frame()
	if err := tt.Click("模型与思考"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for _, want := range []string{"deepseek-chat", "deepseek-reasoner", "core-local/qwen2.5-14b", "仅收藏"} {
		if !tt.HasText(want) {
			t.Fatalf("model panel missing %q: %q", want, tt.Texts())
		}
	}

	for _, label := range []string{"收藏 deepseek-chat", "收藏 core-local/qwen2.5-14b"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		tt.Frame()
	}
	if !slices.Equal(a.settings.FavoriteModelIDs, []string{"deepseek-chat", "core-local/qwen2.5-14b"}) {
		t.Fatalf("favorites = %v", a.settings.FavoriteModelIDs)
	}
	if !tt.HasText("收藏模型") {
		t.Fatalf("favorite group missing: %q", tt.Texts())
	}

	if err := tt.Click("仅收藏"); err != nil {
		t.Fatalf("click 仅收藏: %v", err)
	}
	tt.Frame()
	if !tt.HasText("deepseek-chat") || !tt.HasText("core-local/qwen2.5-14b") {
		t.Fatalf("favorite models missing in filter: %q", tt.Texts())
	}
	if tt.HasText("deepseek-reasoner") {
		t.Fatalf("unfavorited model leaked into filter: %q", tt.Texts())
	}

	if err := tt.Click("仅收藏"); err != nil {
		t.Fatalf("unclick 仅收藏: %v", err)
	}
	tt.Frame()
	if !tt.HasText("deepseek-reasoner") {
		t.Fatalf("unfiltered list missing model: %q", tt.Texts())
	}

	if err := tt.Click("取消收藏 core-local/qwen2.5-14b"); err != nil {
		t.Fatalf("click unstar: %v", err)
	}
	tt.Frame()
	if !slices.Equal(a.settings.FavoriteModelIDs, []string{"deepseek-chat"}) {
		t.Fatalf("favorites after unstar = %v", a.settings.FavoriteModelIDs)
	}

	if err := a.saveNow(); err != nil {
		t.Fatal(err)
	}
	loaded, err := a.ws.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(loaded.FavoriteModelIDs, []string{"deepseek-chat"}) {
		t.Fatalf("saved favorites = %v", loaded.FavoriteModelIDs)
	}
	settingsObj := backup.SettingsObject(models.CloneAppSettings(loaded))
	if _, ok := settingsObj["favoriteModelIds"]; !ok {
		t.Fatal("backup settings missing favoriteModelIds")
	}
}
