//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

// BenchmarkFillAndLayoutRow covers the per-cell work a scrolling list repeats:
// text, icon and hint props are applied, then the cell lays out its labels.
func BenchmarkFillAndLayoutRow(b *testing.B) {
	display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3, ImageMaxHeight: 64}
	row := presentation.HistoryRow{ID: "row", Kind: "text", Title: "headline",
		Preview: "body text that wraps", Detail: "文本 · 刚刚"}
	b.ReportAllocs()
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			b.Fatal(err)
		}
		cell := newHistoryRow()
		_, measurement := historyRowMeasurement(row, display, 360)
		b.ResetTimer()
		for b.Loop() {
			fillHistoryRow(cell, row, display, false, false, "", measurement)
			layoutHistoryRow(cell, CGSize{Width: 360, Height: measurement.height})
		}
	})
}
