package presentation

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/sourceapp"
)

// SettingsValues is the view state of the settings window.
type SettingsValues struct {
	TrayIcon             bool
	AutoStart            bool
	RunAsAdmin           bool
	AdminLaunchSupported bool
	RunningAsAdmin       bool
	AdminTaskReady       bool
	Theme                string
	Language             string
	DataDir              string
	CanRestoreDataDir    bool
	CopyThenHideWindow   bool
	UpdateOnReuse        bool
	CopySound            SoundSettings
	PasteSound           SoundSettings
	NoteDisplay          string
	AutoFavorite         bool
	AutoPaste            string
	ConfirmDelete        bool
	Sort                 string
	WindowPosition       string
	DefaultPinned        bool
	ClearFiltersOnOpen   bool
	ScrollToTopOnOpen    bool
	MiddleClick          bool
	MiddleClickAction    string
	Density              string
	TimeFormat           string
	SecretHandling       string
	Retention            string
	MaxCount             uint32
	MaxStorageMB         uint32
	MaxTextMB            uint32
	MaxImageMB           uint32
	KeepAllFormats       bool
	Apps                 []SettingsApp
	Shortcuts            []SettingsShortcut
	WinVAvailable        bool
	WinV                 bool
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
