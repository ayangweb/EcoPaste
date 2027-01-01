package app

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestPanelMiddleClickRespectsShortcutRecording(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("injects global pointer events through the headless platform")
	}
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if err := newSettingsModel(store).Apply("window.middleClick", true); err != nil {
		t.Fatal(err)
	}
	var host *panelHost
	var wiring *settingsWiring
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		keys := newHotKeySet(cx, store)
		wiring = &settingsWiring{hotKeys: keys}
		host = newPanelHost(cx, store, nil, nil, nil)
		host.shortcutsSuspended = func() bool { return keys.suspended }
	}, nsgotest.Environment(core.Environment{
		OS: core.OSMacOS, Idiom: core.IdiomDesktop, CanWatchPointer: true,
	}))

	visible := func() bool {
		var shown bool
		app.Post(func() { shown = host.window.Visible() })
		app.Settle()
		return shown
	}
	click := func() {
		app.PointerEvent(core.PointerEvent{Kind: core.PointerDown, Button: core.MouseButtonMiddle, Clicks: 1})
		app.Settle()
	}
	if visible() || !app.WatchingPointer() {
		t.Fatal("expected a hidden panel with middle-click watching enabled")
	}

	app.Post(func() { wiring.onShortcutsSuspended(true) })
	app.Settle()
	click()
	if visible() {
		t.Fatal("middle click opened the panel while a shortcut was being recorded")
	}
	if !app.WatchingPointer() || !store.Snapshot().Clipboard.Window.MiddleClick {
		t.Fatal("recording changed the middle-click setting or removed its watcher")
	}

	app.Post(func() { wiring.onShortcutsSuspended(false) })
	app.Settle()
	click()
	if !visible() {
		t.Fatal("middle click did not open the panel after shortcut recording ended")
	}
	click()
	if !visible() {
		t.Fatal("middle click hid an already visible panel")
	}
}
