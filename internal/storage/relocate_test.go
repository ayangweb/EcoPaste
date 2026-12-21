package storage

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyTreeHonorsCanceledContext(t *testing.T) {
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "data.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	dst := filepath.Join(t.TempDir(), "target")
	err := copyTree(ctx, src, dst, nil, make([]byte, copyBufferSize))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("copyTree error = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(dst); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("target exists after canceled copy: %v", err)
	}
}

func TestCopyTreeCopiesNestedContents(t *testing.T) {
	src := t.TempDir()
	data := []byte("one shared buffer")
	if err := os.MkdirAll(filepath.Join(src, "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first.txt", "nested/second.txt"} {
		if err := os.WriteFile(filepath.Join(src, filepath.FromSlash(name)), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(src, "skip.txt"), []byte("skip"), 0o644); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(t.TempDir(), "target")
	if err := copyTree(context.Background(), src, dst, func(name string) bool {
		return name == "skip.txt"
	}, make([]byte, copyBufferSize)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"first.txt", "nested/second.txt"} {
		got, err := os.ReadFile(filepath.Join(dst, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(data) {
			t.Fatalf("%s = %q, want %q", name, got, data)
		}
	}
	if _, err := os.Stat(filepath.Join(dst, "skip.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("skipped file copied: %v", err)
	}
}

func TestChangeRootMovesDataAndUpdatesManifest(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	paths, err := Resolve(base, Dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Config, "settings.json"), []byte(`{"general":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.State, "instance.lock"), []byte("lock"), 0o644); err != nil {
		t.Fatal(err)
	}
	var reloaded []string
	snapshot := func(_ context.Context, target string) error {
		return os.WriteFile(target, []byte("snapshot"), 0o644)
	}
	reload := func(_ context.Context, next *Paths) error {
		reloaded = append(reloaded, next.Root)
		return nil
	}
	parent := t.TempDir()
	moved, err := ChangeRoot(ctx, Dev, paths, parent, snapshot, reload)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(parent, CustomDataDirName, Dev)
	if moved.Root != want {
		t.Fatalf("root = %q, want %q", moved.Root, want)
	}
	if len(reloaded) != 1 || reloaded[0] != want {
		t.Fatalf("reloaded = %v", reloaded)
	}
	if _, err := os.Stat(filepath.Join(moved.Config, "settings.json")); err != nil {
		t.Errorf("settings not copied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(moved.State, "instance.lock")); !os.IsNotExist(err) {
		t.Errorf("runtime state was copied: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(moved.DB, "clipboard.db")); err != nil || string(data) != "snapshot" {
		t.Errorf("snapshot = %q, %v", data, err)
	}
	if _, err := os.Stat(filepath.Join(paths.Root, manifestName)); err != nil {
		t.Errorf("bootstrap manifest removed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(paths.Root, "config")); !os.IsNotExist(err) {
		t.Errorf("old payload kept: %v", err)
	}
	resolved, err := Resolve(base, Dev)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Root != want {
		t.Errorf("manifest root = %q, want %q", resolved.Root, want)
	}
	if _, err := ChangeRoot(ctx, Dev, moved, parent, snapshot, reload); err == nil {
		t.Error("existing target directory was accepted")
	}
}

func TestChangeRootRemovesTargetAndRestoresManifestWhenReloadFails(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	paths, err := Resolve(base, Dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(paths.Config, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var reloads []string
	reload := func(_ context.Context, next *Paths) error {
		reloads = append(reloads, next.Root)
		if len(reloads) == 1 {
			return errors.New("boom")
		}
		return nil
	}
	snapshot := func(_ context.Context, target string) error { return os.WriteFile(target, []byte("db"), 0o644) }
	parent := t.TempDir()
	if _, err := ChangeRoot(ctx, Dev, paths, parent, snapshot, reload); err == nil {
		t.Fatal("reload failure was ignored")
	}
	target := filepath.Join(parent, CustomDataDirName, Dev)
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Errorf("failed target kept: %v", err)
	}
	resolved, err := Resolve(base, Dev)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Root != paths.Root {
		t.Errorf("manifest root = %q, want %q", resolved.Root, paths.Root)
	}
	if len(reloads) != 2 || reloads[1] != paths.Root {
		t.Errorf("rollback reloads = %v", reloads)
	}
}

func TestChangeRootRemovesTargetWhenSnapshotFails(t *testing.T) {
	base := t.TempDir()
	paths, err := Resolve(base, Dev)
	if err != nil {
		t.Fatal(err)
	}
	parent := t.TempDir()
	snapshot := func(context.Context, string) error { return errors.New("snapshot failed") }
	reload := func(context.Context, *Paths) error { return nil }
	if _, err := ChangeRoot(context.Background(), Dev, paths, parent, snapshot, reload); err == nil {
		t.Fatal("snapshot failure was ignored")
	}
	if _, err := os.Stat(filepath.Join(parent, CustomDataDirName, Dev)); !os.IsNotExist(err) {
		t.Errorf("failed target kept: %v", err)
	}
}

func TestRestoreDefaultRootMovesDataBackAndKeepsBackup(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	defaults, err := Resolve(base, Dev)
	if err != nil {
		t.Fatal(err)
	}
	custom := filepath.Join(base, CustomDataDirName, Dev)
	if err := SetRoot(base, Dev, custom); err != nil {
		t.Fatal(err)
	}
	customPaths, err := Resolve(base, Dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customPaths.Config, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var reloads []string
	snapshot := func(_ context.Context, target string) error { return os.WriteFile(target, []byte("snapshot"), 0o644) }
	reload := func(_ context.Context, next *Paths) error {
		reloads = append(reloads, next.Root)
		return nil
	}
	restored, err := RestoreDefaultRoot(ctx, Dev, customPaths, snapshot, reload)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Root != defaults.Root {
		t.Fatalf("root = %q, want %q", restored.Root, defaults.Root)
	}
	if len(reloads) != 1 || reloads[0] != defaults.Root {
		t.Fatalf("reloads = %v", reloads)
	}
	if _, err := os.Stat(filepath.Join(restored.Config, "settings.json")); err != nil {
		t.Errorf("settings not restored: %v", err)
	}
	if _, err := os.Stat(customPaths.Root); !os.IsNotExist(err) {
		t.Errorf("custom source kept: %v", err)
	}
	backups, err := filepath.Glob(filepath.Join(base, Dev+"-backup-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if _, err := RestoreDefaultRoot(ctx, Dev, restored, snapshot, reload); err == nil {
		t.Error("default root was accepted as a custom root")
	}
}

func TestRestoreDefaultRootRollsBackWhenReloadFails(t *testing.T) {
	ctx := context.Background()
	base := t.TempDir()
	if _, err := Resolve(base, Dev); err != nil {
		t.Fatal(err)
	}
	custom := filepath.Join(base, CustomDataDirName, Dev)
	if err := SetRoot(base, Dev, custom); err != nil {
		t.Fatal(err)
	}
	customPaths, err := Resolve(base, Dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(customPaths.Config, "settings.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatal(err)
	}
	reloads := 0
	snapshot := func(_ context.Context, target string) error { return os.WriteFile(target, []byte("snapshot"), 0o644) }
	reload := func(context.Context, *Paths) error {
		reloads++
		if reloads == 1 {
			return errors.New("boom")
		}
		return nil
	}
	if _, err := RestoreDefaultRoot(ctx, Dev, customPaths, snapshot, reload); err == nil {
		t.Fatal("reload failure was ignored")
	}
	if reloads != 2 {
		t.Errorf("reloads = %d, want 2", reloads)
	}
	if _, err := os.Stat(filepath.Join(customPaths.Config, "settings.json")); err != nil {
		t.Errorf("custom data lost after rollback: %v", err)
	}
	resolved, err := Resolve(base, Dev)
	if err != nil {
		t.Fatal(err)
	}
	if resolved.Root != customPaths.Root {
		t.Errorf("manifest root = %q, want %q", resolved.Root, customPaths.Root)
	}
	if _, err := os.Stat(filepath.Join(base, Dev, manifestName)); err != nil {
		t.Errorf("bootstrap manifest not restored: %v", err)
	}
	backups, err := filepath.Glob(filepath.Join(base, Dev+"-backup-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 0 {
		t.Errorf("backup kept after rollback: %v", backups)
	}
}
