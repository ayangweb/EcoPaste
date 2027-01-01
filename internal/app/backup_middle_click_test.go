package app

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/backup"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestBackupOverwriteRefreshesIndependentMiddleClickSettings(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("uses the headless platform's global pointer hook")
	}
	for _, initialWake := range []bool{false, true} {
		name := "enable-wake"
		if initialWake {
			name = "disable-wake"
		}
		t.Run(name, func(t *testing.T) {
			initialAction, restoreAction := settings.MiddleClickPastePlain, settings.MiddleClickDisabled
			if initialWake {
				initialAction, restoreAction = restoreAction, initialAction
			}
			ctx := t.Context()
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
			for path, value := range map[string]any{
				"window.middleClick": !initialWake, "content.middleClickAction": string(restoreAction),
			} {
				if err := newSettingsModel(sourceStore).Apply(path, value); err != nil {
					t.Fatal(err)
				}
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
			defer target.Close()
			store, err := settings.Open(filepath.Join(paths.Config, settings.FileName))
			if err != nil {
				t.Fatal(err)
			}
			for path, value := range map[string]any{
				"window.middleClick": initialWake, "content.middleClickAction": string(initialAction),
			} {
				if err := newSettingsModel(store).Apply(path, value); err != nil {
					t.Fatal(err)
				}
			}
			var host *panelHost
			runtime := &clipboardRuntime{ctx: ctx, db: target, paths: paths, store: store}
			app := nsgotest.StartApp(t, func(cx *core.Scope) {
				host = newPanelHost(cx, store, nil, nil, nil)
				runtime.syncMiddleClick = host.SyncMiddleClick
			}, nsgotest.Environment(core.Environment{
				OS: core.OSMacOS, Idiom: core.IdiomDesktop, CanWatchPointer: true,
			}))
			if app.WatchingPointer() != initialWake {
				t.Fatal("initial global hook did not match the wake setting")
			}
			if _, err := backup.StageImport(ctx, archive, "", paths.State); err != nil {
				t.Fatal(err)
			}
			if err := runSettingsWorker(t, app, func() error {
				runtime.dataMu.Lock()
				defer runtime.dataMu.Unlock()
				_, err := applyBackupOverwriteLocked(ctx, runtime)
				return err
			}); err != nil {
				t.Fatal(err)
			}
			app.Settle()
			if app.WatchingPointer() != !initialWake || host.middleClick.Enabled() != !initialWake {
				t.Fatal("restored wake setting did not refresh the global pointer hook")
			}
			cfg := store.Snapshot().Clipboard
			if cfg.Window.MiddleClick != !initialWake || cfg.Content.MiddleClickAction != restoreAction {
				t.Fatalf("restored middle-click settings: wake=%v action=%v", cfg.Window.MiddleClick, cfg.Content.MiddleClickAction)
			}
			if got := newHistoryModel(runtime, store).PanelOptions().Behavior.MiddleClickAction; got != restoreAction {
				t.Fatalf("local middle-click action = %v, want %v", got, restoreAction)
			}
		})
	}
}
