package desktopapp

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

// editHistoryContent turns a loaded history entry into the editor's starting
// state, passing through the lookup error unchanged.
func editHistoryContent(entry *database.Item, err error) (presentation.EditContent, error) {
	if err != nil {
		return presentation.EditContent{}, err
	}
	return clipboard.EditContent(entry)
}

// editHistoryText applies one edited text through the clipboard service, the
// same path capture uses to derive hash, search text, summary and sub kind.
func editHistoryText(ctx context.Context, service *clipboard.Service, id, text string) error {
	if service == nil {
		return i18n.Error(i18n.ClipboardServiceDown)
	}
	_, err := service.EditText(ctx, id, text)
	return err
}
