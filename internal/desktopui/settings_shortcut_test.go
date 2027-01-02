package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type shortcutApplyCall struct {
	path  string
	value any
}

type shortcutTestSettings struct {
	values    presentation.SettingsValues
	applied   chan shortcutApplyCall
	suspend   chan bool
	applyErr  error
	applyGate chan struct{}
}

func newShortcutTestSettings() *shortcutTestSettings {
	return &shortcutTestSettings{
		values: presentation.SettingsValues{
			Theme:     "auto",
			Language:  "en-US",
			Sort:      "updatedAtDesc",
			Shortcuts: presentation.BuildSettingsShortcuts(settings.Default().Shortcuts),
		},
		applied: make(chan shortcutApplyCall, 8),
		suspend: make(chan bool, 8),
	}
}

func (f *shortcutTestSettings) Load() presentation.SettingsValues { return f.values }

func (f *shortcutTestSettings) Apply(path string, value any) error {
	f.applied <- shortcutApplyCall{path: path, value: value}
	if f.applyGate != nil {
		<-f.applyGate
	}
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
	app.Press("id:settings-tab-shortcuts")
	return app
}

func waitShortcutApply(t *testing.T, app *nsgotest.App, settingsModel *shortcutTestSettings) shortcutApplyCall {
	t.Helper()
	return waitEvent(t, app, settingsModel.applied)
}

func waitWinVChecked(t *testing.T, app *nsgotest.App, want bool) {
	t.Helper()
	waitFor(t, app, func() bool {
		view := app.Find("id:settings-shortcut-win-v")
		return view != nil && view.Props.Checked == want
	})
}

func TestSettingsWinVHiddenWhenUnavailable(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-clipboard", 2*time.Second)
	if app.Exists("id:settings-shortcut-win-v") || app.Exists("id:settings-info-shortcut-win-v") {
		t.Fatal("Win+V row shown on a platform without hook support")
	}
}

func TestSettingsWinVTogglesAndExplains(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	settingsModel.values.WinVAvailable = true
	settingsModel.values.WinV = true
	app := startShortcutSettings(t, settingsModel)
	waitWinVChecked(t, app, true)
	waitText(t, app, i18n.T(i18n.SettingsWinV))
	revealSettingsInfo(t, app, "settings-info-shortcut-win-v", i18n.T(i18n.SettingsWinVHelp))

	app.Press("id:settings-shortcut-win-v")
	if call := waitShortcutApply(t, app, settingsModel); call.path != presentation.WinVPath || call.value != false {
		t.Fatalf("Win+V switch applied %+v, want disabled", call)
	}
	waitWinVChecked(t, app, false)

	app.Press("id:settings-shortcut-win-v")
	if call := waitShortcutApply(t, app, settingsModel); call.path != presentation.WinVPath || call.value != true {
		t.Fatalf("Win+V switch applied %+v, want enabled", call)
	}
	waitWinVChecked(t, app, true)
}

func TestSettingsWinVFailureRollsBackAndWarns(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	settingsModel.values.WinVAvailable = true
	settingsModel.values.WinV = true
	settingsModel.applyErr = errors.New("hook unavailable")
	app := startShortcutSettings(t, settingsModel)
	waitWinVChecked(t, app, true)

	app.Press("id:settings-shortcut-win-v")
	if call := waitShortcutApply(t, app, settingsModel); call.path != presentation.WinVPath || call.value != false {
		t.Fatalf("Win+V switch applied %+v, want disabled", call)
	}
	waitWinVChecked(t, app, true)
	waitText(t, app, i18n.T(i18n.NoticeSettingsFailed))
	waitText(t, app, "hook unavailable")
	if toast := app.Find("id:" + settingsApplyNoticeID); toast.Props.Role != core.RoleAlert {
		t.Fatalf("Win+V failure toast role = %v, want alert", toast.Props.Role)
	}
}

