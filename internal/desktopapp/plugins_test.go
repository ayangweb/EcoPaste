package desktopapp

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/pluginservice"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/ayangweb/EcoPaste/pkg/pluginapi"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDesktopPluginNotifierQueuesUntilScopeAndDelivers(t *testing.T) {
	var scope *core.Scope
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		scope = cx
	},
		nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, Lifecycle: core.LifecycleActive}),
		nsgotest.Size(480, 620),
	)
	app.NotificationPermission = core.NotificationsGranted

	notifier := &desktopPluginNotifier{}
	for index := 0; index < maxPendingPluginNotices+4; index++ {
		notifier.notify("ocr", pluginapi.NotifyParams{
			Title:   fmt.Sprintf("notice-%d", index),
			Message: fmt.Sprintf("body-%d", index),
		})
	}
	if len(notifier.pending) != maxPendingPluginNotices {
		t.Fatalf("pending notices = %d, want %d", len(notifier.pending), maxPendingPluginNotices)
	}
	notifier.deliver("ocr", pluginapi.NotifyParams{Title: "before scope"})

	notifier.setScope(scope)
	app.Settle()
	if len(app.Notifications) != maxPendingPluginNotices {
		t.Fatalf("delivered notices = %d, want %d", len(app.Notifications), maxPendingPluginNotices)
	}
	first := app.Notifications[0]
	if first.Title != "notice-0" || first.Body != "body-0" || !strings.HasPrefix(first.ID, "plugin:ocr:") {
		t.Fatalf("first delivered notice = %+v", first)
	}
	last := app.Notifications[len(app.Notifications)-1]
	if last.Title != "notice-15" || last.Body != "body-15" {
		t.Fatalf("last delivered notice = %+v", last)
	}

	notifier.notify("wechat-ime", pluginapi.NotifyParams{Title: "  ", Message: "fallback title"})
	notifier.notify("wechat-ime", pluginapi.NotifyParams{Title: "  trimmed  ", Message: "live body"})
	app.Settle()
	if len(app.Notifications) != maxPendingPluginNotices+2 {
		t.Fatalf("notifications after scope = %d, want %d", len(app.Notifications), maxPendingPluginNotices+2)
	}
	fallback := app.Notifications[len(app.Notifications)-2]
	if fallback.Title != "EcoPaste" || fallback.Body != "fallback title" || !strings.HasPrefix(fallback.ID, "plugin:wechat-ime:") {
		t.Fatalf("fallback notice = %+v", fallback)
	}
	live := app.Notifications[len(app.Notifications)-1]
	if live.Title != "trimmed" || live.Body != "live body" || live.ID == fallback.ID {
		t.Fatalf("live notice = %+v", live)
	}
}

func TestDesktopSettingsPluginPathsWithoutService(t *testing.T) {
	config := &desktopSettings{}
	cases := []struct {
		path  string
		value any
	}{
		{path: presentation.PluginCommandPath("ocr", "status"), value: map[string]any{}},
		{path: presentation.PluginActionPath("ocr", "install"), value: nil},
		{path: presentation.PluginConfigPath("ocr", "provider"), value: "auto"},
		{path: presentation.PluginEnabledPath("ocr"), value: true},
	}
	wantError := i18n.Error(i18n.ClipboardServiceDown).Error()
	for _, tc := range cases {
		err := config.Apply(tc.path, tc.value)
		if err == nil || err.Error() != wantError {
			t.Fatalf("Apply(%q) error = %v, want %q", tc.path, err, wantError)
		}
	}
	if config.PluginChanges() != nil {
		t.Fatal("PluginChanges without a service should be nil")
	}
	values := config.Load()
	if len(values.Plugins) != 0 || len(values.PluginCatalog) != 0 {
		t.Fatalf("Load without a service returned plugins: %+v, catalog: %+v", values.Plugins, values.PluginCatalog)
	}
	if got := config.PluginCommandResult(presentation.PluginCommandPath("ocr", "status")); got != "" {
		t.Fatalf("plugin command result without service = %q", got)
	}
}

