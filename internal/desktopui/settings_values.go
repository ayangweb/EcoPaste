package desktopui

import (
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func applySettingValue(v presentation.SettingsValues, path string, value any) presentation.SettingsValues {
	switch path {
	case "general.autoStart":
		v.AutoStart = value == true
	case "general.runAsAdmin":
		v.RunAsAdmin = value == true
	case "general.trayIcon":
		v.TrayIcon = value == true
	case "appearance.theme":
		if s, ok := value.(string); ok {
			v.Theme = s
		}
	case "appearance.language":
		if s, ok := value.(string); ok {
			v.Language = s
		}
	case "content.copyThenHideWindow":
		v.CopyThenHideWindow = value == true
	case "content.updateOnReuse":
		v.UpdateOnReuse = value == true
	case "content.middleClickAction":
		if s, ok := value.(string); ok {
			v.MiddleClickAction = s
		}
	case "content.confirmDelete":
		v.ConfirmDelete = value == true
	case "content.autoFavorite":
		v.AutoFavorite = value == true
	case "content.noteDisplay":
		if s, ok := value.(string); ok {
			v.NoteDisplay = s
		}
	case "content.sort":
		if s, ok := value.(string); ok {
			v.Sort = s
		}
	case "capture.maxTextMb":
		if n, ok := settingUint(value); ok {
			v.MaxTextMB = n
		}
	case "capture.keepAllFormats":
		v.KeepAllFormats = value == true
	case "capture.maxImageMb":
		if n, ok := settingUint(value); ok {
			v.MaxImageMB = n
		}
	case "history.retention":
		if s, ok := value.(string); ok {
			v.Retention = s
		}
	case "history.maxCount":
		if n, ok := settingUint(value); ok {
			v.MaxCount = n
		}
	case "history.maxStorageMb":
		if n, ok := settingUint(value); ok {
			v.MaxStorageMB = n
		}
	case "content.autoPaste":
		if s, ok := value.(string); ok {
			v.AutoPaste = s
		}
	case "display.density":
		if s, ok := value.(string); ok {
			v.Density = s
		}
	case "display.timeFormat":
		if s, ok := value.(string); ok {
			v.TimeFormat = s
		}
	case "window.position":
		if s, ok := value.(string); ok {
			v.WindowPosition = s
		}
	case "window.defaultPinned":
		v.DefaultPinned = value == true
	case "window.clearFiltersOnOpen":
		v.ClearFiltersOnOpen = value == true
	case "window.scrollToTopOnOpen":
		v.ScrollToTopOnOpen = value == true
	case "window.middleClick":
		v.MiddleClick = value == true
	case presentation.WinVPath:
		if enabled, ok := value.(bool); ok {
			v.WinV = enabled
		}
	case "sensitive.handling":
		if s, ok := value.(string); ok {
			v.SecretHandling = s
		}
	}
	if target, ok := settings.ParseShortcutPath(path); ok {
		return applyShortcutSettingValue(v, target, value)
	}
	if event, command, ok := presentation.SoundCommand(path); ok {
		return applySoundSettingValue(v, event, command, value)
	}
	return v
}

func applyShortcutSettingValue(v presentation.SettingsValues, target settings.ShortcutTarget, value any) presentation.SettingsValues {
	base := settings.ShortcutPath(target.Scope, target.Action, false)
	items := append([]presentation.SettingsShortcut(nil), v.Shortcuts...)
	for index := range items {
		if items[index].Path != base {
			continue
		}
		if target.Enabled {
			if enabled, ok := value.(bool); ok {
				items[index].Enabled = enabled
			}
			continue
		}
		keys, ok := value.(string)
		if !ok {
			continue
		}
		if keys == "" {
			items[index].Keys = ""
			items[index].Enabled = false
			continue
		}
		scope := shortcut.ScopeGlobal
		if items[index].Window {
			scope = shortcut.ScopeWindow
		}
		if canonical, err := shortcut.Canonical(keys, scope); err == nil {
			keys = canonical
		}
		items[index].Keys = keys
	}
	v.Shortcuts = items
	return v
}
