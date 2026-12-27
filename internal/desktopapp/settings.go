package desktopapp

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/pluginservice"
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
	"general.runAsAdmin":          {"general", "runAsAdmin"},
	"general.trayIcon":            {"general", "trayIcon"},
	"appearance.theme":            {"appearance", "theme"},
	"appearance.language":         {"appearance", "language"},
	"capture.maxTextMb":           {"clipboard", "capture", "maxTextMb"},
	"capture.maxImageMb":          {"clipboard", "capture", "maxImageMb"},
	"capture.keepAllFormats":      {"clipboard", "capture", "keepAllFormats"},
	"history.retention":           {"clipboard", "history", "retention"},
	"history.maxCount":            {"clipboard", "history", "maxCount"},
	"history.maxStorageMb":        {"clipboard", "history", "maxStorageMb"},
	"content.copyThenHideWindow":  {"clipboard", "content", "copyThenHideWindow"},
	"content.updateOnReuse":       {"clipboard", "content", "updateOnReuse"},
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

const (
	sourceURL = "https://github.com/ayangweb/EcoPaste"
	issuesURL = sourceURL + "/issues"
)

type desktopSettings struct {
	shortcutMu            sync.Mutex
	store                 *settings.Store
	winVActive            func() bool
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
	onRunAsAdmin          func(enabled bool, persist func() error) error
	adminStatus           func() (runningAsAdmin, taskReady bool)
	onShortcuts           func(bindings settings.Shortcuts, changed string) error
	onShortcutRecording   func(recording bool)
	sounds                *desktopSounds
	backup                settingsBackup
	settingsScope         *core.Scope
	resizeSettings        func(*core.Scope, float64)
	plugins               *pluginservice.Service
	pluginMu              sync.Mutex
	pluginResults         map[string]string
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
	if s.winVActive != nil {
		values.WinVAvailable = true
		values.WinV = s.winVActive()
	}
	if s.canRestoreDataDir != nil {
		values.CanRestoreDataDir = s.canRestoreDataDir()
	}
	if s.listApps != nil {
		values.Apps = s.listApps()
	}
	if s.adminStatus != nil {
		values.AdminLaunchSupported = true
		values.RunningAsAdmin, values.AdminTaskReady = s.adminStatus()
	}
	if s.plugins != nil {
		values.Plugins = s.plugins.SettingsPlugins()
		values.PluginCatalog = s.plugins.PluginCatalog()
	}
	return values
}

// PluginChanges reports plugin state changes for an open settings window.
func (s *desktopSettings) PluginChanges() <-chan struct{} {
	if s.plugins == nil {
		return nil
	}
	return s.plugins.PluginChanges()
}

func (s *desktopSettings) storePluginResult(path, result string) {
	s.pluginMu.Lock()
	if s.pluginResults == nil {
		s.pluginResults = map[string]string{}
	}
	s.pluginResults[path] = result
	s.pluginMu.Unlock()
}

func (s *desktopSettings) clearPluginResult(path string) {
	s.pluginMu.Lock()
	delete(s.pluginResults, path)
	s.pluginMu.Unlock()
}

// PluginCommandResult returns the last successful command output for path.
func (s *desktopSettings) PluginCommandResult(path string) string {
	s.pluginMu.Lock()
	defer s.pluginMu.Unlock()
	return s.pluginResults[path]
}

func (s *desktopSettings) applyPlugin(path string, value any) (bool, error) {
	if id, command, ok := presentation.ParsePluginCommandPath(path); ok {
		input, _ := value.(map[string]any)
		if s.plugins == nil {
			return true, i18n.Error(i18n.ClipboardServiceDown)
		}
		s.clearPluginResult(path)
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		result, err := s.plugins.RunPluginCommand(ctx, id, command, input)
		if err != nil {
			return true, err
		}
		s.storePluginResult(path, result)
		return true, nil
	}
	if id, action, ok := presentation.ParsePluginActionPath(path); ok {
		if s.plugins == nil {
			return true, i18n.Error(i18n.ClipboardServiceDown)
		}
		s.clearPluginResult(path)
		var result string
		var err error
		switch action {
		case "install":
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			result, err = s.plugins.Install(ctx, id)
			cancel()
		case "uninstall":
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			result, err = s.plugins.Uninstall(ctx, id)
			cancel()
		default:
			return true, fmt.Errorf("unknown plugin action %q", action)
		}
		if err != nil {
			return true, err
		}
		s.storePluginResult(path, result)
		return true, nil
	}
	if id, key, ok := presentation.ParsePluginConfigPath(path); ok {
		if s.plugins == nil {
			return true, i18n.Error(i18n.ClipboardServiceDown)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return true, s.plugins.UpdatePluginConfig(ctx, id, key, value)
	}
	if id, ok := presentation.ParsePluginEnabledPath(path); ok {
		enabled, _ := value.(bool)
		if s.plugins == nil {
			return true, i18n.Error(i18n.ClipboardServiceDown)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return true, s.plugins.SetEnabled(ctx, id, enabled)
	}
	return false, nil
}

func (s *desktopSettings) Apply(path string, value any) error {
	if handled, err := s.applyPlugin(path, value); handled {
		return err
	}
	if s.store == nil {
		return nil
	}
	if path == presentation.WinVPath {
		return s.applyWinV(value)
	}
	if settings.IsShortcutPath(path) {
		return s.applyShortcut(path, value)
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
	keys, ok := settingPaths[path]
	if !ok {
		return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), path)
	}
	value, err := normalizeSettingValue(path, value)
	if err != nil {
		return err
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
	if path == "general.runAsAdmin" && s.onRunAsAdmin != nil {
		enabled, ok := value.(bool)
		if !ok {
			return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), path)
		}
		if err := s.onRunAsAdmin(enabled, func() error {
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
	s.notifyChanged()
	return nil
}

func (s *desktopSettings) applyShortcut(path string, value any) error {
	s.shortcutMu.Lock()
	defer s.shortcutMu.Unlock()
	snapshot := s.store.Snapshot()
	change, err := settings.BuildShortcutChange(snapshot, path, value)
	if err != nil {
		return shortcut.LocalizeError(err)
	}
	if _, err := s.store.Update(change.Patch); err != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutSave), err)
	}
	if change.Target.Scope == shortcut.ScopeGlobal && s.onShortcuts != nil {
		action := string(change.Target.Action)
		if err := s.onShortcuts(s.store.Snapshot().Shortcuts, action); err != nil {
			latest := s.store.Snapshot().Shortcuts
			// A backup or another settings window may have replaced this value
			// while the platform answered; its newer choice owns the binding.
			if latest.Binding(change.Target.Action) != change.Next.Binding(change.Target.Action) {
				return err
			}
			restored := snapshot.Shortcuts.Binding(change.Target.Action)
			restore := map[string]any{"shortcuts": map[string]any{
				action: map[string]any{"enabled": restored.Enabled, "keys": restored.Keys},
			}}
			if _, rollbackErr := s.store.Update(restore); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestore), err, rollbackErr)
			}
			if rollbackErr := s.onShortcuts(s.store.Snapshot().Shortcuts, action); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestoreRegister), err, rollbackErr)
			}
			return err
		}
	}
	s.notifyChanged()
	return nil
}

