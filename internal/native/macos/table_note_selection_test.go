//go:build darwin

package macos

import (
	"fmt"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestHistoryNoteDisplayChangesKeepNativeSingleSelection(t *testing.T) {
	for _, test := range []struct {
		name  string
		count int
		index int
	}{
		{name: "second row", count: 4, index: 1},
		{name: "scrolled row", count: 80, index: 45},
	} {
		t.Run(test.name, func(t *testing.T) {
			withHistorySelectionPanel(t, func(panel *Panel, selections *[]string) {
				rows := make([]presentation.HistoryRow, test.count)
				for index := range rows {
					rows[index] = presentation.HistoryRow{
						ID: fmt.Sprint(index), Kind: "text",
						Title: fmt.Sprintf("match row %d", index),
						Note:  fmt.Sprintf("match annotation %d", index),
					}
				}
				panel.SetProp("rows", rows)
				panel.SetProp("filter", "text")
				panel.SetProp("group", "selected-group")
				panel.selectRow(test.index)
				if panel.view.Send(sel("window")) == 0 || !send[bool](panel.view.Send(sel("window")), sel("isVisible")) {
					t.Fatal("fixture is not attached to a shown native window")
				}
				if test.index > 1 && firstVisibleRow(panel.table) == 0 {
					t.Fatal("fixture did not scroll the selected row into view")
				}
				wantID, wantQuery := panel.selection, panel.query
				display := panel.display
				for _, mode := range noteSelectionModeTransitions() {
					panel.updateHover(test.index)
					*selections = nil
					display.NoteDisplay = mode
					panel.SetProp("display", display)
					if panel.selection != wantID || panel.selectedIndex() != test.index || send[int64](panel.table, sel("selectedRow")) != int64(test.index) {
						t.Errorf("mode %q selection = %q at model/native %d/%d, want %q at %d", mode, panel.selection, panel.selectedIndex(), send[int64](panel.table, sel("selectedRow")), wantID, test.index)
					}
					for _, selected := range *selections {
						if selected != wantID {
							t.Errorf("mode %q emitted unintended selection %q; events = %v", mode, selected, *selections)
						}
					}
					if panel.query != wantQuery || panel.filterValue != "text" || panel.groupID != "selected-group" || panel.selectionIntent != selectionKeep || panel.multi.Active() {
						t.Errorf("mode %q changed search, filter, group, or selection mode", mode)
					}
					if send[bool](panel.table, sel("allowsEmptySelection")) {
						t.Errorf("mode %q left native single selection optional", mode)
					}
				}
			})
		})
	}
}

func TestHistoryNoteDisplayChangesKeepNativeMultiSelection(t *testing.T) {
	for _, empty := range []bool{false, true} {
		t.Run(fmt.Sprintf("empty=%v", empty), func(t *testing.T) {
			withHistorySelectionPanel(t, func(panel *Panel, selections *[]string) {
				for index := range panel.rows {
					panel.rows[index].Note = fmt.Sprintf("match annotation %d", index)
				}
				panel.SetProp("rows", panel.rows)
				panel.SetProp("total", int64(len(panel.rows)))
				panel.selectRow(2)
				panelSelectionPressed(0, 0, panel.multiToggle)
				if !empty {
					panel.selectMultiple(2, false, false)
					panel.selectMultiple(1, false, false)
				}
				panel.focusSelection(3)
				wantID, wantToken, wantQuery := panel.selection, panel.selectionToken, panel.query
				wantFirst, wantSecond, wantCount := panel.multi.Position("2"), panel.multi.Position("1"), panel.multi.Len()
				display := panel.display
				for _, mode := range noteSelectionModeTransitions() {
					panel.updateHover(3)
					*selections = nil
					display.NoteDisplay = mode
					panel.SetProp("display", display)
					if panel.selection != wantID || panel.selectionToken != wantToken || panel.query != wantQuery || !panel.multiFocusShown || !panel.multi.Active() || panel.multi.Len() != wantCount || panel.multi.Position("2") != wantFirst || panel.multi.Position("1") != wantSecond {
						t.Errorf("mode %q changed the focused row, ordered selection, token, or search", mode)
					}
					if len(*selections) != 0 {
						t.Errorf("mode %q emitted a multi-selection focus change: %v", mode, *selections)
					}
					if !send[bool](panel.table, sel("allowsEmptySelection")) {
						t.Errorf("mode %q disabled empty multi-selection", mode)
					}
					for index := range panel.rows {
						want := panel.multi.Position(panel.rows[index].ID) > 0
						if got := send[bool](panel.table, sel("isRowSelected:"), int64(index)); got != want {
							t.Errorf("mode %q native row %d checked = %v, want %v", mode, index, got, want)
						}
					}
				}
			})
		})
	}
}

func TestHistoryNoteDisplayChangesEndEmptyResultsMultiSelection(t *testing.T) {
	withHistorySelectionPanel(t, func(panel *Panel, _ *[]string) {
		panel.SetProp("rows", []presentation.HistoryRow{})
		panel.SetProp("total", int64(0))
		panelSelectionPressed(0, 0, panel.multiToggle)
		if !panel.multi.Active() || !send[bool](panel.table, sel("allowsEmptySelection")) {
			t.Fatal("fixture did not enter multi-selection on empty results")
		}
		display := panel.display
		display.NoteDisplay = settings.NoteDisplayBoth
		panel.SetProp("display", display)
		if panel.multi.Active() || send[bool](panel.table, sel("allowsEmptySelection")) {
			t.Error("empty result reconciliation left multi-selection active or native single selection optional")
		}
	})
}

// Cover every directed transition between the three modes, starting at Hover.
func noteSelectionModeTransitions() []settings.NoteDisplay {
	return []settings.NoteDisplay{
		settings.NoteDisplayBoth, settings.NoteDisplayOnly, settings.NoteDisplayHover,
		settings.NoteDisplayOnly, settings.NoteDisplayBoth, settings.NoteDisplayHover,
	}
}
