//go:build linux

package desktopapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/backup"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type linuxBackupTestEnv struct {
	base        string
	paths       *storage.Paths
	pathBox     *dataPathBox
	store       *settings.Store
	db          *database.DB
	images      *storage.ImageStore
	appIcons    *storage.AppIconStore
	policy      *sourceapp.Policy
	runtime     *linuxClipboardRuntime
	windowState *storage.WindowState
	backup      *linuxBackup
	app         *nsgotest.App
	scope       *core.Scope
	notify      chan struct{}
}

func newLinuxBackupTestEnv(t *testing.T, withApp bool) *linuxBackupTestEnv {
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
	policy := sourceapp.NewPolicy()
	runtime := &linuxClipboardRuntime{}
	notify := make(chan struct{}, 1)
	pathBox := newDataPathBox(paths)
	env := &linuxBackupTestEnv{
		base: base, paths: paths, pathBox: pathBox, store: store, db: db,
		images: images, appIcons: appIcons, policy: policy, runtime: runtime,
		windowState: windowState, notify: notify,
	}
	env.backup = &linuxBackup{
		pathBox: pathBox, store: store, db: db, runtime: runtime,
		policy: policy, images: images, appIcons: appIcons,
		windowState: windowState,
		syncAutostart: func(context.Context) error {
			return nil
		},
		applyRuntime: func(settings.Settings) {},
		notify: func() {
			select {
			case notify <- struct{}{}:
			default:
			}
		},
	}
	if withApp {
		env.app = nsgotest.StartApp(t, func(cx *core.Scope) {
			env.scope = cx
			env.backup.app = cx
		})
		env.app.Settle()
	}
	t.Cleanup(func() {
		_ = env.db.Close()
	})
	return env
}

func seedLinuxBackupText(t *testing.T, env *linuxBackupTestEnv, text string) {
	t.Helper()
	if _, _, err := env.db.Upsert(t.Context(), &database.Item{Kind: database.KindText, Content: text}); err != nil {
		t.Fatalf("seed %q: %v", text, err)
	}
}

func linuxBackupTexts(t *testing.T, db *database.DB) []string {
	t.Helper()
	page, err := db.Page(t.Context(), database.Query{Limit: 50})
	if err != nil {
		t.Fatalf("read history: %v", err)
	}
	texts := make([]string, 0, len(page.Items))
	for _, listed := range page.Items {
		item, err := db.FindByID(t.Context(), listed.ID)
		if err != nil || item == nil {
			t.Fatalf("read history item %q: %+v, %v", listed.ID, item, err)
		}
		texts = append(texts, item.Content)
	}
	slices.Sort(texts)
	return texts
}

func exportLinuxBackupFixture(t *testing.T, env *linuxBackupTestEnv, target string, mode backup.Mode, password string) {
	t.Helper()
	_, err := backup.Export(t.Context(), backup.Source{
		Database:   env.db,
		Resources:  env.paths.Resources,
		Settings:   filepath.Join(env.paths.Config, settings.FileName),
		AppName:    "EcoPaste",
		AppVersion: "2.0.0",
	}, target, backup.ExportOptions{Mode: mode, Password: password})
	if err != nil {
		t.Fatalf("export fixture: %v", err)
	}
}

func runLinuxBackupExport(t *testing.T, env *linuxBackupTestEnv, mode, password string) (presentation.BackupExportResult, error) {
	t.Helper()
	type outcome struct {
		result presentation.BackupExportResult
		err    error
	}
	done := make(chan outcome, 1)
	go func() {
		result, err := env.backup.Export(t.Context(), mode, password)
		done <- outcome{result, err}
	}()
	var got outcome
	env.app.WaitUntil(2*time.Second, func() bool {
		select {
		case got = <-done:
			return true
		default:
			return false
		}
	})
	env.app.Settle()
	return got.result, got.err
}

func drainLinuxNotify(ch chan struct{}) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}

