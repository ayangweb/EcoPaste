//go:build darwin

package macos

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

// A card filled with the panel's measurements must place every label exactly
// where a fresh inline measurement would, including hover-revealed originals.
func TestFillHistoryRowReusesPanelMeasurements(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3, ImageMaxHeight: 64}
		for _, test := range []struct {
			name string
			row  presentation.HistoryRow
			reve bool
		}{
			{"text", presentation.HistoryRow{Kind: "text", Title: "clipboard headline", Preview: strings.Repeat("正文 content ", 12)}, false},
			{"note revealed", presentation.HistoryRow{Kind: "text", Title: "copied value", Note: "备注内容"}, true},
		} {
			t.Run(test.name, func(t *testing.T) {
				panel := &Panel{display: display}
				panel.setRows([]presentation.HistoryRow{test.row})
				metrics := panel.rowMetrics[0]
				if !metrics.normal.valid {
					t.Fatal("text row measured without reuse data")
				}
				if test.reve {
					if !metrics.revealed.valid {
						t.Fatal("revealed note measured without reuse data")
					}
				} else if metrics.normal.previewHeight <= 0 {
					t.Fatal("preview block measured as empty")
				}

				frames := func(cell objc.ID) map[int64]CGRect {
					setFrame(cell, 0, 0, 420, 120)
					fillHistoryRow(cell, test.row, display, test.reve, false, "", metrics)
					result := map[int64]CGRect{}
					for _, tag := range []int64{rowTitleTag, rowPreviewTag, rowDetailTag} {
						result[tag] = objc.Send[CGRect](viewWithTag(cell, tag), sel("frame"))
					}
					return result
				}

				measured := newHistoryRow()
				fresh := newHistoryRow()
				defer measured.Send(sel("release"))
				defer fresh.Send(sel("release"))
				reused := frames(measured)
				inline := frames(fresh)
				for tag, want := range inline {
					if got := reused[tag]; got != want {
						t.Fatalf("tag %d frame = %+v; want %+v", tag, got, want)
					}
				}
			})
		}
	})
}

// The table delegate must hand the panel's measurements to the cell instead
// of making every fill wrap the labels a second time.
func TestPanelRowsFillCellsWithReusedMeasurements(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := NewPanel(nil).(*Panel)
		panel.cx = selectionTestEmitter(func(string, any) {})
		defer panel.Close()
		panel.SetProp("rows", []presentation.HistoryRow{
			{ID: "text", Kind: "text", Title: "clipboard headline", Preview: strings.Repeat("正文 content ", 12)},
		})
		cell := historyTargetViewForRow(0, 0, panel.table, 0, 0)
		if cell == 0 {
			t.Fatal("table returned no cell")
		}
		layout := rowLayoutFor(cell)
		if layout == nil || !layout.textHeights.valid {
			t.Fatal("cell did not receive the measured label block")
		}
		if want := rowContentWidth(panel.rowWidth()); layout.measuredWidth != want {
			t.Fatalf("measured width = %v; want %v", layout.measuredWidth, want)
		}
	})
}
