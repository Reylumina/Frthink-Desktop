package app

import (
	"encoding/json"
	"sync"
	"time"

	"frthink/internal/engine/workspace"
)

// settingsSaveDelay is how long an edit waits before the settings document is
// written. Typing in a corpus entry fires a change on every keystroke, and the
// document holds every library, skill and universe entry, so writing on each one
// would block the UI thread on the disk for no gain.
var settingsSaveDelay = 400 * time.Millisecond

// settingsSaver owns the debounce, single-flight writer and disk serialization.
// It does not know App: the composition root supplies dispatch and error hooks.
type settingsSaver struct {
	ws       *workspace.Service
	timer    *time.Timer
	writer   workspace.CoalescedWriter[[]byte]
	mu       sync.Mutex
	dispatch func(func())
	report   func(error)
}

func newSaver(ws *workspace.Service, dispatch func(func()), report func(error)) *settingsSaver {
	return &settingsSaver{ws: ws, dispatch: dispatch, report: report}
}

func (s *settingsSaver) schedule(encode func() ([]byte, error)) {
	s.stop()
	s.timer = time.AfterFunc(settingsSaveDelay, func() {
		s.dispatch(func() {
			s.write(encode)
		})
	})
}

func (s *settingsSaver) stop() {
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
}

func (s *settingsSaver) save(encode func() ([]byte, error)) error {
	s.stop()
	data, err := encode()
	if err != nil {
		return err
	}
	s.writer.CancelPending()
	s.mu.Lock()
	err = s.ws.SaveSettingsJSON(data)
	s.mu.Unlock()
	return err
}

func (s *settingsSaver) write(encode func() ([]byte, error)) {
	data, err := encode()
	if err != nil {
		s.report(err)
		return
	}
	s.writer.Enqueue(
		data,
		func(_, next []byte) []byte { return next },
		func(seq uint64, data []byte) {
			s.mu.Lock()
			var writeErr error
			if s.writer.IsCurrent(seq) {
				writeErr = s.ws.SaveSettingsJSON(data)
			}
			s.mu.Unlock()
			if writeErr != nil {
				s.dispatch(func() {
					s.report(writeErr)
				})
			}
		},
	)
}

func (a *App) scheduleSettingsSave() {
	a.pcCoreCtrl.refreshRuntime()
	a.saver.schedule(a.encodeSettings)
}

func (a *App) stopSave() {
	a.saver.stop()
}

func (a *App) flush() {
	a.saver.stop()
	if err := a.saveNow(); err != nil {
		a.Error("保存设置失败：" + err.Error())
	}
}

func (a *App) saveNow() error {
	a.pcCoreCtrl.refreshRuntime()
	return a.saver.save(a.encodeSettings)
}

func (a *App) encodeSettings() ([]byte, error) {
	settings := a.snapshot()
	settings.Normalize()
	return json.MarshalIndent(settings, "", "  ")
}

func (a *App) reportSaveError(err error) {
	a.Error("保存设置失败：" + err.Error())
	a.Invalidate()
}
