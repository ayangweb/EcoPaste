package storage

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
)

func testPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	img.Set(0, 0, color.RGBA{B: 255, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImageStoreIsIdempotent(t *testing.T) {
	store := NewImageStore(t.TempDir())
	data := testPNG(t, 3, 2)
	first, err := store.StorePNG(data)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.StorePNG(data)
	if err != nil {
		t.Fatal(err)
	}
	if first.FileName != second.FileName || first.Width != 3 || first.Height != 2 {
		t.Fatalf("stored = %+v / %+v", first, second)
	}
	stored, err := store.Read(first.FileName)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, data) {
		t.Error("stored bytes differ")
	}
	if err := store.Remove(first.FileName); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(store.root, "origin")); err != nil {
		t.Fatalf("origin dir missing: %v", err)
	}
}

func TestImageStoreUsesPublishedBLAKE3NameAndShard(t *testing.T) {
	const emptyBLAKE3 = "af1349b9f5f9a1a6a0404dea36dcc9499bcb25c9adc112b7cc9a93cae41f3262"
	if got := imageDigest(nil); got != emptyBLAKE3 {
		t.Fatalf("image digest = %q, want %q", got, emptyBLAKE3)
	}
	store := NewImageStore(t.TempDir())
	data := testPNG(t, 5, 4)
	stored, err := store.StorePNG(data)
	if err != nil {
		t.Fatal(err)
	}
	if stored.FileName != stored.Digest+".png" {
		t.Errorf("file name = %q, digest = %q", stored.FileName, stored.Digest)
	}
	want := filepath.Join(store.root, "origin", stored.Digest[:2], stored.FileName)
	if got := store.OriginPath(stored.FileName); got != want {
		t.Errorf("origin path = %q, want %q", got, want)
	}
	if _, err := os.Stat(store.OriginPath(stored.FileName)); err != nil {
		t.Fatal(err)
	}
}

func TestPNGDimensionsRejectsOtherData(t *testing.T) {
	if w, h := PNGDimensions([]byte("not a png")); w != 0 || h != 0 {
		t.Errorf("dimensions = %d×%d", w, h)
	}
}

func TestImageStoreCreatesBoundedThumbnail(t *testing.T) {
	store := NewImageStore(t.TempDir())
	stored, err := store.StorePNG(testPNG(t, 900, 300))
	if err != nil {
		t.Fatal(err)
	}
	thumbPath := store.ThumbPath(stored.FileName)
	data, err := os.ReadFile(thumbPath)
	if err != nil {
		t.Fatal(err)
	}
	thumb, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if got := thumb.Bounds().Dx(); got != ThumbnailMaxEdge {
		t.Errorf("thumbnail width = %d, want %d", got, ThumbnailMaxEdge)
	}
	if got := thumb.Bounds().Dy(); got != 100 {
		t.Errorf("thumbnail height = %d, want 100", got)
	}
	if err := store.Remove(stored.FileName); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(thumbPath); !os.IsNotExist(err) {
		t.Errorf("thumbnail still exists: %v", err)
	}
}

