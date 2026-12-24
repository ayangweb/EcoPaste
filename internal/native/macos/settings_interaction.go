//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func (v *SettingsView) buildInteractionPage() {
	document := v.newPage("interaction")
	top := 18.0

	_, cardTop := v.addSectionCardInfo(document, top, i18n.SettingsWindowOpen, i18n.SettingsWindowHint, 4)
	v.addPopup(document, settingsRowTop(cardTop, 0), i18n.SettingsPosition, "window.position",
		[]settingsOption{
			{Key: i18n.SettingsPositionFollow, Value: "followCursor"},
			{Key: i18n.SettingsPositionCenter, Value: "center"},
			{Key: i18n.SettingsPositionKeep, Value: "remember"},
		}, func(s presentation.SettingsValues) string { return s.WindowPosition })
	v.addSwitch(document, settingsRowTop(cardTop, 1), i18n.SettingsClearFilters, "window.clearFiltersOnOpen",
		func(s presentation.SettingsValues) bool { return s.ClearFiltersOnOpen })
	v.addSwitch(document, settingsRowTop(cardTop, 2), i18n.SettingsScrollTop, "window.scrollToTopOnOpen",
		func(s presentation.SettingsValues) bool { return s.ScrollToTopOnOpen })
	v.addSwitch(document, settingsRowTop(cardTop, 3), i18n.SettingsCompactCategories, "window.compactCategories",
		func(s presentation.SettingsValues) bool { return s.CompactCategories })
	top = cardTop + 4*settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCardInfo(document, top, i18n.SettingsInteractionContent, i18n.SettingsInteractionIntro, 4)
	v.addPopup(document, settingsRowTop(cardTop, 0), i18n.SettingsClickAction, "content.autoPaste",
		[]settingsOption{
			{Key: i18n.SettingsDisabled, Value: "disabled"},
			{Key: i18n.SettingsSingleClickPaste, Value: "singleClickPaste"},
			{Key: i18n.SettingsDoubleClickPaste, Value: "doubleClickPaste"},
			{Key: i18n.SettingsSingleClickCopy, Value: "singleClickCopy"},
			{Key: i18n.SettingsDoubleClickCopy, Value: "doubleClickCopy"},
		}, func(s presentation.SettingsValues) string { return s.AutoPaste })
	v.addSwitch(document, settingsRowTop(cardTop, 1), i18n.SettingsCopyThenHide, "content.copyThenHideWindow",
		func(s presentation.SettingsValues) bool { return s.CopyThenHideWindow })
	v.addSwitch(document, settingsRowTop(cardTop, 2), i18n.SettingsAutoFavorite, "content.autoFavorite",
		func(s presentation.SettingsValues) bool { return s.AutoFavorite })
	v.addSwitch(document, settingsRowTop(cardTop, 3), i18n.SettingsShowOriginal, "content.showOriginalPreview",
		func(s presentation.SettingsValues) bool { return s.ShowOriginalPreview })
	top = cardTop + 4*settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCardInfo(document, top, i18n.SettingsSounds, i18n.SettingsSoundsHint, 2)
	v.addSoundRow(document, settingsRowTop(cardTop, 0), i18n.SettingsCopySound, i18n.SettingsPreviewCopySound,
		presentation.CopySoundPath, func(s presentation.SettingsValues) presentation.SoundSettings { return s.CopySound })
	v.addSoundRow(document, settingsRowTop(cardTop, 1), i18n.SettingsPasteSound, i18n.SettingsPreviewPasteSound,
		presentation.PasteSoundPath, func(s presentation.SettingsValues) presentation.SoundSettings { return s.PasteSound })
	v.finishPage(document)
}
