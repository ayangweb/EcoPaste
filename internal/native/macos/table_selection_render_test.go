//go:build darwin

package macos

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

type selectionTestEmitter func(string, any)

func (emit selectionTestEmitter) Emit(name string, data any) { emit(name, data) }

func withHistorySelectionPanel(t *testing.T, run func(*Panel, *[]string)) {
	t.Helper()
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		panel.pinned = true
		panel.display.ShowOriginal = true
		var selections []string
		panel.cx = selectionTestEmitter(func(name string, data any) {
			if name == "select" {
				selections = append(selections, data.(string))
			}
		})
		window := newPanelFixtureWindow(t, panel, CGRect{Origin: CGPoint{X: 80, Y: 100}, Size: CGSize{Width: 420, Height: 560}})
		defer func() {
			panel.Close()
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()
		rows := make([]presentation.HistoryRow, 4)
		for index := range rows {
			rows[index] = presentation.HistoryRow{ID: fmt.Sprint(index), Kind: "text", Title: fmt.Sprintf("match row %d", index)}
		}
		panel.query = "match"
		panel.setRows(rows)
		panel.table.Send(sel("reloadData"))
		panel.syncTableFrame()
		showPanelFixtureWindow(window)
		panel.selectRow(0)
		for index := range rows {
			if cell := selectionTestCell(panel, index); cell == 0 {
				t.Errorf("row %d has no realized native cell", index)
				return
			}
		}
		selections = nil
		run(panel, &selections)
	})
}

func selectionTestCell(panel *Panel, row int) objc.ID {
	return panel.table.Send(sel("viewAtColumn:row:makeIfNecessary:"), int64(0), int64(row), true)
}

func rowTextAttribute(cell objc.ID, key string, index int) objc.ID {
	attr := viewWithTag(cell, rowTitleTag).Send(sel("attributedStringValue"))
	return attr.Send(sel("attribute:atIndex:effectiveRange:"), nsString(key), uint64(index), objc.ID(0))
}

func TestHistorySelectionOnlyUpdatesChangedCells(t *testing.T) {
	withHistorySelectionPanel(t, func(panel *Panel, selections *[]string) {
		unchanged := selectionTestCell(panel, 2)
		label := viewWithTag(unchanged, rowTitleTag)
		// A marker detects redundant rewrites without relying on AppKit getters
		// returning the same attributed-string object each time.
		marked := label.Send(sel("attributedStringValue")).Send(sel("mutableCopy"))
		marked.Send(sel("addAttribute:value:range:"), nsString("EcoPasteSelectionTest"), nsString("retained"), NSRange{Length: 1})
		label.Send(sel("setAttributedStringValue:"), marked)
		marked.Send(sel("release"))
		if got := goString(rowTextAttribute(unchanged, "EcoPasteSelectionTest", 0)); got != "retained" {
			t.Error("fixture did not retain the attributed-text marker")
			return
		}

		indexes := objc.ID(class("NSIndexSet")).Send(sel("indexSetWithIndex:"), uint64(1))
		panel.table.Send(sel("selectRowIndexes:byExtendingSelection:"), indexes, false)
		if panel.selection != "1" || !reflect.DeepEqual(*selections, []string{"1"}) {
			t.Errorf("selection = %q, events = %v; want row 1 and one event", panel.selection, *selections)
		}
		for _, index := range []int{0, 1, 2} {
			cell := selectionTestCell(panel, index)
			selected := index == 1
			if got := historyRowSelected(cell); got != selected {
				t.Errorf("row %d selected = %v, want %v", index, got, selected)
			}
			titleColor, _, _ := historyRowTextColors(selected)
			if color := rowTextAttribute(cell, "NSColor", 6); !objc.Send[bool](color, sel("isEqual:"), titleColor) {
				t.Errorf("row %d text color does not match selected=%v", index, selected)
			}
			if rowTextAttribute(cell, "NSBackgroundColor", 0) == 0 {
				t.Errorf("row %d lost its query highlight", index)
			}
		}
		if got := goString(rowTextAttribute(unchanged, "EcoPasteSelectionTest", 0)); got != "retained" {
			t.Error("selecting another row rebuilt an unchanged cell's attributed text")
		}

		note := objc.ID(class("NSNotification")).Send(sel("notificationWithName:object:"),
			nsString("NSTableViewSelectionDidChangeNotification"), panel.table)
		historyTargetSelectionDidChange(0, 0, note)
		if !reflect.DeepEqual(*selections, []string{"1", "1"}) {
			t.Errorf("repeated selection events = %v, want existing notification semantics", *selections)
		}
		if got := goString(rowTextAttribute(unchanged, "EcoPasteSelectionTest", 0)); got != "retained" {
			t.Error("same-selection notification rebuilt an unchanged cell's attributed text")
		}
	})
}

