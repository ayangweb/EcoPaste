//go:build windows

package desktopapp

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

func newActionHistory(t *testing.T) (*windowsHistory, *database.DB, *settings.Store, *storage.ImageStore) {
	t.Helper()
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	images := storage.NewImageStore(filepath.Join(dir, "resources"))
	history := &windowsHistory{db: db, store: store, images: images}
	return history, db, store, images
}

func TestWindowsHistoryOpenResolvesItems(t *testing.T) {
	history, db, _, _ := newActionHistory(t)
	ctx := context.Background()
	var openedURL, openedPath string
	history.openURL = func(value string) error { openedURL = value; return nil }
	history.openPath = func(value string) error { openedPath = value; return nil }

	urlSub, emailSub, pathSub := database.SubURL, database.SubEmail, database.SubPath
	urlID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, SubKind: &urlSub, Content: " www.example.com "})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Open(ctx, urlID); err != nil {
		t.Fatal(err)
	}
	if openedURL != "https://www.example.com" {
		t.Fatalf("opened url = %q", openedURL)
	}
	emailID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, SubKind: &emailSub, Content: "hello@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Open(ctx, emailID); err != nil {
		t.Fatal(err)
	}
	if openedURL != "mailto:hello@example.com" {
		t.Fatalf("opened email = %q", openedURL)
	}
	path := filepath.Join(t.TempDir(), "note.txt")
	pathID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, SubKind: &pathSub, Content: path})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Open(ctx, pathID); err != nil {
		t.Fatal(err)
	}
	if openedPath != path {
		t.Fatalf("opened path = %q, want %q", openedPath, path)
	}
	quotedPathID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, SubKind: &pathSub, Content: `"` + path + `"`})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Open(ctx, quotedPathID); err != nil {
		t.Fatal(err)
	}
	if openedPath != path {
		t.Fatalf("opened quoted path = %q, want %q", openedPath, path)
	}
	plainID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "plain"})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Open(ctx, plainID); err == nil || err.Error() != i18n.T(i18n.ErrorOpenUnsupported) {
		t.Fatalf("plain open error = %v", err)
	}
	if err := history.Open(ctx, "missing"); err == nil || err.Error() != i18n.T(i18n.HistoryItemMissing) {
		t.Fatalf("missing open error = %v", err)
	}
}

func TestWindowsHistoryRevealSelectsExistingPath(t *testing.T) {
	history, db, _, _ := newActionHistory(t)
	ctx := context.Background()
	var revealed string
	history.revealPath = func(value string) error { revealed = value; return nil }

	existing := filepath.Join(t.TempDir(), "exists.txt")
	if err := os.WriteFile(existing, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	filesID, _, err := db.Upsert(ctx, &database.Item{
		Kind: database.KindFiles, Content: filepath.Join(t.TempDir(), "missing.txt") + "\n" + existing,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Reveal(ctx, filesID); err != nil {
		t.Fatal(err)
	}
	if revealed != existing {
		t.Fatalf("revealed = %q, want %q", revealed, existing)
	}
	pathSub := database.SubPath
	pathID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, SubKind: &pathSub, Content: existing})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Reveal(ctx, pathID); err != nil {
		t.Fatal(err)
	}
	if revealed != existing {
		t.Fatalf("revealed path = %q", revealed)
	}
	quotedPathID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, SubKind: &pathSub, Content: `"` + existing + `"`})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Reveal(ctx, quotedPathID); err != nil {
		t.Fatal(err)
	}
	if revealed != existing {
		t.Fatalf("revealed quoted path = %q", revealed)
	}
	plainID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "plain"})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.Reveal(ctx, plainID); err == nil || err.Error() != i18n.T(i18n.ErrorRevealUnsupportedWindows) {
		t.Fatalf("plain reveal error = %v", err)
	}
}

func TestWindowsHistorySaveImageUsesSaveDialogData(t *testing.T) {
	history, db, _, images := newActionHistory(t)
	ctx := context.Background()
	var pngBytes bytes.Buffer
	source := image.NewRGBA(image.Rect(0, 0, 2, 2))
	source.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := png.Encode(&pngBytes, source); err != nil {
		t.Fatal(err)
	}
	stored, err := images.StorePNG(pngBytes.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	created := time.Date(2025, 3, 4, 5, 6, 7, 0, time.Local)
	imageID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: stored.FileName, CreatedAt: created, UpdatedAt: created})
	if err != nil {
		t.Fatal(err)
	}
	wantName := "EcoPaste-" + created.Local().Format("20060102-150405") + ".png"
	var gotOptions core.SaveOptions
	history.saveFile = func(_ context.Context, options core.SaveOptions) (bool, error) {
		gotOptions = options
		return true, nil
	}
	if err := history.SaveImage(ctx, imageID); err != nil {
		t.Fatal(err)
	}
	if gotOptions.Name != wantName {
		t.Fatalf("save name = %q, want %q", gotOptions.Name, wantName)
	}
	if gotOptions.MIME != "image/png" || !bytes.Equal(gotOptions.Data, pngBytes.Bytes()) {
		t.Fatalf("save options = MIME %q, %d bytes", gotOptions.MIME, len(gotOptions.Data))
	}

	history.saveFile = func(context.Context, core.SaveOptions) (bool, error) { return false, nil }
	if err := history.SaveImage(ctx, imageID); err != nil {
		t.Fatalf("cancelled save returned error: %v", err)
	}
	history.saveFile = func(context.Context, core.SaveOptions) (bool, error) { return false, errors.New("disk full") }
	if err := history.SaveImage(ctx, imageID); err == nil || !strings.Contains(err.Error(), "disk full") {
		t.Fatalf("save failure = %v", err)
	}

	plainID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "plain"})
	if err != nil {
		t.Fatal(err)
	}
	if err := history.SaveImage(ctx, plainID); err == nil || err.Error() != i18n.T(i18n.ErrorNotImage) {
		t.Fatalf("non-image save error = %v", err)
	}
}