func (s *desktopSettings) applyWinV(value any) error {
	enabled, ok := value.(bool)
	if !ok {
		return fmt.Errorf("%s must be a bool", presentation.WinVPath)
	}
	s.shortcutMu.Lock()
	defer s.shortcutMu.Unlock()
	snapshot := s.store.Snapshot()
	if _, err := s.store.Update(map[string]any{"shortcuts": map[string]any{"winV": enabled}}); err != nil {
		return fmt.Errorf(i18n.T(i18n.ShortcutSave), err)
	}
	if s.onShortcuts != nil {
		if err := s.onShortcuts(s.store.Snapshot().Shortcuts, "winV"); err != nil {
			latest := s.store.Snapshot().Shortcuts
			// A backup or another settings window may have replaced this value
			// while the platform answered; its newer choice owns the binding.
			if latest.WinV != enabled {
				return err
			}
			fallback := snapshot.Shortcuts.WinV
			if s.winVActive != nil {
				fallback = s.winVActive()
			}
			if _, rollbackErr := s.store.Update(map[string]any{"shortcuts": map[string]any{"winV": fallback}}); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestore), err, rollbackErr)
			}
			return err
		}
	}
	s.notifyChanged()
	return nil
}

// restoreShortcuts reapplies the settings snapshot written by a backup import.
// A settings edit may have finished since the import wrote it, so a failed
// Win+V install rolls the stored value back to the live hook state.
func (s *desktopSettings) restoreShortcuts() error {
	if s.store == nil || s.onShortcuts == nil {
		return nil
	}
	s.shortcutMu.Lock()
	defer s.shortcutMu.Unlock()
	bindings := s.store.Snapshot().Shortcuts
	err := s.onShortcuts(bindings, "")
	if err != nil && s.winVActive != nil {
		if active := s.winVActive(); active != bindings.WinV {
			if _, rollbackErr := s.store.Update(map[string]any{"shortcuts": map[string]any{"winV": active}}); rollbackErr != nil {
				return fmt.Errorf(i18n.T(i18n.ShortcutRestore), err, rollbackErr)
			}
		}
	}
	return err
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
		TrayIcon:            snapshot.General.TrayIcon,
		AutoStart:           snapshot.General.AutoStart,
		RunAsAdmin:          snapshot.General.RunAsAdmin,
		Theme:               string(snapshot.Appearance.Theme),
		Language:            string(snapshot.Appearance.Language),
		DataDir:             dataDir,
		CopyThenHideWindow:  cfg.Content.CopyThenHideWindow,
		UpdateOnReuse:       cfg.Content.UpdateOnReuse,
		CopySound:           soundSettingsValues(cfg.Sounds.Copy),
		PasteSound:          soundSettingsValues(cfg.Sounds.Paste),
		ShowOriginalPreview: cfg.Content.ShowOriginalPreview,
		AutoFavorite:        cfg.Content.AutoFavorite,
		AutoPaste:           string(cfg.Content.AutoPaste),
		ConfirmDelete:       cfg.Content.ConfirmDelete,
		Sort:                string(cfg.Content.Sort),
		WindowPosition:      string(cfg.Window.Position),
		ClearFiltersOnOpen:  cfg.Window.ClearFiltersOnOpen,
		ScrollToTopOnOpen:   cfg.Window.ScrollToTopOnOpen,
		Density:             string(cfg.Display.Density),
		SecretHandling:      string(cfg.Sensitive.Handling),
		Retention:           settings.FormatRetention(cfg.History.Retention),
		MaxCount:            cfg.History.MaxCount,
		MaxStorageMB:        cfg.History.MaxStorageMB,
		MaxTextMB:           cfg.Capture.MaxTextMB,
		MaxImageMB:          cfg.Capture.MaxImageMB,
		KeepAllFormats:      cfg.Capture.KeepAllFormats,
		Shortcuts:           presentation.BuildSettingsShortcuts(snapshot.Shortcuts),
		WinV:                snapshot.Shortcuts.WinV,
	}
}