func TestLinuxBackupExportInspectAndCancel(t *testing.T) {
	env := newLinuxBackupTestEnv(t, true)
	seedLinuxBackupText(t, env, "linux-backup-marker")
	plainPath := filepath.Join(t.TempDir(), "EcoPaste-linux.ecopastebak")
	env.app.SaveFile = func(nsgotest.FileSave) string { return plainPath }

	result, err := runLinuxBackupExport(t, env, presentation.BackupModePlain, "")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Saved || result.Path != plainPath || result.Items != 1 || result.TotalBytes <= 0 {
		t.Fatalf("plain export result = %+v", result)
	}
	if mode, err := env.backup.Inspect(plainPath); err != nil || mode != string(presentation.BackupModePlain) {
		t.Fatalf("Inspect(plain) = %q, %v", mode, err)
	}
	if _, err := env.backup.Export(t.Context(), presentation.BackupModeEncrypted, ""); err == nil || err.Error() != i18n.T(i18n.BackupPasswordMissing) {
		t.Fatalf("encrypted export without password = %v", err)
	}
	if _, err := env.backup.Export(t.Context(), "bogus", ""); err == nil {
		t.Fatal("unknown export mode succeeded")
	}
	if len(env.app.Saves) != 1 {
		t.Fatal("rejected export opened the save dialog")
	}

	encryptedPath := filepath.Join(t.TempDir(), "EcoPaste-encrypted.ecopastebak")
	env.app.SaveFile = func(nsgotest.FileSave) string { return encryptedPath }
	result, err = runLinuxBackupExport(t, env, presentation.BackupModeEncrypted, "s3cret")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Saved || result.Path != encryptedPath || result.Items != 1 {
		t.Fatalf("encrypted export result = %+v", result)
	}
	if mode, err := env.backup.Inspect(encryptedPath); err != nil || mode != string(presentation.BackupModeEncrypted) {
		t.Fatalf("Inspect(encrypted) = %q, %v", mode, err)
	}

	env.app.SaveFile = func(nsgotest.FileSave) string { return "" }
	result, err = runLinuxBackupExport(t, env, presentation.BackupModePlain, "")
	if err != nil || result.Saved || result.Path != "" || result.Items != 0 {
		t.Fatalf("cancelled export = %+v, %v", result, err)
	}

	var missing *linuxBackup
	if _, err := missing.Inspect(plainPath); err == nil {
		t.Fatal("nil backup inspected a file")
	}
	if _, err := missing.Export(t.Context(), presentation.BackupModePlain, ""); err == nil {
		t.Fatal("nil backup exported")
	}
	if _, err := missing.Import(t.Context(), plainPath, "", presentation.BackupImportMerge); err == nil {
		t.Fatal("nil backup imported")
	}
}

