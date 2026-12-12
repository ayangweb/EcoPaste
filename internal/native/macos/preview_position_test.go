//go:build darwin

package macos

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

type previewTestEmitter func(string, any)

func (emit previewTestEmitter) Emit(name string, data any) { emit(name, data) }

// The fixture uses synthetic rows and a standalone window, without touching
// clipboard history or application settings.
func withPreviewPanel(t *testing.T, run func(*Panel)) {
	t.Helper()
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		panel.pinned = true
		panel.loading = true
		panel.cx = previewTestEmitter(func(name string, _ any) {
			if name == "hidePreview" {
				t.Error("native positioning unexpectedly ended the preview session")
			}
		})
		screen := objc.ID(class("NSScreen")).Send(sel("mainScreen"))
		visible := objc.Send[CGRect](screen, sel("visibleFrame"))
		origin := CGPoint{
			// Reserve room for AppKit's popover chrome as well as its body.
			// A cramped right edge can make AppKit choose a vertical arrow.
			X: math.Floor(visible.Origin.X + 24),
			// Integral points avoid backing-scale rounding on non-Retina CI.
			Y: math.Floor(visible.Origin.Y + math.Max(24, (visible.Size.Height-560)/2)),
		}
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Origin: origin, Size: CGSize{Width: 420, Height: 560}},
			uint64(0), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		window.Send(sel("setContentView:"), panel.view)
		defer func() {
			panel.previewing = false
			panel.Close()
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()

		rows := make([]presentation.HistoryRow, 80)
		for index := range rows {
			rows[index] = presentation.HistoryRow{ID: fmt.Sprint(index), Kind: "text", Title: fmt.Sprintf("Preview item %d", index)}
		}
		panel.setRows(rows)
		panel.table.Send(sel("reloadData"))
		panel.syncTableFrame()
		panel.previewPopover.Send(sel("setAnimates:"), false)
		window.Send(sel("orderFront:"), objc.ID(0))
		if frame := objc.Send[CGRect](window, sel("frame")); frame.Origin != origin {
			t.Errorf("fixture window moved to %+v, want %+v; check leaked placement state", frame.Origin, origin)
			return
		}
		panel.selectRow(0)
		panel.setPreview(presentation.PreviewContent{Active: true, Title: "Synthetic preview", Text: "Preview body"})
		if !objc.Send[bool](panel.previewPopover, sel("isShown")) {
			t.Error("preview was not shown in the native test window")
			return
		}
		run(panel)
	})
}

func assertPreviewPointsAtSelection(t *testing.T, panel *Panel) {
	t.Helper()
	row := objc.Send[CGRect](panel.table, sel("rectOfRow:"), int64(panel.selectedIndex()))
	viewport := objc.Send[CGRect](panel.table, sel("visibleRect"))
	row, visible := visiblePreviewAnchor(row, viewport)
	if !visible || !objc.Send[bool](panel.previewPopover, sel("isShown")) {
		t.Error("selected row or its preview is not visible")
		return
	}
	if got := objc.Send[CGRect](panel.previewPopover, sel("positioningRect")); got != row {
		t.Errorf("positioning rect = %+v, selected row's visible rect = %+v", got, row)
	}
	rowInWindow := objc.Send[CGRect](panel.table, sel("convertRect:toView:"), row, objc.ID(0))
	rowOnScreen := objc.Send[CGRect](panel.view.Send(sel("window")), sel("convertRectToScreen:"), rowInWindow)
	previewWindow := panel.preview.Send(sel("window"))
	frame := objc.Send[CGRect](previewWindow, sel("frame"))
	// Short previews away from screen edges center their arrow on the row.
	want := rowOnScreen.Origin.Y + rowOnScreen.Size.Height/2
	got := frame.Origin.Y + frame.Size.Height/2
	if math.Abs(got-want) > 2 {
		t.Errorf("popover center y = %.1f, selected row center y = %.1f (popover frame = %+v, row = %+v)", got, want, frame, rowOnScreen)
	}
}

