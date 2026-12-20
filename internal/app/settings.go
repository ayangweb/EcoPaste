package app

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

type settingsModel struct {
	shortcutMu           sync.Mutex
	permissions          *permissionManager
	store                *settings.Store
	setAutoStart         func(bool, func() error) error
	setTrayIcon          func(bool) error
	setAppearance        func(string) error
	setLanguage          func(string) error
	applySound           func(soundEvent, string, any) error
	plugins              func() []presentation.SettingsPlugin
	pluginCatalog        func() []presentation.SettingsPluginCatalogItem
	pluginChanges        func() <-chan struct{}
	setPluginEnabled     func(string, bool) error
	updatePluginConfig   func(string, string, any) error
	runPluginCommand     func(string, string, map[string]any) (string, error)
	installPlugin        func(string) (string, error)
	uninstallPlugin      func(string) (string, error)
	pluginResultMu       sync.Mutex
	pluginResults        map[string]string
	sourceAppsChanged    <-chan struct{}
	listSourceApps       func() ([]sourceApp, error)
	setSourceAppMode     func(id, name string, mode sourceapp.Mode) error
	appIconPath          func(string) string
	onShortcutsChanged   func(string) error
	onShortcutsSuspended func(bool)
	onChanged            func()
	dataDir              func() string
	changeDataDir        func(string) error
	restoreDataDir       func() error
	canRestoreDataDir    func() bool
	exportBackup         func()
	importBackup         func()
	checkUpdates         func()
	openLogs             func() error
	openDataDir          func() error
	diagnostics          func() string
}

func newSettingsModel(store *settings.Store) *settingsModel {
	return &settingsModel{store: store}
}

func (m *settingsModel) Load() presentation.SettingsValues {
	snapshot := m.store.Snapshot()
	cfg := snapshot.Clipboard
	return presentation.SettingsValues{
		TrayIcon:               snapshot.General.TrayIcon,
		AutoStart:              snapshot.General.AutoStart,
		Theme:                  string(snapshot.Appearance.Theme),
		Language:               string(snapshot.Appearance.Language),
		DataDir:                m.currentDataDir(),
		CanRestoreDataDir:      m.canRestoreDataDir != nil && m.canRestoreDataDir(),
		CopyThenHideWindow:     cfg.Content.CopyThenHideWindow,
		CopySound:              soundValues(cfg.Sounds.Copy),
		PasteSound:             soundValues(cfg.Sounds.Paste),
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
		Retention:              encodeRetention(cfg.History.Retention),
		MaxCount:               cfg.History.MaxCount,
		MaxStorageMB:           cfg.History.MaxStorageMB,
		MaxTextMB:              cfg.Capture.MaxTextMB,
		MaxImageMB:             cfg.Capture.MaxImageMB,
		Apps:                   m.loadSourceApps(),
		OpenClipboardShortcut:  snapshot.Shortcuts.OpenClipboard,
		OpenPreferenceShortcut: snapshot.Shortcuts.OpenPreference,
		Plugins:                m.loadPlugins(),
		PluginCatalog:          m.loadPluginCatalog(),
	}
}

func (m *settingsModel) Diagnostics() string {
	if m.diagnostics == nil {
		return ""
	}
	return m.diagnostics()
}

// applyBeforeSave applies the settings that must reach the system before the
// file is written, so a failed native call does not leave the two out of sync.
func (m *settingsModel) applyBeforeSave(path string, value any) error {
	if path == "general.trayIcon" {
		if m.setTrayIcon == nil {
			return nil
		}
		visible, _ := value.(bool)
		return m.setTrayIcon(visible)
	}
	if path == "appearance.theme" {
		if m.setAppearance == nil {
			return nil
		}
		theme, _ := value.(string)
		return m.setAppearance(theme)
	}
	return nil
}

func (m *settingsModel) update(patch map[string]any) error {
	_, err := m.store.Update(patch)
	return err
}

