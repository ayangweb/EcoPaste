package desktopui

import (
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
)

func TestSettingsShortcutRecorderAcceptsShiftOnly(t *testing.T) {
	for _, platform := range []core.OS{core.OSWindows, core.OSLinux} {
		for _, tc := range []struct {
			id, path, key, want, label string
		}{
			{"clipboard", "shortcuts.openClipboard", "a", "Shift+A", "Shift+A"},
			{"clipboard", "shortcuts.openClipboard", "space", "Shift+Space", "Shift+Space"},
			{"clipboard", "shortcuts.openClipboard", "enter", "Shift+Enter", "Shift+Enter"},
			{"clipboard", "shortcuts.openClipboard", "escape", "Shift+Esc", "Shift+Esc"},
			{"clipboard", "shortcuts.openClipboard", "1", "Shift+1", "Shift+1"},
			{"clipboard", "shortcuts.openClipboard", ";", "Shift+;", "Shift+;"},
			{"window-note", "shortcuts.window.note", "a", "Shift+A", "Shift+A"},
			{"window-note", "shortcuts.window.note", "space", "Shift+Space", "Shift+Space"},
			{"window-note", "shortcuts.window.note", "enter", "Shift+Enter", "Shift+Enter"},
			{"window-note", "shortcuts.window.note", "escape", "Shift+Esc", "Shift+Esc"},
		} {
			t.Run(string(platform)+"/"+tc.id+"/"+tc.want, func(t *testing.T) {
				model := newShortcutTestSettings()
				app := startShortcutSettings(t, model)
				env := panelTestEnv(core.LifecycleActive)
				env.OS = platform
				app.SetEnvironment(env)
				app.Press("id:settings-shortcut-" + tc.id)
				waitSuspend(t, app, model, true)
				app.KeyDown("shift")
				app.KeyDown(tc.key)
				if call := waitShortcutApply(t, app, model); call.path != tc.path || call.value != tc.want {
					t.Fatalf("recorded %+v, want %s = %s", call, tc.path, tc.want)
				}
				waitSuspend(t, app, model, false)
				app.KeyUp(tc.key)
				app.KeyUp("shift")
				app.WaitFor("id:settings-shortcut-"+tc.id+" >> text:"+tc.label, 2*time.Second)
			})
		}
	}
}

func TestSettingsShortcutRecorderBareEscapeStillCancels(t *testing.T) {
	for _, target := range []string{"clipboard", "window-note"} {
		t.Run(target, func(t *testing.T) {
			model := newShortcutTestSettings()
			app := startShortcutSettings(t, model)
			app.Press("id:settings-shortcut-" + target)
			waitSuspend(t, app, model, true)
			app.Key("escape")
			waitSuspend(t, app, model, false)
			requireNoEvent(t, app, model.applied, "bare Escape saved a shortcut instead of cancelling")
			if app.Find("id:settings-shortcut-" + target).Focused {
				t.Fatal("bare Escape left the recorder focused")
			}
		})
	}
}

func TestSettingsShortcutRecorderAddsShiftAfterOrdinaryKey(t *testing.T) {
	model := newShortcutTestSettings()
	app := startShortcutSettings(t, model)
	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, model, true)
	app.KeyDown("a")
	requireNoEvent(t, app, model.applied, "an unmodified ordinary key was accepted")
	app.KeyDown("shift")
	if call := waitShortcutApply(t, app, model); call.path != "shortcuts.openClipboard" || call.value != "Shift+A" {
		t.Fatalf("key then Shift recorded %+v", call)
	}
	waitSuspend(t, app, model, false)
}

func TestSettingsShortcutRecorderRejectsShiftConflicts(t *testing.T) {
	for _, tc := range []struct {
		key, target string
		global      bool
	}{
		{"a", "preference", true},
		{"up", "window-note", false},
		{"down", "window-note", false},
	} {
		t.Run(tc.key, func(t *testing.T) {
			model := newShortcutTestSettings()
			if tc.global {
				shortcuts := settings.Default().Shortcuts
				shortcuts.OpenClipboard.Keys = "Shift+A"
				model.values.Shortcuts = presentation.BuildSettingsShortcuts(shortcuts)
			}
			app := startShortcutSettings(t, model)
			app.Press("id:settings-shortcut-" + tc.target)
			waitSuspend(t, app, model, true)
			app.KeyDown("shift")
			app.KeyDown(tc.key)
			app.WaitFor("text:"+i18n.T(i18n.ShortcutInUse)+" >> nth=0", 2*time.Second)
			requireNoEvent(t, app, model.applied, "a conflicting Shift shortcut was saved")
			app.KeyUp(tc.key)
			app.KeyUp("shift")
			app.Key("escape")
			waitSuspend(t, app, model, false)
		})
	}
}

func TestSettingsShortcutShiftSaveFailureRestoresBinding(t *testing.T) {
	model := newShortcutTestSettings()
	model.applyErr = errors.New("Shift+A is already used by another app")
	app := startShortcutSettings(t, model)
	app.Press("id:settings-shortcut-clipboard")
	waitSuspend(t, app, model, true)
	app.Key("shift+a")
	if call := waitShortcutApply(t, app, model); call.value != "Shift+A" {
		t.Fatalf("save attempted %+v, want Shift+A", call)
	}
	waitSuspend(t, app, model, false)
	app.WaitFor("id:settings-shortcut-clipboard >> text:Alt+C", 2*time.Second)
	app.WaitFor("text:"+model.applyErr.Error(), 2*time.Second)
}