func TestSmallImageThumbnailIsOriginal(t *testing.T) {
	store := NewImageStore(t.TempDir())
	data := testPNG(t, 12, 8)
	stored, err := store.StorePNG(data)
	if err != nil {
		t.Fatal(err)
	}
	thumb, err := os.ReadFile(store.ThumbPath(stored.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(thumb, data) {
		t.Error("small thumbnail was re-encoded")
	}
}

func TestCachedThumbnailSkipsImageDecoding(t *testing.T) {
	store := NewImageStore(t.TempDir())
	stored, err := store.StorePNG(testPNG(t, 900, 300))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.writeThumbnail(stored.FileName, nil, 0, 0); err != nil {
		t.Fatalf("cached thumbnail tried to decode the source again: %v", err)
	}
	if err := store.writeThumbnail("missing.png", nil, 0, 0); err == nil {
		t.Fatal("uncached invalid source bypassed image validation")
	}
}

func TestImageStoreRecreatesMissingThumbnail(t *testing.T) {
	store := NewImageStore(t.TempDir())
	data := testPNG(t, 900, 300)
	stored, err := store.StorePNG(data)
	if err != nil {
		t.Fatal(err)
	}
	path := store.ThumbPath(stored.FileName)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, err := store.StorePNG(data); err != nil {
		t.Fatal(err)
	}
	thumb, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if width, height := PNGDimensions(thumb); width != 300 || height != 100 {
		t.Fatalf("restored thumbnail size = %d×%d", width, height)
	}
}

func TestRemoveUnreferencedImagesStopsWhenContextCancels(t *testing.T) {
	store := NewImageStore(t.TempDir())
	stored, err := store.StorePNG(testPNG(t, 16, 16))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := store.RemoveUnreferenced(ctx, map[string]struct{}{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("RemoveUnreferenced error = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(store.OriginPath(stored.FileName)); err != nil {
		t.Fatalf("image removed despite canceled context: %v", err)
	}
}

func TestRemoveUnreferencedImages(t *testing.T) {
	root := t.TempDir()
	store := NewImageStore(root)
	kept, err := store.StorePNG(testPNG(t, 32, 32))
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := store.StorePNG(testPNG(t, 16, 16))
	if err != nil {
		t.Fatal(err)
	}
	files, removedBytes, err := store.RemoveUnreferenced(context.Background(), map[string]struct{}{kept.FileName: {}})
	if err != nil {
		t.Fatal(err)
	}
	if files != 2 || removedBytes <= 0 {
		t.Fatalf("removed files=%d bytes=%d", files, removedBytes)
	}
	if _, err := os.Stat(store.OriginPath(kept.FileName)); err != nil {
		t.Fatalf("referenced image removed: %v", err)
	}
	if _, err := os.Stat(store.OriginPath(orphan.FileName)); !os.IsNotExist(err) {
		t.Fatalf("orphan image kept: %v", err)
	}
	if _, err := os.Stat(store.ThumbPath(orphan.FileName)); !os.IsNotExist(err) {
		t.Fatalf("orphan thumbnail kept: %v", err)
	}
	for _, path := range []string{store.OriginPath(orphan.FileName), store.ThumbPath(orphan.FileName)} {
		if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
			t.Errorf("empty shard was kept: %v", err)
		}
	}
}

func TestImageStoreUsageCountsOriginalsAndThumbnails(t *testing.T) {
	store := NewImageStore(t.TempDir())
	stored, err := store.StorePNG(testPNG(t, 900, 300))
	if err != nil {
		t.Fatal(err)
	}
	origin, err := os.Stat(store.OriginPath(stored.FileName))
	if err != nil {
		t.Fatal(err)
	}
	thumb, err := os.Stat(store.ThumbPath(stored.FileName))
	if err != nil {
		t.Fatal(err)
	}
	want := origin.Size() + thumb.Size()
	usage, err := store.Usage(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if usage != want {
		t.Errorf("usage = %d, want %d", usage, want)
	}
	fileSize, err := store.FileSize(stored.FileName)
	if err != nil || fileSize != want {
		t.Errorf("file size = %d, %v; want %d", fileSize, err, want)
	}
	if err := store.Remove(stored.FileName); err != nil {
		t.Fatal(err)
	}
	usage, err = store.Usage(context.Background())
	if err != nil || usage != 0 {
		t.Errorf("usage after remove = %d, %v; want 0", usage, err)
	}
}

func TestImageStoreRejectsImportedPathNames(t *testing.T) {
	store := NewImageStore(t.TempDir())
	outside := filepath.Join(store.root, "..", "victim.txt")
	if err := os.WriteFile(outside, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"../../../../../../" + filepath.Base(outside),
		"..",
		"../evil.png",
		"",
		"notaimage.png",
		strings.Repeat("g", 64) + ".png",
	} {
		if got := store.OriginPath(name); got != "" {
			t.Errorf("OriginPath(%q) = %q, want \"\"", name, got)
		}
		if got := store.ThumbPath(name); got != "" {
			t.Errorf("ThumbPath(%q) = %q, want \"\"", name, got)
		}
		if _, err := store.Read(name); err == nil {
			t.Errorf("Read(%q) succeeded, want error", name)
		}
		if _, err := store.FileSize(name); err == nil {
			t.Errorf("FileSize(%q) succeeded, want error", name)
		}
		if err := store.Remove(name); err != nil {
			t.Errorf("Remove(%q) = %v, want nil", name, err)
		}
	}
	if data, err := os.ReadFile(outside); err != nil || string(data) != "secret" {
		t.Fatalf("outside file damaged: %q %v", data, err)
	}
}