func TestPreviewPositionFollowsSelectionBeforeContentReturns(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		closed := 0
		block := apple.NewBlock(func(_ objc.Block, _ objc.ID) { closed++ })
		center := objc.ID(class("NSNotificationCenter")).Send(sel("defaultCenter"))
		observer := center.Send(sel("addObserverForName:object:queue:usingBlock:"),
			nsString("NSPopoverDidCloseNotification"), panel.previewPopover, objc.ID(0), objc.ID(block))
		block.Release()
		defer center.Send(sel("removeObserver:"), observer)
		assertPreviewPointsAtSelection(t, panel)
		for _, key := range []uint16{keyDownArrow, keyDownArrow, keyUpArrow, keyPageDown, keyEnd, keyHome} {
			if !panel.handlePreviewKey(key, 0, false) {
				t.Errorf("preview did not handle navigation key %d", key)
			}
			assertPreviewPointsAtSelection(t, panel)
		}
		if closed != 0 {
			t.Errorf("keyboard navigation closed and reopened the preview %d times", closed)
		}
	})
}

func TestPreviewPositionFollowsNativeSelectionNotification(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		indexes := objc.ID(class("NSIndexSet")).Send(sel("indexSetWithIndex:"), uint64(3))
		panel.table.Send(sel("selectRowIndexes:byExtendingSelection:"), indexes, false)
		if panel.selectedIndex() != 3 {
			t.Error("native selection notification did not update the selected ID")
		}
		assertPreviewPointsAtSelection(t, panel)
	})
}

func TestPreviewPositionFollowsContentRefresh(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		for _, index := range []int{1, 3, 2, 35, 79, 0} {
			panel.selectRow(index)
			panel.setPreview(presentation.PreviewContent{Active: true, Title: "Updated preview", Text: "Updated body"})
			assertPreviewPointsAtSelection(t, panel)
		}
	})
}

func TestPreviewPositionSurvivesContentSizeChanges(t *testing.T) {
	for _, style := range []struct {
		name  string
		value int64
	}{{"legacy scroller", 0}, {"overlay scroller", 1}} {
		t.Run(style.name, func(t *testing.T) {
			withPreviewPanel(t, func(panel *Panel) {
				// A legacy scroller takes room from the clip view; its width
				// must not become part of the preview's visible row anchor.
				panel.scroll.Send(sel("setScrollerStyle:"), style.value)
				panel.scroll.Send(sel("tile"))
				panel.syncTableFrame()
				for _, index := range []int{0, 4, 79, 0} {
					panel.selectRow(index)
					for _, lines := range []int{1, 100, 2} {
						panel.setPreview(presentation.PreviewContent{Active: true, Text: strings.Repeat("Synthetic preview body\n", lines)})
						row := objc.Send[CGRect](panel.table, sel("rectOfRow:"), int64(index))
						viewport := objc.Send[CGRect](panel.table, sel("visibleRect"))
						want, visible := visiblePreviewAnchor(row, viewport)
						got := objc.Send[CGRect](panel.previewPopover, sel("positioningRect"))
						if !visible || got != want || !objc.Send[bool](panel.previewPopover, sel("isShown")) {
							t.Errorf("%d-line preview anchor = %+v, selected row's visible rect = %+v (row = %+v, viewport = %+v)", lines, got, want, row, viewport)
						}
					}
				}
			})
		})
	}
}

func TestPreviewPositionFollowsScrollWithinSelectedRow(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		panel.selectRow(4)
		panel.setPreview(presentation.PreviewContent{Active: true, Text: "Preview body"})
		clip := panel.scroll.Send(sel("contentView"))
		for _, y := range []float64{20, 40, 0} {
			clip.Send(sel("scrollToPoint:"), CGPoint{Y: y})
			panel.scroll.Send(sel("reflectScrolledClipView:"), clip)
			assertPreviewPointsAtSelection(t, panel)
		}
	})
}

func TestPreviewPositionFollowsReloadAndRowHeightChanges(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		panel.selectRow(3)
		panel.display.TextMaxLines = 4
		panel.rows[0].Title = strings.Repeat("A longer synthetic title ", 20)
		panel.recomputeRowHeights()
		panel.table.Send(sel("reloadData"))
		panel.syncTableFrame()
		panel.ensureSelection()
		assertPreviewPointsAtSelection(t, panel)
		// The same selected ID can move to a different index after a reload.
		panel.rows[0], panel.rows[3] = panel.rows[3], panel.rows[0]
		panel.recomputeRowHeights()
		panel.table.Send(sel("reloadData"))
		panel.syncTableFrame()
		panel.ensureSelection()
		assertPreviewPointsAtSelection(t, panel)
	})
}

