package app

import (
	"github.com/egoist/mygo/ui"

	"frthink/internal/core/models"
)

func (c *settingsController) addSkill(agentID string) {
	a := c.app
	a.addSkill(agentID)
	a.scheduleSettingsSave()
	c.bumpAgents()
}

func (c *settingsController) removeSkill(id string) {
	a := c.app
	a.removeSkill(id)
	a.scheduleSettingsSave()
	c.bumpAgents()
}

func (c *settingsController) toggleBinding(sk *ui.Store[models.SkillProfile], agentID string) {
	a := c.app
	a.toggleBinding(sk, agentID)
	a.scheduleSettingsSave()
	c.bumpAgents()
}

func (c *settingsController) AddChatShortcut(name, text string) {
	a := c.app
	a.addShortcut(name, text)
	a.scheduleSettingsSave()
}

func (c *settingsController) RemoveChatShortcut(id string) {
	a := c.app
	a.removeShortcut(id)
	a.scheduleSettingsSave()
}

func (c *settingsController) bumpAgents() {
	sig := c.agentsRevSignal()
	writeSignal(c.app, sig, sig.Peek()+1)
}

// commit installs next and writes it once. A failed write puts back the
// previous in-memory settings and refreshes the PC Core snapshot.
func (c *settingsController) commit(previous, next models.AppSettings, reconcile bool) error {
	a := c.app
	a.replace(next)
	if reconcile {
		a.providerCtrl.reconcileCredentials()
	}
	if err := a.saveNow(); err != nil {
		a.replace(previous)
		a.pcCoreCtrl.refreshRuntime()
		return err
	}
	return nil
}
