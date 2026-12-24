//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func historyTableMethods() []objc.MethodDef {
	return []objc.MethodDef{
		{Cmd: sel("copy:"), Fn: historyTableCopy},
		{Cmd: sel("paste:"), Fn: historyTablePaste},
		{Cmd: sel("rightMouseDown:"), Fn: historyTableRightMouseDown},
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
	if p := panelsByTable[self]; p != nil && p.selection != "" {
		p.cx.Emit("copy", p.selection)
	}
}

func historyTablePaste(self objc.ID, _ objc.SEL, _ objc.ID) {
	if p := panelsByTable[self]; p != nil && p.selection != "" {
		p.cx.Emit("activate", p.selection)
	}
}

func historyTableRightMouseDown(self objc.ID, _ objc.SEL, event objc.ID) {
	if p := panelsByTable[self]; p != nil {
		row := historyRowAtEvent(self, event)
		if row >= 0 && row < len(p.rows) {
			p.selectRow(row)
		}
	}
	sendSuper[objc.ID](self, historyTableClass, sel("rightMouseDown:"), event)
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
	sendSuper[objc.ID](self, historyTableClass, sel("mouseDown:"), event)
	if p == nil || !left {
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
	key := send[uint16](event, sel("keyCode"))
	flags := uint64(send[uint](event, sel("modifierFlags")))
	index := p.activeIndex()
	row := presentation.HistoryRow{}
	if index >= 0 && index < len(p.rows) {
		row = p.rows[index]
	}
	action, handled := historyKeyAction(key, flags, row)
	target := p.selection
	if target == "" {
		target = row.ID
	}
	switch {
	case !handled:
		sendSuper[objc.ID](self, historyTableClass, sel("keyDown:"), event)
	case action == "focusSearch":
		p.focusSearch()
	case action == "firstRow", action == "lastRow", action == "pageUp",
		action == "pageDown", action == "previousRow", action == "nextRow":
		p.applyNavigation(action)
	case action == "delete":
		// Deletion stays tied to an explicit selection so an empty list
		// focus never removes the first item by accident.
		if p.selection != "" {
			p.deleteRow(row)
		}
	default:
		p.cx.Emit(action, target)
	}
}

func historyTableMenuNeedsUpdate(self objc.ID, _ objc.SEL, menu objc.ID) {
	p := panelsByTable[self]
	if p == nil {
		return
	}
	row := int(send[int64](self, sel("selectedRow")))
	if row < 0 || row >= len(p.rows) {
		menu.Send(sel("removeAllItems"))
		return
	}
	p.populateMenu(menu, p.rows[row])
}
