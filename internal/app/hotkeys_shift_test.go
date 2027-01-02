package app

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestShiftOnlyHotKeysRegisterRebindAndFollowEnableSwitches(t *testing.T) {
	values := []string{"Shift+Space", "Shift+Enter", "Shift+A"}
	for _, action := range []shortcut.Action{shortcut.OpenClipboard, shortcut.OpenPreference} {
		for index, value := range values {
			t.Run(string(action)+"/"+value, func(t *testing.T) {
				app, keys, model := newHotKeyTestApp(t)
				path := settings.ShortcutPath(shortcut.ScopeGlobal, action, false)
				old := keys.store.Snapshot().Shortcuts.Binding(action)
				if err := runSettingsWorker(t, app, func() error { return model.Apply(path, value) }); err != nil {
					t.Fatal(err)
				}
				if got := keys.store.Snapshot().Shortcuts.Binding(action); got != (settings.ShortcutBinding{Enabled: true, Keys: value}) {
					t.Fatalf("saved binding = %+v", got)
				}
				if got := probeHotKey(t, app, keys, strings.ToLower(value)); got != desktop.HotKeyTaken {
					t.Fatalf("Shift shortcut registration state = %v, want taken", got)
				}
				if got := probeHotKey(t, app, keys, registrationShortcut(old.Keys)); got != desktop.HotKeyRegistered {
					t.Fatalf("previous binding was not released: %v", got)
				}
				if err := runSettingsWorker(t, app, func() error { return model.Apply(path+".enabled", false) }); err != nil {
					t.Fatal(err)
				}
				if got := keys.store.Snapshot().Shortcuts.Binding(action); got.Enabled || got.Keys != value {
					t.Fatalf("disabled binding lost its key: %+v", got)
				}
				if got := probeHotKey(t, app, keys, strings.ToLower(value)); got != desktop.HotKeyRegistered {
					t.Fatalf("disabling did not release Shift shortcut: %v", got)
				}
				if err := runSettingsWorker(t, app, func() error { return model.Apply(path+".enabled", true) }); err != nil {
					t.Fatal(err)
				}
				if got := probeHotKey(t, app, keys, strings.ToLower(value)); got != desktop.HotKeyTaken {
					t.Fatalf("re-enabling did not restore Shift shortcut: %v", got)
				}
				next := values[(index+1)%len(values)]
				app.Post(func() { keys.suspend(true) })
				app.Settle()
				if err := runSettingsWorker(t, app, func() error { return model.Apply(path, next) }); err != nil {
					t.Fatal(err)
				}
				if !keys.suspended || keys.owner != nil {
					t.Fatal("accepted recording resumed global hotkeys before the recorder ended")
				}
				if got := probeHotKey(t, app, keys, strings.ToLower(next)); got != desktop.HotKeyRegistered {
					t.Fatalf("paused recording retained its temporary registration: %v", got)
				}
				app.Post(func() { keys.suspend(false) })
				app.Settle()
				if got := probeHotKey(t, app, keys, strings.ToLower(next)); got != desktop.HotKeyTaken {
					t.Fatalf("ending recording did not register the new Shift shortcut: %v", got)
				}
				if got := probeHotKey(t, app, keys, strings.ToLower(value)); got != desktop.HotKeyRegistered {
					t.Fatalf("rebinding did not release old Shift shortcut: %v", got)
				}
				if err := runSettingsWorker(t, app, func() error { return model.Apply(path, "") }); err != nil {
					t.Fatal(err)
				}
				if got := probeHotKey(t, app, keys, strings.ToLower(next)); got != desktop.HotKeyRegistered {
					t.Fatalf("clearing did not release Shift shortcut: %v", got)
				}
			})
		}
	}
}

func TestShiftOnlyHotKeyFailuresRollBackWhileRecorderIsPaused(t *testing.T) {
	for _, action := range []shortcut.Action{shortcut.OpenClipboard, shortcut.OpenPreference} {
		for _, value := range []string{"Shift+Space", "Shift+Enter", "Shift+A"} {
			for _, failure := range []struct {
				name   string
				option nsgotest.Option
			}{
				{"taken", nsgotest.HotKeyTaken(strings.ToLower(value))},
				{"unsupported", nsgotest.HotKeyUnsupported(strings.ToLower(value))},
			} {
				t.Run(string(action)+"/"+value+"/"+failure.name, func(t *testing.T) {
					app, keys, model := newHotKeyTestApp(t, failure.option)
					before := keys.store.Snapshot().Shortcuts
					original := before.Binding(action)
					app.Post(func() { keys.suspend(true) })
					app.Settle()
					if got := probeHotKey(t, app, keys, registrationShortcut(original.Keys)); got != desktop.HotKeyRegistered {
						t.Fatalf("recording did not release original shortcut: %v", got)
					}
					path := settings.ShortcutPath(shortcut.ScopeGlobal, action, false)
					if err := runSettingsWorker(t, app, func() error { return model.Apply(path, value) }); err == nil {
						t.Fatalf("%s Shift shortcut was accepted", failure.name)
					}
					if got := keys.store.Snapshot().Shortcuts; got != before {
						t.Fatalf("%s registration did not restore both original bindings", failure.name)
					}
					if !keys.suspended || keys.owner != nil {
						t.Fatal("rejected recording resumed global hotkeys")
					}
					app.Post(func() { keys.suspend(false) })
					app.Settle()
					if got := probeHotKey(t, app, keys, registrationShortcut(original.Keys)); got != desktop.HotKeyTaken {
						t.Fatalf("canceling rejected recording did not restore original shortcut: %v", got)
					}
				})
			}
		}
	}
}
