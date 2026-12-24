package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type shortcutApplyCall struct {
	path  string
	value any
}

type shortcutTestSettings struct {
	values   presentation.SettingsValues
	applied  chan shortcutApplyCall
	suspend  chan bool
	applyErr error
}

func newShortcutTestSettings() *shortcutTestSettings {
	return &shortcutTestSettings{
		values: presentation.SettingsValues{
			Theme:                  "auto",
			Language:               "en-US",
			Sort:                   "updatedAtDesc",
			OpenClipboardShortcut:  "Alt+C",
			OpenPreferenceShortcut: "Alt+X",
			AppShortcuts:           presentation.AppShortcutValues(nil, false),
		},
		applied: make(chan shortcutApplyCall, 8),
		suspend: make(chan bool, 8),
	}
}

func (f *shortcutTestSettings) Load() presentation.SettingsValues { return f.values }

func (f *shortcutTestSettings) Apply(path string, value any) error {
	f.applied <- shortcutApplyCall{path: path, value: value}
	return f.applyErr
}

func (f *shortcutTestSettings) OpenDataDir() error { return nil }

func (f *shortcutTestSettings) ChangeDataDir(string) error { return nil }

func (f *shortcutTestSettings) RestoreDefaultDataDir() error { return nil }

func (f *shortcutTestSettings) CheckForUpdates() error { return nil }

func (f *shortcutTestSettings) CopyDiagnostics() error { return nil }

func (f *shortcutTestSettings) OpenLogs() error { return nil }

func (f *shortcutTestSettings) OpenSource() error { return nil }

func (f *shortcutTestSettings) OpenIssues() error { return nil }

func (f *shortcutTestSettings) ResizeSettings(float64) {}

func (f *shortcutTestSettings) InspectBackup(string) (string, error) {
	return presentation.BackupModePlain, nil
}

func (f *shortcutTestSettings) ExportBackup(string, string) (presentation.BackupExportResult, error) {
	return presentation.BackupExportResult{}, nil
}

func (f *shortcutTestSettings) ImportBackup(string, string, string) (presentation.BackupImportResult, error) {
	return presentation.BackupImportResult{}, nil
}

func (f *shortcutTestSettings) SetShortcutsSuspended(suspended bool) {
	f.suspend <- suspended
}

func startShortcutSettings(t *testing.T, settingsModel *shortcutTestSettings) *nsgotest.App {
	t.Helper()
	var app *nsgotest.App
	model := Model{Settings: settingsModel, Version: "2.0.0"}
	model.Post = func(fn func()) { app.Post(fn) }
	app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return SettingsWindow(model)(cx)
	}, nsgotest.Environment(panelTestEnv(core.LifecycleActive)), nsgotest.Size(480, 900))
	return app
}

func openShortcutSettings(app *nsgotest.App) {
	app.Press("id:settings-tab-shortcuts")
	app.WaitFor("id:settings-shortcut-clipboard", 2*time.Second)
}

func waitShortcutApply(t *testing.T, settingsModel *shortcutTestSettings) shortcutApplyCall {
	t.Helper()
	select {
	case call := <-settingsModel.applied:
		return call
	case <-time.After(2 * time.Second):
		t.Fatal("shortcut setting was not applied")
		return shortcutApplyCall{}
	}
}

