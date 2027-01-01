package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func newHotKeyTestApp(t *testing.T, options ...nsgotest.Option) (*nsgotest.App, *hotKeySet, *settingsModel) {
	t.Helper()
	if nsgotest.Target() != "" {
		t.Skip("uses the headless platform's shortcut registration answers")
	}
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	var keys *hotKeySet
	app := nsgotest.StartApp(t, func(cx *core.Scope) {
		keys = newHotKeySet(cx, store)
		keys.togglePanel = func() {}
		keys.openSettings = func() {}
		keys.reloadAsync()
	}, options...)
	model := newSettingsModel(store)
	model.onShortcutsChanged = keys.reloadChanged
	return app, keys, model
}

func runSettingsWorker(t *testing.T, app *nsgotest.App, work func() error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- work() }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		select {
		case result := <-done:
			return result
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("settings worker did not finish")
		}
		app.Settle()
		time.Sleep(time.Millisecond)
	}
}

// A fresh binding competes with the app's actual NSGo registration, so it
// observes whether pausing, replacing or disposing its owner released the key.
func probeHotKey(t *testing.T, app *nsgotest.App, keys *hotKeySet, key string) desktop.HotKeyState {
	t.Helper()
	var owner *core.Scope
	var handle *desktop.HotKey
	app.Post(func() {
		keys.app.Run(func() { owner = keys.app.Child() })
		owner.Run(func() { handle = desktop.RegisterHotKey(owner, key, nil) })
	})
	app.Settle()
	var state desktop.HotKeyState
	app.Post(func() {
		state = handle.State()
		owner.Dispose()
	})
	app.Settle()
	return state
}

func TestHotKeyRegistrationUsesExplicitAppOwner(t *testing.T) {
	app, keys, _ := newHotKeyTestApp(t)
	app.Post(func() {
		caller := keys.app.Child()
		caller.Run(keys.reloadAsync)
		caller.Dispose()
	})
	app.Settle()
	if got := probeHotKey(t, app, keys, "alt+c"); got != desktop.HotKeyTaken {
		t.Fatalf("shortcut did not outlive its initiating scope: %v", got)
	}
}

func TestHotKeyRegistrationChangedBindingIgnoresOtherFailure(t *testing.T) {
	app, keys, model := newHotKeyTestApp(t, nsgotest.HotKeyTaken("alt+x"))
	err := runSettingsWorker(t, app, func() error {
		return model.Apply("shortcuts.openClipboard", "Command+Shift+K")
	})
	if err != nil {
		t.Fatalf("other shortcut's failure rejected the changed binding: %v", err)
	}
	if got := keys.store.Snapshot().Shortcuts.OpenClipboard.Keys; got != "Command+Shift+K" {
		t.Fatalf("shortcut = %q", got)
	}
	if got := probeHotKey(t, app, keys, "command+shift+k"); got != desktop.HotKeyTaken {
		t.Fatalf("changed shortcut was not registered: %v", got)
	}
}

func TestHotKeyRegistrationConflictRollsBackWhileRecorderPaused(t *testing.T) {
	app, keys, model := newHotKeyTestApp(t, nsgotest.HotKeyTaken("command+shift+k", "alt+x"))
	app.Post(func() { keys.suspend(true) })
	app.Settle()
	if got := probeHotKey(t, app, keys, "alt+c"); got != desktop.HotKeyRegistered {
		t.Fatalf("recorder did not release the old shortcut: %v", got)
	}
	err := runSettingsWorker(t, app, func() error {
		return model.Apply("shortcuts.openClipboard", "Command+Shift+K")
	})
	if err == nil {
		t.Fatal("taken shortcut was accepted")
	}
	if got := keys.store.Snapshot().Shortcuts.OpenClipboard.Keys; got != "Alt+C" {
		t.Fatalf("shortcut did not roll back: %q", got)
	}
	if !keys.suspended || keys.owner != nil {
		t.Fatal("rejected recording resumed global shortcuts")
	}
	app.Post(func() { keys.suspend(false) })
	app.Settle()
	if got := probeHotKey(t, app, keys, "alt+c"); got != desktop.HotKeyTaken {
		t.Fatalf("canceling recorder did not restore the old shortcut: %v", got)
	}
}

func TestHotKeyRegistrationAcceptsPausedEditAndClearsBindings(t *testing.T) {
	app, keys, model := newHotKeyTestApp(t)
	app.Post(func() { keys.suspend(true) })
	app.Settle()
	if err := runSettingsWorker(t, app, func() error {
		return model.Apply("shortcuts.openClipboard", "Control+Esc")
	}); err != nil {
		t.Fatal(err)
	}
	if keys.owner != nil || !keys.suspended {
		t.Fatal("validation left global shortcuts active during recording")
	}
	app.Post(func() { keys.suspend(false) })
	app.Settle()
	if got := probeHotKey(t, app, keys, "control+escape"); got != desktop.HotKeyTaken {
		t.Fatalf("accepted recording was not registered: %v", got)
	}
	for _, path := range []string{"shortcuts.openClipboard", "shortcuts.openPreference"} {
		if err := runSettingsWorker(t, app, func() error { return model.Apply(path, "") }); err != nil {
			t.Fatal(err)
		}
	}
	if got := probeHotKey(t, app, keys, "control+escape"); got != desktop.HotKeyRegistered {
		t.Fatalf("clearing did not release the shortcut: %v", got)
	}
	if clipboard, preference := keys.shortcuts(); clipboard != "" || preference != "" {
		t.Fatalf("cleared shortcuts = %q, %q", clipboard, preference)
	}
}

