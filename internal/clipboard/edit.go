package clipboard

import (
	"context"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

// richTextSubKind reports whether sub stores markup in Content and puts the
// visible text in SearchText.
func richTextSubKind(sub *database.SubKind) bool {
	return sub != nil && (*sub == database.SubRTF || *sub == database.SubHTML)
}

// editorText returns the plain text the editor shows for item. Rich text rows
// keep HTML or RTF markup in Content and the visible text in SearchText.
func editorText(item *database.Item) string {
	if richTextSubKind(item.SubKind) && item.SearchText != nil {
		return *item.SearchText
	}
	return item.Content
}

// EditContent returns the editor's starting state for item and reports
// whether the row can be edited as text at all.
func EditContent(item *database.Item) (presentation.EditContent, error) {
	if item == nil || item.Kind != database.KindText {
		return presentation.EditContent{}, i18n.Error(i18n.ErrorEditUnsupported)
	}
	return presentation.EditContent{
		ID:   item.ID,
		Text: editorText(item),
		Rich: richTextSubKind(item.SubKind),
	}, nil
}

// EditText replaces the text of one history row and reports whether the
// stored value changed. Editing keeps the row itself: updated_at, use count,
// favorite, pin, group, note and creation time stay untouched, and a duplicate
// content hash is kept because the edit belongs to this row. An edited rich
// text row is stored as plain text. The system pasteboard is not written.
func (s *Service) EditText(ctx context.Context, id, text string) (bool, error) {
	item, err := s.DB.FindByID(ctx, id)
	if err != nil {
		return false, err
	}
	if item == nil {
		return false, i18n.Error(i18n.HistoryItemMissing)
	}
	if item.Kind != database.KindText {
		return false, i18n.Error(i18n.ErrorEditUnsupported)
	}
	if text == editorText(item) {
		return false, nil
	}
	if text == "" {
		return false, i18n.Error(i18n.ErrorEditEmpty)
	}
	var cfg settings.Clipboard
	if s.Settings != nil {
		cfg = s.Settings()
	} else {
		cfg = settings.Default().Clipboard
	}
	if exceeds(len(text), s.capturePolicy(cfg).maxTextBytes) {
		return false, i18n.Error(i18n.ErrorEditTooLarge)
	}
	update := database.TextUpdate{
		Content:     text,
		ContentHash: database.Hash(database.KindText, text),
		SearchText:  text,
		Summary:     summarize(text),
		Size:        int64(len(text)),
		IsSensitive: ContainsSecret(text),
	}
	if kind, ok := DetectTextSubKind(text); ok {
		update.SubKind = &kind
	}
	if err := s.DB.UpdateText(ctx, id, update); err != nil {
		return false, err
	}
	return true, nil
}
