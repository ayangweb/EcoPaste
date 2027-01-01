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

func TestPanelMiddleClickSettingsStayIndependent(t *testing.T) {
	if nsgotest.Target() != "" {
		t.Skip("inspects the headless platform's global pointer hook")
	}
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := newSettingsModel(store)
	history := newHistoryModel(nil, store)
	var host *panelHost
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		host = newPanelHost(cx, store, nil, nil, nil)
		model.onChanged = host.SyncMiddleClick
	}, nsgotest.Environment(core.Environment{
		OS: core.OSMacOS, Idiom: core.IdiomDesktop, CanWatchPointer: true,
	}))
	if app.WatchingPointer() || history.PanelOptions().Behavior.MiddleClickPastePlain {
		t.Fatal("middle-click actions should be disabled by default")
	}
	for _, change := range []struct {
		path        string
		value       any
		wake, plain bool
	}{
		{"content.middleClickAction", "pastePlain", false, true},
		{"window.middleClick", true, true, true},
		{"content.middleClickAction", "disabled", true, false},
		{"window.middleClick", false, false, false},
	} {
		if err := model.Apply(change.path, change.value); err != nil {
			t.Fatal(err)
		}
		app.Settle()
		if app.WatchingPointer() != change.wake {
			t.Fatalf("after %s=%v: global hook=%v, want %v", change.path, change.value, app.WatchingPointer(), change.wake)
		}
		if got := history.PanelOptions().Behavior.MiddleClickPastePlain; got != change.plain {
			t.Fatalf("after %s=%v: plain paste=%v, want %v", change.path, change.value, got, change.plain)
		}
		app.PointerEvent(core.PointerEvent{Kind: core.PointerDown, Button: core.MouseButtonMiddle, Clicks: 1})
		app.Settle()
		var visible bool
		app.Post(func() {
			visible = host.window.Visible()
			host.Hide()
		})
		app.Settle()
		if visible != change.wake {
			t.Fatalf("after %s=%v: middle click opened panel=%v, want %v", change.path, change.value, visible, change.wake)
		}
	}
}
