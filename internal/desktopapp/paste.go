//go:build windows || linux

package desktopapp

import (
	"context"
	"log/slog"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const panelPasteDelay = 120 * time.Millisecond

// pasteIntoForeground injects Ctrl+V once prepare has moved the panel out of
// the keystroke's way on the UI goroutine (hiding it, or suspending focus on a
// pinned panel). finish, when non-nil, runs on the UI goroutine after the
// injection attempt so the caller can restore a hidden panel or re-engage a
// pinned panel; sent reports whether the keystroke was delivered.
func pasteIntoForeground(ctx context.Context, app *core.Scope, prepare func() func(sent bool), pasted func()) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ready := make(chan struct{})
	var finish func(bool)
	app.Post(func() {
		if prepare != nil {
			finish = prepare()
		}
		close(ready)
	})
	select {
	case <-ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	timer := time.NewTimer(panelPasteDelay)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := sendPaste(); err != nil {
		slog.Error("paste into foreground app", "module", "desktopapp.clipboard", "error", err)
		if finish != nil {
			app.Post(func() { finish(false) })
		}
		return err
	}
	if finish != nil {
		app.Post(func() { finish(true) })
	}
	if pasted != nil {
		pasted()
	}
	return nil
}

// preparePanelPaste runs on the UI goroutine before a paste keystroke. An
// unpinned panel hides as before; a pinned panel stays visible and only
// suspends focus so the paste reaches the previous app. The returned finish
// re-shows a failed hidden panel or re-engages the pinned panel after the
// paste attempt.
func preparePanelPaste(pinned bool, hide, restore func(), release func() bool, resume func()) func(bool) {
	if pinned {
		if release == nil || !release() {
			return nil
		}
		return func(bool) {
			if resume != nil {
				resume()
			}
		}
	}
	if hide != nil {
		hide()
	}
	if restore == nil {
		return nil
	}
	return func(sent bool) {
		if !sent {
			restore()
		}
	}
}

// hideAndPaste hides the panel so the window manager returns focus to the
// previous application, then injects Ctrl+V after the focus transition
// settles. A failed injection restores the panel so the UI can show the reason
// instead of leaving the user without feedback.
func hideAndPaste(ctx context.Context, app *core.Scope, hide func(), restore func(), pasted func()) error {
	return pasteIntoForeground(ctx, app, func() func(bool) {
		return preparePanelPaste(false, hide, restore, nil, nil)
	}, pasted)
}
