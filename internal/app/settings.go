package app

import (
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/capture"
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
	restart              func()
	exportBackup         func()
	importBackup         func()
	checkUpdates         func()
	openLogs             func() error
	openDataDir          func() error
	showStorageUsage     func() error
	cleanCache           func() error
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
		CopyPlain:              cfg.Content.CopyPlain,
		CopyThenHideWindow:     cfg.Content.CopyThenHideWindow,
		ShowOriginalPreview:    cfg.Content.ShowOriginalPreview,
		AutoFavorite:           cfg.Content.AutoFavorite,
		AutoPaste:              string(cfg.Content.AutoPaste),
		ConfirmDelete:          cfg.Content.ConfirmDelete,
		Sort:                   string(cfg.Content.Sort),
		WindowPosition:         string(cfg.Window.Position),
		CaptureOrder:           captureOrderValues(cfg.Capture.Order),
		RestoreSelection:       cfg.Window.RestoreSelection,
		ScrollToTopOnOpen:      cfg.Window.ScrollToTopOnOpen,
		SearchClear:            cfg.Search.ClearOnHide,
		Density:                string(cfg.Display.Density),
		SecretHandling:         string(cfg.Sensitive.Handling),
		Retention:              encodeRetention(cfg.History.Retention),
		MaxCount:               cfg.History.MaxCount,
		MaxTextMB:              cfg.Capture.MaxTextMB,
		MaxImageMB:             cfg.Capture.MaxImageMB,
		Apps:                   m.loadSourceApps(),
		OpenClipboardShortcut:  snapshot.Shortcuts.OpenClipboard,
		OpenPreferenceShortcut: snapshot.Shortcuts.OpenPreference,
	}
}

func (m *settingsModel) Diagnostics() string {
	if m.diagnostics == nil {
		return ""
	}
	return m.diagnostics()
}

func captureOrderValues(order []capture.Kind) []string {
	normalized := capture.NormalizeOrder(order)
	values := make([]string, 0, len(normalized))
	for _, kind := range normalized {
		values = append(values, string(kind))
	}
	return values
}

// applyCaptureOrder persists a complete capture priority list. Duplicate
// kinds are collapsed and missing kinds are appended so capture cannot
// silently lose a representation after a malformed update.
func (m *settingsModel) applyCaptureOrder(value any) error {
	values, ok := value.([]string)
	if !ok {
		return i18n.Error(i18n.ErrorInvalidCaptureOrder)
	}
	order := make([]capture.Kind, 0, len(values))
	for _, text := range values {
		kind := capture.Kind(text)
		if !capture.IsKind(kind) {
			return fmt.Errorf(i18n.T(i18n.ErrorUnknownCaptureKind), text)
		}
		order = append(order, kind)
	}
	order = capture.NormalizeOrder(order)
	return m.update(map[string]any{"clipboard": map[string]any{
		"capture": map[string]any{"order": order},
	}})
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
	"copyPlain":                   {"clipboard", "content", "copyPlain"},
	"copyThenHideWindow":          {"clipboard", "content", "copyThenHideWindow"},
	"content.confirmDelete":       {"clipboard", "content", "confirmDelete"},
	"content.autoPaste":           {"clipboard", "content", "autoPaste"},
	"content.autoFavorite":        {"clipboard", "content", "autoFavorite"},
	"content.showOriginalPreview": {"clipboard", "content", "showOriginalPreview"},
	"sort":                        {"clipboard", "content", "sort"},
	"display.density":             {"clipboard", "display", "density"},
	"window.position":             {"clipboard", "window", "position"},
	"window.restoreSelection":     {"clipboard", "window", "restoreSelection"},
	"window.scrollToTopOnOpen":    {"clipboard", "window", "scrollToTopOnOpen"},
	"search.clearOnHide":          {"clipboard", "search", "clearOnHide"},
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
