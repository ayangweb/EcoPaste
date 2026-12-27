package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
)

// requestRunAsAdmin asks before enabling administrator launch because Windows
// restarts the app and may show a UAC prompt. Disabling does not need a
// confirmation dialog.
func (s *settingsState) requestRunAsAdmin(enabled bool) {
	if s.readOnly || s.model == nil || s.post == nil || s.scope == nil || s.adminBusy.Get() {
		return
	}
	if !enabled {
		s.beginRunAsAdmin(false)
		return
	}
	confirm := i18n.T(i18n.SettingsAdminRestartConfirm)
	base.ShowAlertDialog(s.scope, base.AlertDialog{
		Title:         i18n.T(i18n.SettingsAdminRestartTitle),
		Description:   i18n.T(i18n.SettingsAdminRestartBody),
		CloseOnEscape: core.ToggleOn,
		Actions: []core.AlertAction{
			{Label: confirm, Role: core.AlertDefault},
			{Label: i18n.T(i18n.CommonCancel), Role: core.AlertCancel},
		},
	}, func(label string) {
		if label == confirm {
			s.beginRunAsAdmin(true)
		}
	})
}

func (s *settingsState) beginRunAsAdmin(enabled bool) {
	if s.readOnly || s.model == nil || s.post == nil || s.adminBusy.Get() {
		return
	}
	current := s.values.Get()
	s.adminRestarting = enabled != current.RunningAsAdmin
	s.adminBusy.Set(true)
	s.values.Update(func(v presentation.SettingsValues) presentation.SettingsValues {
		return applySettingValue(v, "general.runAsAdmin", enabled)
	})
	s.applyRemote("general.runAsAdmin", enabled, func() {
		s.replaceValues(s.model.Load())
	})
}
