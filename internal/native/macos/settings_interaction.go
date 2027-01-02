//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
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
	v.addSwitch(document, settingsRowTop(cardTop, 1), i18n.SettingsDefaultPinned, "window.defaultPinned",
		func(s presentation.SettingsValues) bool { return s.DefaultPinned })
	v.addInfoAfterText(document, settingsContentX+settingsRowInset,
		settingsRowTop(cardTop, 1)+settingsRowHeight/2, i18n.SettingsDefaultPinned,
		systemFont(13), i18n.SettingsDefaultPinnedHint)
	v.addSwitch(document, settingsRowTop(cardTop, 2), i18n.SettingsClearFilters, "window.clearFiltersOnOpen",
		func(s presentation.SettingsValues) bool { return s.ClearFiltersOnOpen })
	v.addSwitch(document, settingsRowTop(cardTop, 3), i18n.SettingsScrollTop, "window.scrollToTopOnOpen",
		func(s presentation.SettingsValues) bool { return s.ScrollToTopOnOpen })
	top = cardTop + 4*settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCard(document, top, i18n.SettingsMouseActions, 3)
	v.addPopup(document, settingsRowTop(cardTop, 0), i18n.SettingsClickAction, "content.autoPaste",
		[]settingsOption{
			{Key: i18n.SettingsDisabled, Value: "disabled"},
			{Key: i18n.SettingsSingleClickPaste, Value: "singleClickPaste"},
			{Key: i18n.SettingsDoubleClickPaste, Value: "doubleClickPaste"},
			{Key: i18n.SettingsSingleClickCopy, Value: "singleClickCopy"},
			{Key: i18n.SettingsDoubleClickCopy, Value: "doubleClickCopy"},
		}, func(s presentation.SettingsValues) string { return s.AutoPaste })
	v.addInfoAfterText(document, settingsContentX+settingsRowInset,
		settingsRowTop(cardTop, 0)+settingsRowHeight/2, i18n.SettingsClickAction,
		systemFont(13), i18n.SettingsInteractionIntro)
	v.addPopup(document, settingsRowTop(cardTop, 1), i18n.SettingsMiddleClickAction, "content.middleClickAction",
		[]settingsOption{
			{Key: i18n.SettingsDisabled, Value: "disabled"},
			{Key: i18n.MenuCopy, Value: "copy"},
			{Key: i18n.MenuPaste, Value: "paste"},
			{Key: i18n.SettingsMiddleClickPastePlain, Value: "pastePlain"},
		}, func(s presentation.SettingsValues) string { return s.MiddleClickAction })
	v.addInfoAfterText(document, settingsContentX+settingsRowInset,
		settingsRowTop(cardTop, 1)+settingsRowHeight/2, i18n.SettingsMiddleClickAction,
		systemFont(13), i18n.SettingsMiddleClickActionHint)
	v.addSwitch(document, settingsRowTop(cardTop, 2), i18n.SettingsMiddleClickOpen, "window.middleClick",
		func(s presentation.SettingsValues) bool { return s.MiddleClick })
	v.addInfoAfterText(document, settingsContentX+settingsRowInset,
		settingsRowTop(cardTop, 2)+settingsRowHeight/2, i18n.SettingsMiddleClickOpen,
		systemFont(13), i18n.SettingsMiddleClickOpenHint)
	top = cardTop + 3*settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCard(document, top, i18n.SettingsInteractionContent, 4)
	v.addSwitch(document, settingsRowTop(cardTop, 0), i18n.SettingsCopyThenHide, "content.copyThenHideWindow",
		func(s presentation.SettingsValues) bool { return s.CopyThenHideWindow })
	v.addSwitch(document, settingsRowTop(cardTop, 1), i18n.SettingsUpdateOnReuse, "content.updateOnReuse",
		func(s presentation.SettingsValues) bool { return s.UpdateOnReuse })
	v.addInfoAfterText(document, settingsContentX+settingsRowInset,
		settingsRowTop(cardTop, 1)+settingsRowHeight/2, i18n.SettingsUpdateOnReuse,
		systemFont(13), i18n.SettingsUpdateOnReuseHint)
	v.addSwitch(document, settingsRowTop(cardTop, 2), i18n.SettingsAutoFavorite, "content.autoFavorite",
		func(s presentation.SettingsValues) bool { return s.AutoFavorite })
	v.addPopup(document, settingsRowTop(cardTop, 3), i18n.SettingsNoteDisplay, "content.noteDisplay",
		[]settingsOption{
			{Key: i18n.SettingsNoteDisplayBoth, Value: string(settings.NoteDisplayBoth)},
			{Key: i18n.SettingsNoteDisplayHover, Value: string(settings.NoteDisplayHover)},
			{Key: i18n.SettingsNoteDisplayOnly, Value: string(settings.NoteDisplayOnly)},
		}, func(s presentation.SettingsValues) string { return s.NoteDisplay })
	v.addInfoAfterText(document, settingsContentX+settingsRowInset,
		settingsRowTop(cardTop, 3)+settingsRowHeight/2, i18n.SettingsNoteDisplay,
		systemFont(13), i18n.SettingsNoteDisplayHint)
	top = cardTop + 4*settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCardInfo(document, top, i18n.SettingsSounds, i18n.SettingsSoundsHint, 2)
	v.addSoundRow(document, settingsRowTop(cardTop, 0), i18n.SettingsCopySound, i18n.SettingsPreviewCopySound,
		presentation.CopySoundPath, func(s presentation.SettingsValues) presentation.SoundSettings { return s.CopySound })
	v.addSoundRow(document, settingsRowTop(cardTop, 1), i18n.SettingsPasteSound, i18n.SettingsPreviewPasteSound,
		presentation.PasteSoundPath, func(s presentation.SettingsValues) presentation.SoundSettings { return s.PasteSound })
	v.finishPage(document)
}
