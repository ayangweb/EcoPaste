package desktopui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func pluginSettingsValues() presentation.SettingsValues {
	return presentation.SettingsValues{
		Theme:    "auto",
		Language: "en-US",
		Plugins: []presentation.SettingsPlugin{{
			ID:          "ocr",
			Name:        "OCR",
			Author:      "EcoPaste",
			Version:     "1.0.0",
			Description: "Recognize text in images",
			State:       "running",
			Enabled:     true,
			Permissions: []string{"clipboard.read", "network"},
			Config: []presentation.SettingsPluginField{
				{Key: "enabled", Type: "boolean", Title: "Enable OCR", Description: "Toggle recognition", Value: true},
				{Key: "provider", Type: "select", Title: "Provider", Value: "auto", Options: []presentation.SettingsPluginOption{
					{Value: "auto", Label: "Auto"},
					{Value: "local", Label: "Local"},
				}},
				{Key: "endpoint", Type: "string", Title: "Endpoint", Placeholder: "https://example", Value: "https://example"},
				{Key: "apiKey", Type: "password", Title: "API key", Value: "secret"},
			},
			Commands: []presentation.SettingsPluginCommand{
				{ID: "ping", Title: "Ping", Description: "Check the plugin"},
				{ID: "test", Title: "Test", Description: "Run a test", Inputs: []presentation.SettingsPluginField{
					{Key: "text", Type: "string", Title: "Text", Placeholder: "hello"},
					{Key: "token", Type: "password", Title: "Token"},
				}},
			},
		}},
		PluginCatalog: []presentation.SettingsPluginCatalogItem{
			{ID: "ocr", Name: "OCR", Description: "Recognize text in images", Installed: true, InstalledVersion: "1.0.0", AvailableVersion: "1.1.0", UpdateAvailable: true},
			{ID: "notes", Name: "Notes", Description: "Sync notes to the clipboard", AvailableVersion: "1.2.0"},
		},
	}
}

func startPluginSettings(t *testing.T, settingsModel *fakeSettings) *nsgotest.App {
	t.Helper()
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(480, 900), nsgotest.PendingAlerts())
	app.WaitFor("id:settings-tab-plugins", 2*time.Second)
	app.Press("id:settings-tab-plugins")
	app.WaitFor("id:settings-plugins-page", 2*time.Second)
	return app
}

func appliedValues(settingsModel *fakeSettings, path string) []any {
	var values []any
	for _, entry := range settingsModel.applied {
		if entry == path {
			values = append(values, entry)
		}
	}
	return values
}

func waitApplied(t *testing.T, app *nsgotest.App, settingsModel *fakeSettings, path string) {
	t.Helper()
	app.WaitUntil(2*time.Second, func() bool {
		for _, entry := range settingsModel.applied {
			if entry == path {
				return true
			}
		}
		return false
	})
}

func TestSettingsPluginsTabListFilterAndSearch(t *testing.T) {
	settingsModel := &fakeSettings{values: pluginSettingsValues()}
	app := startPluginSettings(t, settingsModel)

	app.WaitFor("id:settings-plugins-search", 2*time.Second)
	app.WaitFor("id:settings-plugins-filter-all", 2*time.Second)
	app.WaitFor("id:settings-plugins-filter-installed", 2*time.Second)
	app.WaitFor("id:settings-plugins-filter-available", 2*time.Second)
	app.WaitFor("id:settings-plugin-row-ocr", 2*time.Second)
	app.WaitFor("id:settings-plugin-catalog-notes", 2*time.Second)
	waitText(t, app, "Notes  v1.2.0")
	if app.Exists("id:settings-plugin-catalog-ocr") {
		t.Fatal("installed plugin also shows in the available catalog")
	}
	waitText(t, app, i18n.Tf(i18n.SettingsPluginsUpdateAvailable, "1.1.0"))

	app.Press("id:settings-plugins-filter-installed")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:settings-plugin-catalog-notes") })
	app.WaitFor("id:settings-plugin-row-ocr", 2*time.Second)

	app.Press("id:settings-plugins-filter-available")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:settings-plugin-row-ocr") })
	app.WaitFor("id:settings-plugin-catalog-notes", 2*time.Second)

	app.Press("id:settings-plugins-filter-all")
	app.WaitFor("id:settings-plugin-row-ocr", 2*time.Second)
	app.WaitFor("id:settings-plugin-catalog-notes", 2*time.Second)

	app.Type("id:settings-plugins-search", "notes")
	app.WaitUntil(2*time.Second, func() bool { return !app.Exists("id:settings-plugin-row-ocr") })
	app.WaitFor("id:settings-plugin-catalog-notes", 2*time.Second)
}