func TestDesktopSettingsPluginServiceIntegration(t *testing.T) {
	root := t.TempDir()
	paths := &storage.Paths{
		Root:   root,
		Config: filepath.Join(root, "config"),
		State:  filepath.Join(root, "state"),
		Logs:   filepath.Join(root, "logs"),
	}
	for _, dir := range []string{paths.Config, paths.State, paths.Logs} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	service := pluginservice.New(pluginservice.Options{
		Paths:  paths,
		Mode:   func() string { return storage.Prod },
		Locale: func() string { return "en-US" },
		OS:     runtime.GOOS,
		Arch:   runtime.GOARCH,
	})
	if err := service.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = service.Close() })

	config := &desktopSettings{plugins: service}
	values := config.Load()
	if len(values.Plugins) != 0 {
		t.Fatalf("plugins with fresh service = %+v", values.Plugins)
	}
	if len(values.PluginCatalog) != 1 || values.PluginCatalog[0].ID != "ocr" || values.PluginCatalog[0].Installed {
		t.Fatalf("catalog with fresh service = %+v", values.PluginCatalog)
	}
	if config.PluginChanges() == nil {
		t.Fatal("PluginChanges did not expose the service changes")
	}

	commandPath := presentation.PluginCommandPath("missing", "status")
	config.storePluginResult(commandPath, "stale result")
	if err := config.Apply(commandPath, map[string]any{}); err == nil {
		t.Fatal("command for missing plugin succeeded")
	}
	if got := config.PluginCommandResult(commandPath); got != "" {
		t.Fatalf("command result after failure = %q, want cleared", got)
	}

	actionPath := presentation.PluginActionPath("ocr", "install")
	config.storePluginResult(actionPath, "stale action")
	err := config.Apply(actionPath, nil)
	if err == nil || err.Error() != i18n.Error(i18n.PluginOnlineUnavailable).Error() {
		t.Fatalf("production install error = %v", err)
	}
	if got := config.PluginCommandResult(actionPath); got != "" {
		t.Fatalf("action result after failure = %q, want cleared", got)
	}

	unknownAction := presentation.PluginActionPath("ocr", "bogus")
	if err := config.Apply(unknownAction, nil); err == nil || !strings.Contains(err.Error(), `unknown plugin action "bogus"`) {
		t.Fatalf("unknown action error = %v", err)
	}
	if err := config.Apply(presentation.PluginConfigPath("missing", "provider"), "auto"); err == nil {
		t.Fatal("config update for missing plugin succeeded")
	}
	if err := config.Apply(presentation.PluginEnabledPath("missing"), true); err == nil {
		t.Fatal("enable for missing plugin succeeded")
	}

	config.storePluginResult(actionPath, "installed 0.1.0")
	if got := config.PluginCommandResult(actionPath); got != "installed 0.1.0" {
		t.Fatalf("stored plugin result = %q", got)
	}
	config.clearPluginResult(actionPath)
	if got := config.PluginCommandResult(actionPath); got != "" {
		t.Fatalf("cleared plugin result = %q", got)
	}
}

func TestDesktopPluginServiceWaitsForExplicitStart(t *testing.T) {
	root := t.TempDir()
	paths := &storage.Paths{
		Root:   root,
		Config: filepath.Join(root, "config"),
		State:  filepath.Join(root, "state"),
		Logs:   filepath.Join(root, "logs"),
	}
	for _, dir := range []string{paths.Config, paths.State, paths.Logs} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	notifier := &desktopPluginNotifier{}
	service := newDesktopPluginService(paths, nil, nil, nil, nil, notifier)
	if service == nil {
		t.Fatal("plugin service was not created")
	}
	if service.Manager() != nil || service.PluginChanges() != nil {
		t.Fatal("plugin service started before the host called Start")
	}
	startDesktopPluginService(service)
	t.Cleanup(func() { _ = service.Close() })
	if service.Manager() == nil || service.PluginChanges() == nil {
		t.Fatal("plugin service did not start on request")
	}
	startDesktopPluginService(service)
	startDesktopPluginService(nil)
}
