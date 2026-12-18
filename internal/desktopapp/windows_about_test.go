//go:build windows

package desktopapp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/clipboard"
	"github.com/ayangweb/EcoPaste/internal/database"
	"github.com/ayangweb/EcoPaste/internal/desktopui"
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/sourceapp"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type aboutTestEnv struct {
	paths   *storage.Paths
	store   *settings.Store
	db      *database.DB
	images  *storage.ImageStore
	runtime *windowsClipboardRuntime
	source  *fakeClipboardSource
	writer  *fakeClipboardWriter
}

func newAboutTestEnv(t *testing.T) *aboutTestEnv {
	t.Helper()
	dir := t.TempDir()
	logs := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logs, 0o755); err != nil {
		t.Fatal(err)
	}
	paths := &storage.Paths{
		Base:      dir,
		Bootstrap: dir,
		Root:      dir,
		DB:        filepath.Join(dir, "clipboard.db"),
		Resources: filepath.Join(dir, "resources"),
		Config:    filepath.Join(dir, "settings.json"),
		State:     filepath.Join(dir, "state"),
		Logs:      logs,
	}
	store, err := settings.Open(paths.Config)
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(paths.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	images := storage.NewImageStore(paths.Resources)
	source := &fakeClipboardSource{}
	source.count.Store(1)
	writer := &fakeClipboardWriter{source: source}
	runtime := newWindowsClipboardRuntime(
		db, images, store, sourceapp.NewPolicy(), source, writer, time.Hour, time.Hour, nil, nil, nil,
	)
	t.Cleanup(runtime.stop)
	return &aboutTestEnv{
		paths: paths, store: store, db: db, images: images,
		runtime: runtime, source: source, writer: writer,
	}
}

func TestWindowsAboutPageRunsRealActions(t *testing.T) {
	env := newAboutTestEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	env.source.set(clipboard.Payload{Text: "secret-clipboard-marker"}, clipboard.SourceApp{})
	if captured, err := env.runtime.watcher.Poll(ctx); err != nil || !captured {
		t.Fatalf("seed clipboard capture = %v, %v", captured, err)
	}
	history := &windowsHistory{
		db: env.db, store: env.store, images: env.images,
		runtime: env.runtime, changed: env.runtime.changed,
	}
	now := time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)

	config := &desktopSettings{}
	app := nsgotest.StartApp(t, func(scope *core.Scope) {
		i18n.Bind(scope)
		config.checkUpdates = func() (desktopui.UpdateCheck, error) { return checkWindowsUpdates(scope) }
		config.copyDiagnostics = func() error {
			report := windowsDiagnostics(env.paths, env.store, env.db, now)
			if report == "" {
				return i18n.Error(i18n.SettingsCopyFailed)
			}
			return history.copyText(report)
		}
		config.openLogs = func() error {
			return openFolderWithFailure(scope, env.paths.Logs, i18n.OpenLogsFailed)
		}
		config.openLink = func(target string) error { return openExternalURL(scope, target) }
		nsgo.SetMainView(scope, desktopui.SettingsWindow(desktopui.Model{
			Settings: config,
			Version:  "2.0.0",
		}))
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}),
		nsgotest.Size(480, 900), nsgotest.PendingAlerts(),
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, NativePreferences: true}))
	app.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{Shown: true} }

	app.WaitFor("id:settings-tab-about", 2*time.Second)
	app.Press("id:settings-tab-about")
	app.WaitFor("id:settings-about-card", 2*time.Second)

	app.Press("id:settings-about-source")
	app.WaitUntil(2*time.Second, func() bool {
		return len(app.OpenedURLs) == 1 && app.OpenedURLs[0] == sourceURL
	})
	app.Press("id:settings-about-feedback")
	app.WaitUntil(2*time.Second, func() bool {
		return len(app.OpenedURLs) == 2 && app.OpenedURLs[1] == issuesURL
	})
	app.Press("id:settings-about-logs")
	app.WaitUntil(2*time.Second, func() bool {
		return len(app.OpenedFiles) == 1 && app.OpenedFiles[0].Path == env.paths.Logs
	})

	app.Press("id:settings-about-diagnostics")
	app.WaitUntil(2*time.Second, func() bool {
		env.writer.mu.Lock()
		defer env.writer.mu.Unlock()
		return len(env.writer.writes) == 1
	})
	env.writer.mu.Lock()
	written := env.writer.writes[0].Text
	env.writer.mu.Unlock()
	if len(written) == 0 || written == "secret-clipboard-marker" {
		t.Fatalf("diagnostics clipboard payload = %q", written)
	}
	var report windowsDiagnosticReport
	if err := json.Unmarshal([]byte(written), &report); err != nil {
		t.Fatalf("diagnostics payload is not JSON: %v", err)
	}
	if report.GeneratedAt != now.Format(time.RFC3339) || report.Storage.Location != "default" {
		t.Fatalf("diagnostics header = %+v", report)
	}
	if !report.Settings.Available || !report.History.Available || report.History.Total != 1 || report.History.Text != 1 {
		t.Fatalf("diagnostics settings/history = %+v / %+v", report.Settings, report.History)
	}

	app.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{Shown: true} }
	app.Press("id:settings-about-update")
	app.WaitUntil(2*time.Second, func() bool { return len(app.UpdateChecks) == 1 })
	if len(app.Alerts()) != 0 {
		t.Fatalf("production update check opened alerts instead of WinSparkle's own window: %+v", app.Alerts())
	}
	if app.Exists("id:settings-update-dialog") || app.Exists("id:settings-notice-update") {
		t.Fatal("production update check showed custom in-window update UI")
	}
}

