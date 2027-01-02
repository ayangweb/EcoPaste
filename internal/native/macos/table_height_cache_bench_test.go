//go:build darwin

package macos

import (
	"fmt"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

// BenchmarkMeasureEightyTextRows covers a cold panel fill: every row has its
// own text, so the height cache cannot help and each visible card pays for
// its AppKit wrapping pass. Warm refills are covered by the height cache.
func BenchmarkMeasureEightyTextRows(b *testing.B) {
	display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3, ImageMaxHeight: 64}
	rows := make([]presentation.HistoryRow, 80)
	for index := range rows {
		rows[index] = presentation.HistoryRow{ID: fmt.Sprintf("row-%d", index), Kind: "text",
			Title:   fmt.Sprintf("clipboard headline %d", index),
			Preview: fmt.Sprintf("正文 content %d with a bit more text to wrap a couple of lines", index)}
	}
	b.ReportAllocs()
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		b.ResetTimer()
		for b.Loop() {
			panel := &Panel{display: display}
			panel.setRows(rows)
		}
	})
}
