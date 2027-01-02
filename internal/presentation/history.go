// Package presentation defines data shared by app models and native views.
package presentation

import (
	"time"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

// HistoryFile is one file entry a files card lists on its own line.
type HistoryFile struct {
	Name     string
	Path     string
	Detail   string
	IconPath string
	IsDir    bool
	IsImage  bool
	Missing  bool
}

// FilePreviewList is the structured body of a file preview.
type FilePreviewList struct {
	Files []HistoryFile
	Note  string
}

// HistoryRow is one history card ready for presentation.
type HistoryRow struct {
	ID             string
	GroupID        string
	Kind           string
	SubKind        string
	Title          string
	Preview        string
	Detail         string
	SourceIconPath string
	ImagePath      string
	ImageWidth     int
	ImageHeight    int
	Files          []HistoryFile
	Note           string
	Favorite       bool
	Pinned         bool
	CanDelete      bool
	DeleteConfirm  bool
}

// DragPayload contains the representations offered when a history row is dragged.
// Files remain separate items so a drop target receives every path. Images keep
// their bytes and, when the model could stage a file, the path that lets targets
// which only accept files (Finder, chat apps, office suites) resolve one.
type DragPayload struct {
	Text      string
	HTML      string
	RTF       string
	URL       string
	ImageData []byte
	ImageFile string
	Files     []string
}

// PreviewContent is the content shown by a history preview.
type PreviewContent struct {
	Active     bool
	Kind       string
	Title      string
	Meta       string
	Text       string
	RichText   string
	RichFormat string
	ImagePath  string
	FileList   *FilePreviewList
}

// NoteSave is the note editor's save event.
type NoteSave struct {
	ID   string
	Text string
}

// EditContent is the clipboard panel's text editor state. Active asks the
// native panel to open the editor for ID with Text; Rich reports that the
// entry carries rich formats, so saving keeps its plain text only.
type EditContent struct {
	Active bool
	ID     string
	Text   string
	Rich   bool
}

// EditSave is the text editor's save event.
type EditSave struct {
	ID   string
	Text string
}

// PanelBehavior controls interaction handling in the panel. Paste says
// whether a single or double click pastes instead of copying; native
// renderers that only handle activation may ignore it.
type PanelBehavior struct {
	SingleClick       bool
	DoubleClick       bool
	Paste             bool
	MiddleClickAction settings.MiddleClickAction
}

// GroupOption is one custom group in the panel toolbar and item menu.
type GroupOption struct {
	ID   string
	Name string
}

// GroupRename is the shared group popover's rename event.
type GroupRename struct {
	ID   string
	Name string
}

// PanelDisplay is the list density configured in settings.
type PanelDisplay struct {
	TextMaxLines   int
	ImageMaxHeight int
	FileMaxCount   int
	NoteDisplay    settings.NoteDisplay
}

// HistoryItem is one row the history list can show without knowing how
// history is stored.
type HistoryItem struct {
	ID                  string
	GroupID             string
	Kind                string
	SubKind             string
	Title               string
	SourceApp           string
	SourceAppIcon       string
	FileSummary         string
	Note                string
	ImagePath           string
	ImageWidth          int
	ImageHeight         int
	Files               []HistoryFile
	CreatedAt           time.Time
	TimeFormat          settings.TimeFormat
	Favorite            bool
	Pinned              bool
	CanDelete           bool
	DeleteConfirm       bool
	NeedsFullDiskAccess bool
}

// HistoryPage is one page of history rows.
type HistoryPage struct {
	Items   []HistoryItem
	Total   int64
	HasMore bool
}

// HistoryQuery selects a page of history. Filter and FavoriteOnly select the
// content type, while GroupID selects the collection; they are independent
// dimensions and combine.
type HistoryQuery struct {
	Keyword      string
	Filter       string
	FavoriteOnly bool
	GroupID      string
	Limit        int
	Offset       int
}

// HistoryPreview is the full content behind one list row.
type HistoryPreview struct {
	Enabled             bool
	Kind                string
	Title               string
	Meta                string
	Text                string
	RichText            string
	RichFormat          string
	ImagePath           string
	FileList            *FilePreviewList
	NeedsFullDiskAccess bool
}

// HistoryPanelOptions contains the settings read whenever the panel props are
// refreshed, so the app model can return them from one settings snapshot.
type HistoryPanelOptions struct {
	CopyThenHideWindow bool
	Behavior           PanelBehavior
	Display            PanelDisplay
	Shortcuts          PanelShortcuts
}

// HistoryOpenBehavior selects the pin and list state when the panel opens.
// Filter is "preserve", "" (all) or a content category; GroupID is
// "preserve", "" (all groups) or a group id. The two dimensions combine.
type HistoryOpenBehavior struct {
	// DefaultPinned only pins on open; false preserves the runtime pin state.
	DefaultPinned bool
	ScrollTop     bool
	Filter        string
	GroupID       string
}

// ResetsView reports whether opening drops the previous browsing state: the
// collection, content category, group and search all return to their defaults.
func (o HistoryOpenBehavior) ResetsView() bool { return o.Filter != "preserve" }
