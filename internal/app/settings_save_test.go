package app

import (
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
	settings, err := a.store.LoadSettings()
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
	a.flushSettingsSave()

	a.settings.CorpusLibraries[0].Rules = "第一版"
	a.scheduleSettingsSave()
	if got := settingsFile(t, a); strings.Contains(got, "第一版") {
		t.Fatalf("a scheduled save reached the disk before its delay: %q", got)
	}

	a.flushSettingsSave()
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
	a.flushSettingsSave()

	for _, value := range []string{"第", "第一", "第一版"} {
		a.settings.CorpusLibraries[0].Rules = value
		a.scheduleSettingsSave()
	}
	a.flushSettingsSave()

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
