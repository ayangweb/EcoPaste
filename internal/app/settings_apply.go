package app

import (
	"fmt"
	"strconv"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

// settingsCommands are actions settings controls trigger directly rather
// than by writing a value into settings.json.
var settingsCommands = map[string]func(*settingsModel, any) error{
	presentation.SourceAppModePath: (*settingsModel).applySourceAppMode,
	"shortcuts.openClipboard": func(m *settingsModel, value any) error {
		return m.applyShortcut("shortcuts.openClipboard", value)
	},
	"shortcuts.openPreference": func(m *settingsModel, value any) error {
		return m.applyShortcut("shortcuts.openPreference", value)
	},
	"backup.export": func(m *settingsModel, _ any) error {
		if m.exportBackup == nil {
			return i18n.Error(i18n.ErrorBackupUnavailable)
		}
		m.exportBackup()
		return nil
	},
	"backup.import": func(m *settingsModel, _ any) error {
		if m.importBackup == nil {
			return i18n.Error(i18n.ErrorBackupUnavailable)
		}
		m.importBackup()
		return nil
	},
	"update.check": func(m *settingsModel, _ any) error {
		if m.checkUpdates == nil {
			return i18n.Error(i18n.UpdateCheckFailedBody)
		}
		m.checkUpdates()
		return nil
	},
	"logs.open": func(m *settingsModel, _ any) error {
		if m.openLogs == nil {
			return i18n.Error(i18n.ErrorOpenFile)
		}
		return m.openLogs()
	},
	"storage.open": func(m *settingsModel, _ any) error {
		if m.openDataDir == nil {
			return i18n.Error(i18n.ErrorOpenFile)
		}
		return m.openDataDir()
	},
	"general.dataDir": func(m *settingsModel, value any) error {
		parent, _ := value.(string)
		if m.changeDataDir == nil {
			return i18n.Error(i18n.ErrorDataDirChange)
		}
		return m.changeDataDir(parent)
	},
	"general.defaultDataDir": func(m *settingsModel, _ any) error {
		if m.restoreDataDir == nil {
			return i18n.Error(i18n.ErrorDataDirRestore)
		}
		return m.restoreDataDir()
	},
	"history.retention": func(m *settingsModel, value any) error {
		text, _ := value.(string)
		retention, err := decodeRetention(text)
		if err != nil {
			return err
		}
		if err := m.update(map[string]any{
			"clipboard": map[string]any{
				"history": map[string]any{"retention": retention},
			},
		}); err != nil {
			return err
		}
		m.notifyChanged()
		return nil
	},
	"capture.maxTextMb": func(m *settingsModel, value any) error {
		return m.applyCaptureLimit("maxTextMb", value)
	},
	"capture.maxImageMb": func(m *settingsModel, value any) error {
		return m.applyCaptureLimit("maxImageMb", value)
	},
	"history.maxCount": func(m *settingsModel, value any) error {
		text, _ := value.(string)
		count, err := strconv.ParseUint(text, 10, 32)
		if err != nil {
			return i18n.Error(i18n.ErrorInvalidHistoryCount)
		}
		if err := m.update(map[string]any{
			"clipboard": map[string]any{
				"history": map[string]any{"maxCount": uint32(count)},
			},
		}); err != nil {
			return err
		}
		m.notifyChanged()
		return nil
	},
	"history.maxStorageMb": func(m *settingsModel, value any) error {
		text, _ := value.(string)
		mb, err := strconv.ParseUint(text, 10, 32)
		if err != nil {
			return i18n.Error(i18n.ErrorInvalidHistoryStorage)
		}
		if err := m.update(map[string]any{
			"clipboard": map[string]any{
				"history": map[string]any{"maxStorageMb": uint32(mb)},
			},
		}); err != nil {
			return err
		}
		m.notifyChanged()
		return nil
	},
}

func (m *settingsModel) applyCaptureLimit(field string, value any) error {
	text, _ := value.(string)
	mb, err := strconv.ParseUint(text, 10, 32)
	if err != nil || mb > 1024 {
		return i18n.Error(i18n.ErrorInvalidCaptureSize)
	}
	return m.update(map[string]any{
		"clipboard": map[string]any{
			"capture": map[string]any{field: uint32(mb)},
		},
	})
}

func (m *settingsModel) Apply(path string, value any) error {
	if id, command, ok := presentation.ParsePluginCommandPath(path); ok {
		input, _ := value.(map[string]any)
		if m.runPluginCommand == nil {
			return clipboardServiceDown()
		}
		result, err := m.runPluginCommand(id, command, input)
		if err != nil {
			return err
		}
		m.storePluginCommandResult(path, result)
		return nil
	}
	if id, action, ok := presentation.ParsePluginActionPath(path); ok {
		var result string
		var err error
		switch action {
		case "install":
			if m.installPlugin == nil {
				return clipboardServiceDown()
			}
			result, err = m.installPlugin(id)
		case "uninstall":
			if m.uninstallPlugin == nil {
				return clipboardServiceDown()
			}
			result, err = m.uninstallPlugin(id)
		default:
			return fmt.Errorf("unknown plugin action %q", action)
		}
		if err != nil {
			return err
		}
		m.storePluginCommandResult(path, result)
		return nil
	}
	if id, key, ok := presentation.ParsePluginConfigPath(path); ok {
		return m.applyPluginConfig(id, key, value)
	}
	if id, ok := presentation.ParsePluginEnabledPath(path); ok {
		enabled, _ := value.(bool)
		if m.setPluginEnabled == nil {
			return clipboardServiceDown()
		}
		return m.setPluginEnabled(id, enabled)
	}
	if event, command, ok := presentation.SoundCommand(path); ok {
		if m.applySound == nil {
			return clipboardServiceDown()
		}
		return m.applySound(soundEvent(event), command, value)
	}
	if command, ok := settingsCommands[path]; ok {
		return command(m, value)
	}
	return m.applySettingPath(path, value)
}

func (m *settingsModel) applySettingPath(path string, value any) error {
	keys, ok := settingsPaths[path]
	if !ok {
		return fmt.Errorf(i18n.T(i18n.ErrorUnknownSetting), path)
	}
	if err := m.applyBeforeSave(path, value); err != nil {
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
	if path == "general.autoStart" && m.setAutoStart != nil {
		if enabled, ok := value.(bool); ok {
			return m.setAutoStart(enabled, func() error { return m.saveSetting(path, value, patch) })
		}
	}
	return m.saveSetting(path, value, patch)
}

func (m *settingsModel) saveSetting(path string, value any, patch map[string]any) error {
	if err := m.update(patch); err != nil {
		return err
	}
	if path == "appearance.language" && m.setLanguage != nil {
		language, _ := value.(string)
		if err := m.setLanguage(language); err != nil {
			return err
		}
	}
	m.notifyChanged()
	return nil
}

func (m *settingsModel) applyPluginConfig(id, key string, value any) error {
	if m.updatePluginConfig == nil {
		return clipboardServiceDown()
	}
	return m.updatePluginConfig(id, key, value)
}
