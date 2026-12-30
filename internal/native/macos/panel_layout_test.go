//go:build darwin

package macos

import "testing"

func TestPanelSearchWidthLeavesRoomForToolbar(t *testing.T) {
	const width = 420.0
	toolbar := headerToolbarX(width)
	got := panelSearchWidth(width)
	want := toolbar.multi - panelHeaderSearchMargin - panelToolbarGap
	if got != want {
		t.Fatalf("search width = %v, want %v", got, want)
	}
	if got < 200 {
		t.Fatalf("search width = %v, too narrow for the panel", got)
	}
	searchRight := panelHeaderSearchMargin + got
	if searchRight > toolbar.multi {
		t.Fatalf("search field ends at %v, toolbar starts at %v", searchRight, toolbar.multi)
	}
	if gap := toolbar.multi - searchRight; gap != panelToolbarGap {
		t.Fatalf("gap between search and multi-select = %v, want %v", gap, panelToolbarGap)
	}
}

func TestPanelHeaderToolbarOrder(t *testing.T) {
	toolbar := headerToolbarX(420)
	order := []float64{toolbar.multi, toolbar.clear, toolbar.filter, toolbar.settings, toolbar.pin}
	for i := 1; i < len(order); i++ {
		if gap := order[i] - (order[i-1] + panelIconSize); gap != panelIconGap {
			t.Fatalf("toolbar gap %d = %v, want %v", i, gap, panelIconGap)
		}
	}
	if right := 420 - (toolbar.pin + panelIconSize - panelIconInset); right != panelHeaderMargin {
		t.Fatalf("toolbar right margin = %v, want %v", right, panelHeaderMargin)
	}
}

func TestPanelHeaderKeepsEqualMargins(t *testing.T) {
	const width, height = 420.0, 560.0
	header := layoutHeader(width, height)

	// The glyphs sit inside their frames, so the visible gap is measured
	// from the frames the text and the symbols are drawn in.
	left := header.searchX + panelSearchInset
	right := width - (header.pinX + panelIconSize - panelIconInset)
	top := height - (header.iconY + panelIconSize - panelIconInset)
	bottom := (header.iconY + panelIconInset) - (header.listTop - historyRowInsetY - rowLeadingInset)

	for name, got := range map[string]float64{
		"left":   left,
		"right":  right,
		"top":    top,
		"bottom": bottom,
	} {
		if got != panelHeaderMargin {
			t.Errorf("%s margin = %.1f, want %.1f", name, got, panelHeaderMargin)
		}
	}
}

func TestPanelHeaderCentersSearchOnIconAxis(t *testing.T) {
	const width, height = 420.0, 560.0
	header := layoutHeader(width, height)

	// The search text is drawn just under the field's top edge, the
	// symbols are centered in their button: both must end up on the
	// same vertical axis.
	iconAxis := header.iconY + panelIconSize/2
	textAxis := header.searchY + panelSearchText - panelSearchInset - panelSearchInkHeight/2
	if textAxis != iconAxis {
		t.Fatalf("search text axis = %.1f, icon axis = %.1f", textAxis, iconAxis)
	}
}
