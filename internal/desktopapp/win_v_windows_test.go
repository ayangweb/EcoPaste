//go:build windows

package desktopapp

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
)

func TestDesktopSettingsWinV(t *testing.T) {
	app, store, config, shell, toggles := newShortcutSettingsApp(t)
	if !store.Snapshot().Shortcuts.WinV || !shell.shortcuts.WinV {
		t.Fatal("Win+V must be enabled on first install")
	}
	if values := (&desktopSettings{store: store}).Load(); values.WinVAvailable || !values.WinV {
		t.Fatalf("platform without Win+V support = %+v", values)
	}
	active := true
	config.winVActive = func() bool { return active }
	shell.setWinV = func(enabled bool) error {
		active = enabled
		return nil
	}
	if values := config.Load(); !values.WinVAvailable || !values.WinV {
		t.Fatalf("supported Win+V settings = %+v", values)
	}
	for _, enabled := range []bool{false, true, false} {
		if err := applyDesktopSetting(t, app, config, "shortcuts.winV", enabled); err != nil {
			t.Fatal(err)
		}
		if shell.shortcuts.WinV != enabled || config.Load().WinV != enabled || savedShortcuts(t, store).WinV != enabled {
			t.Fatalf("runtime, UI and saved Win+V should all be %t", enabled)
		}
		app.HotKey("alt+c")
		waitToggle(t, app, toggles)
	}
}

func TestDesktopSettingsRejectsInvalidWinVValue(t *testing.T) {
	_, store, config, _, _ := newShortcutSettingsApp(t)
	if err := config.Apply("shortcuts.winV", "true"); err == nil {
		t.Fatal("accepted a non-boolean Win+V value")
	}
	if !store.Snapshot().Shortcuts.WinV || !savedShortcuts(t, store).WinV {
		t.Fatal("invalid Win+V value changed the stored setting")
	}
}

func savedShortcuts(t *testing.T, store *settings.Store) settings.Shortcuts {
	t.Helper()
	reopened, err := settings.Open(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	return reopened.Snapshot().Shortcuts
}

func TestWinVUsesPanelShortcutPolicyAndStopsOnExit(t *testing.T) {
	var active, visible bool
	var post func()
	t.Cleanup(func() {
		if active {
			t.Error("Win+V still active after app cleanup")
		}
	})
	app, _, _, shell, toggles := newShortcutSettingsApp(t)
	if !shell.shortcuts.WinV {
		t.Fatal("test app should start with Win+V enabled")
	}
	shell.wakeBlocked = func() bool { return true }
	shell.panelVisible = func() bool { return visible }
	app.Post(func() {
		shell.bindWinV(func(enabled bool, notify func()) error {
			active, post = enabled, notify
			return nil
		})
	})
	app.Settle()
	if !active || post == nil {
		t.Fatal("stored Win+V was not installed at startup")
	}
	post()
	app.Settle()
	if len(toggles) != 0 {
		t.Fatal("Win+V bypassed the source app rule")
	}
	visible = true
	post()
	app.Settle()
	waitToggle(t, app, toggles)
	app.Post(func() { shell.setShortcutsSuspended(true) })
	post()
	app.Settle()
	if len(toggles) != 0 {
		t.Fatal("Win+V toggled the panel while recording")
	}
	// Disabling is live, and resuming recording does not install it again.
	app.Post(func() {
		shell.shortcuts.WinV = false
		shell.setShortcutsSuspended(false)
	})
	post()
	app.Settle()
	if len(toggles) != 0 {
		t.Fatal("disabled Win+V still toggled the panel")
	}
}

func TestWinVRestoreFailureKeepsActiveBinding(t *testing.T) {
	for _, initial := range []bool{true, false} {
		app, store, config, shell, toggles := newShortcutSettingsApp(t)
		shell.shortcuts.WinV = initial
		shell.setWinV = func(bool) error { return context.Canceled }
		config.winVActive = func() bool { return initial }
		_, err := store.Update(map[string]any{"shortcuts": map[string]any{
			"winV": !initial, "openClipboard": "Control+Alt+K",
		}})
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- config.restoreShortcuts() }()
		app.WaitUntil(2*time.Second, func() bool { return len(done) > 0 })
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("restore from %t: err = %v", initial, err)
		}
		saved := savedShortcuts(t, store)
		if saved.WinV != initial || shell.shortcuts.WinV != initial || config.Load().WinV != initial {
			t.Fatalf("restore did not keep the active Win+V state %t", initial)
		}
		if saved.OpenClipboard.Keys != "Control+Alt+K" || !saved.OpenClipboard.Enabled {
			t.Fatalf("lost restored shortcut %+v", saved.OpenClipboard)
		}
		app.HotKey("ctrl+alt+k")
		waitToggle(t, app, toggles)
	}
}

func TestWinVStartupFailureKeepsOrdinaryHotKeys(t *testing.T) {
	app, store, config, shell, toggles := newShortcutSettingsApp(t)
	if !store.Snapshot().Shortcuts.WinV {
		t.Fatal("test store should start with Win+V enabled")
	}
	config.winVActive = func() bool { return false }
	app.NotificationPermission = core.NotificationsGranted
	app.Post(func() {
		shell.shortcuts = store.Snapshot().Shortcuts
		shell.bindWinV(func(enabled bool, post func()) error {
			if enabled {
				return context.Canceled
			}
			return nil
		})
	})
	app.Settle()
	if len(app.Notifications) != 1 || shell.shortcuts.WinV || config.Load().WinV {
		t.Fatal("startup failure should warn and show Win+V as inactive")
	}
	if err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+K"); err != nil {
		t.Fatal(err)
	}
	if shell.shortcuts.WinV || !store.Snapshot().Shortcuts.WinV {
		t.Fatal("ordinary shortcut edit changed the live or saved Win+V state")
	}

	// A failed retry from Settings rolls back to the live state.
	if err := applyDesktopSetting(t, app, config, "shortcuts.winV", true); err == nil {
		t.Fatal("accepted a failed Win+V install")
	}
	if savedShortcuts(t, store).WinV || shell.shortcuts.WinV || config.Load().WinV {
		t.Fatal("failed Win+V install was not rolled back")
	}
	app.HotKey("ctrl+alt+k")
	waitToggle(t, app, toggles)
}
