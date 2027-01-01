package ui

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

// HistoryModel is the app service the history panel consumes. Copy
// reports whether the panel should close after copying.
type HistoryModel interface {
	MatchingItems(context.Context, presentation.HistoryQuery) ([]presentation.SelectionItem, error)
	Batch(context.Context, presentation.BatchRequest) (bool, error)
	PermissionRequests
	List(context.Context, presentation.HistoryQuery) (presentation.HistoryPage, error)
	Copy(context.Context, string) (hide bool, err error)
	CopyPlain(context.Context, string) (hide bool, err error)
	Activate(context.Context, string) (paste bool, hide bool, err error)
	ActivatePlain(context.Context, string) (paste bool, hide bool, err error)
	ActivateSingleClick(context.Context, string) (paste bool, hide bool, err error)
	ActivateDoubleClick(context.Context, string) (paste bool, hide bool, err error)
	SendPaste() error
	NeedsAccessibility(error) bool
	ToggleFavorite(context.Context, string) (bool, error)
	TogglePinned(context.Context, string) (bool, error)
	Delete(context.Context, string) error
	Open(context.Context, string) error
	Reveal(context.Context, string) error
	SaveImage(context.Context, string) error
	Drag(context.Context, string) (presentation.DragPayload, error)
	SaveNote(context.Context, string, string) error
	EditContent(context.Context, string) (presentation.EditContent, error)
	SaveEdit(context.Context, string, string) error
	Preview(context.Context, string) (presentation.HistoryPreview, error)
	Groups(context.Context) ([]presentation.GroupOption, error)
	CreateGroup(context.Context, string) (*presentation.GroupOption, error)
	RenameGroup(context.Context, string, string) (bool, error)
	DeleteGroup(context.Context, string) (bool, error)
	MoveToGroup(context.Context, string, string) error
	ClearHistory(context.Context) error
	PanelOptions() presentation.HistoryPanelOptions
	OpenBehavior() presentation.HistoryOpenBehavior
	OpenSettings(tab string)
	Updates() <-chan struct{}
}