func TestSettingsPluginsSearchEmptyAndEmptyCatalog(t *testing.T) {
	settingsModel := &fakeSettings{values: pluginSettingsValues()}
	app := startPluginSettings(t, settingsModel)
	app.Type("id:settings-plugins-search", "missing")
	app.WaitFor("id:settings-plugins-search-empty", 2*time.Second)
	waitText(t, app, i18n.T(i18n.SettingsPluginsNoResults))
	waitText(t, app, i18n.T(i18n.SettingsPluginsNoResultsHint))
	if app.Exists("id:settings-plugin-row-ocr") || app.Exists("id:settings-plugin-catalog-notes") {
		t.Fatal("no-results search still shows plugin rows")
	}

	empty := &fakeSettings{values: presentation.SettingsValues{Theme: "auto", Language: "en-US"}}
	app = startPluginSettings(t, empty)
	app.WaitFor("id:settings-plugins-empty", 2*time.Second)
	waitText(t, app, i18n.T(i18n.SettingsPluginsEmpty))
	waitText(t, app, i18n.T(i18n.SettingsPluginsCatalogEmptyLocal))
}

func TestSettingsPluginDetailConfigCommandsAndManage(t *testing.T) {
	values := pluginSettingsValues()
	settingsModel := &fakeSettings{values: values}
	settingsModel.pluginResults = map[string]string{
		presentation.PluginCommandPath("ocr", "ping"): "pong",
	}
	settingsModel.applyFn = func(path string, value any) {
		if _, command, ok := presentation.ParsePluginCommandPath(path); ok && command == "ping" {
			settingsModel.pluginResults[path] = "pong"
		}
	}
	app := startPluginSettings(t, settingsModel)

	app.Press("id:settings-plugin-detail-ocr")
	app.WaitFor("id:settings-plugin-detail", 2*time.Second)
	if app.Exists("id:settings-plugin-row-ocr") {
		t.Fatal("detail and list are rendered together")
	}
	waitText(t, app, i18n.T(i18n.SettingsPluginsStateRunning))
	waitText(t, app, pluginPermissionName("clipboard.read"))
	waitText(t, app, pluginPermissionName("network"))
	for _, id := range []string{
		"settings-plugin-switch-ocr",
		"settings-plugin-config-ocr-enabled",
		"settings-plugin-config-ocr-provider",
		"settings-plugin-config-ocr-endpoint",
		"settings-plugin-config-ocr-apiKey",
		"settings-plugin-command-ocr-ping",
		"settings-plugin-command-ocr-test",
		"settings-plugin-command-ocr-test-text",
		"settings-plugin-command-ocr-test-token",
		"settings-plugin-run-ocr-ping",
		"settings-plugin-run-ocr-test",
		"settings-plugin-action-ocr-install",
		"settings-plugin-action-ocr-uninstall",
	} {
		app.WaitFor("id:"+id, 2*time.Second)
	}
	waitText(t, app, i18n.Tf(i18n.SettingsPluginsUpdateRowTitle, "1.1.0"))
	waitText(t, app, i18n.Tf(i18n.SettingsPluginsLocalPackageDetail, "1.0.0", "1.1.0"))

	app.Type("id:settings-plugin-config-ocr-endpoint", "https://new")
	waitApplied(t, app, settingsModel, presentation.PluginConfigPath("ocr", "endpoint"))

	app.Press("id:settings-plugin-config-ocr-enabled")
	waitApplied(t, app, settingsModel, presentation.PluginConfigPath("ocr", "enabled"))

	app.Type("id:settings-plugin-command-ocr-test-text", "hello world")
	app.Press("id:settings-plugin-run-ocr-test")
	waitApplied(t, app, settingsModel, presentation.PluginCommandPath("ocr", "test"))
	if len(settingsModel.applied) == 0 {
		t.Fatal("command input was not applied")
	}

	app.Press("id:settings-plugin-run-ocr-ping")
	waitApplied(t, app, settingsModel, presentation.PluginCommandPath("ocr", "ping"))
	app.WaitFor("text:"+i18n.T(i18n.NoticePluginCommandDone), 2*time.Second)
	waitText(t, app, "pong")

	app.Press("id:settings-plugin-switch-ocr")
	app.WaitUntil(2*time.Second, func() bool {
		for _, call := range settingsModel.applied {
			if call == presentation.PluginEnabledPath("ocr") {
				return true
			}
		}
		return false
	})

	app.Press("id:settings-plugin-action-ocr-uninstall")
	requireAlert(t, app, i18n.T(i18n.SettingsPluginsUninstallConfirmTitle), "OCR",
		i18n.T(i18n.SettingsPluginsUninstallConfirmAction), i18n.T(i18n.CommonCancel))
	app.Answer(1)
	app.Settle()
	if len(appliedValues(settingsModel, presentation.PluginActionPath("ocr", "uninstall"))) != 0 {
		t.Fatal("cancelled uninstall was applied")
	}
	app.Press("id:settings-plugin-action-ocr-uninstall")
	requireAlert(t, app, i18n.T(i18n.SettingsPluginsUninstallConfirmTitle), "OCR",
		i18n.T(i18n.SettingsPluginsUninstallConfirmAction), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	waitApplied(t, app, settingsModel, presentation.PluginActionPath("ocr", "uninstall"))

	app.Press("id:settings-plugin-back")
	app.WaitFor("id:settings-plugins-list", 2*time.Second)
	if app.Exists("id:settings-plugin-detail") {
		t.Fatal("back did not close the plugin detail")
	}
}

func TestSettingsPluginEnableConfirmation(t *testing.T) {
	values := pluginSettingsValues()
	values.Plugins[0].Enabled = false
	values.Plugins[0].State = "disabled"
	settingsModel := &fakeSettings{values: values}
	settingsModel.applyFn = func(path string, value any) {
		if path == presentation.PluginEnabledPath("ocr") {
			values.Plugins[0].Enabled = value == true
			if values.Plugins[0].Enabled {
				values.Plugins[0].State = "running"
			} else {
				values.Plugins[0].State = "disabled"
			}
			settingsModel.values = values
		}
	}
	app := startPluginSettings(t, settingsModel)

	app.Press("id:settings-plugin-switch-ocr")
	requireAlert(t, app, i18n.T(i18n.SettingsPluginsConfirmTitle),
		"OCR\n\n"+pluginPermissionsText(values.Plugins[0]),
		i18n.T(i18n.SettingsPluginsConfirmAction), i18n.T(i18n.CommonCancel))
	app.Answer(1)
	app.Settle()
	if len(appliedValues(settingsModel, presentation.PluginEnabledPath("ocr"))) != 0 {
		t.Fatal("cancelled enable was applied")
	}

	app.Press("id:settings-plugin-switch-ocr")
	requireAlert(t, app, i18n.T(i18n.SettingsPluginsConfirmTitle),
		"OCR\n\n"+pluginPermissionsText(values.Plugins[0]),
		i18n.T(i18n.SettingsPluginsConfirmAction), i18n.T(i18n.CommonCancel))
	app.Answer(0)
	waitApplied(t, app, settingsModel, presentation.PluginEnabledPath("ocr"))
}

func TestSettingsPluginDisabledRunAndFailureToasts(t *testing.T) {
	settingsModel := &fakeSettings{values: pluginSettingsValues(), applyErr: errors.New("plugin command exploded")}
	app := startPluginSettings(t, settingsModel)
	app.Press("id:settings-plugin-detail-ocr")
	app.WaitFor("id:settings-plugin-run-ocr-ping", 2*time.Second)
	if run := app.Find("id:settings-plugin-run-ocr-ping"); run == nil || run.Props.Disabled || run.Events == 0 {
		t.Fatal("command run button is not enabled before disabling the plugin")
	}
	app.Press("id:settings-plugin-run-ocr-ping")
	app.WaitFor("text:"+i18n.T(i18n.NoticePluginCommandFailed), 2*time.Second)
	waitText(t, app, "plugin command exploded")

	app.Press("id:settings-plugin-action-ocr-install")
	app.WaitFor("text:"+i18n.T(i18n.NoticePluginActionFailed), 2*time.Second)

	disabled := pluginSettingsValues()
	disabled.Plugins[0].Enabled = false
	disabled.Plugins[0].State = "disabled"
	settingsModel = &fakeSettings{values: disabled}
	app = startPluginSettings(t, settingsModel)
	app.Press("id:settings-plugin-detail-ocr")
	app.WaitFor("id:settings-plugin-run-ocr-ping", 2*time.Second)
	if run := app.Find("id:settings-plugin-run-ocr-ping"); run == nil || !run.Props.Disabled {
		t.Fatal("command run button is not disabled while the plugin is disabled")
	}
	app.Hover("id:settings-plugin-run-ocr-ping")
	app.WaitFor("text:"+i18n.T(i18n.SettingsPluginsRunDisabledHint), 2*time.Second)
	if len(appliedValues(settingsModel, presentation.PluginCommandPath("ocr", "ping"))) != 0 {
		t.Fatal("command ran while the plugin was disabled")
	}
}

func TestSettingsPluginChangesRefreshOpenDetailAndCloseWhenRemoved(t *testing.T) {
	values := pluginSettingsValues()
	changes := make(chan struct{}, 1)
	settingsModel := &fakeSettings{values: values, pluginChanges: changes}
	app := startPluginSettings(t, settingsModel)
	app.Press("id:settings-plugin-detail-ocr")
	app.WaitFor("id:settings-plugin-detail", 2*time.Second)

	updated := pluginSettingsValues()
	updated.Plugins[0].State = "failed"
	updated.Plugins[0].Error = "worker crashed"
	settingsModel.values = updated
	changes <- struct{}{}
	waitText(t, app, "worker crashed")
	app.WaitFor("id:settings-plugin-detail", 2*time.Second)

	removed := presentation.SettingsValues{Theme: "auto", Language: "en-US", PluginCatalog: updated.PluginCatalog[1:]}
	settingsModel.values = removed
	changes <- struct{}{}
	app.WaitFor("id:settings-plugins-page", 2*time.Second)
	app.WaitFor("id:settings-plugins-installed-empty", 2*time.Second)
	if app.Exists("id:settings-plugin-detail") {
		t.Fatal("detail stayed open after its plugin was removed")
	}
}

func TestSettingsPluginReinstallRowWhenNoUpdateAvailable(t *testing.T) {
	values := pluginSettingsValues()
	values.PluginCatalog[0].AvailableVersion = "1.0.0"
	values.PluginCatalog[0].UpdateAvailable = false
	settingsModel := &fakeSettings{values: values}
	app := startPluginSettings(t, settingsModel)
	app.Press("id:settings-plugin-detail-ocr")
	app.WaitFor("id:settings-plugin-action-ocr-install", 2*time.Second)
	waitText(t, app, i18n.T(i18n.SettingsPluginsReinstallRowTitle))
	waitText(t, app, i18n.Tf(i18n.SettingsPluginsLocalPackageDetail, "1.0.0", "1.0.0"))
	if strings.Contains(strings.Join(app.Texts(), "\n"), i18n.T(i18n.SettingsPluginsUpdate)) {
		t.Fatal("reinstall row shows an update label")
	}
}
