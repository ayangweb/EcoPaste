package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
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

func defaultShortcutValues() map[string]shortcut.Value {
	values := shortcut.AppValues(nil, false)
	for _, action := range shortcut.GlobalActions() {
		def := shortcut.DefaultBinding(action, false)
		values[action.ID] = shortcut.Value{Binding: def, Default: def, Enabled: true}
	}
	return values
}

func newShortcutTestSettings() *shortcutTestSettings {
	return &shortcutTestSettings{
		values: presentation.SettingsValues{
			Theme:     "auto",
			Language:  "en-US",
			Sort:      "updatedAtDesc",
			Shortcuts: defaultShortcutValues(),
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

func TestSettingsShortcutRecorderAppliesAndResets(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	openShortcutSettings(app)
	app.WaitFor("text:Alt+C >> nth=0", 2*time.Second)
	app.WaitFor("text:Alt+X", 2*time.Second)
	if app.Exists("id:settings-shortcut-clear-clipboard") {
		t.Fatal("clear button should be replaced by the enable switch")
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

	app.Press("id:settings-shortcut-reset-clipboard")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.openClipboard.reset" || call.value != true {
		t.Fatalf("reset applied %+v, want reset for open clipboard", call)
	}
	app.WaitFor("text:Alt+C >> nth=0", 2*time.Second)
}

func TestSettingsShortcutRecorderMapsArrowAndIgnoresPlainDelete(t *testing.T) {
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
	select {
	case call := <-settingsModel.applied:
		t.Fatalf("plain delete applied %+v, want ignored", call)
	case <-time.After(100 * time.Millisecond):
	}
	app.Key("escape")
	waitSuspend(t, settingsModel, false)
	app.WaitFor("text:Ctrl+↑", 2*time.Second)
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

	// Fixed actions expose a read-only field with no recording state, but keep
	// an independent switch and reset button.
	app.WaitFor("id:settings-shortcut-app-activate", 2*time.Second)
	app.Press("id:settings-shortcut-app-activate")
	select {
	case change := <-settingsModel.suspend:
		t.Fatalf("fixed shortcut started recording: %v", change)
	case <-time.After(100 * time.Millisecond):
	}
	app.Press("id:settings-shortcut-toggle-app-activate")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.app.activate.enabled" || call.value != false {
		t.Fatalf("applied %+v, want activate disabled", call)
	}
	app.WaitFor("id:settings-shortcut-reset-app-activate", 2*time.Second)
	app.Press("id:settings-shortcut-reset-app-activate")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.app.activate.reset" || call.value != true {
		t.Fatalf("applied %+v, want activate reset", call)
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

	app.Press("id:settings-shortcut-toggle-app-copy")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.app.copy.enabled" || call.value != false {
		t.Fatalf("applied %+v, want copy disabled", call)
	}
	app.WaitFor("text:Ctrl+Shift+Y", 2*time.Second)

	app.Press("id:settings-shortcut-reset-app-copy")
	if call := waitShortcutApply(t, settingsModel); call.path != "shortcuts.app.copy.reset" || call.value != true {
		t.Fatalf("applied %+v, want copy reset", call)
	}
	app.WaitFor("text:Ctrl+C", 2*time.Second)
}

func TestApplyShortcutValueTracksOptimisticState(t *testing.T) {
	values := presentation.SettingsValues{Shortcuts: defaultShortcutValues()}
	custom := applySettingValue(values, "shortcuts.app.copy", "Control+Shift+C")
	if got := custom.Shortcuts["copy"]; got.Binding != "Control+Shift+C" || !got.Enabled || !got.Custom {
		t.Fatalf("custom copy = %+v", got)
	}
	if got := values.Shortcuts["copy"]; got.Custom {
		t.Fatalf("optimistic update mutated the previous values map: %+v", got)
	}
	disabled := applySettingValue(custom, "shortcuts.app.copy.enabled", false)
	if got := disabled.Shortcuts["copy"]; got.Binding != "Control+Shift+C" || got.Enabled || !got.Custom {
		t.Fatalf("disabled copy = %+v", got)
	}
	disabledEdit := applySettingValue(disabled, "shortcuts.app.copy", "Control+Shift+X")
	if got := disabledEdit.Shortcuts["copy"]; got.Binding != "Control+Shift+X" || got.Enabled || !got.Custom {
		t.Fatalf("disabled binding edit = %+v", got)
	}
	reset := applySettingValue(disabled, "shortcuts.app.copy.reset", true)
	if got := reset.Shortcuts["copy"]; got.Binding != "Control+C" || !got.Enabled || got.Custom {
		t.Fatalf("reset copy = %+v", got)
	}
	backToDefault := applySettingValue(custom, "shortcuts.app.copy", "Control+C")
	if got := backToDefault.Shortcuts["copy"]; got.Binding != "Control+C" || !got.Enabled || got.Custom {
		t.Fatalf("default binding copy = %+v", got)
	}
	fixedBinding := applySettingValue(values, "shortcuts.app.activate", "Control+E")
	if got := fixedBinding.Shortcuts["activate"]; got.Binding != "Enter" || got.Custom {
		t.Fatalf("fixed action accepted binding: %+v", got)
	}
	fixedDisabled := applySettingValue(values, "shortcuts.app.activate.enabled", false)
	if got := fixedDisabled.Shortcuts["activate"]; got.Binding != "Enter" || got.Enabled || got.Custom {
		t.Fatalf("disabled activate = %+v", got)
	}
	fixedReset := applySettingValue(fixedDisabled, "shortcuts.app.activate.reset", true)
	if got := fixedReset.Shortcuts["activate"]; got.Binding != "Enter" || !got.Enabled || got.Custom {
		t.Fatalf("reset activate = %+v", got)
	}
	legacy := presentation.SettingsValues{Shortcuts: defaultShortcutValues()}
	off := applySettingValue(legacy, "shortcuts.openClipboard.enabled", false)
	offEdit := applySettingValue(off, "shortcuts.openClipboard", "Alt+J")
	if got := offEdit.Shortcuts["openClipboard"]; got.Binding != "Alt+J" || got.Enabled || !got.Custom {
		t.Fatalf("disabled global edit = %+v", got)
	}
	globalReset := applySettingValue(offEdit, "shortcuts.openClipboard.reset", true)
	if got := globalReset.Shortcuts["openClipboard"]; got.Binding != "Alt+C" || !got.Enabled || got.Custom {
		t.Fatalf("reset openClipboard = %+v", got)
	}
}
