package desktopui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// testWaitTimeout bounds every condition wait in the desktop UI tests.
const testWaitTimeout = 2 * time.Second

// asyncNoCallGrace is the observation window for the few assertions that an
// asynchronous copy or paste did not start. Those calls run on their own
// goroutines, so there is no completion event to wait for when the expected
// result is "nothing happened"; all positive waits use a condition instead.
const asyncNoCallGrace = 20 * time.Millisecond

// waitFor pumps the app loop (posted callbacks, timers, frames and background
// goroutines) until cond holds. Use this instead of polling a model from the
// test goroutine: a blocked test goroutine cannot run the app loop, so work it
// is waiting for never gets a chance to complete.
func waitFor(t *testing.T, app *nsgotest.App, cond func() bool) {
	t.Helper()
	app.WaitUntil(testWaitTimeout, cond)
}

// waitEvent returns the next value from a channel that a callback or
// background goroutine writes to, pumping the app loop while waiting.
func waitEvent[T any](t *testing.T, app *nsgotest.App, ch <-chan T) T {
	t.Helper()
	var value T
	app.WaitUntil(testWaitTimeout, func() bool {
		select {
		case value = <-ch:
			return true
		default:
			return false
		}
	})
	return value
}

// requireNoEvent asserts that a synchronous callback did not emit a value.
// The app loop is settled first so any work queued by the last interaction has
// run. Do not use it for asynchronous model calls; use
// requireNoHistoryCalls for those.
func requireNoEvent[T any](t *testing.T, app *nsgotest.App, ch <-chan T, what string) {
	t.Helper()
	app.Settle()
	select {
	case value := <-ch:
		t.Fatalf("%s: unexpected event %+v", what, value)
	default:
	}
}

// requireNoHistoryCalls observes the fake history briefly after an interaction
// that must not start a copy or paste. Model copy and paste calls run on
// detached goroutines, so a negative assertion has no completion signal to
// wait for; this is the only place tests wait on real time for a result.
func requireNoHistoryCalls(t *testing.T, app *nsgotest.App, history *fakeHistory, what string) {
	t.Helper()
	beforeCopy, beforePaste := countCalls(history)
	deadline := time.Now().Add(asyncNoCallGrace)
	for {
		app.Settle()
		if copies, pastes := countCalls(history); copies != beforeCopy || pastes != beforePaste {
			t.Fatalf("%s: copy calls %d -> %d, paste calls %d -> %d", what, beforeCopy, copies, beforePaste, pastes)
		}
		if !time.Now().Before(deadline) {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

// waitHistory drives the app loop until check accepts the fake history state.
func waitHistory(t *testing.T, app *nsgotest.App, history *fakeHistory, check func(*fakeHistory) bool) {
	t.Helper()
	app.WaitUntil(testWaitTimeout, func() bool {
		history.mu.Lock()
		defer history.mu.Unlock()
		return check(history)
	})
}

func waitForCopy(t *testing.T, app *nsgotest.App, history *fakeHistory, wantID string, wantPlain *bool) {
	t.Helper()
	waitHistory(t, app, history, func(h *fakeHistory) bool {
		return h.copiedID == wantID && (wantPlain == nil || h.copyPlain == *wantPlain)
	})
}

func waitForPaste(t *testing.T, app *nsgotest.App, history *fakeHistory, wantID string) {
	t.Helper()
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.pastedID == wantID })
}

func waitForCopyResult(t *testing.T, app *nsgotest.App, history *fakeHistory, check func() bool) {
	t.Helper()
	waitHistory(t, app, history, func(*fakeHistory) bool { return check() })
}

func waitPreviewed(t *testing.T, app *nsgotest.App, history *fakeHistory, wantID string) {
	t.Helper()
	waitHistory(t, app, history, func(h *fakeHistory) bool { return h.previewedID == wantID })
}

// waitForEntered waits until the view's enter transition has settled. Presses
// issued mid-transition use animated geometry that may still differ from the
// final layout.
func waitForEntered(t *testing.T, app *nsgotest.App, selector string) {
	t.Helper()
	app.WaitUntil(testWaitTimeout, func() bool {
		if len(app.Query(selector)) != 1 {
			return false
		}
		style := app.Animated(selector)
		return style.Opacity == 1 && style.Transform == (core.Transform{})
	})
}

// settleUpdateChannel sends a second notification and waits for the consumer
// to receive it. The consumer receives the second only after it has queued the
// app post for the first, so a following Settle deterministically runs the
// pending update work without a real-time grace period.
func settleUpdateChannel(t *testing.T, app *nsgotest.App, updates chan<- struct{}) {
	t.Helper()
	updates <- struct{}{}
	waitFor(t, app, func() bool { return len(updates) == 0 })
	app.Settle()
}
