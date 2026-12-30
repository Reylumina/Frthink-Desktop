package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func (a *App) addSkill(agentID string) {
	a.settingsService.addSkill(agentID)
	a.scheduleSettingsSave()
	a.bumpAgents()
}

func (a *App) removeSkill(id string) {
	a.settingsService.removeSkill(id)
	a.scheduleSettingsSave()
	a.bumpAgents()
}

func (a *App) toggleBinding(sk *ui.Store[models.SkillProfile], agentID string) {
	a.settingsService.toggleBinding(sk, agentID)
	a.scheduleSettingsSave()
	a.bumpAgents()
}

func (a *App) addShortcut(name, text string) {
	a.settingsService.addShortcut(name, text)
	a.scheduleSettingsSave()
}

func (a *App) removeShortcut(id string) {
	a.settingsService.removeShortcut(id)
	a.scheduleSettingsSave()
}

func (a *App) bumpAgents() {
	sig := a.agentsRevSignal()
	writeSignal(a, sig, sig.Peek()+1)
}

// commit installs next and writes it once. A failed write puts back the
// previous in-memory settings and refreshes the PC Core snapshot.
func (a *App) commit(previous, next models.AppSettings, reconcile bool) error {
	a.replace(next)
	if reconcile {
		a.reconcileCredentials()
	}
	if err := a.saveNow(); err != nil {
		a.replace(previous)
		a.pcCoreCtrl.refreshRuntime()
		return err
	}
	return nil
}
