//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func (v *SettingsView) buildDataPage() {
	document := v.newPage("data")
	top := 18.0

	_, cardTop := v.addSectionCardInfo(document, top, i18n.SettingsHistorySensitive, i18n.SettingsHistoryHint, 1)
	v.addPopup(document, settingsRowTop(cardTop, 0), i18n.SettingsSecretHandling, "sensitive.handling",
		[]settingsOption{
			{Key: i18n.SettingsSecretMask, Value: "mask"},
			{Key: i18n.SettingsSecretSkip, Value: "skip"},
			{Key: i18n.SettingsSecretShow, Value: "show"},
		}, func(s presentation.SettingsValues) string { return s.SecretHandling })
	top = cardTop + settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCardInfo(document, top, i18n.SettingsDeletionBehavior, i18n.SettingsDeletionIntro, 1)
	v.addSwitch(document, settingsRowTop(cardTop, 0), i18n.SettingsDeleteConfirm, "content.confirmDelete",
		func(s presentation.SettingsValues) bool { return s.ConfirmDelete })
	top = cardTop + settingsRowHeight + settingsGroupGap

	v.buildStorageSection(document, top)
	v.finishPage(document)
}
