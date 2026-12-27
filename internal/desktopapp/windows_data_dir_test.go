//go:build windows

package desktopapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

type windowsDataDirTestEnv struct {
	base          string
	paths         *storage.Paths
	pathBox       *windowsPathBox
	store         *settings.Store
	db            *database.DB
	windowState   *storage.WindowState
	fileIcons     *storage.FileIconStore
	fileIconCache *windowsFileIconCache
	runtime       *windowsClipboardRuntime
	backup        *windowsBackup
}

func newWindowsDataDirTestEnv(t *testing.T) *windowsDataDirTestEnv {
	t.Helper()
	base := t.TempDir()
	paths, err := storage.Resolve(base, storage.Dev)
	if err != nil {
		t.Fatal(err)
	}
	store, err := settings.Open(filepath.Join(paths.Config, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	windowState, err := storage.OpenWindowState(paths.State)
	if err != nil {
		db.Close()
		t.Fatal(err)
	}
	images := storage.NewImageStore(paths.Resources)
	appIcons := storage.NewAppIconStore(paths.Resources)
	fileIcons := storage.NewFileIconStore(paths.Resources)
	fileIconCache := newWindowsFileIconCache(db, fileIcons)
	policy := sourceapp.NewPolicy()
	source := &fakeClipboardSource{}
	source.count.Store(1)
	runtime := newWindowsClipboardRuntime(
		db, images, store, policy, source, &fakeClipboardWriter{source: source}, time.Hour, time.Hour, nil, nil, nil,
	)
	pathBox := newWindowsPathBox(paths)
	env := &windowsDataDirTestEnv{
		base: base, paths: paths, pathBox: pathBox, store: store, db: db,
		windowState: windowState, fileIcons: fileIcons, fileIconCache: fileIconCache, runtime: runtime,
		backup: &windowsBackup{
			paths: paths, pathBox: pathBox, store: store, db: db, runtime: runtime,
			policy: policy, images: images, appIcons: appIcons, windowState: windowState,
			fileIcons: fileIcons, fileIconCache: fileIconCache,
		},
	}
	t.Cleanup(func() {
		env.runtime.stop()
		_ = env.db.Close()
	})
	return env
}

func TestWindowsChangeDataDirMovesLiveState(t *testing.T) {
	ctx := context.Background()
	env := newWindowsDataDirTestEnv(t)
	if env.backup.CanRestore() {
		t.Fatal("default data root reported as restorable")
	}
	if _, _, err := env.db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "moved"}); err != nil {
		t.Fatal(err)
	}
	if _, err := env.store.Update(map[string]any{"general": map[string]any{"trayIcon": false}}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(env.paths.Resources, "a.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	frame := storage.WindowFrame{X: 10, Y: 20, Width: 420, Height: 560}
	if err := env.windowState.SaveFrame(frame); err != nil {
		t.Fatal(err)
	}
	env.fileIconCache.load = func(string) []byte { return testFileIconPNG(t) }
	iconSource := filepath.Join(t.TempDir(), "icon.txt")
	if err := os.WriteFile(iconSource, []byte("icon"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldIconPath := env.fileIconCache.Path(ctx, iconSource, false)
	if oldIconPath == "" {
		t.Fatal("file icon was not cached before moving the data root")
	}

	parent := t.TempDir()
	if err := env.backup.ChangeDataDir(ctx, parent); err != nil {
		t.Fatal(err)
	}
	select {
	case <-env.runtime.changed:
	default:
		t.Fatal("moving the data directory did not notify the clipboard panel")
	}
	want := filepath.Join(parent, storage.CustomDataDirName, storage.Dev)
	moved := env.pathBox.Load()
	if moved == nil || moved.Root != want {
		t.Fatalf("path box root = %+v, want %q", moved, want)
	}
	if env.backup.paths != moved {
		t.Errorf("backup paths = %q, want %q", env.backup.paths.Root, want)
	}
	if !env.backup.CanRestore() {
		t.Error("custom data root not reported as restorable")
	}
	if data, err := os.ReadFile(filepath.Join(moved.Resources, "a.txt")); err != nil || string(data) != "data" {
		t.Fatalf("resource after move = %q, %v", data, err)
	}
	iconName := filepath.Base(oldIconPath)
	movedIconPath := env.fileIcons.Path(iconName)
	if !strings.HasPrefix(movedIconPath, moved.Resources) {
		t.Errorf("re-based file icon path = %q, want under %q", movedIconPath, moved.Resources)
	}
	if _, err := os.Stat(movedIconPath); err != nil {
		t.Errorf("moved file icon missing: %v", err)
	}
	if got := env.fileIconCache.Path(ctx, iconSource, false); got != movedIconPath {
		t.Errorf("file icon cache after move = %q, want %q", got, movedIconPath)
	}
	counts, err := env.db.Counts(ctx)
	if err != nil || counts.Items != 1 {
		t.Fatalf("live database after move = %+v, %v", counts, err)
	}
	if env.store.Path() != filepath.Join(moved.Config, settings.FileName) {
		t.Errorf("store path = %q, want %q", env.store.Path(), filepath.Join(moved.Config, settings.FileName))
	}
	if env.store.Snapshot().General.TrayIcon {
		t.Error("settings state was not preserved after move")
	}
	if got, ok := env.windowState.Frame(); !ok || got != frame {
		t.Errorf("window state after move = %+v, %v", got, ok)
	}
	next := frame
	next.X = 99
	if err := env.windowState.SaveFrame(next); err != nil {
		t.Fatal(err)
	}
	reopened, err := storage.OpenWindowState(moved.State)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := reopened.Frame(); !ok || got.X != 99 {
		t.Errorf("persisted window state = %+v, %v", got, ok)
	}
	if _, err := os.Stat(filepath.Join(env.paths.Root, "storage.json")); err != nil {
		t.Errorf("bootstrap manifest removed: %v", err)
	}
	if _, err := os.Stat(env.paths.DB); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("old payload kept after move: %v", err)
	}
	resolved, err := storage.Resolve(env.base, storage.Dev)
	if err != nil || resolved.Root != want {
		t.Fatalf("manifest root = %+v, %v", resolved, err)
	}
	if err := env.backup.ChangeDataDir(ctx, parent); err == nil {
		t.Error("existing target directory was accepted")
	}
}

func TestWindowsRestoreDefaultDataDir(t *testing.T) {
	ctx := context.Background()
	env := newWindowsDataDirTestEnv(t)
	if _, _, err := env.db.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "restored"}); err != nil {
		t.Fatal(err)
	}
	if err := env.backup.ChangeDataDir(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	custom := env.pathBox.Load()
	if err := os.WriteFile(filepath.Join(custom.Resources, "extra.txt"), []byte("extra"), 0o644); err != nil {
		t.Fatal(err)
	}
	drainRuntimeSignal(env.runtime.changed)
	if err := env.backup.RestoreDefaultDataDir(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-env.runtime.changed:
	default:
		t.Fatal("restoring the default data directory did not notify the clipboard panel")
	}
	restored := env.pathBox.Load()
	if restored.Root != env.paths.Bootstrap {
		t.Fatalf("restored root = %q, want %q", restored.Root, env.paths.Bootstrap)
	}
	if env.backup.CanRestore() {
		t.Error("default data root reported as restorable after restore")
	}
	if _, err := os.Stat(custom.Root); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("custom root kept after restore: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(restored.Resources, "extra.txt")); err != nil || string(data) != "extra" {
		t.Fatalf("resource after restore = %q, %v", data, err)
	}
	counts, err := env.db.Counts(ctx)
	if err != nil || counts.Items != 1 {
		t.Fatalf("live database after restore = %+v, %v", counts, err)
	}
	if env.store.Path() != filepath.Join(restored.Config, settings.FileName) {
		t.Errorf("store path = %q, want %q", env.store.Path(), filepath.Join(restored.Config, settings.FileName))
	}
	backups, err := filepath.Glob(filepath.Join(env.base, storage.Dev+"-backup-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if _, err := os.Stat(filepath.Join(backups[0], "storage.json")); err != nil {
		t.Errorf("backup manifest missing: %v", err)
	}
	if err := env.backup.RestoreDefaultDataDir(ctx); err == nil {
		t.Error("default directory was accepted as a custom root")
	}
}

func TestWindowsChangeDataDirRejectsBlankParent(t *testing.T) {
	env := newWindowsDataDirTestEnv(t)
	if err := env.backup.ChangeDataDir(context.Background(), "  "); err == nil {
		t.Fatal("blank parent accepted")
	}
	if env.backup.paths != env.paths || env.backup.CanRestore() {
		t.Error("data root changed after rejected move")
	}
}
