package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/logging"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/plugin"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/ayangweb/EcoPaste/internal/ui"
	"github.com/ayangweb/EcoPaste/internal/update"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// settingsWiring connects the settings UI to the running app. The runtime
// and tray are fetched lazily because the settings window can be created
// before either service finishes starting.
type settingsWiring struct {
	app                  *core.Scope
	permissions          *permissionManager
	store                *settings.Store
	logger               *logging.Logger
	hotKeys              *hotKeySet
	autostart            *autostartService
	runtime              func() *clipboardRuntime
	tray                 func() *desktop.Tray
	applyApplicationMenu func()
	reloadHotkeys        func() error
	sourceAppsChanged    <-chan struct{}
	settingsWindow       *desktop.Window
	settingsContent      func(*core.Scope) core.Node
}

func (w *settingsWiring) open() {
	opening := w.settingsWindow == nil || w.settingsWindow.Closed()
	if opening {
		desktop.SetDockVisible(w.app, true)
	}
	if w.settingsContent == nil {
		w.settingsContent = ui.SettingsWindow(w.app, w.newModel())
	}
	window := desktop.OpenWindow(w.app, desktop.WindowOptions{
		Title:       i18n.T(i18n.SettingsWindowTitle),
		Width:       480,
		Height:      500,
		Key:         "settings",
		Constraints: core.WindowConstraints{MinWidth: 480, MaxWidth: 480, NoResize: true, NoMaximize: true},
	}, w.settingsContent)
	if !opening || window == nil {
		return
	}
	w.settingsWindow = window
	window.OnClosing(w.app, func(*desktop.WindowClosing) { desktop.SetDockVisible(w.app, false) })
}

func (w *settingsWiring) openTab(tab string) {
	macos.SelectSettingsTab(tab)
	w.open()
}

func (w *settingsWiring) newModel() *settingsModel {
	model := newSettingsModel(w.store)
	model.permissions = w.permissions
	model.dataDir = w.dataDir
	model.changeDataDir = w.changeDataDir
	model.canRestoreDataDir = w.canRestoreDataDir
	model.restoreDataDir = w.restoreDataDir
	model.sourceAppsChanged = w.sourceAppsChanged
	model.listSourceApps = w.listSourceApps
	model.setSourceAppMode = w.setSourceAppMode
	model.appIconPath = w.appIconPath
	model.onShortcutsChanged = w.onShortcutsChanged
	model.onShortcutsSuspended = w.onShortcutsSuspended
	model.onChanged = w.signalHistory
	model.setLanguage = w.setLanguage
	model.setAppearance = w.setAppearance
	model.setTrayIcon = w.setTrayIcon
	model.applySound = func(event soundEvent, command string, value any) error {
		return runWithTimeout(w.runtime(), 10*time.Second, func(ctx context.Context, rt *clipboardRuntime) error {
			return rt.applySound(ctx, event, command, value)
		})
	}
	if w.autostart != nil {
		model.setAutoStart = w.autostart.applySetting
	}
	model.exportBackup = w.exportBackup
	model.importBackup = w.importBackup
	model.checkUpdates = w.checkUpdates
	model.openLogs = w.openLogs
	model.openDataDir = w.openDataDir
	model.diagnostics = w.diagnostics
	model.plugins = func() []presentation.SettingsPlugin {
		plugins := w.pluginManager()
		if plugins == nil {
			return nil
		}
		infos := plugins.List()
		items := make([]presentation.SettingsPlugin, 0, len(infos))
		for _, info := range infos {
			items = append(items, settingsPlugin(info))
		}
		return items
	}
	model.pluginCatalog = func() []presentation.SettingsPluginCatalogItem {
		return w.runtime().pluginCatalog()
	}
	model.installPlugin = func(id string) (string, error) {
		return runWithTimeoutValue(w.runtime(), 2*time.Minute, func(ctx context.Context, rt *clipboardRuntime) (string, error) {
			return rt.installOfficialPlugin(ctx, id)
		})
	}
	model.uninstallPlugin = func(id string) (string, error) {
		return runWithTimeoutValue(w.runtime(), 30*time.Second, func(ctx context.Context, rt *clipboardRuntime) (string, error) {
			return rt.uninstallOfficialPlugin(ctx, id)
		})
	}
	model.pluginChanges = func() <-chan struct{} {
		if plugins := w.pluginManager(); plugins != nil {
			return plugins.Changes()
		}
		return nil
	}
	model.runPluginCommand = func(id, command string, input map[string]any) (string, error) {
		plugins := w.pluginManager()
		if plugins == nil {
			return "", clipboardServiceDown()
		}
		info, ok := plugins.Get(id)
		if !ok {
			return "", fmt.Errorf("plugin %s not found", id)
		}
		for _, declared := range info.Commands {
			if declared.ID != command {
				continue
			}
			for _, field := range declared.Inputs {
				value, exists := input[field.Key]
				if !exists {
					continue
				}
				if field.Type == "number" {
					if text, ok := value.(string); ok {
						number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
						if err != nil {
							return "", fmt.Errorf("plugin command %s/%s input %s: %w", id, command, field.Key, err)
						}
						input[field.Key] = number
					}
				}
			}
			break
		}
		return runWithTimeoutValue(w.runtime(), 30*time.Second, func(ctx context.Context, rt *clipboardRuntime) (string, error) {
			plugins := rt.pluginManager()
			if plugins == nil {
				return "", clipboardServiceDown()
			}
			result, err := plugins.RunCommand(ctx, id, command, input)
			if err != nil {
				return "", err
			}
			return formatPluginCommandResult(result), nil
		})
	}
	model.updatePluginConfig = func(id, key string, value any) error {
		plugins := w.pluginManager()
		if plugins == nil {
			return clipboardServiceDown()
		}
		info, ok := plugins.Get(id)
		if !ok {
			return fmt.Errorf("plugin %s not found", id)
		}
		for _, field := range info.Config {
			if field.Key != key {
				continue
			}
			if field.Type == "number" {
				if text, ok := value.(string); ok {
					number, err := strconv.ParseFloat(strings.TrimSpace(text), 64)
					if err != nil {
						return fmt.Errorf("plugin config %s/%s: %w", id, key, err)
					}
					value = number
				}
			}
			return runWithTimeout(w.runtime(), 15*time.Second, func(ctx context.Context, rt *clipboardRuntime) error {
				plugins := rt.pluginManager()
				if plugins == nil {
					return clipboardServiceDown()
				}
				if err := plugins.UpdateConfig(ctx, id, map[string]any{key: value}); err != nil {
					return err
				}
				if plugins.HasCapability(pluginapi.CapabilityOCR) {
					rt.triggerOCRBackfillWhenReady()
				}
				return nil
			})
		}
		return fmt.Errorf("plugin %s has no config field %q", id, key)
	}
	model.setPluginEnabled = func(id string, enabled bool) error {
		plugins := w.pluginManager()
		if plugins == nil {
			return clipboardServiceDown()
		}
		return runWithTimeout(w.runtime(), 15*time.Second, func(ctx context.Context, rt *clipboardRuntime) error {
			plugins := rt.pluginManager()
			if plugins == nil {
				return clipboardServiceDown()
			}
			if err := plugins.SetEnabled(ctx, id, enabled); err != nil {
				return err
			}
			if enabled {
				rt.triggerOCRBackfillWhenReady()
			}
			return nil
		})
	}
	return model
}

