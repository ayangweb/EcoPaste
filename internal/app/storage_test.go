package app

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func testPNGBytes(t *testing.T, width, height int, shade uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			img.Set(x, y, color.RGBA{R: shade, G: shade, B: shade, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCleanCacheKeepsReferencedFiles(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db, err := database.Open(filepath.Join(dir, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	images := storage.NewImageStore(dir)
	icons := storage.NewAppIconStore(dir)
	fileIcons := storage.NewFileIconStore(dir)

	kept, err := images.StorePNG(testPNGBytes(t, 32, 32, 10))
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := images.StorePNG(testPNGBytes(t, 24, 24, 20))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindImage, Content: kept.FileName}); err != nil {
		t.Fatal(err)
	}
	keptIcon, err := icons.StorePNG(testPNGBytes(t, 16, 16, 30))
	if err != nil {
		t.Fatal(err)
	}
	orphanIcon, err := icons.StorePNG(testPNGBytes(t, 16, 16, 40))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.EnsureApp(ctx, "com.example.app", "Example", &keptIcon); err != nil {
		t.Fatal(err)
	}
	keptFileIcon, err := fileIcons.StorePNG(testPNGBytes(t, 16, 16, 50))
	if err != nil {
		t.Fatal(err)
	}
	orphanFileIcon, err := fileIcons.StorePNG(testPNGBytes(t, 16, 16, 60))
	if err != nil {
		t.Fatal(err)
	}
	if err := db.UpsertFileIcon(ctx, ".pdf", keptFileIcon); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * cacheCleanupGracePeriod)
	for _, path := range []string{
		images.OriginPath(orphan.FileName),
		images.ThumbPath(orphan.FileName),
		icons.Path(orphanIcon),
		fileIcons.Path(orphanFileIcon),
	} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}

	runtime := &clipboardRuntime{db: db, images: images, appIcons: icons, fileIcons: fileIcons}
	files, freed, err := runtime.cleanCache(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if files != 4 || freed <= 0 {
		t.Fatalf("removed %d files, %d bytes", files, freed)
	}
	if _, err := os.Stat(images.OriginPath(kept.FileName)); err != nil {
		t.Errorf("referenced image removed: %v", err)
	}
	if _, err := os.Stat(images.OriginPath(orphan.FileName)); !os.IsNotExist(err) {
		t.Errorf("orphan image kept: %v", err)
	}
	if !icons.Exists(keptIcon) {
		t.Error("referenced icon removed")
	}
	if icons.Exists(orphanIcon) {
		t.Error("orphan icon kept")
	}
	if !fileIcons.Exists(keptFileIcon) {
		t.Error("referenced file icon removed")
	}
	if fileIcons.Exists(orphanFileIcon) {
		t.Error("orphan file icon kept")
	}
}

func TestChangeDataDirCopiesLiveData(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	paths, err := storage.Resolve(base, storage.Dev)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, _, err := db.Upsert(ctx, &database.Item{
		Kind: database.KindText, Content: "relocate smoke"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Config, "settings.json"), []byte(`{"general":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(paths.Resources, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Resources, "a.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.State, "panel-frame.json"), []byte(`{"x":20,"y":30,"width":420,"height":560}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.State, "instance.lock"), []byte("123"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Logs, "ecopaste.log"), []byte("log"), 0o644); err != nil {
		t.Fatal(err)
	}

	runtime := &clipboardRuntime{db: db, paths: paths}
	parent := t.TempDir()
	moved, err := runtime.changeDataDir(ctx, parent)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(parent, storage.CustomDataDirName, storage.Dev)
	if moved.Root != want {
		t.Fatalf("root = %q, want %q", moved.Root, want)
	}
	if runtime.paths.Root != want {
		t.Errorf("runtime root = %q, want %q", runtime.paths.Root, want)
	}
	resolved, err := storage.Resolve(base, storage.Dev)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Root != want {
		t.Errorf("manifest root = %q, want %q", resolved.Root, want)
	}
	if _, err := os.Stat(filepath.Join(moved.Resources, "a.png")); err != nil {
		t.Errorf("resource not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(moved.Config, "settings.json")); err != nil {
		t.Errorf("settings not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(moved.State, "panel-frame.json")); err != nil {
		t.Errorf("window state not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(moved.State, "instance.lock")); !os.IsNotExist(err) {
		t.Errorf("instance lock was copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(moved.Logs, "ecopaste.log")); err != nil {
		t.Errorf("log file not migrated: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Root, "storage.json")); err != nil {
		t.Errorf("default directory anchor was removed: %v", err)
	}
	if _, err := os.Stat(paths.DB); !os.IsNotExist(err) {
		t.Errorf("default directory payload was kept: %v", err)
	}
	copied, err := database.Open(filepath.Join(moved.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	counts, err := copied.Counts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Items != 1 {
		t.Errorf("copied counts = %+v", counts)
	}
	live, err := runtime.db.Counts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if live.Items != 1 {
		t.Errorf("live connection counts = %+v", live)
	}
	if _, err := runtime.changeDataDir(ctx, parent); err == nil {
		t.Error("existing target directory was accepted")
	}
}

func TestChangeDataDirRemovesTargetOnFailure(t *testing.T) {
	base := t.TempDir()
	paths, err := storage.Resolve(base, storage.Dev)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.Close()

	runtime := &clipboardRuntime{db: db, paths: paths}
	parent := t.TempDir()
	if _, err := runtime.changeDataDir(context.Background(), parent); err == nil {
		t.Fatal("closed database snapshot was accepted")
	}
	target := filepath.Join(parent, storage.CustomDataDirName, storage.Dev)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("failed target was kept: %v", err)
	}
	resolved, err := storage.Resolve(base, storage.Dev)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Root != paths.Root {
		t.Errorf("manifest moved after failure: %q", resolved.Root)
	}
}

func TestRestoreDefaultDataDir(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	defaultPaths, err := storage.Resolve(base, storage.Dev)
	if err != nil {
		t.Fatal(err)
	}
	custom := filepath.Join(base, "EcoPasteData", storage.Dev)
	if err := storage.SetRoot(base, storage.Dev, custom); err != nil {
		t.Fatal(err)
	}
	customPaths, err := storage.Resolve(base, storage.Dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customPaths.Config, "settings.json"), []byte(`{"general":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customPaths.Resources, "a.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customPaths.State, "panel-frame.json"), []byte(`{"x":20,"y":30,"width":420,"height":560}`), 0o644); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(customPaths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, _, err := db.Upsert(ctx, &database.Item{
		Kind: database.KindText, Content: "restored smoke"}); err != nil {
		t.Fatal(err)
	}

	runtime := &clipboardRuntime{db: db, paths: customPaths}
	restored, err := runtime.restoreDefaultDataDir(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Root != defaultPaths.Root {
		t.Fatalf("root = %q, want %q", restored.Root, defaultPaths.Root)
	}
	if _, err := os.Stat(customPaths.Root); !os.IsNotExist(err) {
		t.Errorf("custom source was not removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(restored.Config, "settings.json")); err != nil {
		t.Errorf("settings not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(restored.Resources, "a.png")); err != nil {
		t.Errorf("resource not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(restored.State, "panel-frame.json")); err != nil {
		t.Errorf("window state not restored: %v", err)
	}
	copied, err := database.Open(filepath.Join(restored.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	counts, err := copied.Counts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if counts.Items != 1 {
		t.Errorf("restored counts = %+v", counts)
	}
	backups, err := filepath.Glob(filepath.Join(base, storage.Dev+"-backup-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if _, err := os.Stat(filepath.Join(backups[0], "storage.json")); err != nil {
		t.Errorf("backup manifest missing: %v", err)
	}
	if _, err := runtime.restoreDefaultDataDir(ctx); err == nil {
		t.Error("restored default directory was accepted again")
	}
}

func TestChangeDataDirFromCustomRemovesOldRootAndReloadsState(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	paths, err := storage.Resolve(base, storage.Dev)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, _, err := db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "kept"}); err != nil {
		t.Fatal(err)
	}
	store, err := settings.Open(filepath.Join(paths.Config, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	runtime := &clipboardRuntime{ctx: ctx, db: db, paths: paths, store: store}
	first, err := runtime.changeDataDir(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(first.Resources, "extra.txt"), []byte("extra"), 0o644); err != nil {
		t.Fatal(err)
	}
	second, err := runtime.changeDataDir(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(first.Root); !os.IsNotExist(err) {
		t.Errorf("old custom root was not removed: %v", err)
	}
	if runtime.paths.Root != second.Root {
		t.Errorf("runtime paths = %q, want %q", runtime.paths.Root, second.Root)
	}
	if store.Path() != filepath.Join(second.Config, settings.FileName) {
		t.Errorf("store path = %q, want %q", store.Path(), filepath.Join(second.Config, settings.FileName))
	}
	if _, err := os.Stat(filepath.Join(second.Resources, "extra.txt")); err != nil {
		t.Errorf("file from previous custom root was not migrated: %v", err)
	}
	counts, err := runtime.db.Counts(ctx)
	if err != nil || counts.Items != 1 {
		t.Fatalf("live connection after switch = %+v, %v", counts, err)
	}
}
