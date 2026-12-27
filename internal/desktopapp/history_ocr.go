package desktopapp

import (
	"context"
	"fmt"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

// recognizeHistoryImage runs the plugin OCR flow shared by the desktop hosts:
// validate the image item, recognize its bytes, then copy the text as a self-write.
func recognizeHistoryImage(
	ctx context.Context,
	findEntry func(context.Context, string) (*database.Item, error),
	images *storage.ImageStore,
	id string,
	recognize func(context.Context, []byte) (string, error),
	copyText func(string) error,
) error {
	entry, err := findEntry(ctx, id)
	if err != nil {
		return err
	}
	if entry.Kind != database.KindImage {
		return i18n.Error(i18n.ErrorNotImage)
	}
	if images == nil || recognize == nil {
		return i18n.Error(i18n.ErrorOCRUnavailable)
	}
	data, err := images.Read(entry.Content)
	if err != nil {
		return fmt.Errorf(i18n.T(i18n.ErrorReadImage), err)
	}
	text, err := recognize(ctx, data)
	if err != nil {
		return err
	}
	if text == "" {
		return i18n.Error(i18n.ErrorOCRNoText)
	}
	if err := copyText(text); err != nil {
		return i18n.Error(i18n.ErrorOCRCopy)
	}
	return nil
}