func TestHistoryRowRefillRefreshesUnchangedSelection(t *testing.T) {
	withHistorySelectionPanel(t, func(panel *Panel, _ *[]string) {
		panel.SetProp("query", "row")
		cell := selectionTestCell(panel, 0)
		if rowTextAttribute(cell, "NSBackgroundColor", 0) != 0 || rowTextAttribute(cell, "NSBackgroundColor", 6) == 0 {
			t.Error("query reload did not replace the highlighted range")
		}
		panel.rows[0].Title = "replacement row"
		panel.rows[0].Note = "row note"
		panel.refreshHistoryRow(0)
		assertTitle := func(want string) {
			cell := selectionTestCell(panel, 0)
			if got := goString(viewWithTag(cell, rowTitleTag).Send(sel("stringValue"))); got != want {
				t.Errorf("refilled title = %q, want %q", got, want)
			}
			if !historyRowSelected(cell) {
				t.Error("refilling the cell cleared its selection")
			}
		}
		assertTitle(i18n.T(i18n.NoteDetailPrefix) + "row note")
		panel.setOriginalRow(0)
		assertTitle("replacement row")
		panel.setOriginalRow(-1)
		assertTitle(i18n.T(i18n.NoteDetailPrefix) + "row note")

		cell = selectionTestCell(panel, 0)
		fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", Title: "reused row"}, panel.display, false, true, "reused")
		if got := goString(viewWithTag(cell, rowTitleTag).Send(sel("stringValue"))); got != "reused row" ||
			rowTextAttribute(cell, "NSBackgroundColor", 0) == 0 || !historyRowSelected(cell) {
			t.Errorf("reused selected cell did not refresh its content and highlight: %q", got)
		}
	})
}

func TestHistoryMultiSelectionUncheckRestoresRowAppearance(t *testing.T) {
	withHistorySelectionPanel(t, func(panel *Panel, _ *[]string) {
		panel.selectRow(0)
		panelSelectionPressed(0, 0, panel.batchButtons[selectionToggle])
		panel.selectMultiple(2, false, false)
		cell := selectionTestCell(panel, 2)
		selectedTitle, _, _ := historyRowTextColors(true)
		if !historyRowSelected(cell) {
			t.Fatal("clicking an unchecked row did not check it")
		}
		if color := rowTextAttribute(cell, "NSColor", 6); !objc.Send[bool](color, sel("isEqual:"), selectedTitle) {
			t.Error("checked row title did not use the alternate selection color")
		}
		if historyRowFocused(cell) {
			t.Error("mouse selection left a visible keyboard focus highlight")
		}

		// AppKit marks the clicked table cell emphasized before the table
		// selection is reconciled. The row must clear that stale background
		// style so its dynamic text colors return to the normal palette.
		cell.Send(sel("setBackgroundStyle:"), int64(1))
		panel.refreshVisibleSelection()
		if got := send[int64](cell, sel("backgroundStyle")); got != 0 {
			t.Fatalf("refresh kept emphasized cell background style %d", got)
		}
		cell.Send(sel("setBackgroundStyle:"), int64(1))

		panel.selectMultiple(2, false, false)
		if historyRowSelected(cell) || historyRowFocused(cell) {
			t.Fatal("unchecking by mouse kept selection or keyboard focus")
		}
		if got := send[int64](cell, sel("backgroundStyle")); got != 0 {
			t.Fatalf("unchecked row background style = %d, want regular", got)
		}
		normalTitle, _, _ := historyRowTextColors(false)
		if color := rowTextAttribute(cell, "NSColor", 6); !objc.Send[bool](color, sel("isEqual:"), normalTitle) {
			t.Error("unchecked row title kept the alternate selection color")
		}

		panel.runPanelAction("nextRow", panel.rows[2], false)
		focused := selectionTestCell(panel, 3)
		if !historyRowFocused(focused) || historyRowSelected(focused) {
			t.Fatal("keyboard navigation did not move focus to the unchecked row")
		}
		if got := send[int64](focused, sel("backgroundStyle")); got != 0 {
			t.Fatalf("keyboard-focused row background style = %d, want regular", got)
		}
		if color := rowTextAttribute(focused, "NSColor", 6); !objc.Send[bool](color, sel("isEqual:"), normalTitle) {
			t.Error("keyboard focus changed an unchecked row to white text")
		}

		// Space toggles the focused row without turning focus into a bordered
		// selection state; unchecking again must restore normal text.
		panel.runPanelAction("preview", panel.rows[3], false)
		if !historyRowSelected(focused) || !historyRowFocused(focused) {
			t.Fatal("Space did not check the keyboard-focused row")
		}
		panel.runPanelAction("preview", panel.rows[3], false)
		if historyRowSelected(focused) || !historyRowFocused(focused) {
			t.Fatal("Space did not uncheck the keyboard-focused row")
		}
		if color := rowTextAttribute(focused, "NSColor", 6); !objc.Send[bool](color, sel("isEqual:"), normalTitle) {
			t.Error("unchecking with the keyboard left white text")
		}
	})
}

func TestHistoryRowAppearanceRefreshesHighlight(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		for _, selected := range []bool{false, true} {
			cell := newHistoryRow()
			cell.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
			fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", Title: "match row"}, presentation.PanelDisplay{ShowOriginal: true, TextMaxLines: 1},
				false, selected, "match")
			for _, appearance := range []string{"NSAppearanceNameDarkAqua", "NSAppearanceNameAqua"} {
				cell.Send(sel("setAppearance:"), namedAppearance(appearance))
				cell.Send(sel("viewDidChangeEffectiveAppearance"))
				label := viewWithTag(cell, rowTitleTag)
				background, foreground := historyRowHighlightColors(label)
				for _, attribute := range []struct {
					key  string
					want objc.ID
				}{{"NSBackgroundColor", background}, {"NSColor", foreground}} {
					if color := rowTextAttribute(cell, attribute.key, 0); !objc.Send[bool](color, sel("isEqual:"), attribute.want) {
						t.Errorf("selected=%v %s highlight %s did not follow the cell appearance", selected, appearance, attribute.key)
					}
				}
				if got := historyRowSelected(cell); got != selected {
					t.Errorf("appearance changed selected state to %v, want %v", got, selected)
				}
			}
		}
	})
}