func TestLinuxBackupMergeAppliesDataSettingsAndPermissions(t *testing.T) {
	src := newLinuxBackupTestEnv(t, false)
	dst := newLinuxBackupTestEnv(t, false)
	seedLinuxBackupText(t, src, "from-backup")
	seedLinuxBackupText(t, dst, "local-only")
	ctx := t.Context()
	if err := src.db.SaveSourceAppPermission(ctx, "code", sourceapp.ModeBlockCapture, sourceapp.OriginUser); err != nil {
		t.Fatal(err)
	}
	if _, err := src.store.Update(map[string]any{"appearance": map[string]any{"theme": "light"}}); err != nil {
		t.Fatal(err)
	}
	backupPath := filepath.Join(t.TempDir(), "merge.ecopastebak")
	exportLinuxBackupFixture(t, src, backupPath, backup.ModePlain, "")

	var syncCalls atomic.Int32
	var appliedMu sync.Mutex
	var applied []settings.Settings
	dst.backup.syncAutostart = func(context.Context) error {
		syncCalls.Add(1)
		return nil
	}
	dst.backup.applyRuntime = func(next settings.Settings) {
		appliedMu.Lock()
		applied = append(applied, next)
		appliedMu.Unlock()
	}
	drainLinuxNotify(dst.notify)

	result, err := dst.backup.Import(ctx, backupPath, "", presentation.BackupImportMerge)
	if err != nil {
		t.Fatal(err)
	}
	if result.Action != presentation.BackupImportMerge || result.Items != 1 || result.Skipped != 0 || result.SettingsError != "" || result.AutostartError != "" {
		t.Fatalf("merge result = %+v", result)
	}
	if got := linuxBackupTexts(t, dst.db); !slices.Equal(got, []string{"from-backup", "local-only"}) {
		t.Fatalf("merged history = %q", got)
	}
	if dst.store.Snapshot().Appearance.Theme != settings.ThemeLight {
		t.Fatalf("theme after merge = %q", dst.store.Snapshot().Appearance.Theme)
	}
	if !dst.policy.BlocksCapture("code") {
		t.Fatal("merged source app permission was not applied")
	}
	if syncCalls.Load() != 1 {
		t.Fatalf("autostart sync calls = %d, want 1", syncCalls.Load())
	}
	appliedMu.Lock()
	if len(applied) != 1 || applied[0].Appearance.Theme != settings.ThemeLight {
		t.Fatalf("applied settings = %+v", applied)
	}
	appliedMu.Unlock()
	select {
	case <-dst.notify:
	default:
		t.Fatal("merge did not notify the clipboard panel")
	}

	encryptedPath := filepath.Join(t.TempDir(), "encrypted.ecopastebak")
	exportLinuxBackupFixture(t, src, encryptedPath, backup.ModeEncrypted, "s3cret")
	drainLinuxNotify(dst.notify)
	if _, err := dst.backup.Import(ctx, encryptedPath, "wrong", presentation.BackupImportMerge); err == nil {
		t.Fatal("merge with wrong password succeeded")
	}
	if got := linuxBackupTexts(t, dst.db); !slices.Equal(got, []string{"from-backup", "local-only"}) {
		t.Fatalf("history after failed decrypt = %q", got)
	}
	if _, err := dst.backup.Import(ctx, encryptedPath, "s3cret", "bogus"); err == nil {
		t.Fatal("unknown import action succeeded")
	}
	if _, err := dst.backup.Import(ctx, filepath.Join(t.TempDir(), "missing.ecopastebak"), "", presentation.BackupImportMerge); err == nil {
		t.Fatal("missing backup merged")
	}
}

