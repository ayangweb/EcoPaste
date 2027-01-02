//go:build darwin

package macos

import (
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

const (
	eventRightMouseDown = 3
	eventOtherMouseDown = 25

	// eventMaskOutsideClick matches mouse-down events in other applications
	// (left, right and other buttons). A global monitor needs no Accessibility
	// permission and never fires for clicks inside EcoPaste's own windows,
	// popovers, menus or status bar button.
	eventMaskOutsideClick = uint64(1<<eventLeftMouseDown | 1<<eventRightMouseDown | 1<<eventOtherMouseDown)
)

func registerPanelObserverClass() error {
	var err error
	observerClass, err = objc.RegisterClass("EcoPastePanelObserver", class("NSObject"), nil, nil, panelObserverMethods())
	return err
}

func panelObserverMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("windowBecameKey:"), Fn: panelWindowBecameKey},
		{Cmd: sel("windowResignedKey:"), Fn: panelWindowResignedKey},
		{Cmd: sel("windowDidOrderOffScreen:"), Fn: panelWindowDidOrderOffScreen},
		{Cmd: sel("windowDidOrderOnScreen:"), Fn: panelWindowDidOrderOnScreen},
		{Cmd: sel("searchTextChanged:"), Fn: panelSearchTextChanged},
		{Cmd: sel("scrollBoundsChanged:"), Fn: panelScrollBoundsChanged},
	}
}

// panelForWindow returns the panel observing the notification when its
// window is the one named by the notification.
func panelForWindow(self, note objc.ID) (*Panel, objc.ID) {
	p := panelsByObserver[self]
	if p == nil {
		return nil, 0
	}
	window := p.view.Send(sel("window"))
	if window == 0 || window != send[objc.ID](note, sel("object")) {
		return nil, 0
	}
	return p, window
}

func panelWindowBecameKey(self objc.ID, _ objc.SEL, note objc.ID) {
	p, window := panelForWindow(self, note)
	if p == nil {
		return
	}
	if send[bool](window, sel("isVisible")) {
		p.startOutsideClickMonitor()
	}
	// An open popover owns keyboard focus. On the first summon the app becomes
	// active and this panel-key notification can arrive after the popover opened;
	// moving first responder back to the list would steal the caret from the
	// popover. Keep the popover focused instead: the guarded focus helper re-keys
	// the popover window and focuses its input if that is still pending.
	if p.editPopoverActive() {
		p.focusEditArea()
		return
	}
	if p.notePopoverActive() {
		p.focusNoteArea()
		return
	}
	if p.groupPopoverActive() {
		p.focusGroupInput()
		return
	}
	if p.previewing || (p.shortcutPopover != 0 && send[bool](p.shortcutPopover, sel("isShown"))) {
		return
	}
	// The search field always takes focus when the panel opens, so typing
	// filters immediately; with an empty query, arrows navigate the list and
	// collections without taking AppKit's field editor away from the search.
	window.Send(sel("makeFirstResponder:"), p.search)
}

func (p *Panel) canBlurHide() bool {
	return !suppressPanelBlur.Load() && !p.pinned && !p.dragging && !p.previewing &&
		!p.groupPopoverActive() && !p.notePopoverActive() && !p.editPopoverActive()
}

func (p *Panel) emitBlurHide() {
	p.stopOutsideClickMonitor()
	syncNavVisibility(p)
	if p.cx != nil {
		p.cx.Emit("blurHide", nil)
	}
}

func panelWindowResignedKey(self objc.ID, _ objc.SEL, note objc.ID) {
	p := panelsByObserver[self]
	if p == nil || !p.canBlurHide() {
		return
	}
	p, window := panelForWindow(self, note)
	if p == nil || !send[bool](window, sel("isVisible")) {
		return
	}
	p.emitBlurHide()
}

// startOutsideClickMonitor watches mouse-down events in other applications
// while the panel is visible. Showing a non-activating panel leaves the
// frontmost app unchanged, so clicking or right-clicking back into that app,
// the desktop or another Space never delivers NSWindowDidResignKeyNotification.
func (p *Panel) startOutsideClickMonitor() {
	if p.outsideMonitor != 0 {
		return
	}
	// Defer handling onto the next main-queue turn so hiding the panel and
	// removing this monitor never releases the block while it is running.
	handler := apple.NewBlock(func(_ objc.Block, _ objc.ID) {
		apple.OnMain(p.handleOutsideClick)
	})
	monitor := objc.ID(class("NSEvent")).Send(
		sel("addGlobalMonitorForEventsMatchingMask:handler:"),
		eventMaskOutsideClick, objc.ID(handler))
	handler.Release()
	if monitor != 0 {
		p.outsideMonitor = monitor.Send(sel("retain"))
	}
}

func (p *Panel) stopOutsideClickMonitor() {
	if p.outsideMonitor == 0 {
		return
	}
	objc.ID(class("NSEvent")).Send(sel("removeMonitor:"), p.outsideMonitor)
	p.outsideMonitor.Send(sel("release"))
	p.outsideMonitor = 0
}

func (p *Panel) handleOutsideClick() {
	if p.outsideMonitor == 0 || panelsByView[p.view] != p {
		return
	}
	window := p.view.Send(sel("window"))
	if window == 0 || !send[bool](window, sel("isVisible")) {
		p.stopOutsideClickMonitor()
		return
	}
	if !p.canBlurHide() {
		return
	}
	p.emitBlurHide()
}

func panelWindowDidOrderOffScreen(self objc.ID, _ objc.SEL, note objc.ID) {
	p, _ := panelForWindow(self, note)
	if p == nil {
		return
	}
	p.stopOutsideClickMonitor()
	p.cancelInteractions()
	if p.shortcutPopover != 0 &&
		send[bool](p.shortcutPopover, sel("isShown")) {
		p.shortcutPopover.Send(sel("close"))
	}
	if p.groupPopoverActive() {
		p.groupClosing = true
		p.groupPopover.Send(sel("close"))
	}
	if p.notePopoverActive() {
		p.noteClosing = true
		p.notePopover.Send(sel("close"))
	}
	if p.editPopoverActive() {
		p.editClosing = true
		p.editPopover.Send(sel("close"))
	}
}

func (p *Panel) cancelInteractions() {
	p.cancelMoveGroupMenu()
	p.endSelection()
	cancelPendingClick(p.table)
	p.pendingClick = ""
	endPanelDrag(p)
	p.hideHover()
	p.settleRowReveals()
}

func panelWindowDidOrderOnScreen(self objc.ID, _ objc.SEL, note objc.ID) {
	p, _ := panelForWindow(self, note)
	if p == nil {
		return
	}
	applyPlacement(p)
	syncNavVisibility(p)
	p.startOutsideClickMonitor()
	animateIn(p.view, panelFadeDuration)
}

func panelSearchTextChanged(_ objc.ID, _ objc.SEL, note objc.ID) {
	panelApplySearch(send[objc.ID](note, sel("object")))
}

// panelScrollBoundsChanged reacts to the clip view scrolling: it keeps the
// hovered-row highlight on the row under the pointer and asks for the next page
// when the bottom nears the loaded rows.
func panelScrollBoundsChanged(self objc.ID, _ objc.SEL, _ objc.ID) {
	p := panelsByObserver[self]
	if p == nil || p.rowRevealLayout {
		return
	}
	p.refreshHoverFromMouse()
	p.showPreviewAtSelection()
	p.checkLoadMore()
}
