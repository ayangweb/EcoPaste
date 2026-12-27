package desktopapp

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func testOCRPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestRecognizeHistoryImageFlow(t *testing.T) {
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	images := storage.NewImageStore(filepath.Join(dir, "resources"))
	pngBytes := testOCRPNG(t)
	stored, err := images.StorePNG(pngBytes)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	imageID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: stored.FileName})
	if err != nil {
		t.Fatal(err)
	}
	missingFileID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: "missing.png"})
	if err != nil {
		t.Fatal(err)
	}
	textID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "plain text"})
	if err != nil {
		t.Fatal(err)
	}
	findEntry := func(ctx context.Context, id string) (*database.Item, error) {
		entry, err := db.FindByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if entry == nil {
			return nil, i18n.Error(i18n.HistoryItemMissing)
		}
		return entry, nil
	}

	if err := recognizeHistoryImage(ctx, findEntry, images, "missing", nil, nil); err == nil || err.Error() != i18n.T(i18n.HistoryItemMissing) {
		t.Fatalf("missing entry error = %v", err)
	}
	called := false
	recognize := func(context.Context, []byte) (string, error) { called = true; return "text", nil }
	copyText := func(string) error { called = true; return nil }
	if err := recognizeHistoryImage(ctx, findEntry, images, textID, recognize, copyText); err == nil || err.Error() != i18n.T(i18n.ErrorNotImage) {
		t.Fatalf("non-image error = %v", err)
	}
	if err := recognizeHistoryImage(ctx, findEntry, nil, imageID, recognize, copyText); err == nil || err.Error() != i18n.T(i18n.ErrorOCRUnavailable) {
		t.Fatalf("nil images error = %v", err)
	}
	if err := recognizeHistoryImage(ctx, findEntry, images, imageID, nil, copyText); err == nil || err.Error() != i18n.T(i18n.ErrorOCRUnavailable) {
		t.Fatalf("nil recognizer error = %v", err)
	}
	readErr := func() error {
		_, err := images.Read("missing.png")
		return err
	}()
	if err := recognizeHistoryImage(ctx, findEntry, images, missingFileID, recognize, copyText); err == nil || err.Error() != fmt.Errorf(i18n.T(i18n.ErrorReadImage), readErr).Error() {
		t.Fatalf("read failure error = %v", err)
	}
	if called {
		t.Fatal("recognizer or copy ran for a rejected item")
	}

	var recognizedData []byte
	var copied string
	recognize = func(_ context.Context, data []byte) (string, error) {
		recognizedData = data
		return "recognized text", nil
	}
	copyText = func(text string) error {
		copied = text
		return nil
	}
	if err := recognizeHistoryImage(ctx, findEntry, images, imageID, recognize, copyText); err != nil {
		t.Fatalf("success error = %v", err)
	}
	if !bytes.Equal(recognizedData, pngBytes) || copied != "recognized text" {
		t.Fatalf("recognized data matches=%v, copied=%q", bytes.Equal(recognizedData, pngBytes), copied)
	}

	sentinel := errors.New("plugin failed")
	recognize = func(context.Context, []byte) (string, error) { return "", sentinel }
	if err := recognizeHistoryImage(ctx, findEntry, images, imageID, recognize, copyText); !errors.Is(err, sentinel) {
		t.Fatalf("recognizer error = %v, want sentinel", err)
	}
	recognize = func(context.Context, []byte) (string, error) { return "", nil }
	if err := recognizeHistoryImage(ctx, findEntry, images, imageID, recognize, copyText); err == nil || err.Error() != i18n.T(i18n.ErrorOCRNoText) {
		t.Fatalf("empty text error = %v", err)
	}
	recognize = func(context.Context, []byte) (string, error) { return "text", nil }
	copyText = func(string) error { return errors.New("clipboard failed") }
	if err := recognizeHistoryImage(ctx, findEntry, images, imageID, recognize, copyText); err == nil || err.Error() != i18n.T(i18n.ErrorOCRCopy) {
		t.Fatalf("copy error = %v", err)
	}
}