func TestHotKeyRegistrationEnablesDisabledPastePlain(t *testing.T) {
	app, keys, model := newHotKeyTestApp(t)
	triggered := make(chan struct{}, 1)
	app.Post(func() { keys.pastePlainAction = func() { triggered <- struct{}{} } })
	app.Settle()
	if got := probeHotKey(t, app, keys, "alt+shift+v"); got != desktop.HotKeyRegistered {
		t.Fatalf("disabled paste plain shortcut was registered: %v", got)
	}

	if err := runSettingsWorker(t, app, func() error {
		return model.Apply("shortcuts.pastePlain.enabled", true)
	}); err != nil {
		t.Fatal(err)
	}
	if got := probeHotKey(t, app, keys, "alt+shift+v"); got != desktop.HotKeyTaken {
		t.Fatalf("enabled paste plain shortcut was not registered: %v", got)
	}
	app.HotKey("alt+shift+v")
	app.WaitUntil(2*time.Second, func() bool {
		select {
		case <-triggered:
			return true
		default:
			return false
		}
	})
}

func TestHotKeyRegistrationMapsStoredDirectionKeys(t *testing.T) {
	for _, pair := range [][2]string{
		{"Alt+ArrowUp", "alt+up"}, {"Alt+ArrowDown", "alt+down"},
		{"Alt+ArrowLeft", "alt+left"}, {"Alt+ArrowRight", "alt+right"},
		{"Control+Esc", "control+escape"},
	} {
		t.Run(pair[0], func(t *testing.T) {
			app, keys, model := newHotKeyTestApp(t, nsgotest.HotKeyUnsupported(pair[1]))
			if err := runSettingsWorker(t, app, func() error {
				return model.Apply("shortcuts.openClipboard", pair[0])
			}); err == nil {
				t.Fatal("stored key did not reach the configured NSGo key")
			}
			if got := keys.store.Snapshot().Shortcuts.OpenClipboard.Keys; got != "Alt+C" {
				t.Fatalf("unsupported shortcut did not roll back: %q", got)
			}
		})
	}
}

func TestHotKeyRegistrationSupersedesPendingRequest(t *testing.T) {
	app, keys, _ := newHotKeyTestApp(t)
	first := make(chan error, 1)
	second := make(chan error, 1)
	app.Post(func() {
		keys.register(&hotKeyRequest{ctx: keys.ctx, done: func(err error) { first <- err }})
		keys.register(&hotKeyRequest{ctx: keys.ctx, done: func(err error) { second <- err }})
	})
	app.Settle()
	if err := <-first; !errors.Is(err, context.Canceled) {
		t.Fatalf("superseded request = %v", err)
	}
	if err := <-second; err != nil {
		t.Fatalf("newest request = %v", err)
	}
}

func TestHotKeyRegistrationCancellationReleasesPendingOwner(t *testing.T) {
	app, keys, _ := newHotKeyTestApp(t)
	ctx, cancel := context.WithCancel(keys.ctx)
	done := make(chan error, 1)
	app.Post(func() {
		keys.register(&hotKeyRequest{ctx: ctx, done: func(err error) { done <- err }})
		cancel()
	})
	app.Settle()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled registration = %v", err)
	}
	if keys.owner != nil || keys.pending != nil {
		t.Fatal("canceled registration retained resources")
	}
}

func TestHotKeyRegistrationExpiredWorkerDoesNotReplaceActiveBindings(t *testing.T) {
	app, keys, _ := newHotKeyTestApp(t)
	before := keys.owner
	ctx, cancel := context.WithTimeout(keys.ctx, 10*time.Millisecond)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- keys.reloadContext(ctx, "") }()
	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expired worker = %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("worker waited forever for the graph")
	}
	app.Settle()
	if keys.owner != before || keys.pending != nil {
		t.Fatal("expired queued work replaced a live registration")
	}
}

func TestHotKeyRegistrationShutdownSettlesPendingAndStopsNewWorkers(t *testing.T) {
	app, keys, _ := newHotKeyTestApp(t)
	done := make(chan error, 1)
	app.Post(func() {
		keys.register(&hotKeyRequest{ctx: keys.ctx, done: func(err error) { done <- err }})
		keys.app.Dispose()
	})
	app.Settle()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("shutdown request = %v", err)
	}
	if err := keys.reload(); !errors.Is(err, context.Canceled) {
		t.Fatalf("registration after shutdown = %v", err)
	}
	if keys.owner != nil || keys.pending != nil {
		t.Fatal("shutdown retained a registration")
	}
}

func TestHotKeyActionResourcesOutliveRegistration(t *testing.T) {
	app, keys, _ := newHotKeyTestApp(t)
	cleaned := false
	app.Post(func() {
		owner := keys.owner
		owner.Run(keys.action(owner, func() {
			keys.app.Cleanup(func() { cleaned = true })
		}))
		keys.suspend(true)
	})
	app.Settle()
	if cleaned {
		t.Fatal("pausing the shortcut disposed resources its action created for the app")
	}
	app.Post(func() { keys.app.Dispose() })
	app.Settle()
	if !cleaned {
		t.Fatal("action resources did not belong to the app lifecycle")
	}
}