func TestSettingsWinVRapidTogglesApplyInOrder(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	settingsModel.values.WinVAvailable = true
	settingsModel.values.WinV = true
	settingsModel.applyGate = make(chan struct{}, 3)
	app := startShortcutSettings(t, settingsModel)
	waitWinVChecked(t, app, true)

	app.Press("id:settings-shortcut-win-v")
	waitWinVChecked(t, app, false)
	if call := waitShortcutApply(t, app, settingsModel); call.path != presentation.WinVPath || call.value != false {
		t.Fatalf("first Win+V apply = %+v, want false", call)
	}
	// The first write is still pending. Two more toggles must queue behind it
	// and finish with the switch and the store agreeing on the final value.
	app.Press("id:settings-shortcut-win-v")
	waitWinVChecked(t, app, true)
	app.Press("id:settings-shortcut-win-v")
	waitWinVChecked(t, app, false)
	for range 3 {
		settingsModel.applyGate <- struct{}{}
	}
	// Later writes start from the UI completion post, so pump the app loop
	// while waiting for their backend calls.
	for _, want := range []bool{true, false} {
		call := waitEvent(t, app, settingsModel.applied)
		if call.path != presentation.WinVPath || call.value != want {
			t.Fatalf("queued Win+V apply = %+v, want %v", call, want)
		}
	}
	waitWinVChecked(t, app, false)
	if app.Exists("id:" + settingsApplyNoticeID) {
		t.Fatal("successful Win+V toggles showed a failure notice")
	}
}

func waitSuspend(t *testing.T, app *nsgotest.App, settingsModel *shortcutTestSettings, want bool) {
	t.Helper()
	if got := waitEvent(t, app, settingsModel.suspend); got != want {
		t.Fatalf("shortcut suspension = %v, want %v", got, want)
	}
}

func TestSettingsShortcutRecorderCancelsWhenWindowInactive(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	app.SetEnvironment(panelTestEnv(core.LifecycleInactive))
	waitSuspend(t, app, settingsModel, false)
}

func TestSettingsShortcutRecorderCancelsWhenTabChanges(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	app.Press("id:settings-tab-general")
	waitSuspend(t, app, settingsModel, false)
}

func TestSettingsShortcutRecorderBlursWhenClickingOutside(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	if !app.Find("id:settings-shortcut-clipboard").Focused {
		t.Fatal("recorder was not focused while recording")
	}
	app.WaitFor("text:"+i18n.T(i18n.SettingsRecording), 2*time.Second)

	app.MouseDown("id:settings-shortcut-enabled-preference", core.MouseButtonLeft)
	app.MouseUp("id:settings-shortcut-enabled-preference", core.MouseButtonLeft)
	waitSuspend(t, app, settingsModel, false)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)
	if app.Find("id:settings-shortcut-clipboard").Focused {
		t.Fatal("recorder kept focus after clicking outside")
	}
}

func TestSettingsShortcutRecorderStaysActiveWhenClickingInside(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)

	app.MouseDown("id:settings-shortcut-clipboard", core.MouseButtonLeft)
	app.MouseUp("id:settings-shortcut-clipboard", core.MouseButtonLeft)
	requireNoEvent(t, app, settingsModel.suspend, "clicking inside the recorder changed suspension")
	if !app.Find("id:settings-shortcut-clipboard").Focused {
		t.Fatal("recorder lost focus after clicking inside")
	}
	app.WaitFor("text:"+i18n.T(i18n.SettingsRecording), 2*time.Second)
}

func TestSettingsShortcutRecorderApplies(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)
	app.WaitFor("id:settings-shortcut-preference >> text:Alt+X", 2*time.Second)
	if app.Exists("id:settings-shortcut-clear-clipboard") {
		t.Fatal("customizable shortcut exposes a clear button")
	}

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	app.WaitFor("text:"+i18n.T(i18n.SettingsRecording), 2*time.Second)

	app.KeyDown("ctrl")
	app.KeyDown("shift")
	app.KeyDown("k")
	if call := waitShortcutApply(t, app, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "Control+Shift+K" {
		t.Fatalf("applied %+v, want Control+Shift+K for open clipboard", call)
	}
	waitSuspend(t, app, settingsModel, false)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Ctrl+Shift+K", 2*time.Second)
}

