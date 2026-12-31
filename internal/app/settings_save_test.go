package app

import (
	"slices"
	"strings"
	"testing"
	"time"

	"frthink/internal/core/models"
)

// settingsFile reads settings.json from the store the app was built with, so a
// test can see what actually reached the disk.
// settingsFile reads the written settings as text. A background write can hold
// settings.json for a moment on Windows, so a failed read reports empty and the caller's
// waitFor tries again instead of failing on the lock.
func settingsFile(t *testing.T, a *App) string {
	t.Helper()
	settings, err := a.ws.Store().LoadSettings()
	if err != nil {
		return ""
	}
	encoded := ""
	for _, library := range settings.CorpusLibraries {
		encoded += library.Rules + "\n"
	}
	return encoded
}

// A scheduled write must not reach the disk before its delay, or typing would
// still write on every keystroke, only later.
func TestScheduledSettingsSaveWaitsForItsDelay(t *testing.T) {
	previous := settingsSaveDelay
	settingsSaveDelay = time.Hour
	t.Cleanup(func() { settingsSaveDelay = previous })

	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{{ID: "c1", Name: "语料", Enabled: true}}
	a.flush()

	a.settings.CorpusLibraries[0].Rules = "第一版"
	a.scheduleSettingsSave()
	if got := settingsFile(t, a); strings.Contains(got, "第一版") {
		t.Fatalf("a scheduled save reached the disk before its delay: %q", got)
	}

	a.flush()
	if got := settingsFile(t, a); !strings.Contains(got, "第一版") {
		t.Fatalf("flush did not write the pending change: %q", got)
	}
}

// Several edits inside one delay window collapse into one write, and the file
// ends up holding the last value rather than the first.
func TestSettingsSaveCoalescesTyping(t *testing.T) {
	previous := settingsSaveDelay
	settingsSaveDelay = time.Hour
	t.Cleanup(func() { settingsSaveDelay = previous })

	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{{ID: "c1", Name: "语料", Enabled: true}}
	a.flush()

	for _, value := range []string{"第", "第一", "第一版"} {
		a.settings.CorpusLibraries[0].Rules = value
		a.scheduleSettingsSave()
	}
	a.flush()

	got := settingsFile(t, a)
	if !strings.Contains(got, "第一版") || strings.Contains(got, "第一\n") {
		t.Fatalf("the file does not hold the last value: %q", got)
	}
}

// The debounced path itself writes without a flush, which is what the timer does
// while the author keeps typing.
func TestSettingsSaveWritesInTheBackground(t *testing.T) {
	previous := settingsSaveDelay
	settingsSaveDelay = time.Millisecond
	t.Cleanup(func() { settingsSaveDelay = previous })

	a := newTestApp(t)
	a.settings.CorpusLibraries = []models.CorpusLibrary{{ID: "c1", Name: "语料", Enabled: true}}
	a.settings.CorpusLibraries[0].Rules = "后台写入"
	a.scheduleSettingsSave()

	waitFor(t, "the background settings write", func() bool {
		return strings.Contains(settingsFile(t, a), "后台写入")
	})
}

func TestSettingsServiceSnapshotNoDrift(t *testing.T) {
	settings := models.NewSettings()
	svc := newSettings(settings)

	// Mutate providers via single-entry helper and verify snapshot matches store.
	svc.mutateProviders(func(list *[]models.ProviderSetting) {
		p := models.NewProviderSetting(models.ProviderDeepSeek)
		p.ID = "prov-1"
		p.Model = "deepseek-chat"
		*list = append(*list, p)
	})

	snap := svc.snapshot()
	if !slices.ContainsFunc(snap.Providers, func(p models.ProviderSetting) bool {
		return p.ID == "prov-1" && p.Model == "deepseek-chat"
	}) {
		t.Fatalf("expected mutated provider in snapshot, got %+v", snap.Providers)
	}

	// Direct store update must also be reflected in snapshot (no dual-truth drift).
	updated := slices.Clone(svc.providers.Peek())
	updated[0].Model = "deepseek-reasoner"
	svc.providers.Set(updated)
	snap = svc.snapshot()
	if snap.Providers[0].Model != "deepseek-reasoner" {
		t.Fatalf("expected snapshot to reflect providers store, got %q", snap.Providers[0].Model)
	}

	// Agents store update must also be reflected in snapshot.
	svc.agents.Update(func(list *[]models.AgentProfile) {
		*list = append(*list, models.AgentProfile{ID: "ag-1", Name: "编辑"})
	})
	initialPresets := len(settings.GlobalPresetItems)
	svc.addGlobalPreset()
	svc.addAIFlavorRule()
	svc.aiFlavorRules.Update(func(list *[]models.AIFlavorRule) {
		(*list)[0].Text = "禁用排比"
	})
	snap = svc.snapshot()
	if !slices.ContainsFunc(snap.Agents, func(ag models.AgentProfile) bool {
		return ag.ID == "ag-1" && ag.Name == "编辑"
	}) {
		t.Fatalf("expected agents store update in snapshot, got %+v", snap.Agents)
	}
	if len(snap.GlobalPresetItems) != initialPresets+1 || len(snap.AIFlavorRuleItems) != 1 {
		t.Fatalf("expected preset and flavor rule store updates in snapshot, got presets=%d rules=%d",
			len(snap.GlobalPresetItems), len(snap.AIFlavorRuleItems))
	}
	if snap.EffectiveAIFlavorRules() != "禁用排比" {
		t.Fatalf("EffectiveAIFlavorRules = %q, want %q", snap.EffectiveAIFlavorRules(), "禁用排比")
	}
}
