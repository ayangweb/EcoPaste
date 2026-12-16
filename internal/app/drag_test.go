package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func newDragModel(t *testing.T) (*historyModel, *storage.DragStore) {
	t.Helper()
	root := t.TempDir()
	db, err := database.Open(filepath.Join(root, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	images := storage.NewImageStore(filepath.Join(root, "resources"))
	drag := storage.NewDragStore(t.TempDir())
	model := &historyModel{runtime: &clipboardRuntime{
		db:      db,
		images:  images,
		drag:    drag,
		service: &clipboard.Service{DB: db, Images: images},
	}}
	return model, drag
}

func TestDragOffersRichText(t *testing.T) {
	model, _ := newDragModel(t)
	plain := "rich text"
	sub := database.SubHTML
	id, _, err := model.runtime.db.Upsert(context.Background(), &database.Item{
		Kind:       database.KindText,
		SubKind:    &sub,
		Content:    "<b>rich text</b>",
		SearchText: &plain,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := model.Drag(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Text != plain || payload.HTML != "<b>rich text</b>" || payload.RTF != "" {
		t.Errorf("drag payload = %+v", payload)
	}
	if payload.URL != "" {
		t.Errorf("rich text drag offered a link %q", payload.URL)
	}
	if payload.TextFile == "" {
		t.Fatal("rich text drag staged no text file")
	}
	if staged, err := os.ReadFile(payload.TextFile); err != nil || string(staged) != plain {
		t.Errorf("staged rich text file = %q, %v; want %q", staged, err, plain)
	}
}

func TestDragOffersTextFile(t *testing.T) {
	model, _ := newDragModel(t)
	text := "第一行\nsecond line\n"
	id, _, err := model.runtime.db.Upsert(context.Background(), &database.Item{
		Kind:    database.KindText,
		Content: text,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := model.Drag(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if payload.Text != text {
		t.Errorf("text = %q, want %q", payload.Text, text)
	}
	if payload.TextFile == "" {
		t.Fatal("text drag staged no file, so file-only targets receive nothing")
	}
	if filepath.Ext(payload.TextFile) != ".txt" {
		t.Errorf("staged text path = %q, want a .txt file", payload.TextFile)
	}
	staged, err := os.ReadFile(payload.TextFile)
	if err != nil {
		t.Fatalf("read staged text file: %v", err)
	}
	if string(staged) != text {
		t.Errorf("staged text differs: got %q, want %q", staged, text)
	}
	if payload.ImageFile != "" {
		t.Errorf("text drag staged image file %q", payload.ImageFile)
	}
}

func TestDragOffersLinkForBareAddress(t *testing.T) {
	model, _ := newDragModel(t)
	id, _, err := model.runtime.db.Upsert(context.Background(), &database.Item{
		Kind:    database.KindText,
		Content: "https://example.com/a?b=1",
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := model.Drag(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if payload.URL != "https://example.com/a?b=1" {
		t.Errorf("url = %q, want the dragged address", payload.URL)
	}
}

func TestDragKeepsOnlyReadableFiles(t *testing.T) {
	model, _ := newDragModel(t)
	dir := t.TempDir()
	kept := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(kept, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "gone.txt")
	id, _, err := model.runtime.db.Upsert(context.Background(), &database.Item{
		Kind:    database.KindFiles,
		Content: kept + "\n" + missing,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := model.Drag(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload.Files) != 1 || payload.Files[0] != kept {
		t.Errorf("files = %v, want only %q", payload.Files, kept)
	}
	if payload.Text != "" {
		t.Errorf("file drag offered text %q", payload.Text)
	}
	if payload.TextFile != "" {
		t.Errorf("file drag staged text file %q", payload.TextFile)
	}
}

func TestDragOffersImageBytesAndStagedFile(t *testing.T) {
	model, drag := newDragModel(t)
	png := testPNG(t)
	stored, err := model.runtime.images.StorePNG(png)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := model.runtime.db.Upsert(context.Background(), &database.Item{
		Kind:    database.KindImage,
		Content: stored.FileName,
	})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := model.Drag(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(payload.ImageData, png) {
		t.Errorf("image bytes differ: got %d, want %d", len(payload.ImageData), len(png))
	}
	if payload.ImageFile == "" {
		t.Fatal("image drag staged no file, so file-only targets receive nothing")
	}
	staged, err := os.ReadFile(payload.ImageFile)
	if err != nil {
		t.Fatalf("read staged file: %v", err)
	}
	if !bytes.Equal(staged, png) {
		t.Errorf("staged file differs: got %d bytes, want %d", len(staged), len(png))
	}
	if filepath.Dir(payload.ImageFile) == "" {
		t.Errorf("staged file %q has no directory", payload.ImageFile)
	}
	if removed, err := drag.RemoveStale(time.Now(), time.Hour); err != nil || removed != 0 {
		t.Errorf("fresh drag file was removed: %d, %v", removed, err)
	}
}

func TestDragReplacesStaleFiles(t *testing.T) {
	model, _ := newDragModel(t)
	png := testPNG(t)
	stored, err := model.runtime.images.StorePNG(png)
	if err != nil {
		t.Fatal(err)
	}
	id, _, err := model.runtime.db.Upsert(context.Background(), &database.Item{
		Kind:    database.KindImage,
		Content: stored.FileName,
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := model.Drag(context.Background(), id)
	if err != nil || first.ImageFile == "" {
		t.Fatalf("first drag = %q, %v", first.ImageFile, err)
	}
	// Age the staged file past the lifetime so the next drag prunes it.
	stale := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(first.ImageFile, stale, stale); err != nil {
		t.Fatal(err)
	}
	second, err := model.Drag(context.Background(), id)
	if err != nil || second.ImageFile == "" {
		t.Fatalf("second drag = %q, %v", second.ImageFile, err)
	}
	entries, err := os.ReadDir(filepath.Dir(second.ImageFile))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Errorf("staged files after the second drag = %v, want only the fresh one", names)
	}
	staged, err := os.ReadFile(second.ImageFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(staged, png) {
		t.Errorf("staged file differs after pruning: got %d bytes, want %d", len(staged), len(png))
	}
}

func TestDragRejectsMissingItem(t *testing.T) {
	model, _ := newDragModel(t)
	if _, err := model.Drag(context.Background(), "missing"); err == nil {
		t.Fatal("missing item produced a drag payload")
	}
}

func TestLinkURL(t *testing.T) {
	cases := []struct {
		name string
		text string
		want string
	}{
		{name: "https", text: "https://example.com", want: "https://example.com"},
		{name: "http with path", text: " http://example.com/a ", want: "http://example.com/a"},
		{name: "sentence", text: "see https://example.com now"},
		{name: "two addresses", text: "https://a.com https://b.com"},
		{name: "file path", text: "/Users/ayang/report.pdf"},
		{name: "mailto", text: "mailto:a@b.com"},
		{name: "no host", text: "https://"},
		{name: "empty"},
		{name: "multiline", text: "https://example.com\nhttps://example.org"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := linkURL(tc.text); got != tc.want {
				t.Errorf("linkURL(%q) = %q, want %q", tc.text, got, tc.want)
			}
		})
	}
}
