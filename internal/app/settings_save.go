package app

import (
	"encoding/json"
	"time"
)

// settingsSaveDelay is how long an edit waits before the settings document is
// written. Typing in a corpus entry fires a change on every keystroke, and the
// document holds every library, skill and universe entry, so writing on each one
// would block the UI thread on the disk for no gain.
var settingsSaveDelay = 400 * time.Millisecond

// scheduleSettingsSave queues a settings write and returns immediately. Repeated
// calls within the delay collapse into one write.
func (a *App) scheduleSettingsSave() {
	a.refreshCoreRuntime()
	if a.settingsTimer != nil {
		a.settingsTimer.Stop()
	}
	a.settingsTimer = time.AfterFunc(settingsSaveDelay, func() {
		a.Update(func() {
			a.writeSettingsAsync()
			a.Invalidate()
		})
	})
}

// stopSettingsTimer cancels a queued settings write, so a test that ends does not leave
// one running against its temporary directory.
func (a *App) stopSettingsTimer() {
	if a.settingsTimer != nil {
		a.settingsTimer.Stop()
		a.settingsTimer = nil
	}
}

// flushSettingsSave writes the settings now and waits for the disk. Saving on
// close or from a button has to be durable before it returns, which the debounce
// cannot promise. Taking the write lock makes this the last writer even when a
// background write is still running, so a stale copy cannot overwrite it.
func (a *App) flushSettingsSave() {
	if a.settingsTimer != nil {
		a.settingsTimer.Stop()
		a.settingsTimer = nil
	}
	if err := a.saveSettingsNow(); err != nil {
		a.Error("保存设置失败：" + err.Error())
	}
}

// saveSettingsNow is the single synchronous settings writer. It invalidates
// any in-flight async snapshot and serializes with the background queue, so a
// stale snapshot can never land after a newer direct save.
func (a *App) saveSettingsNow() error {
	if a.settingsTimer != nil {
		a.settingsTimer.Stop()
		a.settingsTimer = nil
	}
	a.refreshCoreRuntime()
	data, err := a.settingsJSON()
	if err != nil {
		return err
	}
	a.settingsSeq.Add(1)
	a.settingsMu.Lock()
	err = a.store.SaveSettingsJSON(data)
	a.settingsMu.Unlock()
	return err
}

// writeSettingsAsync encodes on the UI thread, where the settings value lives, and
// leaves the write to a goroutine. One writer runs at a time and a request that
// arrives mid-write coalesces into a single follow-up.
func (a *App) writeSettingsAsync() {
	if a.settingsWriting {
		a.settingsPending = true
		return
	}
	data, err := a.settingsJSON()
	if err != nil {
		a.Error("保存设置失败：" + err.Error())
		return
	}
	a.settingsSeq.Add(1)
	seq := a.settingsSeq.Load()
	a.settingsWriting = true
	a.settingsPending = false
	st := a.store
	go func() {
		a.settingsMu.Lock()
		var writeErr error
		if seq == a.settingsSeq.Load() {
			writeErr = st.SaveSettingsJSON(data)
		}
		a.settingsMu.Unlock()
		a.runOnUI(func() {
			a.settingsWriting = false
			if writeErr != nil {
				a.Error("保存设置失败：" + writeErr.Error())
				a.Invalidate()
				return
			}
			if a.settingsPending {
				a.writeSettingsAsync()
			}
		})
	}()
}

// settingsJSON normalizes the current settings and encodes them for the writer.
// Normalize runs on the live value, so the in-memory document and the file agree
// on what is empty and what is default.
func (a *App) settingsJSON() ([]byte, error) {
	a.settings.Normalize()
	return json.MarshalIndent(a.settings, "", "  ")
}
