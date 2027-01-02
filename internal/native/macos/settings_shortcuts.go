//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ebitengine/purego/objc"
)

func shortcutTitleKey(action shortcut.Action) i18n.Key {
	switch action {
	case shortcut.OpenClipboard:
		return i18n.SettingsOpenClipboard
	case shortcut.OpenPreference:
		return i18n.SettingsOpenPreference
	case shortcut.Paste:
		return i18n.SettingsShortcutPaste
	case shortcut.PasteNth:
		return i18n.SettingsShortcutPasteNth
	case shortcut.Preview:
		return i18n.SettingsShortcutPreview
	case shortcut.Copy:
		return i18n.SettingsShortcutCopy
	case shortcut.CopyPlain:
		return i18n.SettingsShortcutCopyPlain
	case shortcut.Edit:
		return i18n.SettingsShortcutEdit
	case shortcut.Open:
		return i18n.SettingsShortcutOpen
	case shortcut.Favorite:
		return i18n.SettingsShortcutFavorite
	case shortcut.Pin:
		return i18n.SettingsShortcutPin
	case shortcut.Note:
		return i18n.SettingsShortcutNote
	case shortcut.MoveToGroup:
		return i18n.SettingsShortcutMoveToGroup
	case shortcut.Delete:
		return i18n.SettingsShortcutDelete
	case shortcut.MoveUp:
		return i18n.SettingsShortcutMoveUp
	case shortcut.PreviousCollection:
		return i18n.SettingsShortcutPreviousCollection
	case shortcut.NextCollection:
		return i18n.SettingsShortcutNextCollection
	case shortcut.MoveDown:
		return i18n.SettingsShortcutMoveDown
	case shortcut.JumpFirst:
		return i18n.SettingsShortcutJumpFirst
	case shortcut.JumpLast:
		return i18n.SettingsShortcutJumpLast
	case shortcut.PageUp:
		return i18n.SettingsShortcutPageUp
	case shortcut.PageDown:
		return i18n.SettingsShortcutPageDown
	case shortcut.Search:
		return i18n.SettingsShortcutSearch
	case shortcut.PinWindow:
		return i18n.SettingsShortcutPinWindow
	case shortcut.NewGroup:
		return i18n.SettingsShortcutNewGroup
	case shortcut.ShortcutHelp:
		return i18n.SettingsShortcutHelpAction
	case shortcut.Close:
		return i18n.SettingsShortcutClose
	}
	return ""
}

func settingsShortcutLabelWidth() float64 {
	return settingsShortcutRecorderX() - (settingsContentX + settingsRowInset) - 8
}

func (v *SettingsView) buildShortcutsPage() {
	document := v.newPage("shortcuts")
	top := 18.0
	global := make([]shortcut.Definition, 0, 2)
	window := make([]shortcut.Definition, 0, 22)
	for _, definition := range shortcut.Definitions() {
		if definition.Scope == shortcut.ScopeGlobal {
			global = append(global, definition)
		} else {
			window = append(window, definition)
		}
	}

	_, cardTop := v.addSectionCardInfo(document, top, i18n.SettingsShortcutsGlobal, i18n.SettingsShortcutRule, len(global))
	for index, definition := range global {
		v.addShortcutRow(document, settingsRowTop(cardTop, index), definition)
	}
	top = cardTop + float64(len(global))*settingsRowHeight + settingsGroupGap

	_, cardTop = v.addSectionCardInfo(document, top, i18n.SettingsShortcutsWindow, i18n.SettingsShortcutRuleWindow, len(window))
	for index, definition := range window {
		v.addShortcutRow(document, settingsRowTop(cardTop, index), definition)
	}
	v.finishPage(document)
}

func (v *SettingsView) addShortcutRow(content objc.ID, y float64, definition shortcut.Definition) {
	title := shortcutTitleKey(definition.Action)
	path := settings.ShortcutPath(definition.Scope, definition.Action, false)
	v.addLabelWidth(content, y, title, settingsShortcutLabelWidth())
	lookup := func(values presentation.SettingsValues) presentation.SettingsShortcut {
		item, _ := presentation.SettingsShortcutByPath(values.Shortcuts, path)
		return item
	}
	v.addShortcutRecorder(content, y, title, definition, path, lookup)
	v.addSwitchControl(content, y, title, path+".enabled",
		func(values presentation.SettingsValues) bool { return lookup(values).Enabled })
}