// notifyChanged refreshes list-only settings (sort, density, secret handling,
// delete confirmation, open behavior and previews) in the built panel.
func (m *settingsModel) notifyChanged() {
	if m.onChanged != nil {
		m.onChanged()
	}
}

// SourceAppsChanges refreshes an open settings window after an application
// launches or quits, or a backup merge replaces stored rules.
func (m *settingsModel) SourceAppsChanges() <-chan struct{} {
	return m.sourceAppsChanged
}

// SuspendShortcuts releases the global bindings while the recorder is
// capturing keys, then restores them when recording ends.
func (m *settingsModel) SuspendShortcuts(suspend bool) {
	if m.onShortcutsSuspended != nil {
		m.onShortcutsSuspended(suspend)
	}
}

func (m *settingsModel) loadPlugins() []presentation.SettingsPlugin {
	if m.plugins == nil {
		return nil
	}
	return m.plugins()
}

func (m *settingsModel) loadPluginCatalog() []presentation.SettingsPluginCatalogItem {
	if m.pluginCatalog == nil {
		return nil
	}
	return m.pluginCatalog()
}

// PluginChanges reports plugin state changes for an open settings window.
func (m *settingsModel) PluginChanges() <-chan struct{} {
	if m.pluginChanges == nil {
		return nil
	}
	return m.pluginChanges()
}

func (m *settingsModel) currentDataDir() string {
	if m.dataDir == nil {
		return ""
	}
	return m.dataDir()
}

var settingsPaths = map[string][]string{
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
}

func encodeRetention(r settings.Retention) string {
	if r.Unit == settings.RetentionForever || r.Value == 0 {
		return "forever"
	}
	unit := "d"
	switch r.Unit {
	case settings.RetentionHours:
		unit = "h"
	case settings.RetentionWeeks:
		unit = "w"
	case settings.RetentionMonths:
		unit = "mo"
	}
	return strconv.FormatUint(uint64(r.Value), 10) + unit
}

func decodeRetention(text string) (settings.Retention, error) {
	if text == "forever" {
		return settings.Retention{Unit: settings.RetentionForever}, nil
	}
	if strings.HasSuffix(text, "mo") {
		value, err := strconv.ParseUint(strings.TrimSuffix(text, "mo"), 10, 32)
		if err != nil {
			return settings.Retention{}, fmt.Errorf(i18n.T(i18n.ErrorInvalidRetention), text)
		}
		return settings.Retention{Value: uint32(value), Unit: settings.RetentionMonths}, nil
	}
	if len(text) < 2 {
		return settings.Retention{}, fmt.Errorf(i18n.T(i18n.ErrorInvalidRetention), text)
	}
	value, err := strconv.ParseUint(text[:len(text)-1], 10, 32)
	if err != nil {
		return settings.Retention{}, fmt.Errorf(i18n.T(i18n.ErrorInvalidRetention), text)
	}
	var unit settings.RetentionUnit
	switch text[len(text)-1:] {
	case "h":
		unit = settings.RetentionHours
	case "d":
		unit = settings.RetentionDays
	case "w":
		unit = settings.RetentionWeeks
	default:
		return settings.Retention{}, fmt.Errorf(i18n.T(i18n.ErrorInvalidRetentionUnit), text)
	}
	return settings.Retention{Value: uint32(value), Unit: unit}, nil
}

func (m *settingsModel) storePluginCommandResult(path, result string) {
	m.pluginResultMu.Lock()
	if m.pluginResults == nil {
		m.pluginResults = map[string]string{}
	}
	m.pluginResults[path] = result
	m.pluginResultMu.Unlock()
}

// PluginCommandResult returns the last successful command output for path.
func (m *settingsModel) PluginCommandResult(path string) string {
	m.pluginResultMu.Lock()
	defer m.pluginResultMu.Unlock()
	return m.pluginResults[path]
}
