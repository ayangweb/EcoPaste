package desktopui

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

// HistoryModel is the subset of the clipboard service the panel needs.
type HistoryModel interface {
	MatchingItems(context.Context, presentation.HistoryQuery) ([]presentation.SelectionItem, error)
	Batch(context.Context, presentation.BatchRequest) (bool, error)
	List(context.Context, presentation.HistoryQuery) (presentation.HistoryPage, error)
	Preview(context.Context, string) (presentation.HistoryPreview, error)
	Copy(context.Context, string, bool) error
	CopyText(context.Context, string) error
	DragFiles(context.Context, string) ([]string, error)
	Paste(context.Context, string) error
	PastePlain(context.Context, string) error
	Open(context.Context, string) error
	Reveal(context.Context, string) error
	SaveImage(context.Context, string) error
	SaveNote(context.Context, string, string) error
	EditContent(context.Context, string) (presentation.EditContent, error)
	SaveEdit(context.Context, string, string) error
	ToggleFavorite(context.Context, string) (bool, error)
	TogglePinned(context.Context, string) (bool, error)
	Delete(context.Context, string) error
	Clear(context.Context, bool) error
	Groups(context.Context) ([]presentation.GroupOption, error)
	CreateGroup(context.Context, string) (*presentation.GroupOption, error)
	RenameGroup(context.Context, string, string) (bool, error)
	DeleteGroup(context.Context, string) (bool, error)
	MoveToGroup(context.Context, string, string) error
	PanelOptions() presentation.HistoryPanelOptions
	OpenBehavior() presentation.HistoryOpenBehavior
	Updates() <-chan struct{}
}

// SettingsModel reads and writes the persisted settings.
type SettingsModel interface {
	Load() presentation.SettingsValues
	Apply(path string, value any) error
	OpenDataDir() error
	ChangeDataDir(parent string) error
	RestoreDefaultDataDir() error
	CheckForUpdates() error
	CopyDiagnostics() error
	OpenLogs() error
	OpenSource() error
	OpenIssues() error
	InspectBackup(path string) (string, error)
	ExportBackup(mode, password string) (presentation.BackupExportResult, error)
	ImportBackup(path, password, action string) (presentation.BackupImportResult, error)
	ResizeSettings(height float64)
}

// Model carries the services shared by the clipboard panel and the settings
// window. A nil History or Settings gives a read-only view.
type Model struct {
	History      HistoryModel
	Settings     SettingsModel
	ReadOnly     bool
	Version      string
	AppIcon      []byte
	OnFocusLost  func()
	OnHide       func()
	OpenSettings func()
	// OnPanelCommandKeys reports eligible printable Shift shortcuts so a
	// non-activating host can route commands before translating text.
	OnPanelCommandKeys func([]string)
	// Post schedules UI work on the host's app scope so it survives window rerenders.
	Post func(func())
	// BackupRequests delivers backup archives the system asked the app to open.
	BackupRequests <-chan string
	Pinned         *core.Signal[bool]
	// PanelActive reports keyboard ownership supplied by a platform panel
	// that shows without activating the app (Windows WS_EX_NOACTIVATE). When
	// nil, the shared UI follows the OS window lifecycle as before.
	PanelActive *core.Signal[bool]
	// PanelVisible reports whether the panel window is currently shown. When
	// nil, history updates are applied regardless of panel visibility.
	PanelVisible *core.Signal[bool]
}

const (
	PageHistory  = "history"
	PageSettings = "settings"
)