func waitSuspend(t *testing.T, settingsModel *shortcutTestSettings, want bool) {
	t.Helper()
	select {
	case got := <-settingsModel.suspend:
		if got != want {
			t.Fatalf("shortcut suspension = %v, want %v", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("shortcut suspension did not change to %v", want)
	}
}

func TestSettingsShortcutRecorderCancelsWhenWindowInactive(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	openShortcutSettings(app)
	app.WaitFor("text:Alt+C >> nth=0", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, settingsModel, true)
	app.SetEnvironment(panelTestEnv(core.LifecycleInactive))
	waitSuspend(t, settingsModel, false)
}

func TestSettingsShortcutRecorderCancelsWhenTabChanges(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	openShortcutSettings(app)
	app.WaitFor("text:Alt+C >> nth=0", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, settingsModel, true)
	app.Press("id:settings-tab-general")
	waitSuspend(t, settingsModel, false)
}

func TestSettingsShortcutRecorderAppliesAndClears(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	openShortcutSettings(app)
	app.WaitFor("text:Alt+C >> nth=0", 2*time.Second)
	app.WaitFor("text:Alt+X", 2*time.Second)
	if !app.Exists("id:settings-shortcut-clear-clipboard") {
		t.Fatal("clear button is missing for a recorded shortcut")
	}

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, settingsModel, true)
	app.WaitFor("text:"+i18n.T(i18n.SettingsRecording), 2*time.Second)

	app.KeyDown("ctrl")
	app.KeyDown("shift")
	app.KeyDown("k")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "Control+Shift+K" {
		t.Fatalf("applied %+v, want Control+Shift+K for open clipboard", call)
	}
	waitSuspend(t, settingsModel, false)
	app.WaitFor("text:Ctrl+Shift+K", 2*time.Second)

	app.Press("id:settings-shortcut-clear-clipboard")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "" {
		t.Fatalf("clear applied %+v, want empty open clipboard shortcut", call)
	}
	app.WaitFor("text:"+i18n.T(i18n.SettingsShortcutIdle)+" >> nth=0", 2*time.Second)
}

func TestSettingsShortcutRecorderMapsArrowAndClearsWithDelete(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	openShortcutSettings(app)
	app.WaitFor("text:Alt+C >> nth=0", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, settingsModel, true)
	app.KeyDown("ctrl")
	app.KeyDown("up")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "Control+ArrowUp" {
		t.Fatalf("applied %+v, want Control+ArrowUp", call)
	}
	waitSuspend(t, settingsModel, false)
	app.KeyUp("up")
	app.KeyUp("ctrl")
	app.WaitFor("text:Ctrl+↑", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, settingsModel, true)
	app.KeyDown("backspace")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "" {
		t.Fatalf("delete applied %+v, want empty open clipboard shortcut", call)
	}
	waitSuspend(t, settingsModel, false)
}

func TestSettingsShortcutRecorderRejectsDuplicateAndCancels(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	openShortcutSettings(app)
	app.WaitFor("text:Alt+X", 2*time.Second)

	app.Press("id:settings-shortcut-preference")
	waitSuspend(t, settingsModel, true)
	app.KeyDown("alt")
	app.KeyDown("c")
	app.WaitFor("text:"+i18n.T(i18n.ShortcutInUse)+" >> nth=0", 2*time.Second)
	select {
	case call := <-settingsModel.applied:
		t.Fatalf("duplicate shortcut was applied: %+v", call)
	case <-time.After(100 * time.Millisecond):
	}
	app.Key("escape")
	waitSuspend(t, settingsModel, false)
	app.WaitFor("text:Alt+X", 2*time.Second)
}

func TestSettingsShortcutApplyFailureShowsReason(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	reason := "The shortcut Control+Alt+K is already used by another app"
	settingsModel.applyErr = errors.New(reason)
	app := startShortcutSettings(t, settingsModel)
	openShortcutSettings(app)
	app.WaitFor("text:Alt+C >> nth=0", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, settingsModel, true)
	app.KeyDown("ctrl")
	app.KeyDown("alt")
	app.KeyDown("k")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "Control+Alt+K" {
		t.Fatalf("applied %+v, want Control+Alt+K for open clipboard", call)
	}
	waitSuspend(t, settingsModel, false)
	app.WaitFor("text:"+reason, 2*time.Second)
	app.WaitFor("text:Alt+C >> nth=0", 2*time.Second)
}

func TestSettingsAppShortcutControlsApplyAndUpdate(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	openShortcutSettings(app)

	app.WaitFor("id:settings-app-shortcut-activate", 2*time.Second)
	app.Press("id:settings-app-shortcut-activate")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.app.activate" || call.value != false {
		t.Fatalf("applied %+v, want activate disabled", call)
	}

	app.Press("id:settings-shortcut-app-copy")
	app.WaitFor("text:"+i18n.T(i18n.SettingsRecording)+" >> nth=0", 2*time.Second)
	app.KeyDown("ctrl")
	app.KeyDown("shift")
	app.KeyDown("y")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.app.copy" || call.value != "Control+Shift+Y" {
		t.Fatalf("applied %+v, want Control+Shift+Y for copy", call)
	}
	app.KeyUp("y")
	app.KeyUp("shift")
	app.KeyUp("ctrl")
	app.WaitFor("text:Ctrl+Shift+Y", 2*time.Second)

	app.Press("id:settings-shortcut-clear-app-copy")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.app.copy" || call.value != "" {
		t.Fatalf("clear applied %+v, want empty copy shortcut", call)
	}
	app.WaitFor("text:"+i18n.T(i18n.SettingsShortcutsDisabled)+" >> nth=0", 2*time.Second)
}

func TestApplyAppShortcutValueTracksOptimisticState(t *testing.T) {
	values := presentation.SettingsValues{AppShortcuts: presentation.AppShortcutValues(nil, false)}
	custom := applySettingValue(values, "shortcuts.app.copy", "Control+Shift+C")
	if got := custom.AppShortcuts["copy"]; got.Binding != "Control+Shift+C" || !got.Enabled || !got.Custom {
		t.Fatalf("custom copy = %+v", got)
	}
	if got := values.AppShortcuts["copy"]; got.Custom {
		t.Fatalf("optimistic update mutated the previous values map: %+v", got)
	}
	reset := applySettingValue(custom, "shortcuts.app.copy", "Control+C")
	if got := reset.AppShortcuts["copy"]; got.Binding != "Control+C" || !got.Enabled || got.Custom {
		t.Fatalf("reset copy = %+v", got)
	}
	cleared := applySettingValue(reset, "shortcuts.app.copy", "")
	if got := cleared.AppShortcuts["copy"]; got.Binding != "" || got.Enabled || got.Custom {
		t.Fatalf("cleared copy = %+v", got)
	}
	disabled := applySettingValue(values, "shortcuts.app.activate", false)
	if got := disabled.AppShortcuts["activate"]; got.Enabled || got.Binding != "" {
		t.Fatalf("disabled activate = %+v", got)
	}
	enabled := applySettingValue(disabled, "shortcuts.app.activate", true)
	if got := enabled.AppShortcuts["activate"]; !got.Enabled || got.Binding != "Enter" {
		t.Fatalf("enabled activate = %+v", got)
	}
}