func TestSettingsShortcutRecorderMapsArrowAndClearsWithDelete(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("ctrl")
	app.KeyDown("up")
	if call := waitShortcutApply(t, app, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "Control+ArrowUp" {
		t.Fatalf("applied %+v, want Control+ArrowUp", call)
	}
	waitSuspend(t, app, settingsModel, false)
	app.KeyUp("up")
	app.KeyUp("ctrl")
	app.WaitFor("text:Ctrl+↑", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("backspace")
	if call := waitShortcutApply(t, app, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "" {
		t.Fatalf("delete applied %+v, want empty open clipboard shortcut", call)
	}
	waitSuspend(t, app, settingsModel, false)
}

func TestSettingsShortcutRecorderRejectsDuplicateAndCancels(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-preference >> text:Alt+X", 2*time.Second)

	app.Press("id:settings-shortcut-preference")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("alt")
	app.KeyDown("c")
	app.WaitFor("text:"+i18n.T(i18n.ShortcutInUse)+" >> nth=0", 2*time.Second)
	requireNoEvent(t, app, settingsModel.applied, "duplicate shortcut was applied")
	app.KeyUp("c")
	app.KeyUp("alt")
	app.Key("escape")
	waitSuspend(t, app, settingsModel, false)
	app.WaitFor("id:settings-shortcut-preference >> text:Alt+X", 2*time.Second)
}

func TestSettingsShortcutApplyFailureShowsReason(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	reason := "The shortcut Control+Alt+K is already used by another app"
	settingsModel.applyErr = errors.New(reason)
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("ctrl")
	app.KeyDown("alt")
	app.KeyDown("k")
	if call := waitShortcutApply(t, app, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "Control+Alt+K" {
		t.Fatalf("applied %+v, want Control+Alt+K for open clipboard", call)
	}
	waitSuspend(t, app, settingsModel, false)
	app.WaitFor("text:"+reason, 2*time.Second)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)
}

func TestSettingsShortcutTogglesAndFixedRecorderAreIndependent(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-window-preview", 2*time.Second)

	if app.Exists("id:settings-shortcut-clear-window-preview") || app.Exists("id:settings-shortcut-clear-clipboard") {
		t.Fatal("shortcut rows expose a clear button")
	}
	if view := app.Find("id:settings-shortcut-window-preview"); view == nil || view.Events != 0 || !view.Props.Disabled {
		t.Fatal("fixed preview shortcut does not expose a disabled recorder")
	}
	requireNoEvent(t, app, settingsModel.suspend, "pressing fixed preview shortcut started recording")

	app.Press("id:settings-shortcut-enabled-window-preview")
	call := waitShortcutApply(t, app, settingsModel)
	if call.path != "shortcuts.window.preview.enabled" || call.value != false {
		t.Fatalf("preview switch applied %+v, want disabled preview", call)
	}

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("backspace")
	call = waitShortcutApply(t, app, settingsModel)
	if call.path != "shortcuts.openClipboard" || call.value != "" {
		t.Fatalf("global delete cleared clipboard shortcut = %+v", call)
	}
	waitSuspend(t, app, settingsModel, false)

	app.Press("id:settings-shortcut-window-paste")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("f5")
	call = waitShortcutApply(t, app, settingsModel)
	if call.path != "shortcuts.window.paste" || call.value != "F5" {
		t.Fatalf("window standalone shortcut = %+v, want F5 for paste", call)
	}
	waitSuspend(t, app, settingsModel, false)
	app.WaitFor("id:settings-shortcut-window-paste >> text:F5", 2*time.Second)
}

func TestSettingsShortcutNavigationRowsAreCustomizable(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	editable := []struct {
		id    string
		label string
		key   string
		want  string
		path  string
	}{
		{id: "settings-shortcut-window-moveUp", label: "↑", key: "w", want: "W", path: "shortcuts.window.moveUp"},
		{id: "settings-shortcut-window-moveDown", label: "↓", key: "s", want: "S", path: "shortcuts.window.moveDown"},
		{id: "settings-shortcut-window-previousCollection", label: "←", key: "a", want: "A", path: "shortcuts.window.previousCollection"},
		{id: "settings-shortcut-window-nextCollection", label: "→", key: "d", want: "D", path: "shortcuts.window.nextCollection"},
	}
	for _, row := range editable {
		app.WaitFor("id:"+row.id+" >> text:"+row.label, 2*time.Second)
		if view := app.Find("id:" + row.id); view == nil || view.Props.Disabled {
			t.Fatalf("customizable navigation shortcut %q exposes a disabled recorder", row.id)
		}
		app.Press("id:" + row.id)
		waitSuspend(t, app, settingsModel, true)
		app.KeyDown(row.key)
		call := waitShortcutApply(t, app, settingsModel)
		if call.path != row.path || call.value != row.want {
			t.Fatalf("navigation recording applied %+v, want %s=%s", call, row.path, row.want)
		}
		app.KeyUp(row.key)
		waitSuspend(t, app, settingsModel, false)
		app.WaitFor("id:"+row.id+" >> text:"+row.want, 2*time.Second)
	}
	// The new single-letter binding now conflicts with another window action.
	app.Press("id:settings-shortcut-window-copy")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("w")
	app.WaitFor("text:"+i18n.T(i18n.ShortcutInUse)+" >> nth=0", 2*time.Second)
	requireNoEvent(t, app, settingsModel.applied, "conflicting navigation letter was applied")
	app.Key("escape")
	waitSuspend(t, app, settingsModel, false)

	// Fixed navigation rows keep their disabled recorders.
	for _, row := range []struct{ id, label string }{
		{id: "settings-shortcut-window-jumpFirst", label: "Home"},
		{id: "settings-shortcut-window-jumpLast", label: "End"},
		{id: "settings-shortcut-window-pageUp", label: "PgUp"},
		{id: "settings-shortcut-window-pageDown", label: "PgDn"},
	} {
		app.WaitFor("id:"+row.id+" >> text:"+row.label, 2*time.Second)
		if view := app.Find("id:" + row.id); view == nil || view.Events != 0 || !view.Props.Disabled {
			t.Errorf("fixed navigation shortcut %q does not expose a disabled recorder", row.id)
		}
	}
	requireNoEvent(t, app, settingsModel.suspend, "fixed navigation shortcut recorder started recording")

	app.Press("id:settings-shortcut-enabled-window-moveUp")
	call := waitShortcutApply(t, app, settingsModel)
	if call.path != "shortcuts.window.moveUp.enabled" || call.value != false {
		t.Fatalf("move up switch applied %+v, want disabled move up", call)
	}
}

func TestSettingsShortcutRecorderAcceptsStandaloneWindowKey(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-window-paste >> text:Enter", 2*time.Second)

	app.Press("id:settings-shortcut-window-paste")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("tab")
	call := waitShortcutApply(t, app, settingsModel)
	if call.path != "shortcuts.window.paste" || call.value != "Tab" {
		t.Fatalf("window standalone recording = %+v, want Tab for paste", call)
	}
	waitSuspend(t, app, settingsModel, false)
}

func TestSettingsShortcutRecorderKeepsNumpadKeysDistinct(t *testing.T) {
	settingsModel := newShortcutTestSettings()
	app := startShortcutSettings(t, settingsModel)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("ctrl")
	app.KeyDown("alt")
	app.KeyCodeDown("Numpad0")
	if call := waitShortcutApply(t, app, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "Control+Alt+Numpad0" {
		t.Fatalf("numpad digit recording = %+v, want Control+Alt+Numpad0", call)
	}
	waitSuspend(t, app, settingsModel, false)
	app.KeyCodeUp("Numpad0")
	app.KeyUp("alt")
	app.KeyUp("ctrl")
	app.WaitFor("id:settings-shortcut-clipboard >> text:Ctrl+Alt+Num0", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("ctrl")
	app.KeyDown("alt")
	app.KeyDown("0")
	if call := waitShortcutApply(t, app, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "Control+Alt+0" {
		t.Fatalf("main-row digit recording = %+v, want Control+Alt+0", call)
	}
	waitSuspend(t, app, settingsModel, false)
	app.KeyUp("0")
	app.KeyUp("alt")
	app.KeyUp("ctrl")
	app.WaitFor("id:settings-shortcut-clipboard >> text:Ctrl+Alt+0", 2*time.Second)

	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("alt")
	app.KeyCodeDown("NumpadAdd")
	if call := waitShortcutApply(t, app, settingsModel); call.path != "shortcuts.openClipboard" || call.value != "Alt+NumpadAdd" {
		t.Fatalf("numpad operator recording = %+v, want Alt+NumpadAdd", call)
	}
	waitSuspend(t, app, settingsModel, false)
	app.KeyCodeUp("NumpadAdd")
	app.KeyUp("alt")
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+Num+", 2*time.Second)

	// Window shortcuts keep matching NSGo's logical key names, where keypad
	// digits are already indistinguishable from main-row digits.
	app.Press("id:settings-shortcut-window-note")
	waitSuspend(t, app, settingsModel, true)
	app.KeyDown("ctrl")
	app.KeyDown("shift")
	app.KeyCodeDown("Numpad0")
	if call := waitShortcutApply(t, app, settingsModel); call.path != "shortcuts.window.note" || call.value != "Control+Shift+0" {
		t.Fatalf("window numpad recording = %+v, want Control+Shift+0", call)
	}
	waitSuspend(t, app, settingsModel, false)
	app.KeyCodeUp("Numpad0")
	app.KeyUp("shift")
	app.KeyUp("ctrl")
	app.WaitFor("id:settings-shortcut-window-note >> text:Ctrl+Shift+0", 2*time.Second)
}
