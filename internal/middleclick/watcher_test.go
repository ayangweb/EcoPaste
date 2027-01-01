package middleclick

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestWatcherInstallsHookOnlyWhileEnabled(t *testing.T) {
	var enabled atomic.Bool
	var clicks atomic.Int32
	var once sync.Once
	var watcher *Watcher
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		once.Do(func() {
			watcher = New(
				func() bool { return enabled.Load() },
				func() { clicks.Add(1) },
			)
			watcher.Attach(cx)
		})
		return core.View{TestID: "root"}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, CanWatchPointer: true}))

	if watcher.Enabled() || app.WatchingPointer() {
		t.Fatal("pointer hook installed while the feature is disabled")
	}
	app.PointerEvent(core.PointerEvent{Kind: core.PointerDown, Button: core.MouseButtonMiddle, Clicks: 1})
	app.Settle()
	if got := clicks.Load(); got != 0 {
		t.Fatalf("disabled watcher saw %d clicks", got)
	}

	enabled.Store(true)
	watcher.Update()
	app.Settle()
	if !watcher.Enabled() || !app.WatchingPointer() {
		t.Fatal("pointer hook not installed after enabling")
	}

	app.PointerEvent(core.PointerEvent{Kind: core.PointerDown, Button: core.MouseButtonMiddle, Clicks: 1})
	app.PointerEvent(core.PointerEvent{Kind: core.PointerDown, Button: core.MouseButtonLeft, Clicks: 1})
	app.PointerEvent(core.PointerEvent{Kind: core.PointerMove, Button: core.MouseButtonMiddle, Clicks: 1})
	app.PointerEvent(core.PointerEvent{Kind: core.PointerDown, Button: core.MouseButtonMiddle, Clicks: 0})
	app.Settle()
	if got := clicks.Load(); got != 1 {
		t.Fatalf("middle click count = %d, want 1", got)
	}

	enabled.Store(false)
	watcher.Update()
	app.Settle()
	if watcher.Enabled() || app.WatchingPointer() {
		t.Fatal("pointer hook still installed after disabling")
	}
	app.PointerEvent(core.PointerEvent{Kind: core.PointerDown, Button: core.MouseButtonMiddle, Clicks: 1})
	app.Settle()
	if got := clicks.Load(); got != 1 {
		t.Fatalf("disabled watcher received another click: count = %d", got)
	}
}

func TestWatcherSkipsUnsupportedPointerWatch(t *testing.T) {
	var enabled atomic.Bool
	enabled.Store(true)
	var watcher *Watcher
	var once sync.Once
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		once.Do(func() {
			watcher = New(func() bool { return enabled.Load() }, func() {
				t.Error("unsupported platform dispatched a click")
			})
			watcher.Attach(cx)
		})
		return core.View{TestID: "root"}
	}, nsgotest.Environment(core.Environment{OS: core.OSLinux, CanWatchPointer: false}))

	if watcher.Enabled() || app.WatchingPointer() {
		t.Fatal("pointer hook installed where global pointer watching is unsupported")
	}
	watcher.Update()
	app.Settle()
	if watcher.Enabled() || app.WatchingPointer() {
		t.Fatal("pointer hook installed after update where global pointer watching is unsupported")
	}
}
