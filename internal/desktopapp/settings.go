package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ayangweb/EcoPaste/internal/sound"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/nsgo-dev/nsgo/core"
)

// settingPaths maps the paths used by desktopui controls to settings.json keys.
var settingPaths = map[string][]string{
	"general.autoStart":           {"general", "autoStart"},
	"general.trayIcon":            {"general", "trayIcon"},
	"appearance.theme":            {"appearance", "theme"},
	"appearance.language":         {"appearance", "language"},
	"capture.maxTextMb":           {"clipboard", "capture", "maxTextMb"},
	"capture.maxImageMb":          {"clipboard", "capture", "maxImageMb"},
	"history.retention":           {"clipboard", "history", "retention"},
	"history.maxCount":            {"clipboard", "history", "maxCount"},
	"history.maxStorageMb":        {"clipboard", "history", "maxStorageMb"},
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
	"window.compactCategories":    {"clipboard", "window", "compactCategories"},
	"sensitive.handling":          {"clipboard", "sensitive", "handling"},
	"shortcuts.openClipboard":     {"shortcuts", "openClipboard"},
	"shortcuts.openPreference":    {"shortcuts", "openPreference"},
}

const (
	sourceURL = "https://github.com/ayangweb/EcoPaste"
	issuesURL = sourceURL + "/issues"
)

type desktopSettings struct {
	store                 *settings.Store
	dataDir               func() string
	canRestoreDataDir     func() bool
	listApps              func() []presentation.SettingsApp
	setAppMode            func(context.Context, string, string, sourceapp.Mode) error
	openDataDir           func() error
	changeDataDir         func(context.Context, string) error
	restoreDefaultDataDir func(context.Context) error
	checkUpdates          func()
	copyDiagnostics       func() error
	openLogs              func() error
	openLink              func(string) error
	onAppearance          func(theme, language string)
	onTrayIcon            func(visible bool)
	onChanged             func()
	onAutoStart           func(enabled bool, persist func() error) error
	onShortcuts           func(bindings settings.Shortcuts, changed string) error
	onShortcutRecording   func(recording bool)
	sounds                *desktopSounds
	backup                settingsBackup
	settingsScope         *core.Scope
	resizeSettings        func(*core.Scope, float64)
}

func (s *desktopSettings) SetSettingsScope(scope *core.Scope) {
	s.settingsScope = scope
}

