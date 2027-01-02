//go:build windows || linux

package desktopapp

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestDesktopShiftOnlyShortcutLifecycle(t *testing.T) {
	app, store, config, desktopShell, toggles := newShortcutSettingsApp(t)
	apply := func(path string, value any) {
		t.Helper()
		if err := applyDesktopSetting(t, app, config, path, value); err != nil {
			t.Fatal(err)
		}
	}
	assertInactive := func(key string) {
		t.Helper()
		app.HotKey(key)
		app.Settle()
		select {
		case <-toggles:
			t.Fatalf("inactive shortcut %s toggled the panel", key)
		default:
		}
	}

	apply("shortcuts.openClipboard", "Shift+Space")
	app.HotKey("shift+space")
	waitToggle(t, app, toggles)
	assertInactive("space")
	assertInactive("ctrl+shift+space")

	app.Post(func() { desktopShell.setShortcutsSuspended(true) })
	app.Settle()
	assertInactive("shift+space")
	apply("shortcuts.openClipboard", "Shift+Enter")
	if desktopShell.hotkeyOwner != nil || !desktopShell.hotkeysSuspended {
		t.Fatal("saving a Shift binding while recording resumed global shortcuts")
	}
	app.Post(func() { desktopShell.setShortcutsSuspended(false) })
	app.Settle()
	assertInactive("shift+space")
	app.HotKey("shift+enter")
	waitToggle(t, app, toggles)

	apply("shortcuts.openClipboard.enabled", false)
	assertInactive("shift+enter")
	apply("shortcuts.openClipboard.enabled", true)
	app.HotKey("shift+enter")
	waitToggle(t, app, toggles)

	apply("shortcuts.openClipboard", "Shift+A")
	assertInactive("shift+enter")
	app.HotKey("shift+a")
	waitToggle(t, app, toggles)
	reopened, err := settings.Open(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Snapshot().Shortcuts.OpenClipboard; got != (settings.ShortcutBinding{Enabled: true, Keys: "Shift+A"}) {
		t.Fatalf("reopened Shift binding = %+v", got)
	}
}

func TestDesktopShiftOnlyShortcutRegistrationFailureRollsBack(t *testing.T) {
	tests := []struct {
		name   string
		option nsgotest.Option
		error  i18n.Key
	}{
		{"occupied", nsgotest.HotKeyTaken("shift+a"), i18n.ShortcutOccupied},
		{"unsupported", nsgotest.HotKeyUnsupported("shift+a"), i18n.ShortcutRegister},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app, store, config, desktopShell, toggles := newShortcutSettingsApp(t, test.option)
			err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Shift+A")
			if err == nil || err.Error() != i18n.Tf(test.error, "Shift+A") {
				t.Fatalf("rejected Shift binding error = %v", err)
			}
			if got := store.Snapshot().Shortcuts.OpenClipboard.Keys; got != "Alt+C" {
				t.Fatalf("stored shortcut after rollback = %q", got)
			}
			if got := desktopShell.shortcuts.OpenClipboard.Keys; got != "Alt+C" {
				t.Fatalf("live shortcut after rollback = %q", got)
			}
			app.HotKey("alt+c")
			waitToggle(t, app, toggles)
		})
	}
}
