//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// buildShortcutsPage lays out the shortcuts tab: global hotkeys first, then
// the in-app panel shortcuts. Every row keeps the same controls — binding,
// reset and enable switch — while fixed actions show a disabled binding field.
func (v *SettingsView) buildShortcutsPage() {
	document := v.newPage("shortcuts")
	top := 18.0

	globals := shortcut.GlobalActions()
	_, cardTop := v.addSectionCardInfo(document, top, i18n.SettingsShortcutsGlobal, i18n.SettingsShortcutsGlobalNote, len(globals))
	for index, action := range globals {
		v.addShortcutRow(document, settingsRowTop(cardTop, index), action, i18n.SettingsShortcutRule)
	}
	top = cardTop + float64(len(globals))*settingsRowHeight + settingsGroupGap

	actions := shortcut.AppActions()
	_, cardTop = v.addSectionCardInfo(document, top, i18n.SettingsShortcutsApp, i18n.SettingsShortcutsAppNote, len(actions))
	for index, action := range actions {
		v.addShortcutRow(document, settingsRowTop(cardTop, index), action, "")
	}
	v.finishPage(document)
}
