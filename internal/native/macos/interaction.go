//go:build darwin

package macos

import (
	"sync"

	"github.com/ebitengine/purego/objc"
)

// AppKit owns focus and popup lifetimes. Observe those lifetimes once instead
// of asking every editor, picker and menu to suspend the history shortcuts.
type nativePopoverInteraction struct {
	owner objc.ID
	order uint64
	key   func(objc.ID) bool
}

var nativeInteractions = struct {
	once     sync.Once
	observer objc.ID
	popovers map[objc.ID]nativePopoverInteraction
	menus    map[objc.ID]struct{}
	order    uint64
}{popovers: make(map[objc.ID]nativePopoverInteraction), menus: make(map[objc.ID]struct{})}

func observeNativeInteractions() {
	nativeInteractions.once.Do(func() {
		observer, err := objc.RegisterClass("EcoPasteInteractionObserver", class("NSObject"), nil, nil, []objc.MethodDef{
			{Cmd: sel("popoverClosed:"), Fn: func(_ objc.ID, _ objc.SEL, note objc.ID) {
				popover := send[objc.ID](note, sel("object"))
				// A close delegate may already have reopened the same popover.
				if !send[bool](popover, sel("isShown")) {
					forgetInteractionPopover(popover)
				}
			}},
			{Cmd: sel("menuBeganTracking:"), Fn: func(_ objc.ID, _ objc.SEL, note objc.ID) {
				menu := send[objc.ID](note, sel("object"))
				if _, exists := nativeInteractions.menus[menu]; menu != 0 && !exists {
					nativeInteractions.menus[menu.Send(sel("retain"))] = struct{}{}
				}
			}},
			{Cmd: sel("menuEndedTracking:"), Fn: func(_ objc.ID, _ objc.SEL, note objc.ID) {
				menu := send[objc.ID](note, sel("object"))
				if _, exists := nativeInteractions.menus[menu]; exists {
					delete(nativeInteractions.menus, menu)
					menu.Send(sel("release"))
				}
			}},
		})
		if err != nil {
			panic(err)
		}
		nativeInteractions.observer = objc.ID(observer).Send(sel("new"))
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		for _, notification := range []struct{ name, action string }{
			{"NSPopoverDidCloseNotification", "popoverClosed:"},
			{"NSMenuDidBeginTrackingNotification", "menuBeganTracking:"},
			{"NSMenuDidEndTrackingNotification", "menuEndedTracking:"},
		} {
			center.Send(sel("addObserver:selector:name:object:"), nativeInteractions.observer,
				sel(notification.action), nsString(notification.name), objc.ID(0))
		}
	})
}

func registerInteractionPopover(popover, window objc.ID, key func(objc.ID) bool) {
	observeNativeInteractions()
	forgetInteractionPopover(popover)
	if popover == 0 || window == 0 {
		return
	}
	// Keep both native objects alive until didClose, including animations.
	nativeInteractions.order++
	nativeInteractions.popovers[popover.Send(sel("retain"))] = nativePopoverInteraction{
		owner: interactionRootWindow(window).Send(sel("retain")),
		order: nativeInteractions.order, key: key,
	}
}

func forgetInteractionPopover(popover objc.ID) {
	if scope, exists := nativeInteractions.popovers[popover]; exists {
		delete(nativeInteractions.popovers, popover)
		scope.owner.Send(sel("release"))
		popover.Send(sel("release"))
	}
}

func forgetInteractionPopoversForWindow(window objc.ID) {
	root := interactionRootWindow(window)
	for popover, scope := range nativeInteractions.popovers {
		if scope.owner == root {
			forgetInteractionPopover(popover)
		}
	}
}

func interactionRootWindow(window objc.ID) objc.ID {
	for window != 0 {
		parent := send[objc.ID](window, sel("parentWindow"))
		if parent == 0 {
			return window
		}
		window = parent
	}
	return 0
}

func interactionPopoverBlocks(window, allowed objc.ID) bool {
	root := interactionRootWindow(window)
	for popover, scope := range nativeInteractions.popovers {
		if scope.owner == root && popover != allowed {
			return true
		}
	}
	return false
}

func dispatchPopoverKey(owner, event objc.ID) bool {
	if owner == 0 || !send[bool](owner, sel("isVisible")) || len(nativeInteractions.menus) != 0 ||
		activeFilePanel != 0 || send[objc.ID](owner, sel("attachedSheet")) != 0 {
		return false
	}
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	if send[objc.ID](app, sel("modalWindow")) != 0 {
		return false
	}
	var top objc.ID
	var current nativePopoverInteraction
	root := interactionRootWindow(owner)
	for popover, scope := range nativeInteractions.popovers {
		if scope.owner == root && scope.order > current.order {
			top, current = popover, scope
		}
	}
	if top == 0 || current.key == nil {
		return false
	}
	window := send[objc.ID](event, sel("window"))
	content := send[objc.ID](top, sel("contentViewController"))
	popupWindow := send[objc.ID](send[objc.ID](content, sel("view")), sel("window"))
	if (window != owner && window != popupWindow) || !send[bool](window, sel("isKeyWindow")) ||
		!send[bool](window, sel("isVisible")) || send[objc.ID](window, sel("attachedSheet")) != 0 ||
		nativeHasMarkedText(send[objc.ID](window, sel("firstResponder"))) {
		return false
	}
	return current.key(event)
}

func nativeIsKind(object objc.ID, name string) bool {
	return object != 0 && send[bool](object, sel("isKindOfClass:"), objc.ID(class(name)))
}

func nativeHasMarkedText(responder objc.ID) bool {
	return responder != 0 && send[bool](responder, sel("respondsToSelector:"), sel("hasMarkedText")) &&
		send[bool](responder, sel("hasMarkedText"))
}

func nativeTextSelected(responder objc.ID) bool {
	return nativeIsKind(responder, "NSTextView") && send[NSRange](responder, sel("selectedRange")).Length > 0
}