func TestPreviewPositionFollowsVirtualizedRowsAndPagination(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		cell := panel.table.Send(sel("viewAtColumn:row:makeIfNecessary:"), int64(0), int64(60), false)
		if cell != 0 {
			t.Error("distant row unexpectedly has a realized cell before scrolling")
		}
		for _, index := range []int{60, 61, 59, 79, 0} {
			panel.selectRow(index)
			assertPreviewPointsAtSelection(t, panel)
		}
		panel.selectRow(79)
		rows := append([]presentation.HistoryRow(nil), panel.rows...)
		rows = append(rows, presentation.HistoryRow{ID: "next-page", Kind: "text", Title: "Next page"})
		panel.appendRows(rows)
		assertPreviewPointsAtSelection(t, panel)
		panel.applyNavigation("nextRow")
		assertPreviewPointsAtSelection(t, panel)
	})
}

func TestPreviewPositionHidesOffscreenAnchorAndRestores(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		panel.selectRow(3)
		row := objc.Send[CGRect](panel.table, sel("rectOfRow:"), int64(3))
		clip := panel.scroll.Send(sel("contentView"))
		for _, y := range []float64{row.Origin.Y + 10, row.Origin.Y + row.Size.Height - 1} {
			clip.Send(sel("scrollToPoint:"), CGPoint{Y: y})
			panel.scroll.Send(sel("reflectScrolledClipView:"), clip)
			assertPreviewPointsAtSelection(t, panel)
		}
		clip.Send(sel("scrollToPoint:"), CGPoint{Y: row.Origin.Y + row.Size.Height + rowSpacing})
		panel.scroll.Send(sel("reflectScrolledClipView:"), clip)
		if objc.Send[bool](panel.previewPopover, sel("isShown")) || !panel.previewing {
			t.Error("offscreen anchor must hide the popover while keeping the preview session")
		}
		panel.selectRow(3)
		assertPreviewPointsAtSelection(t, panel)
		panel.setPreview(presentation.PreviewContent{})
		panel.selectRow(4)
		if objc.Send[bool](panel.previewPopover, sel("isShown")) || panel.previewing {
			t.Error("dismissed preview must not reopen on subsequent selection")
		}
	})
}

func TestPreviewPositionUpdatesWithNativeAnimationsEnabled(t *testing.T) {
	withPreviewPanel(t, func(panel *Panel) {
		panel.previewPopover.Send(sel("setAnimates:"), true)
		for range 3 {
			panel.applyNavigation("nextRow")
			assertPreviewPointsAtSelection(t, panel)
		}
		clip := panel.scroll.Send(sel("contentView"))
		clip.Send(sel("scrollToPoint:"), CGPoint{Y: 1000})
		until := objc.ID(class("NSDate")).Send(sel("dateWithTimeIntervalSinceNow:"), 0.3)
		objc.ID(class("NSRunLoop")).Send(sel("mainRunLoop")).Send(sel("runUntilDate:"), until)
		if !panel.previewing {
			t.Error("animated temporary close dismissed the preview session")
		}
		panel.selectRow(3)
		assertPreviewPointsAtSelection(t, panel)
	})
}

func TestVisiblePreviewAnchor(t *testing.T) {
	row := CGRect{Origin: CGPoint{X: 20, Y: 100}, Size: CGSize{Width: 80, Height: 40}}
	cases := []struct {
		name     string
		viewport CGRect
		want     CGRect
		visible  bool
	}{
		{"fully visible", CGRect{Size: CGSize{Width: 200, Height: 200}}, row, true},
		{"clipped on every side", CGRect{Origin: CGPoint{X: 25, Y: 110}, Size: CGSize{Width: 60, Height: 20}},
			CGRect{Origin: CGPoint{X: 25, Y: 110}, Size: CGSize{Width: 60, Height: 20}}, true},
		{"edge only", CGRect{Origin: CGPoint{Y: 140}, Size: CGSize{Width: 200, Height: 200}}, CGRect{}, false},
		{"offscreen", CGRect{Origin: CGPoint{Y: 200}, Size: CGSize{Width: 200, Height: 200}}, CGRect{}, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			got, visible := visiblePreviewAnchor(row, test.viewport)
			if got != test.want || visible != test.visible {
				t.Errorf("anchor = %+v, %v; want %+v, %v", got, visible, test.want, test.visible)
			}
		})
	}
}