func TestWindowsAboutDevelopmentUpdateNotice(t *testing.T) {
	config := &desktopSettings{}
	app := nsgotest.StartApp(t, func(scope *core.Scope) {
		i18n.Bind(scope)
		config.checkUpdates = func() (desktopui.UpdateCheck, error) { return checkWindowsUpdates(scope) }
		nsgo.SetMainView(scope, desktopui.SettingsWindow(desktopui.Model{Settings: config}))
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}),
		nsgotest.Size(480, 900), nsgotest.PendingAlerts(),
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterDevelopment}))

	app.WaitFor("id:settings-tab-about", 2*time.Second)
	app.Press("id:settings-tab-about")
	app.WaitFor("id:settings-about-update", 2*time.Second)
	app.Press("id:settings-about-update")
	app.WaitFor("text:"+i18n.T(i18n.UpdateDevelopmentTitle), 2*time.Second)
	app.WaitFor("text:"+i18n.T(i18n.UpdateDevelopmentBody), 2*time.Second)
	if len(app.Alerts()) != 0 {
		t.Fatalf("development notice opened native alerts: %+v", app.Alerts())
	}
	if len(app.UpdateChecks) != 0 {
		t.Fatalf("development build requested an update check: %v", app.UpdateChecks)
	}
}

func TestWindowsAboutUpdateFallsBackToNSGoUpdaterAlert(t *testing.T) {
	config := &desktopSettings{}
	app := nsgotest.StartApp(t, func(scope *core.Scope) {
		i18n.Bind(scope)
		config.checkUpdates = func() (desktopui.UpdateCheck, error) { return checkWindowsUpdates(scope) }
		nsgo.SetMainView(scope, desktopui.SettingsWindow(desktopui.Model{Settings: config}))
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}),
		nsgotest.Size(480, 900), nsgotest.PendingAlerts(),
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, NativePreferences: true}))
	app.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{} }

	app.WaitFor("id:settings-tab-about", 2*time.Second)
	app.Press("id:settings-tab-about")
	app.WaitFor("id:settings-about-update", 2*time.Second)
	app.Press("id:settings-about-update")
	app.WaitUntil(2*time.Second, func() bool { return len(app.Alerts()) == 1 })
	alert := app.Alerts()[0]
	if alert.Title == "" || alert.Message == "" {
		t.Fatalf("NSGo updater alert = %+v", alert)
	}
	app.Answer(0)
	app.WaitUntil(2*time.Second, func() bool { return len(app.Alerts()) == 0 })
	if len(app.UpdateChecks) != 1 {
		t.Fatalf("update checks = %d, want 1", len(app.UpdateChecks))
	}
}

func TestWindowsShellUpdateCheckUsesNSGoUpdaterOrOpensAbout(t *testing.T) {
	var scope *core.Scope
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		scope = cx
		i18n.Bind(cx)
		nsgo.SetMainView(cx, desktopui.SettingsWindow(desktopui.Model{Settings: &desktopSettings{}}))
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}),
		nsgotest.Size(480, 900), nsgotest.PendingAlerts(),
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterSelf, NativePreferences: true}))
	app.Update = func(bool) core.UpdateCheck { return core.UpdateCheck{Shown: true} }
	developmentShown := false
	app.Post(func() { checkWindowsUpdatesFromShell(scope, func() { developmentShown = true }) })
	app.WaitUntil(2*time.Second, func() bool { return len(app.UpdateChecks) == 1 })
	if developmentShown {
		t.Fatal("production shell check opened the development About page")
	}
	if len(app.Alerts()) != 0 {
		t.Fatalf("production shell check opened alerts instead of WinSparkle's own window: %+v", app.Alerts())
	}

	var devScope *core.Scope
	developmentApp := nsgotest.StartApp(t, func(cx *core.Scope) {
		devScope = cx
		i18n.Bind(cx)
		nsgo.SetMainView(cx, desktopui.SettingsWindow(desktopui.Model{Settings: &desktopSettings{}}))
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}),
		nsgotest.Size(480, 900), nsgotest.PendingAlerts(),
		nsgotest.UpdaterState(core.UpdaterState{Managed: core.UpdaterDevelopment}))
	opened := false
	developmentApp.Post(func() { checkWindowsUpdatesFromShell(devScope, func() { opened = true }) })
	developmentApp.WaitUntil(2*time.Second, func() bool { return opened })
	if len(developmentApp.UpdateChecks) != 0 {
		t.Fatalf("development shell check requested an updater check: %v", developmentApp.UpdateChecks)
	}
}

func TestWindowsDiagnosticsHandlesMissingDependenciesAndCustomRoot(t *testing.T) {
	dir := t.TempDir()
	custom := &storage.Paths{Base: dir, Bootstrap: dir, Root: filepath.Join(dir, "custom-root")}
	report := windowsDiagnostics(custom, nil, nil, time.Unix(0, 0).UTC())
	var parsed windowsDiagnosticReport
	if err := json.Unmarshal([]byte(report), &parsed); err != nil {
		t.Fatalf("empty diagnostics is invalid JSON: %v", err)
	}
	if parsed.Storage.Location != "custom" || parsed.Settings.Available || parsed.History.Available {
		t.Fatalf("empty diagnostics = %+v", parsed)
	}
	if parsed.System.OS != "Windows" || parsed.System.Arch == "" || parsed.App.Version == "" {
		t.Fatalf("diagnostics system/app = %+v / %+v", parsed.System, parsed.App)
	}
	if parsed, _ := json.Marshal(windowsDiagnostics(nil, nil, nil, time.Now())); string(parsed) == "" {
		t.Fatal("nil paths produced an empty report")
	}
}
