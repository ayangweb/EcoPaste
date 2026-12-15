//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

// ClearHistoryChoice is the result of the clear-history dialog.
type ClearHistoryChoice int

const (
	ClearHistoryCancel ClearHistoryChoice = iota
	ClearHistoryKeepProtected
	ClearHistoryAll
)

// newAlert builds a modal alert with the given message and ordered buttons.
// The caller owns the returned alert and must release it.
func newAlert(title, text string, buttons ...string) objc.ID {
	alert := objc.ID(class("NSAlert")).Send(sel("new"))
	alert.Send(sel("setMessageText:"), nsString(title))
	alert.Send(sel("setInformativeText:"), nsString(text))
	for _, button := range buttons {
		alert.Send(sel("addButtonWithTitle:"), nsString(button))
	}
	return alert
}

// presentPanelAlert opens an alert above the clipboard panel: laid out, then
// centered on the panel's frame and raised over the panel's floating window
// level. AppKit resets the level when the modal session starts, so the alert
// is raised again once it is on screen. Callers keep suppressPanelBlur set
// for the whole modal session so the panel stays visible while the alert owns
// key focus.
func presentPanelAlert(alert objc.ID) objc.ID {
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	app.Send(sel("activateIgnoringOtherApps:"), true)
	window := send[objc.ID](alert, sel("window"))
	// Layout sizes the window; without it the frame is still the empty
	// default and the alert cannot be centered on the panel.
	if send[bool](alert, sel("respondsToSelector:"), sel("layout")) {
		alert.Send(sel("layout"))
	}
	window.Send(sel("setLevel:"), int64(1000))
	placeDialogOverPanel(window)
	window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	elevateDialogAfterModalStarts(window)
	return window
}

// restorePanelFocus hands key focus back to the visible panel after a dialog
// closes, so search and list navigation keep working without another click.
// A hidden panel is left alone: the dialog may have been opened elsewhere.
func restorePanelFocus() {
	for _, p := range panelsByView {
		window := p.view.Send(sel("window"))
		if window == 0 || !send[bool](window, sel("isVisible")) {
			continue
		}
		window.Send(sel("makeKeyWindow"))
		window.Send(sel("makeFirstResponder:"), p.search)
		return
	}
}

// ConfirmClearHistory asks how much history to delete. The protected
// option keeps favorites and pinned items.
func ConfirmClearHistory() ClearHistoryChoice {
	choice := ClearHistoryCancel
	onMain(func() {
		// The alert takes key focus; without this the panel would treat the
		// resign as a blur and hide under the dialog the user is answering.
		suppressPanelBlur.Store(true)
		defer suppressPanelBlur.Store(false)

		alert := newAlert(i18n.T(i18n.ClearHistoryTitle), i18n.T(i18n.ClearHistoryBody),
			i18n.T(i18n.CommonCancel), i18n.T(i18n.ClearHistoryProtected), i18n.T(i18n.ClearHistoryAll))
		defer alert.Send(sel("release"))
		presentPanelAlert(alert)
		switch alert.Send(sel("runModal")) {
		case 1001:
			choice = ClearHistoryKeepProtected
		case 1002:
			choice = ClearHistoryAll
		}
		restorePanelFocus()
	})
	return choice
}

// Confirm asks before an action that changes local data.
func Confirm(title, text, confirmTitle string) bool {
	confirmed := false
	onMain(func() {
		alert := newAlert(title, text, i18n.T(i18n.CommonCancel), confirmTitle)
		defer alert.Send(sel("release"))
		confirmed = alert.Send(sel("runModal")) == 1001
	})
	return confirmed
}
