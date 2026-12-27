package presentation

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

// SettingsValues is the view state of the settings window.
type SettingsValues struct {
	TrayIcon               bool
	AutoStart              bool
	RunAsAdmin             bool
	AdminLaunchSupported   bool
	RunningAsAdmin         bool
	AdminTaskReady         bool
	Theme                  string
	Language               string
	DataDir                string
	CanRestoreDataDir      bool
	CopyThenHideWindow     bool
	UpdateOnReuse          bool
	CopySound              SoundSettings
	PasteSound             SoundSettings
	ShowOriginalPreview    bool
	AutoFavorite           bool
	AutoPaste              string
	ConfirmDelete          bool
	Sort                   string
	WindowPosition         string
	ClearFiltersOnOpen     bool
	ScrollToTopOnOpen      bool
	Density                string
	SecretHandling         string
	Retention              string
	MaxCount               uint32
	MaxStorageMB           uint32
	MaxTextMB              uint32
	MaxImageMB             uint32
	KeepAllFormats         bool
	Apps                   []SettingsApp
	Shortcuts              []SettingsShortcut
	WinVAvailable          bool
	WinV                   bool
	OpenClipboardShortcut  string
	OpenPreferenceShortcut string
	Plugins                []SettingsPlugin
	PluginCatalog          []SettingsPluginCatalogItem
}

// SettingsPlugin is one row in the plugin management list.
type SettingsPlugin struct {
	ID          string
	Name        string
	Author      string
	Description string
	Version     string
	State       string
	Error       string
	Enabled     bool
	Permissions []string
	Config      []SettingsPluginField
	Commands    []SettingsPluginCommand
}

// SettingsPluginCommand is one user-invocable plugin command.
type SettingsPluginCommand struct {
	ID          string
	Title       string
	Description string
	Inputs      []SettingsPluginField
}

// SettingsPluginField describes one rendered plugin configuration field.
type SettingsPluginField struct {
	Key         string
	Type        string
	Title       string
	Description string
	Placeholder string
	Value       any
	Required    bool
	Options     []SettingsPluginOption
	Min         *float64
	Max         *float64
}

// SettingsPluginOption is one choice of a select configuration field.
type SettingsPluginOption struct {
	Value string
	Label string
}

// SettingsPluginCatalogItem is one installable official plugin not yet managed
// by the local plugin runtime, or an installed one with available actions.
type SettingsPluginCatalogItem struct {
	ID               string
	Name             string
	Description      string
	Installed        bool
	InstalledVersion string
	AvailableVersion string
	UpdateAvailable  bool
}

// PluginEnabledPath is the settings change path for one plugin's enabled switch.
func PluginEnabledPath(id string) string { return "plugins." + id + ".enabled" }

// PluginActionPath is the settings change path for a plugin lifecycle action
// such as install or uninstall.
func PluginActionPath(id, action string) string {
	return "plugins." + id + ".action." + action
}

// ParsePluginActionPath extracts the plugin id and lifecycle action.
func ParsePluginActionPath(path string) (string, string, bool) {
	return parsePluginActionPath(path, ".action.")
}

// PluginConfigPath is the settings change path for one plugin config field.
func PluginConfigPath(id, key string) string {
	return "plugins." + id + ".config." + key
}

// PluginCommandPath is the settings change path for one plugin command.
func PluginCommandPath(id, command string) string {
	return "plugins." + id + ".command." + command
}

// ParsePluginCommandPath extracts the plugin id and command name from a path.
func ParsePluginCommandPath(path string) (string, string, bool) {
	return parsePluginActionPath(path, ".command.")
}

func parsePluginActionPath(path, marker string) (string, string, bool) {
	if len(path) <= len("plugins.") || path[:len("plugins.")] != "plugins." {
		return "", "", false
	}
	rest := path[len("plugins."):]
	index := strings.Index(rest, marker)
	if index <= 0 {
		return "", "", false
	}
	id := rest[:index]
	name := rest[index+len(marker):]
	if name == "" || strings.ContainsAny(id, ". ") || strings.ContainsAny(name, ". ") {
		return "", "", false
	}
	return id, name, true
}

// ParsePluginConfigPath extracts the plugin id and config key from a path.
func ParsePluginConfigPath(path string) (string, string, bool) {
	return parsePluginActionPath(path, ".config.")
}

// ParsePluginEnabledPath extracts the plugin id from an enabled-switch path.
func ParsePluginEnabledPath(path string) (string, bool) {
	if len(path) <= len("plugins.")+len(".enabled") || path[:len("plugins.")] != "plugins." || path[len(path)-len(".enabled"):] != ".enabled" {
		return "", false
	}
	return path[len("plugins.") : len(path)-len(".enabled")], true
}

// SoundSettings keeps an imported choice available while a preset is selected.
type SoundSettings struct {
	Enabled    bool
	Effect     string
	CustomName string
}

const (
	CopySoundPath  = "sounds.copy"
	PasteSoundPath = "sounds.paste"
	WinVPath       = "shortcuts.winV"
)

func SoundCommand(path string) (event, command string, ok bool) {
	if command, ok := strings.CutPrefix(path, CopySoundPath+"."); ok {
		return "copy", command, true
	}
	if command, ok := strings.CutPrefix(path, PasteSoundPath+"."); ok {
		return "paste", command, true
	}
	return "", "", false
}

func SoundFileExtensions() []string {
	return []string{"wav", "aif", "aiff", "m4a", "mp3", "flac"}
}

// SettingsApp is one row in the source application list.
type SettingsApp struct {
	ID       string
	Name     string
	IconPath string
	Mode     sourceapp.Mode
}

// SettingsAppSelection is one application's chosen source-app mode.
type SettingsAppSelection struct {
	ID   string
	Name string
	Mode sourceapp.Mode
}

// SourceAppModePath is the settings change path for one application's mode.
// The settings window serializes writes per application on this path so rapid
// popup changes keep their order.
const SourceAppModePath = "sourceApps.mode"

// SettingsChange is one settings control's new value.
type SettingsChange struct {
	Path  string
	Value any
}
