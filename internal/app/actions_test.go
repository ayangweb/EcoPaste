package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func actionModel(t *testing.T) (*historyModel, *database.DB) {
	t.Helper()
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	model := &historyModel{runtime: &clipboardRuntime{
		db:     db,
		images: storage.NewImageStore(filepath.Join(root, "resources")),
	}}
	return model, db
}

func TestOpenDispatchesBySubKind(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	var opened []string
	openExternal = func(raw string) error {
		opened = append(opened, raw)
		return nil
	}
	openFile = func(path string) error {
		opened = append(opened, path)
		return nil
	}
	t.Cleanup(func() {
		openExternal = macos.OpenURL
		openFile = macos.OpenPath
	})

	tests := []struct {
		text   string
		sub    database.SubKind
		expect string
	}{
		{"https://example.com", database.SubURL, "https://example.com"},
		{"  www.example.com  ", database.SubURL, "https://www.example.com"},
		{"user@example.com", database.SubEmail, "mailto:user@example.com"},
		{"  /tmp/file.txt  ", database.SubPath, "/tmp/file.txt"},
	}
	for _, tt := range tests {
		sub := tt.sub
		item := &database.Item{Kind: database.KindText, Content: tt.text, SubKind: &sub}
		id, _, err := db.Upsert(ctx, item)
		if err != nil {
			t.Fatal(err)
		}
		if err := model.Open(ctx, id); err != nil {
			t.Fatal(err)
		}
		if got := opened[len(opened)-1]; got != tt.expect {
			t.Errorf("opened %q, want %q", got, tt.expect)
		}
	}
}

func TestRevealFilesAndPath(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	var revealed [][]string
	revealFiles = func(paths []string) error {
		revealed = append(revealed, paths)
		return nil
	}
	t.Cleanup(func() { revealFiles = macos.RevealPaths })

	files := &database.Item{Kind: database.KindFiles, Content: "/tmp/a\n/tmp/b"}
	id, _, err := db.Upsert(ctx, files)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Reveal(ctx, id); err != nil {
		t.Fatal(err)
	}
	sub := database.SubPath
	pathItem := &database.Item{Kind: database.KindText, Content: "/tmp/c", SubKind: &sub}
	id, _, err = db.Upsert(ctx, pathItem)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.Reveal(ctx, id); err != nil {
		t.Fatal(err)
	}
	if len(revealed) != 2 || len(revealed[0]) != 2 || revealed[1][0] != "/tmp/c" {
		t.Errorf("revealed = %v", revealed)
	}
}

func TestSaveImageWritesChosenFile(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	stored, err := model.runtime.images.StorePNG(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	item := &database.Item{Kind: database.KindImage, Content: stored.FileName}
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(t.TempDir(), "saved.png")
	chooseSave = func(_, _ string) (string, bool) { return dest, true }
	t.Cleanup(func() { chooseSave = macos.SavePanel })
	if err := model.SaveImage(ctx, id); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	want, err := model.runtime.images.Read(stored.FileName)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Error("saved image differs")
	}
}

func TestSaveNoteNormalizes(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	item := &database.Item{Kind: database.KindText, Content: "hello"}
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	before, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}

	if err := model.SaveNote(ctx, id, "  a useful note  "); err != nil {
		t.Fatal(err)
	}
	after, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if after.Note == nil || *after.Note != "a useful note" {
		t.Errorf("note = %v", after.Note)
	}
	if after.IsFavorite {
		t.Error("saving a note changed the favorite state")
	}
	if !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Errorf("updated_at moved: %v -> %v", before.UpdatedAt, after.UpdatedAt)
	}
}

func TestSaveNoteAutoFavoritesWhenEnabled(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{"content": map[string]any{"autoFavorite": true}},
	}); err != nil {
		t.Fatal(err)
	}
	model.store = store
	item := &database.Item{Kind: database.KindText, Content: "hello"}
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SaveNote(ctx, id, "keep this"); err != nil {
		t.Fatal(err)
	}
	found, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if !found.IsFavorite {
		t.Error("saving a note did not favorite the item")
	}
	if err := model.SaveNote(ctx, id, "   "); err != nil {
		t.Fatal(err)
	}
	cleared, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.Note != nil || !cleared.IsFavorite {
		t.Errorf("clearing note = %v favorite=%v; want nil note and favorite kept", cleared.Note, cleared.IsFavorite)
	}
}

func TestSaveNoteClears(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	note := "existing"
	item := &database.Item{Kind: database.KindText, Content: "hello", Note: &note}
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}

	if err := model.SaveNote(ctx, id, "   "); err != nil {
		t.Fatal(err)
	}
	found, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if found.Note != nil {
		t.Errorf("note = %v, want nil", found.Note)
	}
}

func TestSaveNoteLimitsLength(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	item := &database.Item{Kind: database.KindText, Content: "hello"}
	id, _, err := db.Upsert(ctx, item)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.SaveNote(ctx, id, strings.Repeat("备", noteMaxChars+10)); err != nil {
		t.Fatal(err)
	}
	found, err := db.FindByID(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if found.Note == nil || len([]rune(*found.Note)) != noteMaxChars {
		t.Errorf("note length = %d", len([]rune(*found.Note)))
	}
}

func TestOCRRejectsNonImageAndMissingPlugin(t *testing.T) {
	model, db := actionModel(t)
	ctx := context.Background()
	textItem := &database.Item{Kind: database.KindText, Content: "hello"}
	id, _, err := db.Upsert(ctx, textItem)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.OCR(ctx, id); err == nil || !strings.Contains(err.Error(), "image") && err.Error() == "" {
		t.Fatalf("OCR on text item = %v; want an error", err)
	}
	stored, err := model.runtime.images.StorePNG(testPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	imageItem := &database.Item{Kind: database.KindImage, Content: stored.FileName}
	id, _, err = db.Upsert(ctx, imageItem)
	if err != nil {
		t.Fatal(err)
	}
	if err := model.OCR(ctx, id); err == nil {
		t.Fatal("OCR without a plugin succeeded")
	}
}

func TestWriteOCRImageStagesPrivateFileAndCleansUp(t *testing.T) {
	path, cleanup, err := writeOCRImage([]byte("png-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want 0600", info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "png-bytes" {
		t.Fatalf("staged data = %q, %v", data, err)
	}
	cleanup()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("staged file still exists after cleanup: %v", err)
	}
}