func (w *settingsWiring) pluginManager() *plugin.Manager {
	runtime := w.runtime()
	if runtime == nil {
		return nil
	}
	return runtime.pluginManager()
}

func settingsPlugin(info plugin.Info) presentation.SettingsPlugin {
	pluginInfo := presentation.SettingsPlugin{
		ID:          info.ID,
		Name:        info.Name,
		Author:      info.Author,
		Description: info.Description,
		Version:     info.Version,
		State:       info.State,
		Error:       info.Error,
		Enabled:     info.Enabled,
		Permissions: info.Permissions,
	}
	for _, field := range info.Config {
		pluginInfo.Config = append(pluginInfo.Config, settingsPluginField(field))
	}
	for _, command := range info.Commands {
		converted := presentation.SettingsPluginCommand{ID: command.ID, Title: command.Title, Description: command.Description}
		for _, input := range command.Inputs {
			converted.Inputs = append(converted.Inputs, settingsPluginField(input))
		}
		pluginInfo.Commands = append(pluginInfo.Commands, converted)
	}
	return pluginInfo
}

func settingsPluginField(field plugin.FieldInfo) presentation.SettingsPluginField {
	converted := presentation.SettingsPluginField{
		Key: field.Key, Type: field.Type, Title: field.Title, Description: field.Description,
		Placeholder: field.Placeholder, Value: field.Value, Required: field.Required,
		Min: field.Min, Max: field.Max,
	}
	for _, option := range field.Options {
		converted.Options = append(converted.Options, presentation.SettingsPluginOption{Value: option.Value, Label: option.Label})
	}
	return converted
}

func formatPluginCommandResult(result pluginapi.CommandResult) string {
	message := strings.TrimSpace(result.Message)
	if len(result.Data) == 0 {
		return message
	}
	data, err := json.MarshalIndent(result.Data, "", "  ")
	if err != nil {
		return message
	}
	if message == "" {
		return string(data)
	}
	return message + "\n" + string(data)
}

