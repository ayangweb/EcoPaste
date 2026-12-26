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

// layoutAlert measures the alert's window so its final size is known before
// placement. Without it the frame is still the empty default and the alert
// cannot be centered on its anchor window.
func layoutAlert(alert objc.ID) {
	if send[bool](alert, sel("respondsToSelector:"), sel("layout")) {
		alert.Send(sel("layout"))
	}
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
	layoutAlert(alert)
	window.Send(sel("setLevel:"), int64(1000))
	placeDialogOverPanel(window)
	window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	elevateDialogAfterModalStarts(searchTarget, sel("elevateDialog:"), window)
	return window
}

// presentSettingsAlert opens an alert above the settings window with the same
// anchored presentation as panel alerts: laid out, centered on the settings
// window's frame and raised over the app's other windows. AppKit resets the
// level when the modal session starts, so the alert is raised and centered
// again once it is on screen. A zero anchor leaves the alert to AppKit's
// app-modal placement.
func presentSettingsAlert(alert, anchor objc.ID) objc.ID {
	window := send[objc.ID](alert, sel("window"))
	if anchor == 0 {
		return window
	}
	// The alert target lives on the settings target class so its modal
	// elevation timer always has a live target when the settings window
	// exists, even if the clipboard panel was never created.
	registerSettingsOnce.Do(registerSettingsTargets)
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	app.Send(sel("activateIgnoringOtherApps:"), true)
	layoutAlert(alert)
	window.Send(sel("setLevel:"), int64(1000))
	centerDialogOverWindow(window, anchor)
	window.Send(sel("makeKeyAndOrderFront:"), objc.ID(0))
	elevateDialogAfterModalStarts(settingsTarget, sel("elevateSettingsDialog:"), window)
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

// runPanelAlert runs alert modally above the clipboard panel and returns the
// clicked button response. The panel stays visible while the alert owns key
// focus and gets focus back once the alert closes.
func runPanelAlert(alert objc.ID) int64 {
	// The alert takes key focus; without this the panel would treat the
	// resign as a blur and hide under the dialog the user is answering.
	suppressPanelBlur.Store(true)
	defer suppressPanelBlur.Store(false)

	presentPanelAlert(alert)
	response := send[int64](alert, sel("runModal"))
	restorePanelFocus()
	return response
}

// runSettingsAlert runs alert modally centered above the visible settings
// window and returns the clicked button response, handing key focus back to
// the settings window after the alert closes. Without a visible settings
// window the alert keeps AppKit's default app-modal placement.
func runSettingsAlert(alert objc.ID) int64 {
	anchor := visibleSettingsWindow()
	if anchor == 0 {
		return send[int64](alert, sel("runModal"))
	}
	presentSettingsAlert(alert, anchor)
	response := send[int64](alert, sel("runModal"))
	anchor.Send(sel("makeKeyWindow"))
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