func (s *desktopSettings) ResizeSettings(height float64) {
	if s.resizeSettings != nil {
		s.resizeSettings(s.settingsScope, height)
	}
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

func (s *desktopSettings) ChangeDataDir(parent string) error {
	if s.changeDataDir == nil {
		return i18n.Error(i18n.ErrorDataDirChange)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	return s.changeDataDir(ctx, parent)
}

func (s *desktopSettings) RestoreDefaultDataDir() error {
	if s.restoreDefaultDataDir == nil {
		return i18n.Error(i18n.ErrorDataDirRestore)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	return s.restoreDefaultDataDir(ctx)
}

func (s *desktopSettings) CheckForUpdates() error {
	if s.checkUpdates == nil {
		return i18n.Error(i18n.UpdateCheckFailedTitle)
	}
	s.checkUpdates()
	return nil
}

func (s *desktopSettings) CopyDiagnostics() error {
	if s.copyDiagnostics == nil {
		return i18n.Error(i18n.SettingsCopyFailed)
	}
	return s.copyDiagnostics()
}

func (s *desktopSettings) OpenLogs() error {
	if s.openLogs == nil {
		return i18n.Error(i18n.OpenLogsFailed)
	}
	return s.openLogs()
}

func (s *desktopSettings) OpenSource() error { return s.openAboutLink(sourceURL) }

func (s *desktopSettings) OpenIssues() error { return s.openAboutLink(issuesURL) }

func (s *desktopSettings) openAboutLink(target string) error {
	if s.openLink == nil {
		return i18n.Error(i18n.ErrorOpenLink)
	}
	return s.openLink(target)
}

func (s *desktopSettings) Load() presentation.SettingsValues {
	dataDir := ""
	if s.dataDir != nil {
		dataDir = s.dataDir()
	}
	var values presentation.SettingsValues
	if s.store == nil {
		values = settingsValues(settings.Default(), dataDir)
	} else {
		values = settingsValues(s.store.Snapshot(), dataDir)
	}
	if s.canRestoreDataDir != nil {
		values.CanRestoreDataDir = s.canRestoreDataDir()
	}
	if s.listApps != nil {
		values.Apps = s.listApps()
	}
	return values
}

func (s *desktopSettings) Apply(path string, value any) error {
	if s.store == nil {
		return nil
	}
	if path == presentation.SourceAppModePath {
		selection, ok := value.(presentation.SettingsAppSelection)
		if !ok || selection.ID == "" || !sourceapp.IsMode(selection.Mode) || s.setAppMode == nil {
			return i18n.Error(i18n.ErrorInvalidSourceApp)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.setAppMode(ctx, selection.ID, selection.Name, selection.Mode)
	}
	if event, command, ok := presentation.SoundCommand(path); ok {
		if s.sounds == nil {
			return i18n.Error(i18n.ErrorSoundSave)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return s.sounds.Apply(ctx, sound.Event(event), command, value)
	}
	if id, ok := shortcut.AppActionIDFromPath(path); ok {
		return s.applyAppShortcut(id, value)
	}
	keys, ok := settingPaths[path]
	if !ok {
		return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), path)
	}
	value, err := normalizeSettingValue(path, value)
	if err != nil {
		return err
	}
	shortcutKey := ""
	if path == "shortcuts.openClipboard" {
		shortcutKey = "openClipboard"
	}
	if path == "shortcuts.openPreference" {
		shortcutKey = "openPreference"
	}
	var previousShortcuts settings.Shortcuts
	if shortcutKey != "" {
		previousShortcuts = s.store.Snapshot().Shortcuts
		if combo, _ := value.(string); combo != "" && shortcutTakenByApp(previousShortcuts.App, combo) {
			return i18n.Error(i18n.ShortcutInUse)
		}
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
		if err := s.onAutoStart(enabled, func() error {
			_, err := s.store.Update(patch)
			return err
		}); err != nil {
			return err
		}
		s.notifyChanged()
		return nil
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
	if shortcutKey != "" && s.onShortcuts != nil {
		if err := s.onShortcuts(s.store.Snapshot().Shortcuts, shortcutKey); err != nil {
			latest := s.store.Snapshot().Shortcuts
			current := latest.OpenClipboard
			previous := previousShortcuts.OpenClipboard
			if shortcutKey == "openPreference" {
				current = latest.OpenPreference
				previous = previousShortcuts.OpenPreference
			}
			combo, _ := value.(string)
			// A backup or another settings window may have replaced this value
			// while the platform answered; its newer choice owns the binding.
			if current != combo {
				return err
			}
			restore := map[string]any{"shortcuts": map[string]any{shortcutKey: previous}}
			if _, rollbackErr := s.store.Update(restore); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestore), err, rollbackErr)
			}
			if rollbackErr := s.onShortcuts(s.store.Snapshot().Shortcuts, shortcutKey); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestoreRegister), err, rollbackErr)
			}
			return err
		}
	}
	s.notifyChanged()
	return nil
}

// applyAppShortcut persists one in-app shortcut change. Customizable actions
// receive the recorded combo ("" clears it); fixed actions receive an enabled
// flag. The panel picks the result up through the history reload signal.
func (s *desktopSettings) applyAppShortcut(id string, value any) error {
	snapshot := s.store.Snapshot().Shortcuts
	override, keep, err := shortcut.NextAppOverride(snapshot.App,
		[]string{snapshot.OpenClipboard, snapshot.OpenPreference}, id, value, false)
	if err != nil {
		return err
	}
	entry := map[string]any{"binding": override.Binding, "disabled": override.Disabled}
	if !keep {
		entry = map[string]any{"binding": "", "disabled": false}
	}
	if _, err := s.store.Update(map[string]any{
		"shortcuts": map[string]any{"app": map[string]any{id: entry}},
	}); err != nil {
		return err
	}
	s.notifyChanged()
	return nil
}

