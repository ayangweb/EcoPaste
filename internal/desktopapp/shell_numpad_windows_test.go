//go:build windows

package desktopapp

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type fakeNumpadHandle struct {
	key      string
	state    desktop.HotKeyState
	onPress  func()
	released atomic.Int32
}

func (h *fakeNumpadHandle) State() desktop.HotKeyState { return h.state }

func (h *fakeNumpadHandle) Release() { h.released.Add(1) }

type fakeNumpadRegistrar struct {
	mu      sync.Mutex
	state   desktop.HotKeyState
	calls   []string
	handles map[string][]*fakeNumpadHandle
}

func newFakeNumpadRegistrar() *fakeNumpadRegistrar {
	return &fakeNumpadRegistrar{state: desktop.HotKeyRegistered, handles: map[string][]*fakeNumpadHandle{}}
}

func (r *fakeNumpadRegistrar) register(key string, onPress func()) (shellHotKeyHandle, bool) {
	if !shortcut.UsesNumpadKey(key) {
		return nil, false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, key)
	handle := &fakeNumpadHandle{key: key, state: r.state, onPress: onPress}
	r.handles[key] = append(r.handles[key], handle)
	return handle, true
}

func (r *fakeNumpadRegistrar) setState(state desktop.HotKeyState) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.state = state
}

func (r *fakeNumpadRegistrar) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

func (r *fakeNumpadRegistrar) last(key string) *fakeNumpadHandle {
	r.mu.Lock()
	defer r.mu.Unlock()
	list := r.handles[key]
	if len(list) == 0 {
		return nil
	}
	return list[len(list)-1]
}

func pressNumpadAndWait(t *testing.T, app *nsgotest.App, handle *fakeNumpadHandle, toggles chan struct{}) {
	t.Helper()
	if handle == nil || handle.onPress == nil {
		t.Fatal("numpad shortcut was not registered")
	}
	handle.onPress()
	app.WaitUntil(time.Second, func() bool { return len(toggles) > 0 })
	waitToggle(t, app, toggles)
}

func TestWindowsNumpadShortcutLifecycle(t *testing.T) {
	app, store, config, desktopShell, toggles := newShortcutSettingsApp(t)
	registrar := newFakeNumpadRegistrar()
	desktopShell.registerNumpadHotKey = registrar.register

	if err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+Numpad0"); err != nil {
		t.Fatal(err)
	}
	if got := savedShortcuts(t, store).OpenClipboard.Keys; got != "Control+Alt+Numpad0" {
		t.Fatalf("saved shortcut = %q, want Control+Alt+Numpad0", got)
	}
	if got := desktopShell.shortcuts.OpenClipboard.Keys; got != "Control+Alt+Numpad0" {
		t.Fatalf("live shortcut = %q, want Control+Alt+Numpad0", got)
	}
	if registrar.callCount() != 1 {
		t.Fatalf("numpad registrations = %d (%v), want 1", registrar.callCount(), registrar.calls)
	}
	first := registrar.last("Control+Alt+Numpad0")
	pressNumpadAndWait(t, app, first, toggles)

	app.Post(func() { desktopShell.setShortcutsSuspended(true) })
	app.Settle()
	if got := first.released.Load(); got != 1 {
		t.Fatalf("releases after recording started = %d, want 1", got)
	}
	first.onPress()
	app.Settle()
	select {
	case <-toggles:
		t.Fatal("released numpad shortcut still toggled the panel")
	default:
	}
	app.Post(func() { desktopShell.setShortcutsSuspended(false) })
	app.Settle()
	if registrar.callCount() != 2 {
		t.Fatalf("numpad registrations after resume = %d, want 2", registrar.callCount())
	}
	restored := registrar.last("Control+Alt+Numpad0")
	if restored == first {
		t.Fatal("resuming recording reused the released numpad handle")
	}
	pressNumpadAndWait(t, app, restored, toggles)

	if err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+NumpadAdd"); err != nil {
		t.Fatal(err)
	}
	if got := savedShortcuts(t, store).OpenClipboard.Keys; got != "Control+Alt+NumpadAdd" {
		t.Fatalf("rebound shortcut = %q, want Control+Alt+NumpadAdd", got)
	}
	if got := restored.released.Load(); got != 1 {
		t.Fatalf("releases after rebind = %d, want 1", got)
	}
	operator := registrar.last("Control+Alt+NumpadAdd")
	pressNumpadAndWait(t, app, operator, toggles)

	// A main-row digit binding keeps using NSGo's ordinary registration path.
	calls := registrar.callCount()
	if err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+0"); err != nil {
		t.Fatal(err)
	}
	if registrar.callCount() != calls {
		t.Fatal("main-row digit binding was routed to the numpad registrar")
	}
	if got := operator.released.Load(); got != 1 {
		t.Fatalf("numpad releases after switching to main-row digit = %d, want 1", got)
	}
	app.HotKey("ctrl+alt+0")
	waitToggle(t, app, toggles)
}

