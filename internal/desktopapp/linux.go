//go:build linux

package desktopapp

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
)

type placeholderHistory struct{}

func (placeholderHistory) List(context.Context, presentation.HistoryQuery) (presentation.HistoryPage, error) {
	return presentation.HistoryPage{}, nil
}

func (placeholderHistory) Preview(context.Context, string) (presentation.HistoryPreview, error) {
	return presentation.HistoryPreview{}, nil
}

func (placeholderHistory) Copy(context.Context, string, bool) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) CopyText(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) DragFiles(context.Context, string) ([]string, error) {
	return nil, i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) Paste(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) Delete(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) Clear(context.Context, bool) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) ToggleFavorite(context.Context, string) (bool, error) {
	return false, i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) TogglePinned(context.Context, string) (bool, error) {
	return false, i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) SaveNote(context.Context, string, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) Open(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) Reveal(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) SaveImage(context.Context, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) Groups(context.Context) ([]presentation.GroupOption, error) {
	return nil, nil
}

func (placeholderHistory) CreateGroup(context.Context, string) (*presentation.GroupOption, error) {
	return nil, i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) RenameGroup(context.Context, string, string) (bool, error) {
	return false, i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) DeleteGroup(context.Context, string) (bool, error) {
	return false, i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) MoveToGroup(context.Context, string, string) error {
	return i18n.Error(i18n.ShellUnavailable)
}

func (placeholderHistory) Updates() <-chan struct{} { return nil }

func (placeholderHistory) PanelOptions() presentation.HistoryPanelOptions {
	return presentation.HistoryPanelOptions{
		Behavior: presentation.PanelBehavior{DoubleClick: true, Paste: true},
		Display: presentation.PanelDisplay{
			TextMaxLines: 3, ImageMaxHeight: 64, FileMaxCount: 3, ShowOriginal: true,
		},
	}
}

func (placeholderHistory) OpenBehavior() presentation.HistoryOpenBehavior {
	return presentation.HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}
}

func newPlatformRunner() (*runner, error) {
	config := &desktopSettings{}
	snapshot := settings.Default()
	current := &runner{
		model: desktopui.Model{
			History:  placeholderHistory{},
			Settings: config,
			ReadOnly: true,
			Version:  core.App().Version,
		},
		theme:    string(snapshot.Appearance.Theme),
		language: string(snapshot.Appearance.Language),
	}
	return current, nil
}
