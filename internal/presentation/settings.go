package presentation

// SettingsValues is the view state of the settings window.
type SettingsValues struct {
	TrayIcon               bool
	AutoStart              bool
	Theme                  string
	Language               string
	DataDir                string
	CanRestoreDataDir      bool
	CopyPlain              bool
	CopyThenHideWindow     bool
	ShowOriginalPreview    bool
	AutoFavorite           bool
	AutoPaste              string
	ConfirmDelete          bool
	Sort                   string
	WindowPosition         string
	CaptureOrder           []string
	RestoreSelection       bool
	ScrollToTopOnOpen      bool
	SearchClear            bool
	Density                string
	SecretHandling         string
	Retention              string
	MaxCount               uint32
	MaxTextMB              uint32
	MaxImageMB             uint32
	Apps                   []SettingsApp
	OpenClipboardShortcut  string
	OpenPreferenceShortcut string
}

// SettingsApp is one row in the source application list.
type SettingsApp struct {
	ID       string
	Name     string
	IconPath string
	Mode     string
}

// SettingsAppSelection is one application's chosen source-app mode.
type SettingsAppSelection struct {
	ID   string
	Name string
	Mode string
}

// SettingsChange is one settings control's new value.
type SettingsChange struct {
	Path  string
	Value any
}