// panelShortcutBindings returns a resolver the shared panel calls to pick up
// in-app shortcut settings after each settings change.
func panelShortcutBindings(store *settings.Store) func() map[string]string {
	return func() map[string]string {
		return shortcut.AppBindings(store.Snapshot().Shortcuts.App, false)
	}
}

// shortcutTakenByApp reports whether an enabled in-app action already uses
// combo, so a global shortcut cannot shadow it.
func shortcutTakenByApp(overrides map[string]shortcut.AppOverride, combo string) bool {
	for id, binding := range shortcut.AppBindings(overrides, false) {
		if shortcut.ActionMatches(id, binding, combo) {
			return true
		}
	}
	return false
}

func (s *desktopSettings) notifyChanged() {
	if s.onChanged != nil {
		s.onChanged()
	}
}

func normalizeSettingValue(path string, value any) (any, error) {
	switch path {
	case "capture.maxTextMb", "capture.maxImageMb":
		mb, err := parseSettingUint(value)
		if err != nil || mb > 1024 {
			return nil, i18n.Error(i18n.ErrorInvalidCaptureSize)
		}
		return mb, nil
	case "history.maxCount":
		count, err := parseSettingUint(value)
		if err != nil {
			return nil, i18n.Error(i18n.ErrorInvalidHistoryCount)
		}
		return count, nil
	case "history.maxStorageMb":
		mb, err := parseSettingUint(value)
		if err != nil {
			return nil, i18n.Error(i18n.ErrorInvalidHistoryStorage)
		}
		return mb, nil
	case "history.retention":
		text, ok := value.(string)
		if !ok {
			return nil, i18n.Error(i18n.ErrorInvalidRetention)
		}
		retention, err := settings.ParseRetention(text)
		if err != nil {
			if errors.Is(err, settings.ErrInvalidRetentionUnit) {
				return nil, i18n.Error(i18n.ErrorInvalidRetentionUnit)
			}
			return nil, i18n.Error(i18n.ErrorInvalidRetention)
		}
		return retention, nil
	}
	return value, nil
}

func parseSettingUint(value any) (uint32, error) {
	text, ok := value.(string)
	if !ok {
		return 0, fmt.Errorf("expected string value")
	}
	n, err := strconv.ParseUint(text, 10, 32)
	if err != nil {
		return 0, err
	}
	return uint32(n), nil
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
		CopySound:              soundSettingsValues(cfg.Sounds.Copy),
		PasteSound:             soundSettingsValues(cfg.Sounds.Paste),
		ShowOriginalPreview:    cfg.Content.ShowOriginalPreview,
		AutoFavorite:           cfg.Content.AutoFavorite,
		AutoPaste:              string(cfg.Content.AutoPaste),
		ConfirmDelete:          cfg.Content.ConfirmDelete,
		Sort:                   string(cfg.Content.Sort),
		WindowPosition:         string(cfg.Window.Position),
		ClearFiltersOnOpen:     cfg.Window.ClearFiltersOnOpen,
		ScrollToTopOnOpen:      cfg.Window.ScrollToTopOnOpen,
		CompactCategories:      cfg.Window.CompactCategories,
		Density:                string(cfg.Display.Density),
		SecretHandling:         string(cfg.Sensitive.Handling),
		Retention:              settings.FormatRetention(cfg.History.Retention),
		MaxCount:               cfg.History.MaxCount,
		MaxStorageMB:           cfg.History.MaxStorageMB,
		MaxTextMB:              cfg.Capture.MaxTextMB,
		MaxImageMB:             cfg.Capture.MaxImageMB,
		OpenClipboardShortcut:  snapshot.Shortcuts.OpenClipboard,
		OpenPreferenceShortcut: snapshot.Shortcuts.OpenPreference,
		AppShortcuts:           presentation.AppShortcutValues(snapshot.Shortcuts.App, false),
	}
}
