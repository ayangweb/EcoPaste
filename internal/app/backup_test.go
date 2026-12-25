package app

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/backup"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/native/macos"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
)

func TestFirstBackupPath(t *testing.T) {
	path, ok := firstBackupPath([]string{"/tmp/notes.txt", "/tmp/history.ECOPASTEBAK"})
	if !ok || path != "/tmp/history.ECOPASTEBAK" {
		t.Errorf("firstBackupPath = %q, %t", path, ok)
	}
	if _, ok := firstBackupPath([]string{"/tmp/notes.txt"}); ok {
		t.Error("accepted a file that is not a backup")
	}
}

func TestBackupOverwriteAppliesInProcess(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	source, err := database.Open(filepath.Join(root, "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	if _, _, err := source.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "from backup"}); err != nil {
		t.Fatal(err)
	}
	sourceStore, err := settings.Open(filepath.Join(root, "source", settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sourceStore.Update(map[string]any{
		"appearance": map[string]any{"theme": "dark"},
	}); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "source.ecopastebak")
	if _, err := backup.Export(ctx, backup.Source{
		Database: source, Settings: sourceStore.Path(), AppVersion: "2.0.0",
	}, archive, backup.ExportOptions{Mode: backup.ModePlain}); err != nil {
		t.Fatal(err)
	}

	paths, err := storage.Resolve(t.TempDir(), storage.Dev)
	if err != nil {
		t.Fatal(err)
	}
	target, err := database.Open(filepath.Join(paths.DB, "clipboard.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := target.Upsert(ctx, &database.Item{Kind: database.KindText, Content: "local"}); err != nil {
		t.Fatal(err)
	}
	store, err := settings.Open(filepath.Join(paths.Config, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	originalShowNotice := showNotice
	notices := []macos.Notice{}
	showNotice = func(notice macos.Notice) *macos.NoticeHandle {
		notices = append(notices, notice)
		return nil
	}
	t.Cleanup(func() { showNotice = originalShowNotice })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app, posts := postedScope(t)
	runtime := &clipboardRuntime{ctx: ctx, db: target, paths: paths, store: store}
	runBackupOverwrite(app, runtime, archive, "")
	runBackupOverwrite(app, runtime, archive, "")
	if len(notices) != 1 || notices[0].Kind != macos.NoticeLoading || notices[0].ID != backupOverwriteNoticeID {
		t.Fatalf("backup import feedback = %+v, want one loading notice", notices)
	}
	select {
	case complete := <-posts:
		complete()
	case <-time.After(5 * time.Second):
		t.Fatal("backup worker did not post completion")
	}
	if runtime.backupOverwritePending.Load() {
		t.Error("completion retained the backup staging guard")
	}
	counts, err := target.Counts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if counts.Items != 1 {
		t.Fatalf("counts after overwrite = %+v", counts)
	}
	items, err := target.Page(context.Background(), database.Query{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(items.Items) != 1 {
		t.Fatalf("history after overwrite = %+v", items)
	}
	full, err := target.FindByID(context.Background(), items.Items[0].ID)
	if err != nil || full == nil || full.Content != "from backup" {
		t.Fatalf("history item after overwrite = %+v, %v", full, err)
	}
	if got := store.Snapshot().Appearance.Theme; got != "dark" {
		t.Errorf("theme after overwrite = %q, want dark", got)
	}
}

func TestBackupMergeReloadsShortcutsBeforePostingFinish(t *testing.T) {
	root := t.TempDir()
	source, err := database.Open(filepath.Join(root, "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	store, err := settings.Open(filepath.Join(root, "source", settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{"shortcuts": map[string]any{
		"openClipboard": "Command+Shift+K",
	}}); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "source.ecopastebak")
	if _, err := backup.Export(context.Background(), backup.Source{
		Database: source, Settings: store.Path(), AppVersion: "2.0.0",
	}, archive, backup.ExportOptions{Mode: backup.ModePlain}); err != nil {
		t.Fatal(err)
	}
	target, err := database.Open(filepath.Join(root, "target.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	targetStore, err := settings.Open(filepath.Join(root, "target", settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	app, posts := postedScope(t)
	notices := recordProgressNotices(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runtime := &clipboardRuntime{ctx: ctx, db: target, paths: &storage.Paths{
		Resources: filepath.Join(root, "resources"),
	}}
	started := make(chan struct{})
	reloaded := make(chan string, 1)
	runBackupMerge(app, runtime, archive, "", targetStore, func() error {
		close(started)
		acknowledged := make(chan struct{})
		app.Post(func() { close(acknowledged) })
		select {
		case <-acknowledged:
			reloaded <- targetStore.Snapshot().Shortcuts.OpenClipboard.Keys
			// The round trip is complete. Cancel before Finish to keep this
			// regression independent of native login items and notice views.
			cancel()
			return nil
		case <-time.After(time.Second):
			return context.DeadlineExceeded
		}
	}, nil)
	select {
	case <-started:
	case <-posts:
		t.Fatal("merge posted Finish before its worker reloaded shortcuts")
	case <-time.After(5 * time.Second):
		t.Fatal("merge did not reload shortcuts")
	}
	select {
	case post := <-posts:
		post()
	case <-time.After(time.Second):
		t.Fatal("shortcut reload did not post to the graph")
	}
	select {
	case shortcut := <-reloaded:
		if shortcut != "Command+Shift+K" {
			t.Fatalf("reload ran before imported settings were stored: %q", shortcut)
		}
	case <-time.After(time.Second):
		t.Fatal("worker could not finish its graph round trip")
	}
	deadline := time.Now().Add(time.Second)
	for {
		_, _, dismissed := (*notices)[0].state()
		if dismissed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("canceled merge did not finish")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestBackupMergeSyncsLatestAutostartFromWorker(t *testing.T) {
	root := t.TempDir()
	source, err := database.Open(filepath.Join(root, "source.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer source.Close()
	sourceStore, err := settings.Open(filepath.Join(root, "source", settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sourceStore.Update(map[string]any{"general": map[string]any{"autoStart": true}}); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "source.ecopastebak")
	if _, err := backup.Export(context.Background(), backup.Source{
		Database: source, Settings: sourceStore.Path(), AppVersion: "2.0.0",
	}, archive, backup.ExportOptions{Mode: backup.ModePlain}); err != nil {
		t.Fatal(err)
	}
	target, err := database.Open(filepath.Join(root, "target.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	store, err := settings.Open(filepath.Join(root, "target", settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	f := newAutostartFixture(t)
	recordProgressNotices(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runtime := &clipboardRuntime{ctx: ctx, db: target, paths: &storage.Paths{
		Resources: filepath.Join(root, "resources"),
	}}
	f.service.Gate <- struct{}{}
	changes, unsubscribe := store.Changes()
	defer unsubscribe()
	reloaded := make(chan error, 1)
	runBackupMerge(f.app, runtime, archive, "", store, func() error {
		cancel()
		reloaded <- nil
		return nil
	}, f.service)
	select {
	case <-changes:
	case <-time.After(time.Second):
		t.Fatal("backup settings were not persisted before synchronization")
	}
	if !store.Snapshot().General.AutoStart {
		t.Fatal("backup did not persist the imported autoStart setting")
	}
	// A user edit that owns the service gate has replaced the imported value
	// while its synchronization was queued.
	if _, err := store.Update(map[string]any{"general": map[string]any{"autoStart": false}}); err != nil {
		t.Fatal(err)
	}
	<-f.service.Gate
	if err := f.wait(t, reloaded); err != nil {
		t.Fatal(err)
	}
	if f.enabled || !slices.Equal(f.calls, []string{"disable", "query"}) {
		t.Fatalf("backup replayed a stale setting: enabled = %t, calls = %v", f.enabled, f.calls)
	}
}

func TestBackupMergeRefreshesSourceAppRulesInOpenSettings(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	const id = "com.example.editor"
	combined := sourceapp.ModeCopyPlain | sourceapp.ModePastePlain | sourceapp.ModeSkipSensitive
	_, source, _ := testAppRegistry(t)
	if err := source.SaveSourceAppPermission(ctx, id, combined, sourceapp.OriginUser); err != nil {
		t.Fatal(err)
	}
	store, err := settings.Open(filepath.Join(root, settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(root, "rules.ecopastebak")
	if _, err := backup.Export(ctx, backup.Source{
		Database: source, Settings: store.Path(), AppVersion: "2.0.0",
	}, archive, backup.ExportOptions{Mode: backup.ModePlain}); err != nil {
		t.Fatal(err)
	}

	registry, target, icons := testAppRegistry(t)
	if err := registry.SetPermission(ctx, id, "Editor", sourceapp.ModeBlockWake); err != nil {
		t.Fatal(err)
	}
	runtime := &clipboardRuntime{
		ctx: ctx, db: target, apps: registry, appIcons: icons,
		paths: &storage.Paths{Resources: filepath.Join(root, "resources")},
	}
	wiring := settingsWiring{runtime: func() *clipboardRuntime { return runtime }, sourceAppsChanged: registry.changed}
	model := wiring.newModel()
	if apps := model.loadSourceApps(); len(apps) != 1 || apps[0].Mode != sourceapp.ModeBlockWake {
		t.Fatalf("initial source rules = %+v", apps)
	}
	app, posts := postedScope(t)
	recordProgressNotices(t)
	runBackupMerge(app, runtime, archive, "", nil, nil, nil)
	select {
	case finish := <-posts:
		finish()
	case <-time.After(5 * time.Second):
		t.Fatal("backup merge did not finish")
	}
	select {
	case <-model.SourceAppsChanges():
		if apps := model.loadSourceApps(); len(apps) != 1 || apps[0].ID != id || apps[0].Mode != combined {
			t.Fatalf("merged source rules = %+v", apps)
		}
	default:
		t.Fatal("backup merge did not notify open settings")
	}
}
