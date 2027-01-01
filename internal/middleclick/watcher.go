// Package middleclick observes global mouse clicks outside the app's windows.
package middleclick

import (
	"sync"

	"github.com/nsgo-dev/nsgo/core"
)

// Watcher installs a global pointer hook only while enabled reports true and
// invokes onClick for a middle-button press outside the app's windows. Attach,
// sync and event callbacks run on the scope's goroutine; Update is safe to call
// from settings workers and posts the reconciliation to the scope.
type Watcher struct {
	mu      sync.Mutex
	cx      *core.Scope
	stop    func()
	enabled func() bool
	onClick func()
}

// New builds a watcher around the enabled state and click handler.
func New(enabled func() bool, onClick func()) *Watcher {
	return &Watcher{enabled: enabled, onClick: onClick}
}

// Attach binds the watcher to a running scope. Call it on the scope's
// goroutine.
func (w *Watcher) Attach(cx *core.Scope) {
	if w == nil {
		return
	}
	w.mu.Lock()
	w.cx = cx
	w.mu.Unlock()
	w.sync()
}

// Update requests a hook reconciliation for the current enabled state. It is a
// no-op before Attach and safe to call from any goroutine.
func (w *Watcher) Update() {
	if w == nil {
		return
	}
	w.mu.Lock()
	cx := w.cx
	w.mu.Unlock()
	if cx != nil {
		cx.Post(w.sync)
	}
}

// Enabled reports whether the hook is currently installed. It is mainly useful
// for tests and diagnostics.
func (w *Watcher) Enabled() bool {
	if w == nil {
		return false
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.stop != nil
}

func (w *Watcher) sync() {
	w.mu.Lock()
	cx := w.cx
	want := cx != nil && w.enabled != nil && w.enabled() && cx.CanWatchPointer()
	started := w.stop != nil
	if want == started {
		w.mu.Unlock()
		return
	}
	if want {
		w.stop = cx.WatchPointer(w.handle)
		w.mu.Unlock()
		return
	}
	stop := w.stop
	w.stop = nil
	w.mu.Unlock()
	stop()
}

func (w *Watcher) handle(ev core.PointerEvent) {
	if ev.Kind != core.PointerDown || ev.Button != core.MouseButtonMiddle || ev.Clicks <= 0 {
		return
	}
	w.mu.Lock()
	cx := w.cx
	enabled := w.enabled
	onClick := w.onClick
	stopped := w.stop == nil
	w.mu.Unlock()
	if cx == nil || stopped || onClick == nil || enabled == nil || !enabled() {
		return
	}
	onClick()
}
