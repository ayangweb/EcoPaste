//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

// buildShortcutsPage lays out the shortcuts tab: global hotkeys first, then
// the in-app panel shortcuts. Customizable rows reuse the hotkey recorder;
// fixed actions only expose an enable switch.
func (v *SettingsView) buildShortcutsPage() {
	document := v.newPage("shortcuts")
	top := 18.0

	_, cardTop := v.addSectionCardInfo(document, top, i18n.SettingsShortcutsGlobal, i18n.SettingsShortcutsGlobalNote, 2)
	v.addShortcutField(document, settingsRowTop(cardTop, 0), i18n.SettingsOpenClipboard, "shortcuts.openClipboard",
		func(s presentation.SettingsValues) string { return s.OpenClipboardShortcut })
	v.addInfoAfterText(document, settingsContentX+settingsRowInset,
		settingsRowTop(cardTop, 0)+settingsRowHeight/2, i18n.SettingsOpenClipboard,
		systemFont(13), i18n.SettingsShortcutRule)
	v.addShortcutField(document, settingsRowTop(cardTop, 1), i18n.SettingsOpenPreference, "shortcuts.openPreference",
		func(s presentation.SettingsValues) string { return s.OpenPreferenceShortcut })
	v.addInfoAfterText(document, settingsContentX+settingsRowInset,
		settingsRowTop(cardTop, 1)+settingsRowHeight/2, i18n.SettingsOpenPreference,
		systemFont(13), i18n.SettingsShortcutRule)
	top = cardTop + 2*settingsRowHeight + settingsGroupGap

	actions := shortcut.AppActions()
	_, cardTop = v.addSectionCardInfo(document, top, i18n.SettingsShortcutsApp, i18n.SettingsShortcutsAppNote, len(actions))
	for index, action := range actions {
		y := settingsRowTop(cardTop, index)
		id := action.ID
		path := shortcut.AppActionPath(id)
		if action.Customizable {
			v.addShortcutRecorder(document, y, action.Label, path, i18n.SettingsShortcutsDisabled,
				func(s presentation.SettingsValues) string { return s.AppShortcuts[id].Binding })
			continue
		}
		v.addSwitch(document, y, action.Label, path,
			func(s presentation.SettingsValues) bool { return s.AppShortcuts[id].Enabled })
	}
	v.finishPage(document)
}