func TestLinuxBackupOverwriteRestoresResourcesAndRejectsFailures(t *testing.T) {
	src := newLinuxBackupTestEnv(t, false)
	dst := newLinuxBackupTestEnv(t, false)
	seedLinuxBackupText(t, src, "from-backup")
	seedLinuxBackupText(t, dst, "local-only")
	ctx := t.Context()
	if err := src.db.SaveSourceAppPermission(ctx, "code", sourceapp.ModeBlockCapture, sourceapp.OriginUser); err != nil {
		t.Fatal(err)
	}
	if _, err := src.store.Update(map[string]any{"appearance": map[string]any{"theme": "light"}}); err != nil {
		t.Fatal(err)
	}
	writeMarker := func(root, marker string) {
		t.Helper()
		folder := filepath.Join(root, storage.SoundDirectory)
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, marker+".txt"), []byte(marker), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeMarker(src.paths.Resources, "restored-marker")
	writeMarker(dst.paths.Resources, "old-marker")
	backupPath := filepath.Join(t.TempDir(), "overwrite.ecopastebak")
	exportLinuxBackupFixture(t, src, backupPath, backup.ModeEncrypted, "s3cret")

	var syncCalls atomic.Int32
	var applied atomic.Int32
	dst.backup.syncAutostart = func(context.Context) error {
		syncCalls.Add(1)
		return nil
	}
	dst.backup.applyRuntime = func(settings.Settings) { applied.Add(1) }
	drainLinuxNotify(dst.notify)

	result, err := dst.backup.Import(ctx, backupPath, "s3cret", presentation.BackupImportOverwrite)
	if err != nil {
		t.Fatal(err)
	}
	if result.Action != presentation.BackupImportOverwrite || result.Items != 1 || result.SettingsError != "" || result.AutostartError != "" {
		t.Fatalf("overwrite result = %+v", result)
	}
	if got := linuxBackupTexts(t, dst.db); !slices.Equal(got, []string{"from-backup"}) {
		t.Fatalf("history after overwrite = %q", got)
	}
	if dst.store.Snapshot().Appearance.Theme != settings.ThemeLight {
		t.Fatalf("theme after overwrite = %q", dst.store.Snapshot().Appearance.Theme)
	}
	if !dst.policy.BlocksCapture("code") {
		t.Fatal("overwrite did not reload source app permissions")
	}
	if _, err := os.Stat(filepath.Join(dst.paths.Resources, storage.SoundDirectory, "restored-marker.txt")); err != nil {
		t.Fatalf("restored resource missing: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst.paths.Resources, storage.SoundDirectory, "old-marker.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("old resource survived overwrite: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dst.paths.State, storage.PendingBackupDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pending import directory survived: %v", err)
	}
	if syncCalls.Load() != 1 || applied.Load() != 1 {
		t.Fatalf("applied callbacks = %d/%d, want 1/1", syncCalls.Load(), applied.Load())
	}
	if dst.runtime.Paused() {
		t.Fatal("runtime stayed paused after overwrite")
	}
	select {
	case <-dst.notify:
	default:
		t.Fatal("overwrite did not notify the clipboard panel")
	}

	drainLinuxNotify(dst.notify)
	if _, err := dst.backup.Import(ctx, backupPath, "wrong", presentation.BackupImportOverwrite); err == nil {
		t.Fatal("overwrite with wrong password succeeded")
	}
	invalidPath := filepath.Join(t.TempDir(), "invalid.ecopastebak")
	if err := os.WriteFile(invalidPath, []byte("not a backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := dst.backup.Import(ctx, invalidPath, "", presentation.BackupImportOverwrite); err == nil {
		t.Fatal("overwrite with invalid backup succeeded")
	}
	if got := linuxBackupTexts(t, dst.db); !slices.Equal(got, []string{"from-backup"}) {
		t.Fatalf("history after rejected overwrite = %q", got)
	}
	if syncCalls.Load() != 1 || applied.Load() != 1 {
		t.Fatal("rejected overwrite ran settings callbacks")
	}
	if dst.runtime.Paused() {
		t.Fatal("rejected overwrite left runtime paused")
	}
	seedLinuxBackupText(t, dst, "after-rejected-overwrite")
	if got := linuxBackupTexts(t, dst.db); !slices.Equal(got, []string{"after-rejected-overwrite", "from-backup"}) {
		t.Fatalf("database after rejected overwrite = %q", got)
	}
}

func TestLinuxBackupMergeInvalidSettingsReportsError(t *testing.T) {
	src := newLinuxBackupTestEnv(t, false)
	dst := newLinuxBackupTestEnv(t, false)
	seedLinuxBackupText(t, src, "invalid-settings-item")
	if err := os.WriteFile(
		filepath.Join(src.paths.Config, settings.FileName),
		[]byte(`{"appearance":{"theme":"neon"}}`),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	backupPath := filepath.Join(t.TempDir(), "bad-settings.ecopastebak")
	exportLinuxBackupFixture(t, src, backupPath, backup.ModePlain, "")

	var applied atomic.Int32
	dst.backup.applyRuntime = func(settings.Settings) { applied.Add(1) }
	result, err := dst.backup.Import(t.Context(), backupPath, "", presentation.BackupImportMerge)
	if err != nil {
		t.Fatalf("merge with invalid settings returned error: %v", err)
	}
	if result.Items != 1 || result.SettingsError == "" {
		t.Fatalf("invalid settings merge result = %+v", result)
	}
	if applied.Load() != 0 {
		t.Fatal("invalid settings still applied runtime callbacks")
	}
}

func TestLinuxChangeAndRestoreDataDirRebasesLiveState(t *testing.T) {
	ctx := t.Context()
	env := newLinuxBackupTestEnv(t, false)
	if env.backup.CanRestore() {
		t.Fatal("default data root reported as restorable")
	}
	seedLinuxBackupText(t, env, "moved")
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
	parent := t.TempDir()
	if err := env.backup.ChangeDataDir(ctx, parent); err != nil {
		t.Fatal(err)
	}
	select {
	case <-env.notify:
	default:
		t.Fatal("moving the data directory did not notify the clipboard panel")
	}
	want := filepath.Join(parent, storage.CustomDataDirName, storage.Dev)
	moved := env.pathBox.Load()
	if moved == nil || moved.Root != want {
		t.Fatalf("path box root = %+v, want %q", moved, want)
	}
	if !env.backup.CanRestore() {
		t.Fatal("custom data root not reported as restorable")
	}
	if env.runtime.Paused() {
		t.Fatal("runtime stayed paused after moving the data directory")
	}
	if data, err := os.ReadFile(filepath.Join(moved.Resources, "a.txt")); err != nil || string(data) != "data" {
		t.Fatalf("resource after move = %q, %v", data, err)
	}
	counts, err := env.db.Counts(ctx)
	if err != nil || counts.Items != 1 {
		t.Fatalf("live database after move = %+v, %v", counts, err)
	}
	if env.store.Path() != filepath.Join(moved.Config, settings.FileName) {
		t.Fatalf("store path = %q, want %q", env.store.Path(), filepath.Join(moved.Config, settings.FileName))
	}
	if env.store.Snapshot().General.TrayIcon {
		t.Fatal("settings state was not preserved after move")
	}
	if got, ok := env.windowState.Frame(); !ok || got != frame {
		t.Fatalf("window state after move = %+v, %v", got, ok)
	}
	if _, err := os.Stat(filepath.Join(env.paths.Root, "storage.json")); err != nil {
		t.Fatalf("bootstrap manifest missing: %v", err)
	}
	if err := env.backup.ChangeDataDir(ctx, parent); err == nil {
		t.Fatal("existing target directory was accepted")
	}
	if err := env.backup.ChangeDataDir(ctx, "  "); err == nil {
		t.Fatal("blank parent accepted")
	}

	custom := env.pathBox.Load()
	if err := os.WriteFile(filepath.Join(custom.Resources, "extra.txt"), []byte("extra"), 0o644); err != nil {
		t.Fatal(err)
	}
	drainLinuxNotify(env.notify)
	if err := env.backup.RestoreDefaultDataDir(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case <-env.notify:
	default:
		t.Fatal("restoring the default data directory did not notify the clipboard panel")
	}
	restored := env.pathBox.Load()
	if restored.Root != env.paths.Bootstrap {
		t.Fatalf("restored root = %q, want %q", restored.Root, env.paths.Bootstrap)
	}
	if env.backup.CanRestore() {
		t.Fatal("default data root reported as restorable after restore")
	}
	if _, err := os.Stat(custom.Root); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("custom root kept after restore: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(restored.Resources, "extra.txt")); err != nil || string(data) != "extra" {
		t.Fatalf("resource after restore = %q, %v", data, err)
	}
	counts, err = env.db.Counts(ctx)
	if err != nil || counts.Items != 1 {
		t.Fatalf("live database after restore = %+v, %v", counts, err)
	}
	backups, err := filepath.Glob(filepath.Join(env.base, storage.Dev+"-backup-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 {
		t.Fatalf("backups = %v", backups)
	}
	if err := env.backup.RestoreDefaultDataDir(ctx); err == nil {
		t.Fatal("default directory was accepted as a custom root")
	}
}

func TestLinuxBackupUnavailableWithoutRuntime(t *testing.T) {
	env := newLinuxBackupTestEnv(t, false)
	env.backup.runtime = nil
	if _, err := env.backup.Export(t.Context(), presentation.BackupModePlain, ""); err == nil {
		t.Fatal("export without runtime accepted")
	}
	if err := env.backup.ChangeDataDir(t.Context(), t.TempDir()); err == nil {
		t.Fatal("data dir change without runtime accepted")
	}
}
