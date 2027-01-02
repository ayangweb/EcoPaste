//go:build darwin

package macos

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestRowHeightCacheMatchesDirectMeasurement(t *testing.T) {
	onMain(func() {
		previous := i18n.Current()
		t.Cleanup(func() { i18n.SetLanguage(string(previous)) })
		i18n.SetLanguage(string(i18n.LanguageZhCN))

		display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 2, ImageMaxHeight: 40, FileMaxCount: 3}
		panel := &Panel{display: display}
		files := func(count int) []presentation.HistoryFile {
			result := make([]presentation.HistoryFile, count)
			for index := range result {
				result[index] = presentation.HistoryFile{Name: "document.pdf"}
			}
			return result
		}
		rows := []presentation.HistoryRow{
			{ID: "plain", Kind: "text", Title: "ordinary text", Detail: "Text"},
			{ID: "wrap", Kind: "text", Title: strings.Repeat("a long line of clipboard text ", 6)},
			{ID: "note", Kind: "text", Title: "copied value", Note: "remember this"},
			{ID: "image", Kind: "image", ImagePath: "/tmp/thumb.png", ImageWidth: 800, ImageHeight: 600},
			{ID: "files", Kind: "files", Files: files(5)},
			{ID: "preview", Kind: "text", Title: "headline", Preview: "body copy"},
			{ID: "same-shape", Kind: "text", Title: "ordinary text", Detail: "Files"},
			{ID: "empty"},
		}
		panel.setRows(rows)

		// Reversing the list shifts every row but keeps its rendering inputs,
		// so heights must come from the cache and still match a fresh measure.
		reversed := make([]presentation.HistoryRow, len(rows))
		for index, row := range rows {
			reversed[len(rows)-1-index] = row
		}
		panel.setRows(reversed)
		assertRowHeights(t, panel, reversed, display)

		// Density changes must remeasure instead of returning cached values.
		panel.display = presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 1, ImageMaxHeight: 20}
		panel.setRows(rows)
		assertRowHeights(t, panel, rows, panel.display)

		// Note rows are measured with a translated prefix, so the cached
		// height is language-specific.
		i18n.SetLanguage(string(i18n.LanguageEnUS))
		panel.setRows(rows)
		assertRowHeights(t, panel, rows, panel.display)
	})
}

func assertRowHeights(t *testing.T, panel *Panel, rows []presentation.HistoryRow, display presentation.PanelDisplay) {
	t.Helper()
	for index, row := range rows {
		want := historyRowHeight(row, display, panel.rowWidth())
		if got := panel.rowHeights[index]; got != want {
			t.Fatalf("row %s height = %v; want %v", row.ID, got, want)
		}
	}
}

func TestRowsExtendRequiresUnchangedPrefix(t *testing.T) {
	cases := []struct {
		name     string
		previous []presentation.HistoryRow
		rows     []presentation.HistoryRow
		want     bool
	}{
		{"extends the list", rowsWithIDs("a", "b"), rowsWithIDs("a", "b", "c"), true},
		{"identical list is still a prefix", rowsWithIDs("a", "b"), rowsWithIDs("a", "b"), true},
		{"changed prefix row", rowsWithIDs("a", "b"), rowsWithIDs("a", "x", "c"), false},
		{"shorter list is not an extend", rowsWithIDs("a", "b", "c"), rowsWithIDs("a", "b"), false},
		{"empty previous is a prefix of anything", nil, rowsWithIDs("a"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := rowsExtend(tc.previous, tc.rows); got != tc.want {
				t.Errorf("rowsExtend = %v; want %v", got, tc.want)
			}
		})
	}
}

func TestCanAppendRows(t *testing.T) {
	width := 420.0
	panel := func(rows []presentation.HistoryRow) *Panel {
		return &Panel{
			rows:            rows,
			rowHeights:      make([]float64, len(rows)),
			rowHeightsWidth: width,
		}
	}
	cases := []struct {
		name string
		p    *Panel
		rows []presentation.HistoryRow
		want bool
	}{
		{"appending a page", panel(rowsWithIDs("a", "b")), rowsWithIDs("a", "b", "c", "d"), true},
		{"empty table never appends", panel(nil), rowsWithIDs("a", "b"), false},
		{"same length is a replace", panel(rowsWithIDs("a", "b")), rowsWithIDs("a", "b"), false},
		{"changed prefix is a replace", panel(rowsWithIDs("a", "b")), rowsWithIDs("a", "x", "c"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.p.canAppendRows(tc.rows); got != tc.want {
				t.Errorf("canAppendRows = %v; want %v", got, tc.want)
			}
		})
	}
}