func TestWindowsNumpadShortcutTakenRollsBack(t *testing.T) {
	app, store, config, desktopShell, toggles := newShortcutSettingsApp(t)
	registrar := newFakeNumpadRegistrar()
	registrar.setState(desktop.HotKeyTaken)
	desktopShell.registerNumpadHotKey = registrar.register

	err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+Numpad4")
	if err == nil || err.Error() != i18n.Tf(i18n.ShortcutOccupied, "Control+Alt+Numpad4") {
		t.Fatalf("apply error = %v, want occupied message", err)
	}
	if got := savedShortcuts(t, store).OpenClipboard.Keys; got != "Alt+C" {
		t.Fatalf("stored shortcut after rejection = %q, want Alt+C", got)
	}
	if got := desktopShell.shortcuts.OpenClipboard.Keys; got != "Alt+C" {
		t.Fatalf("live shortcut after rejection = %q, want Alt+C", got)
	}
	failed := registrar.last("Control+Alt+Numpad4")
	if failed == nil || failed.released.Load() != 1 {
		t.Fatalf("rejected numpad handle = %+v, want released once", failed)
	}
	app.HotKey("alt+c")
	waitToggle(t, app, toggles)
}

func TestWindowsNumpadShortcutPersistsAcrossRestart(t *testing.T) {
	app, store, config, desktopShell, _ := newShortcutSettingsApp(t)
	registrar := newFakeNumpadRegistrar()
	desktopShell.registerNumpadHotKey = registrar.register
	if err := applyDesktopSetting(t, app, config, "shortcuts.openClipboard", "Control+Alt+Numpad7"); err != nil {
		t.Fatal(err)
	}

	reopened, err := settings.Open(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	saved := reopened.Snapshot().Shortcuts
	if saved.OpenClipboard.Keys != "Control+Alt+Numpad7" || !saved.OpenClipboard.Enabled {
		t.Fatalf("reopened shortcut = %+v, want enabled Control+Alt+Numpad7", saved.OpenClipboard)
	}

	restartRegistrar := newFakeNumpadRegistrar()
	restartToggles := make(chan struct{}, 4)
	var restarted *shell
	restartApp := nsgotest.StartApp(t, func(cx *core.Scope) {
		i18n.Bind(cx)
		restarted = newShell(cx, settings.Default(), nil, func() { restartToggles <- struct{}{} })
		restarted.registerNumpadHotKey = restartRegistrar.register
		// Re-registering the reopened configuration runs the same startup path
		// newShell uses for saved shortcuts.
		restarted.shortcuts = saved
		restarted.registerHotKeys(saved, "", false, nil)
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}), nsgotest.Size(480, 620))
	restartApp.Settle()
	if got := restarted.shortcuts.OpenClipboard.Keys; got != "Control+Alt+Numpad7" {
		t.Fatalf("restarted live shortcut = %q, want Control+Alt+Numpad7", got)
	}
	pressNumpadAndWait(t, restartApp, restartRegistrar.last("Control+Alt+Numpad7"), restartToggles)
}
