//go:build darwin

package macos

import (
	"strings"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/core"
)

// panelInteraction collects native facts only. Shortcut ownership is decided
// by the same pure policy used by the other desktop platforms.
func (p *Panel) panelInteraction(window objc.ID, key string) (shortcut.Interaction, objc.ID) {
	ctx := shortcut.Interaction{EditingKey: core.EditsText(key)}
	owner := send[objc.ID](p.view, sel("window"))
	if owner == 0 || window == 0 || !send[bool](owner, sel("isVisible")) ||
		!send[bool](window, sel("isVisible")) || !send[bool](window, sel("isKeyWindow")) {
		return ctx, 0
	}
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	if send[objc.ID](app, sel("modalWindow")) != 0 || activeFilePanel != 0 ||
		send[objc.ID](owner, sel("attachedSheet")) != 0 || len(nativeInteractions.menus) != 0 {
		return ctx, 0
	}
	preview := p.previewing && !p.previewClosing && !p.previewAnchorHide
	allowedPopover := objc.ID(0)
	previewWindow := objc.ID(0)
	if preview && p.previewPopover != 0 && send[bool](p.previewPopover, sel("isShown")) {
		allowedPopover = p.previewPopover
		previewWindow = send[objc.ID](p.preview, sel("window"))
	}
	if interactionPopoverBlocks(owner, allowedPopover) ||
		(window != owner && window != previewWindow) {
		return ctx, 0
	}
	if send[objc.ID](window, sel("attachedSheet")) != 0 {
		return ctx, 0
	}
	responder := send[objc.ID](window, sel("firstResponder"))
	ctx.Composing = nativeHasMarkedText(responder)
	ctx.TextSelected = nativeTextSelected(responder)
	if p.searchOwnsResponder(responder) {
		ctx.Target = shortcut.TargetSearch
		ctx.SearchEmpty = p.searchText() == ""
		return ctx, responder
	}
	if preview {
		if responder == p.previewText || responder == p.preview || responder == p.table ||
			responder == owner || responder == previewWindow {
			ctx.Target = shortcut.TargetPreview
			return ctx, responder
		}
		return ctx, 0
	}
	if responder == p.table || responder == p.view || responder == owner {
		ctx.Target = shortcut.TargetList
		return ctx, responder
	}
	if nativeShortcutControl(responder) {
		ctx.Target = shortcut.TargetControl
		ctx.ControlUsesKey = nativeControlUsesKey(responder, key)
	}
	return ctx, responder
}

func nativeShortcutControl(control objc.ID) bool {
	for _, name := range []string{"NSButton", "NSSwitch", "NSPopUpButton", "NSSlider", "NSStepper", "NSSegmentedControl"} {
		if nativeIsKind(control, name) {
			return true
		}
	}
	return false
}

func (p *Panel) searchText() string {
	if p.search == 0 {
		return ""
	}
	return goString(p.search.Send(sel("stringValue")))
}

func (p *Panel) searchOwnsResponder(responder objc.ID) bool {
	if p.search == 0 || responder == 0 {
		return false
	}
	return responder == p.search || responder == send[objc.ID](p.search, sel("currentEditor"))
}

func nativeControlUsesKey(control objc.ID, key string) bool {
	if key == "tab" || key == "shift+tab" {
		return true
	}
	if strings.Contains(key, "+") {
		return false
	}
	if (nativeIsKind(control, "NSButton") || nativeIsKind(control, "NSSwitch")) && (key == "enter" || key == "space") {
		return true
	}
	if nativeIsKind(control, "NSPopUpButton") || nativeIsKind(control, "NSSlider") ||
		nativeIsKind(control, "NSStepper") || nativeIsKind(control, "NSSegmentedControl") {
		switch key {
		case "enter", "space", "left", "right", "up", "down", "home", "end", "pageup", "pagedown":
			return true
		}
	}
	return false
}

