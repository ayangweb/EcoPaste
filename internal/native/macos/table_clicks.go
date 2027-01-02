//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ayangweb/EcoPaste/internal/shortcut"
	"github.com/ebitengine/purego/objc"
)

func historyTableMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("copy:"), Fn: historyTableCopy},
		{Cmd: sel("paste:"), Fn: historyTablePaste},
		{Cmd: sel("rightMouseDown:"), Fn: historyTableRightMouseDown},
		{Cmd: sel("otherMouseDown:"), Fn: historyTableOtherMouseDown},
		{Cmd: sel("mouseDown:"), Fn: historyTableMouseDown},
		{Cmd: sel("activatePendingClick:"), Fn: historyTableActivatePendingClick},
		{Cmd: sel("keyDown:"), Fn: historyTableKeyDown},
		{Cmd: sel("menuNeedsUpdate:"), Fn: historyTableMenuNeedsUpdate},
		{Cmd: sel("drawContextMenuHighlightForRow:"), Fn: historyTableSuppressContextMenuHighlight},
	}
}

// historyTableSuppressContextMenuHighlight stops AppKit from outlining the
// right-clicked row while its menu is open. The list already shows the
// selected card, and the system outline spans the full row width, reading as
// a stray white frame from the window edge inward.
func historyTableSuppressContextMenuHighlight(objc.ID, objc.SEL, int64) {}

func historyTableCopy(self objc.ID, _ objc.SEL, _ objc.ID) {
	if p := panelsByTable[self]; p != nil && p.selection != "" && p.panelNativeCommandAllowed(shortcut.Copy) {
		if !p.batchAction("copy", false) {
			p.cx.Emit("copy", p.selection)
		}
	}
}

func historyTablePaste(self objc.ID, _ objc.SEL, _ objc.ID) {
	if p := panelsByTable[self]; p != nil && p.selection != "" && p.panelNativeCommandAllowed(shortcut.Paste) {
		if !p.batchAction("activate", false) {
			p.cx.Emit("activate", p.selection)
		}
	}
}

func historyTableRightMouseDown(self objc.ID, _ objc.SEL, event objc.ID) {
	if p := panelsByTable[self]; p != nil {
		row := historyRowAtEvent(self, event)
		if row >= 0 && row < len(p.rows) {
			if p.multi.Active() {
				p.addSelectionRow(row)
			} else if p.multi.Position(p.rows[row].ID) == 0 {
				p.selectRow(row)
			}
		}
	}
	sendSuper[objc.ID](self, historyTableClass, sel("rightMouseDown:"), event)
}

func historyTableOtherMouseDown(self objc.ID, _ objc.SEL, event objc.ID) {
	if button := send[int64](event, sel("buttonNumber")); button != 2 {
		sendSuper[objc.ID](self, historyTableClass, sel("otherMouseDown:"), event)
		return
	}
	p := panelsByTable[self]
	if p == nil {
		return
	}
	p.middleClickRow(historyRowAtEvent(self, event))
}

func historyTableMouseDown(self objc.ID, _ objc.SEL, event objc.ID) {
	left := send[int64](event, sel("buttonNumber")) == 0
	var row, clicks int
	if left {
		row = historyRowAtEvent(self, event)
		clicks = int(send[int64](event, sel("clickCount")))
	}
	p := panelsByTable[self]
	if left && row < 0 && p != nil && panelDragWindow(p, p.view.Send(sel("window")), nil) != 0 {
		return
	}
	if p != nil && left && row >= 0 && row < len(p.rows) {
		flags := userModifiers(uint64(send[uint](event, sel("modifierFlags"))))
		if flags&(commandModifier|shiftModifier) != 0 {
			if clicks == 1 {
				p.selectMultiple(row, flags&shiftModifier != 0, flags&commandModifier != 0)
			}
			return
		}
		p.dragStarted = false
		if p.multi.Active() {
			id := p.rows[row].ID
			if p.multi.Position(id) > 0 {
				sendSuper[objc.ID](self, historyTableClass, sel("mouseDown:"), event)
			}
			if p.dragStarted || !p.multi.Active() {
				return
			}
			if clicks == 1 {
				p.selectMultiple(p.rowIndex(id), false, false)
			} else {
				p.syncCheckedRows()
			}
			return
		}
	}
	sendSuper[objc.ID](self, historyTableClass, sel("mouseDown:"), event)
	if p == nil || !left || p.dragStarted {
		return
	}
	switch {
	case clicks == 2 && row >= 0 && row < len(p.rows):
		cancelPendingClick(self)
		p.pendingClick = ""
		p.selectRow(row)
		if p.behavior.DoubleClick {
			p.cx.Emit("activateDoubleClick", p.rows[row].ID)
		}
	case clicks == 1 && row >= 0 && row < len(p.rows):
		cancelPendingClick(self)
		p.pendingClick = ""
		p.selectRow(row)
		p.handleSingleClick(self, row)
	}
}

