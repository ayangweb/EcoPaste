//go:build darwin

package macos

import (
	"bytes"
	"fmt"
	"image/png"
	"reflect"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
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
		panel.display.NoteDisplay = settings.NoteDisplayHover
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
	withNoticeMotionPreference(t, true, func() {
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
				tag := rowTitleTag
				if layout := rowLayoutFor(cell); layout.hoverNote != "" && layout.reveal == 0 {
					tag = rowHoverNoteTag
				}
				if got := goString(viewWithTag(cell, int64(tag)).Send(sel("stringValue"))); got != want {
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
	})
}

// historyLabelRendersDarkInk reports whether a label still paints dark glyph
// pixels. A dynamic label color resolved under AppKit's emphasized background
// style paints white ink, so this catches the user-visible regression even
// when the stored text color looks correct.
func historyLabelRendersDarkInk(label objc.ID) bool {
	label.Send(sel("display"))
	rect := bounds(label)
	bitmap := label.Send(sel("bitmapImageRepForCachingDisplayInRect:"), rect)
	if bitmap == 0 {
		return false
	}
	label.Send(sel("cacheDisplayInRect:toBitmapImageRep:"), rect, bitmap)
	data := bitmap.Send(sel("representationUsingType:properties:"), uint64(4),
		objc.ID(class("NSDictionary")).Send(sel("dictionary")))
	if data == 0 {
		return false
	}
	raw := make([]byte, send[uint](data, sel("length")))
	copy(raw, unsafeSlice(send[*byte](data, sel("bytes")), send[uint](data, sel("length"))))
	decoded, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		return false
	}
	bounds := decoded.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			red, _, _, alpha := decoded.At(x, y).RGBA()
			if alpha >= 0x8000 && red < 0x6000 {
				return true
			}
		}
	}
	return false
}

func TestHistoryMultiSelectionUncheckRestoresRowAppearance(t *testing.T) {
	withHistorySelectionPanel(t, func(panel *Panel, _ *[]string) {
		// Render plain cards so query-highlighted ranges do not add dark ink
		// when checking the title's actual selection text color.
		panel.query = ""
		panel.table.Send(sel("reloadData"))
		panel.selectRow(0)
		panelSelectionPressed(0, 0, panel.multiToggle)
		panel.selectMultiple(2, false, false)
		cell := selectionTestCell(panel, 2)
		cell.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
		labelTags := []int64{rowTitleTag, rowPreviewTag, rowDetailTag}
		for index := range maxRowFiles {
			labelTags = append(labelTags, fileRowLabelTag(index))
		}
		if historyLabelRendersDarkInk(viewWithTag(cell, rowTitleTag)) {
			t.Error("checked row title should render light ink on the selection fill")
		}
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

		// AppKit can apply table emphasis while tracking a click, after the
		// selection refresh has already run. The row cell must refuse that
		// style so neither the cell nor any label cell can turn dynamic
		// label colors white.
		assertCleanBackground := func(state string) {
			t.Helper()
			if got := send[int64](cell, sel("backgroundStyle")); got != 0 {
				t.Fatalf("%s: row cell background style = %d, want regular", state, got)
			}
			for _, tag := range labelTags {
				labelCell := viewWithTag(cell, tag).Send(sel("cell"))
				if got := send[int64](labelCell, sel("backgroundStyle")); got != 0 {
					t.Fatalf("%s: label %d background style = %d, want regular", state, tag, got)
				}
			}
		}
		cell.Send(sel("setBackgroundStyle:"), int64(1))
		assertCleanBackground("late table emphasis")
		if historyLabelRendersDarkInk(viewWithTag(cell, rowTitleTag)) {
			t.Error("late table emphasis changed the checked card's text color")
		}

		// Even if a stale emphasized style reaches an individual text field
		// cell directly, the next refresh must clear it everywhere.
		for _, tag := range labelTags {
			viewWithTag(cell, tag).Send(sel("cell")).Send(sel("setBackgroundStyle:"), int64(1))
		}
		panel.refreshVisibleSelection()
		assertCleanBackground("refresh after stale label emphasis")

		// Simulate AppKit marking the clicked checked row emphasized right
		// before the click toggles it off; unchecking must still leave a
		// clean card with normal text.
		for _, tag := range labelTags {
			viewWithTag(cell, tag).Send(sel("cell")).Send(sel("setBackgroundStyle:"), int64(1))
		}
		panel.selectMultiple(2, false, false)
		if historyRowSelected(cell) || historyRowFocused(cell) {
			t.Fatal("unchecking by mouse kept selection or keyboard focus")
		}
		assertCleanBackground("unchecked row")
		normalTitle, _, _ := historyRowTextColors(false)
		if color := rowTextAttribute(cell, "NSColor", 6); !objc.Send[bool](color, sel("isEqual:"), normalTitle) {
			t.Error("unchecked row title kept the alternate selection color")
		}
		if !historyLabelRendersDarkInk(viewWithTag(cell, rowTitleTag)) {
			t.Error("unchecked row title still rendered white text")
		}

		// AppKit can apply emphasis after the uncheck refresh has finished.
		// The unchecked card must ignore it immediately, without waiting for
		// another selection refresh, and keep rendering dark text.
		cell.Send(sel("setBackgroundStyle:"), int64(1))
		assertCleanBackground("late table emphasis after uncheck")
		if !historyLabelRendersDarkInk(viewWithTag(cell, rowTitleTag)) {
			t.Error("late table emphasis turned the unchecked row title white")
		}

		panel.runPanelAction("nextRow", panel.rows[2], false)
		focused := selectionTestCell(panel, 3)
		if !historyRowFocused(focused) || historyRowSelected(focused) {
			t.Fatal("keyboard navigation did not move focus to the unchecked row")
		}
		if got := send[int64](focused, sel("backgroundStyle")); got != 0 {
			t.Fatalf("keyboard-focused row background style = %d, want regular", got)
		}
		if got := send[int64](viewWithTag(focused, rowTitleTag).Send(sel("cell")), sel("backgroundStyle")); got != 0 {
			t.Fatalf("keyboard-focused title background style = %d, want regular", got)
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
		viewWithTag(focused, rowTitleTag).Send(sel("cell")).Send(sel("setBackgroundStyle:"), int64(1))
		panel.runPanelAction("preview", panel.rows[3], false)
		if historyRowSelected(focused) || !historyRowFocused(focused) {
			t.Fatal("Space did not uncheck the keyboard-focused row")
		}
		if got := send[int64](viewWithTag(focused, rowTitleTag).Send(sel("cell")), sel("backgroundStyle")); got != 0 {
			t.Fatalf("Space-unchecked title background style = %d, want regular", got)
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
			fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", Title: "match row"}, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 1},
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
