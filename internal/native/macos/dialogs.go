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

const (
	// alertWindowLevel keeps modal alerts above the clipboard panel
	// (NSStatusWindowLevel) and the settings window.
	alertWindowLevel int64 = 1000
	// modalResponseContinue is NSModalResponseContinue: runModalSession keeps
	// pumping the modal loop while it returns this value.
	modalResponseContinue int64 = -1002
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

// layoutAlert measures the alert's window so its final size is known before
// placement. Without it the frame is still the empty default and the alert
// cannot be centered on its anchor window.
func layoutAlert(alert objc.ID) {
	if send[bool](alert, sel("respondsToSelector:"), sel("layout")) {
		alert.Send(sel("layout"))
	}
}

// alertPlacement applies the anchored presentation of an alert window: its
// window level and its origin above the source window.
type alertPlacement func(window objc.ID)

// presentAnchoredAlert activates the app, lays out alert, raises it over the
// source window, centers it with place and orders it front. The returned
// reapply restores that anchored presentation after the modal session starts.
func presentAnchoredAlert(alert objc.ID, place alertPlacement) (objc.ID, alertPlacement) {
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	app.Send(sel("activateIgnoringOtherApps:"), true)
	window := send[objc.ID](alert, sel("window"))
	layoutAlert(alert)
	reapply := func(window objc.ID) {
		window.Send(sel("setLevel:"), alertWindowLevel)
		place(window)
	}
	reapply(window)
	window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	return window, reapply
}

// presentPanelAlert opens an alert above the clipboard panel: laid out, then
// centered on the panel's frame and raised over the panel's floating window
// level. Callers keep suppressPanelBlur set for the whole modal session so
// the panel stays visible while the alert owns key focus.
func presentPanelAlert(alert objc.ID) (objc.ID, alertPlacement) {
	return presentAnchoredAlert(alert, placeDialogOverPanel)
}

// presentSettingsAlert opens an alert above the settings window with the same
// anchored presentation as panel alerts. A zero anchor leaves the alert to
// AppKit's app-modal placement.
func presentSettingsAlert(alert, anchor objc.ID) (objc.ID, alertPlacement) {
	if anchor == 0 {
		return send[objc.ID](alert, sel("window")), nil
	}
	return presentAnchoredAlert(alert, func(window objc.ID) {
		centerDialogOverWindow(window, anchor)
	})
}

// runAlertModal runs alert modally and returns the clicked button response.
// A nil reapply keeps AppKit's default app-modal presentation.
//
// NSAlert's -runModal and -[NSApplication runModalForWindow:] reset the alert
// window level to NSModalPanelWindowLevel when the modal session starts.
// Because that happens after the window is already ordered front, the alert
// would first be composited at the lower level (behind the floating clipboard
// panel) and only jump above it once a later timer raised it again. Starting
// the modal session directly lets reapply restore the anchored level and
// origin synchronously, in the same run-loop turn, so the first displayed
// frame already has the final level and position.
func runAlertModal(alert, window objc.ID, reapply alertPlacement) int64 {
	if reapply == nil {
		return send[int64](alert, sel("runModal"))
	}
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	session := send[objc.ID](app, sel("beginModalSessionForWindow:"), window)
	reapply(window)
	for {
		response := send[int64](app, sel("runModalSession:"), session)
		if response == modalResponseContinue {
			continue
		}
		app.Send(sel("endModalSession:"), session)
		window.Send(sel("orderOut:"), objc.ID(0))
		return response
	}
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

// runPanelAlert runs alert modally above the clipboard panel and returns the
// clicked button response. The panel stays visible while the alert owns key
// focus and gets focus back once the alert closes.
func runPanelAlert(alert objc.ID) int64 {
	// The alert takes key focus; without this the panel would treat the
	// resign as a blur and hide under the dialog the user is answering.
	suppressPanelBlur.Store(true)
	defer suppressPanelBlur.Store(false)

	window, reapply := presentPanelAlert(alert)
	response := runAlertModal(alert, window, reapply)
	restorePanelFocus()
	return response
}

// runSettingsAlert runs alert modally centered above the visible settings
// window and returns the clicked button response, handing key focus back to
// the settings window after the alert closes. Without a visible settings
// window the alert keeps AppKit's default app-modal placement.
func runSettingsAlert(alert objc.ID) int64 {
	anchor := visibleSettingsWindow()
	window, reapply := presentSettingsAlert(alert, anchor)
	response := runAlertModal(alert, window, reapply)
	if anchor != 0 {
		anchor.Send(sel("makeKeyWindow"))
	}
	return response
}

// ConfirmClearHistory asks how much history to delete. The protected
// option keeps favorites and pinned items.
func ConfirmClearHistory() ClearHistoryChoice {
	choice := ClearHistoryCancel
	onMain(func() {
		alert := newAlert(i18n.T(i18n.ClearHistoryTitle), i18n.T(i18n.ClearHistoryBody),
			i18n.T(i18n.CommonCancel), i18n.T(i18n.ClearHistoryProtected), i18n.T(i18n.ClearHistoryAll))
		defer alert.Send(sel("release"))
		switch runPanelAlert(alert) {
		case 1001:
			choice = ClearHistoryKeepProtected
		case 1002:
			choice = ClearHistoryAll
		}
	})
	return choice
}

// Confirm asks before an action that changes local data.
func Confirm(title, text, confirmTitle string) bool {
	confirmed := false
	onMain(func() {
		alert := newAlert(title, text, i18n.T(i18n.CommonCancel), confirmTitle)
		defer alert.Send(sel("release"))
		confirmed = runSettingsAlert(alert) == 1001
	})
	return confirmed
}
