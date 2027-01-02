//go:build darwin

package macos

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

// BenchmarkPanelSetRowsShifted simulates the common reload after a new
// clipboard item arrives: every existing row moves one position while its
// rendering inputs stay the same.
func BenchmarkPanelSetRowsNewItem(b *testing.B) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		panel := &Panel{display: presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3, ImageMaxHeight: 32, FileMaxCount: 3}}
		rows := make([]presentation.HistoryRow, 80)
		for index := range rows {
			rows[index] = presentation.HistoryRow{
				ID:      fmt.Sprint(index),
				Kind:    "text",
				Title:   fmt.Sprintf("clipboard entry %d with a line of copied text", index),
				Preview: strings.Repeat("正文 content ", 24),
				Detail:  "Text · just now",
			}
		}
		panel.setRows(rows)
		b.ReportAllocs()
		for index := 0; b.Loop(); index++ {
			next := make([]presentation.HistoryRow, len(rows))
			next[0] = presentation.HistoryRow{ID: fmt.Sprint(index), Kind: "text",
				Title:   fmt.Sprintf("fresh clipboard entry %d", index),
				Preview: strings.Repeat("正文 content ", 24), Detail: "Text · just now"}
			copy(next[1:], rows[:len(rows)-1])
			panel.setRows(next)
		}
	})
}
