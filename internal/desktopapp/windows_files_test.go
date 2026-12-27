//go:build windows

package desktopapp

import (
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func encodeTestFilePaths(paths []string) string {
	return strings.Join(paths, "\n")
}

func writeFilePreviewPNG(t *testing.T, path string, width, height int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, color.RGBA{R: 0x30, G: 0x80, B: 0xd0, A: 0xff})
		}
	}
	var buf strings.Builder
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(buf.String()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWindowsFileHistoryAndPreviewDetails(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	root := t.TempDir()
	textPath := filepath.Join(root, "notes.txt")
	if err := os.WriteFile(textPath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	folderPath := filepath.Join(root, "folder")
	if err := os.Mkdir(folderPath, 0o755); err != nil {
		t.Fatal(err)
	}
	missingPath := filepath.Join(root, "gone")
	types := "f,d,d"
	history := &windowsHistory{db: db, store: store, images: storage.NewImageStore(filepath.Join(dir, "resources"))}

	ctx := context.Background()
	content := encodeTestFilePaths([]string{textPath, folderPath, missingPath})
	entry := &database.Item{Kind: database.KindFiles, Content: content, FileTypes: &types}
	if _, _, err := db.Upsert(ctx, entry); err != nil {
		t.Fatal(err)
	}
	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items = %d, want 1", len(page.Items))
	}
	item := page.Items[0]
	if len(item.Files) != 3 {
		t.Fatalf("row files = %+v, want 3 entries", item.Files)
	}
	if item.Files[0].Detail != "TXT · 5 B" || item.Files[0].IsDir || item.Files[0].Missing {
		t.Errorf("text file = %+v", item.Files[0])
	}
	if item.Files[1].Detail != i18n.T(i18n.FileFolder) || !item.Files[1].IsDir || item.Files[1].Missing {
		t.Errorf("folder = %+v", item.Files[1])
	}
	if !item.Files[2].Missing || !item.Files[2].IsDir || item.Files[2].Detail != i18n.T(i18n.FileMissing) {
		t.Errorf("missing folder = %+v", item.Files[2])
	}
	if !strings.Contains(item.FileSummary, i18n.Tf(i18n.FileSummaryCount, 3)) ||
		!strings.Contains(item.FileSummary, i18n.Tf(i18n.FileSummaryMissing, 1)) {
		t.Errorf("file summary = %q", item.FileSummary)
	}
	preview, err := history.Preview(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if preview.FileList == nil || len(preview.FileList.Files) != 3 || preview.FileList.Note != "" {
		t.Fatalf("file preview = %+v", preview.FileList)
	}
	if preview.FileList.Files[0].Detail != "TXT · 5 B" ||
		!preview.FileList.Files[1].IsDir ||
		!preview.FileList.Files[2].Missing {
		t.Errorf("preview files = %+v", preview.FileList.Files)
	}
	if !strings.Contains(preview.Meta, i18n.Tf(i18n.FileSummaryMissing, 1)) {
		t.Errorf("preview meta = %q", preview.Meta)
	}
	if !strings.Contains(preview.Text, textPath) || !strings.Contains(preview.Text, i18n.T(i18n.FileMissing)) {
		t.Errorf("preview text = %q", preview.Text)
	}
}

func TestWindowsFilePreviewTruncatesAndShowsSingleImage(t *testing.T) {
	dir := t.TempDir()
	store, err := settings.Open(filepath.Join(dir, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	history := &windowsHistory{db: db, store: store, images: storage.NewImageStore(filepath.Join(dir, "resources"))}
	ctx := context.Background()

	paths := make([]string, presentation.FilePreviewEntryLimit+1)
	for index := range paths {
		paths[index] = filepath.Join(dir, "missing", strings.Repeat("f", index+1)+".txt")
	}
	entry := &database.Item{Kind: database.KindFiles, Content: encodeTestFilePaths(paths)}
	if _, _, err := db.Upsert(ctx, entry); err != nil {
		t.Fatal(err)
	}
	page, err := history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("list = %+v, err=%v", page, err)
	}
	item := page.Items[0]
	_, _, fileCount := settings.Default().Clipboard.Display.Density.Metrics()
	if len(item.Files) != int(fileCount) {
		t.Errorf("row file entries = %d, want display limit %d", len(item.Files), fileCount)
	}
	preview, err := history.Preview(ctx, item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.FileList.Files) != presentation.FilePreviewEntryLimit {
		t.Fatalf("preview entries = %d, want %d", len(preview.FileList.Files), presentation.FilePreviewEntryLimit)
	}
	wantNote := i18n.Tf(i18n.FilePreviewTruncated, presentation.FilePreviewEntryLimit, presentation.FilePreviewEntryLimit+1)
	if preview.FileList.Note != wantNote {
		t.Errorf("preview note = %q, want %q", preview.FileList.Note, wantNote)
	}

	imageDir := t.TempDir()
	imagePath := filepath.Join(imageDir, "photo.png")
	writeFilePreviewPNG(t, imagePath, 2, 3)
	imageTypes := "f"
	imageEntry := &database.Item{Kind: database.KindFiles, Content: encodeTestFilePaths([]string{imagePath}), FileTypes: &imageTypes}
	if _, _, err := db.Upsert(ctx, imageEntry); err != nil {
		t.Fatal(err)
	}
	page, err = history.List(ctx, presentation.HistoryQuery{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, got := range page.Items {
		if got.Title != "photo.png" {
			continue
		}
		found = true
		if got.ImagePath != imagePath || got.ImageWidth != 2 || got.ImageHeight != 3 {
			t.Errorf("image row metadata = (%q, %d, %d), want (%q, 2, 3)", got.ImagePath, got.ImageWidth, got.ImageHeight, imagePath)
		}
		imagePreview, err := history.Preview(ctx, got.ID)
		if err != nil {
			t.Fatal(err)
		}
		if imagePreview.ImagePath != imagePath {
			t.Errorf("image preview path = %q, want %q", imagePreview.ImagePath, imagePath)
		}
		if !strings.Contains(imagePreview.Meta, i18n.T(i18n.KindImage)) {
			t.Errorf("image preview meta = %q", imagePreview.Meta)
		}
	}
	if !found {
		t.Fatal("single image file row was not found")
	}
}
