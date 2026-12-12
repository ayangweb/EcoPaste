//go:build darwin

package macos

import (
	"github.com/ebitengine/purego/objc"
)

// selectSettingsRowNoScroll selects one row without moving the scroll offset.
// Apply-time refresh uses it so updating a table never shifts the user's view.
func selectSettingsRowNoScroll(table objc.ID, row int) {
	if table == 0 || row < 0 {
		return
	}
	indexes := objc.ID(class("NSIndexSet")).Send(sel("indexSetWithIndex:"), int64(row))
	table.Send(sel("selectRowIndexes:byExtendingSelection:"), indexes, false)
}

// moveSelectedRow swaps the selected row with a neighbor and reports the
// row's new index.
func moveSelectedRow[T any](table objc.ID, rows []T, delta int) (int, bool) {
	row := int(send[int64](table, sel("selectedRow")))
	next := row + delta
	if row < 0 || row >= len(rows) || next < 0 || next >= len(rows) {
		return 0, false
	}
	rows[row], rows[next] = rows[next], rows[row]
	return next, true
}

// selectSettingsRow selects and reveals one row in a settings order table.
func selectSettingsRow(table objc.ID, row int) {
	indexes := objc.ID(class("NSIndexSet")).Send(sel("indexSetWithIndex:"), int64(row))
	table.Send(sel("selectRowIndexes:byExtendingSelection:"), indexes, false)
	table.Send(sel("scrollRowToVisible:"), int64(row))
}

// orderMoveEnabled reports which reorder buttons apply to a selection.
func orderMoveEnabled(selected, total int) (bool, bool) {
	if selected < 0 || selected >= total {
		return false, false
	}
	return selected > 0, selected < total-1
}

// updateSettingsMoveButtons enables the reorder controls for the current
// selection.
func updateSettingsMoveButtons(table, up, down objc.ID, total int) {
	row := -1
	if table != 0 {
		row = int(send[int64](table, sel("selectedRow")))
	}
	upEnabled, downEnabled := orderMoveEnabled(row, total)
	if up != 0 {
		up.Send(sel("setEnabled:"), upEnabled)
	}
	if down != 0 {
		down.Send(sel("setEnabled:"), downEnabled)
	}
}