func (p *Panel) handlePanelKeyEvent(event objc.ID) bool {
	if dispatchPopoverKey(send[objc.ID](p.view, sel("window")), event) {
		return true
	}
	key := send[uint16](event, sel("keyCode"))
	flags := uint64(send[uint](event, sel("modifierFlags")))
	normalized := core.NormalizeShortcut(shortcut.NSGoKey(shortcutEventName(key, flags)), true)
	ctx, responder := p.panelInteraction(send[objc.ID](event, sel("window")), normalized)
	row := p.selectedRow()
	if row.ID == "" {
		if index := p.activeIndex(); index >= 0 {
			row = p.rows[index]
		}
	}
	action, handled := historyKeyActionWith(p.shortcuts, key, flags, row)
	if p.previewing {
		action, handled = previewKeyActionWith(p.shortcuts, key, flags, row)
	}
	route := shortcut.ResolveInteraction(ctx, panelShortcutForAction(action), normalized, "meta")
	switch route {
	case shortcut.RouteComponent:
		return false
	case shortcut.RouteSelection:
		copyNativeSelection(responder, panelShortcutForAction(action) == shortcut.CopyPlain)
		return true
	}
	repeat := send[bool](event, sel("isARepeat"))
	if ctx.Target != shortcut.TargetPreview && p.selectionKey(key, flags, repeat) {
		return true
	}
	if panelShortcutMatchesAction(p.shortcuts, shortcut.ShortcutHelp, key, flags) {
		if !repeat {
			p.toggleShortcutHelp()
		}
		return true
	}
	if panelShortcutMatchesAction(p.shortcuts, shortcut.PasteNth, key, flags) {
		if !repeat {
			p.handlePasteNth(key)
		}
		return true
	}
	if !handled {
		return false
	}
	if p.previewing {
		return p.runPreviewAction(action, key, repeat, row)
	}
	return p.runPanelAction(action, row, repeat)
}

func panelShortcutForAction(action string) shortcut.Action {
	switch action {
	case "activate":
		return shortcut.Paste
	case "editText":
		return shortcut.Edit
	case "editNote":
		return shortcut.Note
	case "toggleFavorite":
		return shortcut.Favorite
	case "togglePinned":
		return shortcut.Pin
	case "hide":
		return shortcut.Close
	case "previousRow":
		return shortcut.MoveUp
	case "nextRow":
		return shortcut.MoveDown
	case "firstRow":
		return shortcut.JumpFirst
	case "lastRow":
		return shortcut.JumpLast
	case "pageUp":
		return shortcut.PageUp
	case "pageDown":
		return shortcut.PageDown
	case "previousCollection":
		return shortcut.PreviousCollection
	case "nextCollection":
		return shortcut.NextCollection
	}
	return shortcut.Action(action)
}

// AppKit's Edit menu can send copy:/paste: without going through keyDown:.
func (p *Panel) panelNativeCommandAllowed(action shortcut.Action) bool {
	ctx, _ := p.panelInteraction(send[objc.ID](p.view, sel("window")), "")
	if ctx.Target != shortcut.TargetList || ctx.Composing {
		return false
	}
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	event := send[objc.ID](app, sel("currentEvent"))
	if event == 0 || send[uint64](event, sel("type")) != 10 {
		return true
	}
	key := send[uint16](event, sel("keyCode"))
	flags := uint64(send[uint](event, sel("modifierFlags")))
	if !commandShortcut(flags) || (action == shortcut.Copy && key != keyC) ||
		(action == shortcut.Paste && key != keyV) {
		return true
	}
	// Menu roles still advertise their standard keys after a binding is
	// changed or disabled. A declined key must not re-enter through copy:.
	return panelShortcutMatchesAction(p.shortcuts, action, key, flags)
}

func (p *Panel) cancelPanelFromResponder(view objc.ID) {
	app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
	event := send[objc.ID](app, sel("currentEvent"))
	if event != 0 && send[uint64](event, sel("type")) == 10 &&
		userModifiers(uint64(send[uint](event, sel("modifierFlags")))) != 0 {
		// AppKit can translate Shift+Escape into cancelOperation: after the
		// shortcut router yields to an editor. Preserve the original chord.
		return
	}
	ctx, _ := p.panelInteraction(send[objc.ID](view, sel("window")), "escape")
	if shortcut.ResolveInteraction(ctx, shortcut.Close, "escape", "meta") != shortcut.RoutePanel {
		return
	}
	if p.previewing {
		p.cx.Emit("hidePreview", nil)
		return
	}
	if p.multi.Active() {
		p.endSelection()
		return
	}
	if p.shortcuts.CloseEnabled {
		p.cx.Emit("hide", nil)
	}
}
