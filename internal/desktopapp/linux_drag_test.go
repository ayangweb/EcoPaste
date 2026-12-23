//go:build linux

package desktopapp

import (
	"bytes"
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
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestLinuxHistoryDragFilesStagesTextAndCaches(t *testing.T) {
	history, db, _ := newLinuxHistoryFixture(t)
	history.drag.store = storage.NewDragStore(t.TempDir())
	ctx := context.Background()
	id, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "drag this text"})
	if err != nil {
		t.Fatal(err)
	}
	paths, err := history.DragFiles(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || !strings.HasSuffix(paths[0], ".txt") {
		t.Fatalf("text drag paths = %q", paths)
	}
	data, err := os.ReadFile(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "drag this text" {
		t.Fatalf("staged text = %q", data)
	}
	again, err := history.DragFiles(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 1 || again[0] != paths[0] {
		t.Fatalf("cached text drag paths = %q, want %q", again, paths)
	}

	plain := "rich plain text"
	sub := database.SubHTML
	richID, _, err := db.Upsert(ctx, &database.Item{
		Kind: database.KindText, SubKind: &sub, Content: "<b>rich plain text</b>", SearchText: &plain,
	})
	if err != nil {
		t.Fatal(err)
	}
	richPaths, err := history.DragFiles(ctx, richID)
	if err != nil {
		t.Fatal(err)
	}
	if len(richPaths) != 1 {
		t.Fatalf("rich text drag paths = %q", richPaths)
	}
	richData, err := os.ReadFile(richPaths[0])
	if err != nil {
		t.Fatal(err)
	}
	if string(richData) != plain {
		t.Fatalf("staged rich text = %q, want plain fallback", richData)
	}
}

func TestLinuxHistoryDragFilesExistingFilesAndImages(t *testing.T) {
	history, db, _ := newLinuxHistoryFixture(t)
	history.drag.store = storage.NewDragStore(t.TempDir())
	ctx := context.Background()

	existing := filepath.Join(t.TempDir(), "report.txt")
	if err := os.WriteFile(existing, []byte("report"), 0o644); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "gone.txt")
	filesID, _, err := db.Upsert(ctx, &database.Item{
		Kind: database.KindFiles, Content: existing + "\n" + missing,
	})
	if err != nil {
		t.Fatal(err)
	}
	paths, err := history.DragFiles(ctx, filesID)
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 1 || paths[0] != existing {
		t.Fatalf("file drag paths = %q, want [%q]", paths, existing)
	}

	var encoded bytes.Buffer
	source := image.NewRGBA(image.Rect(0, 0, 2, 2))
	source.Set(0, 0, color.RGBA{B: 255, A: 255})
	if err := png.Encode(&encoded, source); err != nil {
		t.Fatal(err)
	}
	stored, err := history.images.StorePNG(encoded.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	imageID, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: stored.FileName})
	if err != nil {
		t.Fatal(err)
	}
	imagePaths, err := history.DragFiles(ctx, imageID)
	if err != nil {
		t.Fatal(err)
	}
	if len(imagePaths) != 1 || !strings.HasSuffix(imagePaths[0], ".png") ||
		!strings.HasPrefix(filepath.Base(imagePaths[0]), i18n.T(i18n.KindImage)+" ") {
		t.Fatalf("image drag paths = %q, want staged friendly PNG", imagePaths)
	}
	if got, err := os.ReadFile(imagePaths[0]); err != nil || !bytes.Equal(got, encoded.Bytes()) {
		t.Fatalf("staged image = %d bytes, %v", len(got), err)
	}
	again, err := history.DragFiles(ctx, imageID)
	if err != nil || len(again) != 1 || again[0] != imagePaths[0] {
		t.Fatalf("cached image drag paths = %q, %v; want %q", again, err, imagePaths)
	}

	if _, err := history.DragFiles(ctx, "missing"); err == nil {
		t.Fatal("missing item drag returned no error")
	}
}
