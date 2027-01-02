//go:build darwin

package macos

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

var benchmarkHistoryRowHeight float64

func BenchmarkHistoryRowHeight(b *testing.B) {
	display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3, ImageMaxHeight: 64}
	for _, test := range []struct {
		name string
		row  presentation.HistoryRow
	}{
		{"text", presentation.HistoryRow{Title: "clipboard headline", Preview: strings.Repeat("正文 content ", 24)}},
		{"hover_note", presentation.HistoryRow{Title: "clipboard headline", Preview: strings.Repeat("正文 content ", 24), Note: "备注内容"}},
	} {
		b.Run(test.name, func(b *testing.B) {
			b.ReportAllocs()
			onMain(func() {
				for b.Loop() {
					pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
					benchmarkHistoryRowHeight = historyRowHeight(test.row, display, 420)
					pool.Send(sel("drain"))
				}
			})
		})
	}
}

func BenchmarkLayoutHistoryRowText(b *testing.B) {
	b.ReportAllocs()
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			b.Error(err)
			return
		}
		cell := newHistoryRow()
		storeRowLayout(cell, &rowLayout{
			titleText: "clipboard headline", previewText: strings.Repeat("正文 content ", 24),
			hasPreview: true, titleMax: 1, previewMax: 2,
		})
		for b.Loop() {
			iteration := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
			layoutHistoryRow(cell, CGSize{Width: 420, Height: 100})
			iteration.Send(sel("drain"))
		}
	})
}

// The panel already measures each row while sizing the list. This variant
// reflects the production fill path, which reuses those label heights.
func BenchmarkLayoutHistoryRowTextMeasured(b *testing.B) {
	b.ReportAllocs()
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			b.Error(err)
			return
		}
		row := presentation.HistoryRow{Title: "clipboard headline", Preview: strings.Repeat("正文 content ", 24)}
		_, measurement := historyRowMeasurement(row, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3}, 420)
		cell := newHistoryRow()
		storeRowLayout(cell, &rowLayout{
			titleText: row.Title, previewText: row.Preview,
			hasPreview: true, titleMax: 1, previewMax: 2,
			textHeights: measurement.normal, measuredWidth: measurement.width,
		})
		for b.Loop() {
			iteration := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
			layoutHistoryRow(cell, CGSize{Width: 420, Height: 100})
			iteration.Send(sel("drain"))
		}
	})
}
