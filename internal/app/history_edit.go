package app

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
)

// EditContent loads the text editor state for one text history entry. Rows
// masked as sensitive still open with their real text, since editing needs it.
func (m *historyModel) EditContent(ctx context.Context, id string) (presentation.EditContent, error) {
	item, err := m.item(ctx, id)
	if err != nil {
		return presentation.EditContent{}, err
	}
	return clipboard.EditContent(item)
}

// SaveEdit applies edited text through the clipboard service so content hash,
// search text, summary, sub kind and sensitivity are rebuilt in one place.
func (m *historyModel) SaveEdit(ctx context.Context, id, text string) error {
	if m.runtime == nil || m.runtime.service == nil {
		return i18n.Error(i18n.ClipboardServiceDown)
	}
	_, err := m.runtime.service.EditText(ctx, id, text)
	return err
}
