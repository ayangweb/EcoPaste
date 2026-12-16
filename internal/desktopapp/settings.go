package desktopapp

import (
	"fmt"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

// settingPaths maps the paths used by desktopui controls to settings.json keys.
var settingPaths = map[string][]string{
	"general.autoStart":           {"general", "autoStart"},
	"general.trayIcon":            {"general", "trayIcon"},
	"appearance.theme":            {"appearance", "theme"},
	"appearance.language":         {"appearance", "language"},
	"capture.maxTextMb":           {"clipboard", "capture", "maxTextMb"},
	"capture.maxImageMb":          {"clipboard", "capture", "maxImageMb"},
	"content.copyThenHideWindow":  {"clipboard", "content", "copyThenHideWindow"},
	"content.confirmDelete":       {"clipboard", "content", "confirmDelete"},
	"content.autoPaste":           {"clipboard", "content", "autoPaste"},
	"content.autoFavorite":        {"clipboard", "content", "autoFavorite"},
	"content.showOriginalPreview": {"clipboard", "content", "showOriginalPreview"},
	"content.sort":                {"clipboard", "content", "sort"},
	"display.density":             {"clipboard", "display", "density"},
	"window.position":             {"clipboard", "window", "position"},
	"window.clearFiltersOnOpen":   {"clipboard", "window", "clearFiltersOnOpen"},
	"window.scrollToTopOnOpen":    {"clipboard", "window", "scrollToTopOnOpen"},
	"sensitive.handling":          {"clipboard", "sensitive", "handling"},
	"shortcuts.openClipboard":     {"shortcuts", "openClipboard"},
	"shortcuts.openPreference":    {"shortcuts", "openPreference"},
}

type desktopSettings struct {
	store               *settings.Store
	dataDir             string
	openDataDir         func() error
	onAppearance        func(theme, language string)
	onTrayIcon          func(visible bool)
	onAutoStart         func(enabled bool, persist func() error) error
	onShortcuts         func(bindings settings.Shortcuts)
	onShortcutRecording func(recording bool)
}

func (s *desktopSettings) SetShortcutsSuspended(suspended bool) {
	if s.onShortcutRecording != nil {
		s.onShortcutRecording(suspended)
	}
}

func (s *desktopSettings) OpenDataDir() error {
	if s.openDataDir == nil {
		return i18n.Error(i18n.OpenDataDirFailed)
	}
	return s.openDataDir()
}

func (s *desktopSettings) Load() presentation.SettingsValues {
	if s.store == nil {
		return settingsValues(settings.Default(), s.dataDir)
	}
	return settingsValues(s.store.Snapshot(), s.dataDir)
}

func (s *desktopSettings) Apply(path string, value any) error {
	if s.store == nil {
		return nil
	}
	keys, ok := settingPaths[path]
	if !ok {
		return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), path)
	}
	patch := map[string]any{}
	node := patch
	for _, key := range keys[:len(keys)-1] {
		next := map[string]any{}
		node[key] = next
		node = next
	}
	node[keys[len(keys)-1]] = value
	if path == "general.autoStart" && s.onAutoStart != nil {
		enabled, ok := value.(bool)
		if !ok {
			return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), path)
		}
		return s.onAutoStart(enabled, func() error {
			_, err := s.store.Update(patch)
			return err
		})
	}
	if _, err := s.store.Update(patch); err != nil {
		return err
	}
	if (path == "appearance.theme" || path == "appearance.language") && s.onAppearance != nil {
		snapshot := s.store.Snapshot()
		s.onAppearance(string(snapshot.Appearance.Theme), string(snapshot.Appearance.Language))
	}
	if path == "general.trayIcon" && s.onTrayIcon != nil {
		s.onTrayIcon(s.store.Snapshot().General.TrayIcon)
	}
	if (path == "shortcuts.openClipboard" || path == "shortcuts.openPreference") && s.onShortcuts != nil {
		s.onShortcuts(s.store.Snapshot().Shortcuts)
	}
	return nil
}

func settingsValues(snapshot settings.Settings, dataDir string) presentation.SettingsValues {
	cfg := snapshot.Clipboard
	return presentation.SettingsValues{
		TrayIcon:               snapshot.General.TrayIcon,
		AutoStart:              snapshot.General.AutoStart,
		Theme:                  string(snapshot.Appearance.Theme),
		Language:               string(snapshot.Appearance.Language),
		DataDir:                dataDir,
		CopyThenHideWindow:     cfg.Content.CopyThenHideWindow,
		ShowOriginalPreview:    cfg.Content.ShowOriginalPreview,
		AutoFavorite:           cfg.Content.AutoFavorite,
		AutoPaste:              string(cfg.Content.AutoPaste),
		ConfirmDelete:          cfg.Content.ConfirmDelete,
		Sort:                   string(cfg.Content.Sort),
		WindowPosition:         string(cfg.Window.Position),
		ClearFiltersOnOpen:     cfg.Window.ClearFiltersOnOpen,
		ScrollToTopOnOpen:      cfg.Window.ScrollToTopOnOpen,
		Density:                string(cfg.Display.Density),
		SecretHandling:         string(cfg.Sensitive.Handling),
		MaxCount:               cfg.History.MaxCount,
		MaxStorageMB:           cfg.History.MaxStorageMB,
		MaxTextMB:              cfg.Capture.MaxTextMB,
		MaxImageMB:             cfg.Capture.MaxImageMB,
		OpenClipboardShortcut:  snapshot.Shortcuts.OpenClipboard,
		OpenPreferenceShortcut: snapshot.Shortcuts.OpenPreference,
	}
}
