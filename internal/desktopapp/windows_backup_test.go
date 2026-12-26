//go:build windows

package desktopapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/backup"
	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type windowsBackupTestEnv struct {
	paths    *storage.Paths
	store    *settings.Store
	db       *database.DB
	images   *storage.ImageStore
	appIcons *storage.AppIconStore
	policy   *sourceapp.Policy
	runtime  *windowsClipboardRuntime
	source   *fakeClipboardSource
	writer   *fakeClipboardWriter
	app      *nsgotest.App
	scope    *core.Scope
	backup   *windowsBackup
}

func newWindowsBackupTestEnv(t *testing.T) *windowsBackupTestEnv {
	t.Helper()
	dir := t.TempDir()
	paths := &storage.Paths{
		Base:      dir,
		Bootstrap: dir,
		Root:      dir,
		DB:        filepath.Join(dir, "db"),
		Resources: filepath.Join(dir, "resources"),
		Config:    filepath.Join(dir, "config"),
		State:     filepath.Join(dir, "state"),
		Logs:      filepath.Join(dir, "logs"),
	}
	for _, folder := range []string{paths.DB, paths.Resources, paths.Config, paths.State, paths.Logs} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	store, err := settings.Open(filepath.Join(paths.Config, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	images := storage.NewImageStore(paths.Resources)
	appIcons := storage.NewAppIconStore(paths.Resources)
	policy := sourceapp.NewPolicy()
	source := &fakeClipboardSource{}
	source.count.Store(1)
	writer := &fakeClipboardWriter{source: source}
	runtime := newWindowsClipboardRuntime(
		db, images, store, policy, source, writer, time.Hour, time.Hour, nil, nil, nil,
	)
	env := &windowsBackupTestEnv{
		paths: paths, store: store, db: db, images: images, appIcons: appIcons,
		policy: policy, runtime: runtime, source: source, writer: writer,
	}
	t.Cleanup(func() {
		env.runtime.stop()
		_ = env.db.Close()
	})
	env.app = nsgotest.StartApp(t, func(cx *core.Scope) {
		env.scope = cx
		env.backup = &windowsBackup{
			app:       cx,
			paths:     paths,
			store:     store,
			db:        db,
			runtime:   runtime,
			policy:    policy,
			images:    images,
			appIcons:  appIcons,
			iconCache: newWindowsAppIconCache(appIcons),
			syncAutostart: func(context.Context) error {
				return nil
			},
		}
	})
	env.app.Settle()
	return env
}

func TestWindowsPendingBackupImportAppliesOnStartup(t *testing.T) {
	env := newWindowsBackupTestEnv(t)
	seedBackupText(t, env, "from backup")
	target := filepath.Join(t.TempDir(), "backup.ecopastebak")
	exportBackupFixture(t, env, target, backup.ModePlain, "")
	env.runtime.stop()
	if err := env.db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := backup.StageImport(t.Context(), target, "", env.paths.State); err != nil {
		t.Fatalf("stage pending import: %v", err)
	}
	if err := os.RemoveAll(env.paths.DB); err != nil {
		t.Fatal(err)
	}
	applyStartupPendingImport(t.Context(), env.paths)
	if _, err := os.Stat(filepath.Join(env.paths.State, storage.PendingBackupDir)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("pending import still present: %v", err)
	}
	db, err := database.Open(filepath.Join(env.paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	counts, err := db.Counts(t.Context())
	if err != nil || counts.Items != 1 {
		t.Fatalf("restored history counts = %+v, %v", counts, err)
	}
}

func seedBackupText(t *testing.T, env *windowsBackupTestEnv, text string) {
	t.Helper()
	env.source.set(clipboard.Payload{Text: text}, clipboard.SourceApp{ID: "other.exe", Name: "Other"})
	captured, err := env.runtime.watcher.Poll(t.Context())
	if err != nil || !captured {
		t.Fatalf("seed %q = %v, %v", text, captured, err)
	}
}

func exportBackupFixture(t *testing.T, env *windowsBackupTestEnv, target string, mode backup.Mode, password string) {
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

func drainRuntimeSignal(ch chan struct{}) {
	for {
		select {
		case <-ch:
		default:
			return
		}
	}
}

func requireRuntimeSignal(t *testing.T, ch chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal("clipboard runtime was not signalled")
	}
}

type backupExportOutcome struct {
	result presentation.BackupExportResult
	err    error
}

func runWindowsBackupExport(t *testing.T, env *windowsBackupTestEnv, mode, password string) (presentation.BackupExportResult, error) {
	t.Helper()
	done := make(chan backupExportOutcome, 1)
	go func() {
		result, err := env.backup.Export(t.Context(), mode, password)
		done <- backupExportOutcome{result, err}
	}()
	var outcome backupExportOutcome
	env.app.WaitUntil(2*time.Second, func() bool {
		select {
		case outcome = <-done:
			return true
		default:
			return false
		}
	})
	env.app.Settle()
	return outcome.result, outcome.err
}

func backupTexts(t *testing.T, db *database.DB) []string {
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

func TestWindowsBackupExportInspectAndCancel(t *testing.T) {
	env := newWindowsBackupTestEnv(t)
	seedBackupText(t, env, "backup-marker")
	ctx := t.Context()

	plainPath := filepath.Join(t.TempDir(), "EcoPaste.ecopastebak")
	env.app.SaveFile = func(nsgotest.FileSave) string { return plainPath }
	result, err := runWindowsBackupExport(t, env, presentation.BackupModePlain, "")
	if err != nil {
		t.Fatal(err)
	}
	if !result.Saved || result.Path != plainPath || result.Items != 1 || result.TotalBytes <= 0 {
		t.Fatalf("plain export result = %+v", result)
	}
	if len(env.app.Saves) != 1 {
		t.Fatalf("save requests = %d, want 1", len(env.app.Saves))
	}
	save := env.app.Saves[0]
	if !strings.HasPrefix(save.Name, "EcoPaste-") || filepath.Ext(save.Name) != "."+backup.Extension || save.Name != filepath.Base(save.Name) {
		t.Fatalf("suggested backup name = %q", save.Name)
	}
	if _, err := os.Stat(save.Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temporary export file was not removed: %v", err)
	}
	info, err := os.Stat(plainPath)
	if err != nil || info.Size() != result.TotalBytes {
		t.Fatalf("exported file = %v, %v; bytes = %d", info, err, result.TotalBytes)
	}
	if mode, err := env.backup.Inspect(plainPath); err != nil || mode != string(presentation.BackupModePlain) {
		t.Fatalf("Inspect(plain) = %q, %v", mode, err)
	}

	if _, err := runWindowsBackupExport(t, env, presentation.BackupModeEncrypted, ""); err == nil || err.Error() != i18n.T(i18n.BackupPasswordMissing) {
		t.Fatalf("encrypted export without password = %v", err)
	}
	if _, err := runWindowsBackupExport(t, env, "bogus", ""); err == nil {
		t.Fatal("unknown export mode succeeded")
	}
	if len(env.app.Saves) != 1 {
		t.Fatal("rejected export opened the save dialog")
	}

	encryptedPath := filepath.Join(t.TempDir(), "EcoPaste-encrypted.ecopastebak")
	env.app.SaveFile = func(nsgotest.FileSave) string { return encryptedPath }
	result, err = runWindowsBackupExport(t, env, presentation.BackupModeEncrypted, "s3cret")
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
	result, err = runWindowsBackupExport(t, env, presentation.BackupModePlain, "")
	if err != nil {
		t.Fatalf("cancelled export error = %v", err)
	}
	if result.Saved || result.Path != "" || result.Items != 0 {
		t.Fatalf("cancelled export result = %+v", result)
	}
	if len(env.app.Saves) != 3 {
		t.Fatalf("save requests after cancel = %d, want 3", len(env.app.Saves))
	}
	if _, err := os.Stat(env.app.Saves[2].Path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("cancelled temporary export file was not removed: %v", err)
	}

	var missing *windowsBackup
	if _, err := missing.Inspect(plainPath); err == nil {
		t.Fatal("nil backup inspected a file")
	}
	if _, err := missing.Export(ctx, presentation.BackupModePlain, ""); err == nil {
		t.Fatal("nil backup exported")
	}
	if _, err := missing.Import(ctx, plainPath, "", presentation.BackupImportMerge); err == nil {
		t.Fatal("nil backup imported")
	}
}

func TestWindowsBackupMergeAppliesDataSettingsAndPermissions(t *testing.T) {
	src := newWindowsBackupTestEnv(t)
	dst := newWindowsBackupTestEnv(t)
	seedBackupText(t, src, "from-backup")
	seedBackupText(t, dst, "local-only")
	ctx := t.Context()
	if err := src.db.SaveSourceAppPermission(ctx, "notepad.exe", sourceapp.ModeBlockCapture, sourceapp.OriginUser); err != nil {
		t.Fatal(err)
	}
	if _, err := src.store.Update(map[string]any{"appearance": map[string]any{"theme": "light"}}); err != nil {
		t.Fatal(err)
	}
	backupPath := filepath.Join(t.TempDir(), "merge.ecopastebak")
	exportBackupFixture(t, src, backupPath, backup.ModePlain, "")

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
	var shortcutCalls atomic.Int32
	dst.backup.applyShortcuts = func() error {
		shortcutCalls.Add(1)
		return nil
	}
	drainRuntimeSignal(dst.runtime.changed)

	result, err := dst.backup.Import(ctx, backupPath, "", presentation.BackupImportMerge)
	if err != nil {
		t.Fatal(err)
	}
	if result.Action != presentation.BackupImportMerge || result.Items != 1 || result.Skipped != 0 || result.Resources != 0 {
		t.Fatalf("merge result = %+v", result)
	}
	if result.SettingsError != "" || result.AutostartError != "" || result.ShortcutError != "" {
		t.Fatalf("merge errors = %q / %q / %q", result.SettingsError, result.AutostartError, result.ShortcutError)
	}
	if got := backupTexts(t, dst.db); !slices.Equal(got, []string{"from-backup", "local-only"}) {
		t.Fatalf("merged history = %q", got)
	}
	if dst.store.Snapshot().Appearance.Theme != settings.ThemeLight {
		t.Fatalf("theme after merge = %q", dst.store.Snapshot().Appearance.Theme)
	}
	if !dst.policy.BlocksCapture("notepad.exe") {
		t.Fatal("merged source app permission was not applied")
	}
	if syncCalls.Load() != 1 || shortcutCalls.Load() != 1 {
		t.Fatalf("autostart/apply shortcut calls = %d / %d, want 1 each", syncCalls.Load(), shortcutCalls.Load())
	}
	appliedMu.Lock()
	if len(applied) != 1 || applied[0].Appearance.Theme != settings.ThemeLight {
		t.Fatalf("applied settings = %+v", applied)
	}
	appliedMu.Unlock()
	requireRuntimeSignal(t, dst.runtime.changed)

	// Encrypted backups reject a wrong password without touching current data,
	// then merge once the password matches.
	srcEncrypted := newWindowsBackupTestEnv(t)
	seedBackupText(t, srcEncrypted, "encrypted-item")
	if _, err := srcEncrypted.store.Update(map[string]any{"appearance": map[string]any{"theme": "dark"}}); err != nil {
		t.Fatal(err)
	}
	encryptedPath := filepath.Join(t.TempDir(), "encrypted.ecopastebak")
	exportBackupFixture(t, srcEncrypted, encryptedPath, backup.ModeEncrypted, "s3cret")
	drainRuntimeSignal(dst.runtime.changed)
	if _, err := dst.backup.Import(ctx, encryptedPath, "wrong", presentation.BackupImportMerge); err == nil {
		t.Fatal("merge with wrong password succeeded")
	}
	if got := backupTexts(t, dst.db); !slices.Equal(got, []string{"from-backup", "local-only"}) {
		t.Fatalf("history after failed decrypt = %q", got)
	}
	if dst.store.Snapshot().Appearance.Theme != settings.ThemeLight || syncCalls.Load() != 1 {
		t.Fatal("failed decrypt changed settings")
	}
	result, err = dst.backup.Import(ctx, encryptedPath, "s3cret", presentation.BackupImportMerge)
	if err != nil {
		t.Fatal(err)
	}
	if result.Items != 1 || result.SettingsError != "" {
		t.Fatalf("encrypted merge result = %+v", result)
	}
	if got := backupTexts(t, dst.db); !slices.Equal(got, []string{"encrypted-item", "from-backup", "local-only"}) {
		t.Fatalf("history after encrypted merge = %q", got)
	}
	if dst.store.Snapshot().Appearance.Theme != settings.ThemeDark || syncCalls.Load() != 2 {
		t.Fatal("encrypted merge did not apply settings")
	}
	requireRuntimeSignal(t, dst.runtime.changed)

	if _, err := dst.backup.Import(ctx, encryptedPath, "s3cret", "bogus"); err == nil {
		t.Fatal("unknown import action succeeded")
	}
	if _, err := dst.backup.Import(ctx, filepath.Join(t.TempDir(), "missing.ecopastebak"), "", presentation.BackupImportMerge); err == nil {
		t.Fatal("missing backup merged")
	}
}

func TestWindowsBackupMergeReportsSettingsAndAutostartErrors(t *testing.T) {
	ctx := t.Context()
	src := newWindowsBackupTestEnv(t)
	dst := newWindowsBackupTestEnv(t)
	seedBackupText(t, src, "invalid-settings-item")
	if err := os.WriteFile(
		filepath.Join(src.paths.Config, settings.FileName),
		[]byte(`{"appearance":{"theme":"neon"}}`),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	badSettingsPath := filepath.Join(t.TempDir(), "bad-settings.ecopastebak")
	exportBackupFixture(t, src, badSettingsPath, backup.ModePlain, "")

	var runtimeCalls atomic.Int32
	dst.backup.applyRuntime = func(settings.Settings) { runtimeCalls.Add(1) }
	var shortcutCalls atomic.Int32
	dst.backup.applyShortcuts = func() error { shortcutCalls.Add(1); return nil }
	var syncCalls atomic.Int32
	dst.backup.syncAutostart = func(context.Context) error {
		syncCalls.Add(1)
		return nil
	}
	drainRuntimeSignal(dst.runtime.changed)
	result, err := dst.backup.Import(ctx, badSettingsPath, "", presentation.BackupImportMerge)
	if err != nil {
		t.Fatalf("merge with invalid settings returned error: %v", err)
	}
	if result.Items != 1 || result.SettingsError == "" {
		t.Fatalf("invalid settings merge result = %+v", result)
	}
	if runtimeCalls.Load() != 0 || syncCalls.Load() != 0 || shortcutCalls.Load() != 0 {
		t.Fatal("invalid settings still applied runtime callbacks")
	}
	if dst.store.Snapshot().Appearance.Theme != settings.ThemeAuto {
		t.Fatal("invalid settings patch changed the store")
	}
	requireRuntimeSignal(t, dst.runtime.changed)

	srcAutostart := newWindowsBackupTestEnv(t)
	seedBackupText(t, srcAutostart, "autostart-item")
	if _, err := srcAutostart.store.Update(map[string]any{"appearance": map[string]any{"theme": "light"}}); err != nil {
		t.Fatal(err)
	}
	autostartPath := filepath.Join(t.TempDir(), "autostart.ecopastebak")
	exportBackupFixture(t, srcAutostart, autostartPath, backup.ModePlain, "")
	dst.backup.syncAutostart = func(context.Context) error {
		syncCalls.Add(1)
		return errors.New("autostart denied")
	}
	dst.backup.applyShortcuts = func() error {
		shortcutCalls.Add(1)
		return errors.New("shortcut unavailable")
	}
	drainRuntimeSignal(dst.runtime.changed)
	result, err = dst.backup.Import(ctx, autostartPath, "", presentation.BackupImportMerge)
	if err != nil {
		t.Fatalf("merge with autostart failure returned error: %v", err)
	}
	if result.Items != 1 || result.SettingsError != "" || result.AutostartError != "autostart denied" || result.ShortcutError != "shortcut unavailable" {
		t.Fatalf("autostart failure merge result = %+v", result)
	}
	if dst.store.Snapshot().Appearance.Theme != settings.ThemeLight || runtimeCalls.Load() != 1 || syncCalls.Load() != 1 || shortcutCalls.Load() != 1 {
		t.Fatalf("runtime callbacks = %d / %d / %d, want 1 / 1 / 1", runtimeCalls.Load(), syncCalls.Load(), shortcutCalls.Load())
	}
	requireRuntimeSignal(t, dst.runtime.changed)
}

func TestWindowsBackupOverwriteRestoresEverything(t *testing.T) {
	ctx := t.Context()
	src := newWindowsBackupTestEnv(t)
	dst := newWindowsBackupTestEnv(t)
	seedBackupText(t, src, "from-backup")
	seedBackupText(t, dst, "local-only")
	if err := src.db.SaveSourceAppPermission(ctx, "notepad.exe", sourceapp.ModeBlockCapture, sourceapp.OriginUser); err != nil {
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
	exportBackupFixture(t, src, backupPath, backup.ModeEncrypted, "s3cret")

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
	var shortcutCalls atomic.Int32
	dst.backup.applyShortcuts = func() error {
		shortcutCalls.Add(1)
		return nil
	}
	drainRuntimeSignal(dst.runtime.changed)

	result, err := dst.backup.Import(ctx, backupPath, "s3cret", presentation.BackupImportOverwrite)
	if err != nil {
		t.Fatal(err)
	}
	if result.Action != presentation.BackupImportOverwrite || result.Items != 1 || result.SettingsError != "" || result.AutostartError != "" || result.ShortcutError != "" {
		t.Fatalf("overwrite result = %+v", result)
	}
	if got := backupTexts(t, dst.db); !slices.Equal(got, []string{"from-backup"}) {
		t.Fatalf("history after overwrite = %q", got)
	}
	if dst.store.Snapshot().Appearance.Theme != settings.ThemeLight {
		t.Fatalf("theme after overwrite = %q", dst.store.Snapshot().Appearance.Theme)
	}
	if !dst.policy.BlocksCapture("notepad.exe") {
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
	if syncCalls.Load() != 1 || shortcutCalls.Load() != 1 {
		t.Fatalf("autostart/apply shortcut calls = %d / %d, want 1 each", syncCalls.Load(), shortcutCalls.Load())
	}
	appliedMu.Lock()
	if len(applied) != 1 || applied[0].Appearance.Theme != settings.ThemeLight {
		t.Fatalf("applied settings = %+v", applied)
	}
	appliedMu.Unlock()
	if dst.runtime.watcher.Paused() {
		t.Fatal("watcher stayed paused after overwrite")
	}
	requireRuntimeSignal(t, dst.runtime.changed)

	// A wrong password or an unrelated file fails before the live database is
	// replaced, leaving all current data and settings intact.
	drainRuntimeSignal(dst.runtime.changed)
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
	if got := backupTexts(t, dst.db); !slices.Equal(got, []string{"from-backup"}) {
		t.Fatalf("history after rejected overwrite = %q", got)
	}
	if dst.store.Snapshot().Appearance.Theme != settings.ThemeLight || syncCalls.Load() != 1 || shortcutCalls.Load() != 1 {
		t.Fatal("rejected overwrite changed settings")
	}
	if _, err := os.Stat(filepath.Join(dst.paths.Resources, storage.SoundDirectory, "restored-marker.txt")); err != nil {
		t.Fatalf("rejected overwrite damaged resources: %v", err)
	}
	if dst.runtime.watcher.Paused() {
		t.Fatal("rejected overwrite left watcher paused")
	}
	seedBackupText(t, dst, "after-rejected-overwrite")
	if got := backupTexts(t, dst.db); !slices.Equal(got, []string{"after-rejected-overwrite", "from-backup"}) {
		t.Fatalf("database unusable after rejected overwrite: %q", got)
	}
}