// middleClickRow runs the configured row action. Multi-selection keeps its
// existing middle-click behaviour so checking rows is not interrupted.
func (p *Panel) middleClickRow(row int) bool {
	if p == nil || p.multi.Active() || row < 0 || row >= len(p.rows) {
		return false
	}
	var event string
	switch p.behavior.MiddleClickAction {
	case settings.MiddleClickCopy:
		event = "copy"
	case settings.MiddleClickPaste:
		event = "activate"
	case settings.MiddleClickPastePlain:
		event = "activatePlain"
	default:
		return false
	}
	if p.editPopoverActive() {
		p.focusEditArea()
		return false
	}
	cancelPendingClick(p.table)
	p.pendingClick = ""
	p.selectRow(row)
	p.cx.Emit(event, p.rows[row].ID)
	return true
}

// handleSingleClick runs or queues the single-click action for a row. The
// click action settings choose one click action at a time, so a single click
// only waits through the double-click window when a double-click action could
// still replace it.
func (p *Panel) handleSingleClick(table objc.ID, row int) {
	if !p.behavior.SingleClick || row < 0 || row >= len(p.rows) {
		return
	}
	id := p.rows[row].ID
	if !p.behavior.DoubleClick {
		p.cx.Emit("activateSingleClick", id)
		return
	}
	p.pendingClick = id
	table.Send(sel("performSelector:withObject:afterDelay:"),
		sel("activatePendingClick:"), objc.ID(0), doubleClickDelay())
}

func historyTableActivatePendingClick(self objc.ID, _ objc.SEL, _ objc.ID) {
	p := panelsByTable[self]
	if p == nil || p.pendingClick == "" || !p.behavior.SingleClick {
		return
	}
	id := p.pendingClick
	p.pendingClick = ""
	p.cx.Emit("activateSingleClick", id)
}

func historyTableKeyDown(self objc.ID, _ objc.SEL, event objc.ID) {
	p := panelsByTable[self]
	if p == nil {
		sendSuper[objc.ID](self, historyTableClass, sel("keyDown:"), event)
		return
	}
	if p.handlePanelKeyEvent(event) || unboundHistoryArrowKey(event) {
		return
	}
	sendSuper[objc.ID](self, historyTableClass, sel("keyDown:"), event)
}

// unboundHistoryArrowKey reports a plain arrow the panel no longer maps to any
// enabled action. Consuming it keeps NSTableView's native row selection from
// becoming a hidden fallback after item/collection shortcuts are rebound.
func unboundHistoryArrowKey(event objc.ID) bool {
	if event == 0 {
		return false
	}
	if userModifiers(uint64(send[uint](event, sel("modifierFlags")))) != 0 {
		return false
	}
	switch send[uint16](event, sel("keyCode")) {
	case keyLeftArrow, keyRightArrow, keyUpArrow, keyDownArrow:
		return true
	}
	return false
}

func historyTableMenuNeedsUpdate(self objc.ID, _ objc.SEL, menu objc.ID) {
	p := panelsByTable[self]
	if p == nil {
		return
	}
	if p.multi.Active() {
		p.populateBatchMenu(menu)
		return
	}
	row := int(send[int64](self, sel("selectedRow")))
	if row < 0 || row >= len(p.rows) {
		menu.Send(sel("removeAllItems"))
		return
	}
	p.populateMenu(menu, p.rows[row])
}
