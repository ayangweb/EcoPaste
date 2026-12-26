//go:build darwin

package macos

import (
	"sync"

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

// alertWindowLevel keeps modal alerts above the clipboard panel
// (NSStatusWindowLevel) and the settings window.
const alertWindowLevel int64 = 1000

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
// NSAlert's -runModal resets the alert window level to
// NSModalPanelWindowLevel when the modal session starts. Because that happens
// after the window is ordered front, the alert would otherwise be composited
// behind the floating clipboard panel until something raised it again.
// Observing the window's level restores the anchored level and origin
// synchronously inside the reset, before the first frame is drawn, while
// -runModal keeps AppKit's own modal event loop and responder handling.
func runAlertModal(alert, window objc.ID, reapply alertPlacement) int64 {
	if reapply == nil {
		return send[int64](alert, sel("runModal"))
	}
	stopObserving := observeAlertLevel(window, reapply)
	defer stopObserving()
	response := send[int64](alert, sel("runModal"))
	window.Send(sel("orderOut:"), objc.ID(0))
	return response
}

// alertLevelObserver watches an alert window while its modal session runs and
// restores the anchored presentation whenever AppKit changes the level.
type alertLevelObserver struct {
	place     alertPlacement
	restoring bool
}

var (
	alertObserverOnce  sync.Once
	alertObserverClass objc.Class
	alertObservers     = map[objc.ID]*alertLevelObserver{}
)

func registerAlertObserver() {
	alertObserverOnce.Do(func() {
		cls, err := objc.RegisterClass("EcoPasteAlertLevelObserver", class("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: sel("observeValueForKeyPath:ofObject:change:context:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID, object objc.ID, _ objc.ID, _ uintptr) {
				observer := alertObservers[self]
				if observer == nil || observer.restoring || object == 0 {
					return
				}
				if send[int64](object, sel("level")) == alertWindowLevel {
					return
				}
				observer.restoring = true
				object.Send(sel("setLevel:"), alertWindowLevel)
				observer.place(object)
				observer.restoring = false
			}},
		})
		if err != nil {
			panic(err)
		}
		alertObserverClass = cls
	})
}

// observeAlertLevel restores window's anchored level and origin whenever
// AppKit changes its level, and returns a function that stops observing.
func observeAlertLevel(window objc.ID, place alertPlacement) func() {
	registerAlertObserver()
	target := objc.ID(alertObserverClass).Send(sel("new"))
	alertObservers[target] = &alertLevelObserver{place: place}
	window.Send(sel("addObserver:forKeyPath:options:context:"), target, nsString("level"), uint64(1), uintptr(0))
	return func() {
		window.Send(sel("removeObserver:forKeyPath:"), target, nsString("level"))
		delete(alertObservers, target)
		target.Send(sel("release"))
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
