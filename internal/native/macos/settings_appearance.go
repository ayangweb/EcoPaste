//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func (v *SettingsView) buildAppearancePage() {
	document := v.newPage("appearance")
	top := 18.0

	_, cardTop := v.addSectionCard(document, top, i18n.SettingsAppearanceGroup, 2)
	v.addPopup(document, settingsRowTop(cardTop, 0), i18n.SettingsTheme, "appearance.theme",
		[]settingsOption{
			{Key: i18n.SettingsThemeAuto, Value: "auto"},
			{Key: i18n.SettingsThemeLight, Value: "light"},
			{Key: i18n.SettingsThemeDark, Value: "dark"},
		},
		func(s presentation.SettingsValues) string { return s.Theme })
	v.addPopup(document, settingsRowTop(cardTop, 1), i18n.SettingsLanguage, "appearance.language",
		[]settingsOption{
			{Key: i18n.SettingsLanguageAuto, Value: "auto"},
			{Key: i18n.SettingsLanguageZh, Value: "zh-CN"},
			{Key: i18n.SettingsLanguageEn, Value: "en-US"},
		},
		func(s presentation.SettingsValues) string { return s.Language })
	top = cardTop + 2*settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCardInfo(document, top, i18n.SettingsDisplayDensity, i18n.SettingsDensityHint, 2)
	v.addPopup(document, settingsRowTop(cardTop, 0), i18n.SettingsDensityLevel, "display.density",
		[]settingsOption{
			{Key: i18n.SettingsDensityCompact, Value: "compact"},
			{Key: i18n.SettingsDensityStandard, Value: "standard"},
			{Key: i18n.SettingsDensityComfortable, Value: "comfortable"},
		}, func(s presentation.SettingsValues) string { return s.Density })
	v.addPopup(document, settingsRowTop(cardTop, 1), i18n.SettingsTimeFormat, "display.timeFormat",
		[]settingsOption{
			{Key: i18n.SettingsTimeRelative, Value: "relative"},
			{Key: i18n.SettingsTimeAbsolute, Value: "absolute"},
		}, func(s presentation.SettingsValues) string { return s.TimeFormat })
	v.finishPage(document)
}
