// Package desktopui renders the NSGo interface shared by the Windows and
// Linux builds. It owns no platform APIs and no storage: the host injects a
// model, so the same view tree runs with real services on Windows and with a
// read-only placeholder on Linux.
package desktopui

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

// HistoryModel supplies the history list and item previews.
type HistoryModel interface {
	List(ctx context.Context, query presentation.HistoryQuery) (presentation.HistoryPage, error)
	Preview(ctx context.Context, id string) (presentation.HistoryPreview, error)
	// Copy puts a stored item back on the clipboard, optionally as plain text.
	Copy(ctx context.Context, id string, plain bool) error
	// Paste copies an item and pastes it into the application behind the window.
	Paste(ctx context.Context, id string) error
	ToggleFavorite(ctx context.Context, id string) (bool, error)
	TogglePinned(ctx context.Context, id string) (bool, error)
	Delete(ctx context.Context, id string) error
	// Clear removes stored history; all=false keeps favorites and pinned items.
	Clear(ctx context.Context, all bool) error
	// Updates wakes the list when stored history changes; nil disables it.
	Updates() <-chan struct{}
}

// SettingsModel reads and writes persisted settings by control path.
type SettingsModel interface {
	Load() presentation.SettingsValues
	Apply(path string, value any) error
	// OpenDataDir opens the active data folder in the system file manager.
	OpenDataDir() error
}

// Model is the data the shared interface presents.
type Model struct {
	History  HistoryModel
	Settings SettingsModel
	// Navigate requests a page from the host, such as a tray menu or global
	// shortcut; nil disables host navigation.
	Navigate <-chan string
	// OnFocusLost runs when a visible window loses focus after having been
	// active; nil disables hiding on focus loss.
	OnFocusLost func()
	// ReadOnly marks a platform shell that has no services behind it.
	ReadOnly bool
	Version  string
}