func (w *settingsWiring) setAppearance(theme string) error {
	w.app.Post(func() { applyAppearance(w.app, settings.Theme(theme)) })
	return nil
}

func (w *settingsWiring) setTrayIcon(visible bool) error {
	tray := w.tray()
	if tray == nil {
		return i18n.Error(i18n.ErrorTrayNotReady)
	}
	icon := []byte(nil)
	if visible {
		icon = trayIcon()
	}
	// Settings edits run on a worker goroutine; a tray change mutates the
	// reactive tree, so it must run on the graph's goroutine. Post it instead
	// of touching the tree here.
	w.app.Post(func() { tray.SetIcon(icon, true) })
	return nil
}

func (w *settingsWiring) openLogs() error {
	if w.logger == nil || w.logger.Directory() == "" {
		return i18n.Error(i18n.ErrorOpenFile)
	}
	return macos.OpenPath(w.logger.Directory())
}

// openDataDir reveals the active data root in Finder.
func (w *settingsWiring) openDataDir() error {
	runtime := w.runtime()
	if runtime == nil {
		return i18n.Error(i18n.ErrorOpenFile)
	}
	return macos.OpenPath(runtime.paths.Root)
}

func (w *settingsWiring) dataDir() string {
	if runtime := w.runtime(); runtime != nil {
		return runtime.paths.Root
	}
	return ""
}

func (w *settingsWiring) changeDataDir(parent string) error {
	progress := showNotice(macos.Notice{ID: dataDirMoveNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeDataDirMoving)})
	defer progress.Dismiss()
	return runWithTimeout(w.runtime(), 10*time.Minute, func(ctx context.Context, rt *clipboardRuntime) error {
		_, err := rt.changeDataDir(ctx, parent)
		return err
	})
}

func (w *settingsWiring) canRestoreDataDir() bool {
	runtime := w.runtime()
	if runtime == nil {
		return false
	}
	paths, err := storage.Resolve(runtime.paths.Base, storage.Mode())
	return err == nil && paths.Root != paths.Bootstrap
}

func (w *settingsWiring) restoreDataDir() error {
	progress := showNotice(macos.Notice{ID: dataDirRestoreNoticeID, Kind: macos.NoticeLoading, Title: i18n.T(i18n.NoticeDataDirRestoring)})
	defer progress.Dismiss()
	return runWithTimeout(w.runtime(), 10*time.Minute, func(ctx context.Context, rt *clipboardRuntime) error {
		_, err := rt.restoreDefaultDataDir(ctx)
		return err
	})
}

func (w *settingsWiring) listSourceApps() ([]sourceApp, error) {
	return runWithTimeoutValue(w.runtime(), 5*time.Second, func(ctx context.Context, rt *clipboardRuntime) ([]sourceApp, error) {
		if rt.apps == nil {
			return nil, clipboardServiceDown()
		}
		return rt.apps.List(ctx)
	})
}

// setSourceAppMode stores the choice and refreshes the in-memory policy
// immediately, so capture and the global shortcut observe it without a restart.
func (w *settingsWiring) setSourceAppMode(id, name string, mode sourceapp.Mode) error {
	return runWithTimeout(w.runtime(), 5*time.Second, func(ctx context.Context, rt *clipboardRuntime) error {
		if rt.apps == nil {
			return clipboardServiceDown()
		}
		return rt.apps.SetPermission(ctx, id, name, mode)
	})
}

func (w *settingsWiring) appIconPath(name string) string {
	if runtime := w.runtime(); runtime != nil {
		return runtime.appIcons.Path(name)
	}
	return ""
}

func (w *settingsWiring) onShortcutsChanged(changed string) error {
	if w.hotKeys == nil {
		return nil
	}
	return w.hotKeys.reloadChanged(changed)
}

func (w *settingsWiring) onShortcutsSuspended(suspend bool) {
	if w.hotKeys != nil {
		w.hotKeys.suspend(suspend)
	}
}

func (w *settingsWiring) signalHistory() {
	if runtime := w.runtime(); runtime != nil {
		runtime.Signal()
	}
}

func (w *settingsWiring) setLanguage(language string) error {
	w.app.Post(func() {
		applyAppLanguage(w.app, language)
		w.applyApplicationMenu()
	})
	return nil
}

func (w *settingsWiring) exportBackup() {
	exportBackupWithUI(w.app, w.runtime())
}

func (w *settingsWiring) importBackup() {
	importBackupWithUI(w.app, w.runtime(), w.store, w.reloadHotkeys, w.autostart)
}

func (w *settingsWiring) checkUpdates() {
	w.app.Post(func() { update.CheckNow(w.app) })
}
