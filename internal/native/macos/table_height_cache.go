//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

// rowHeightKey captures every input to historyRowHeight that changes its
// result. A reload usually shifts the same cards by one position; matching
// keys let the panel reuse AppKit's text measurements instead of laying out
// every visible row again on the main thread.
type rowHeightKey struct {
	width       float64
	kind        string
	title       string
	preview     string
	note        string
	imagePath   string
	imageWidth  int
	imageHeight int
	files       int
	textLines   int
	imageMax    int
	noteDisplay settings.NoteDisplay
	language    i18n.Language
}

func historyRowHeightKey(row presentation.HistoryRow, display presentation.PanelDisplay, width float64) rowHeightKey {
	files := len(row.Files)
	if files > maxRowFiles {
		files = maxRowFiles
	}
	return rowHeightKey{
		width:       width,
		kind:        row.Kind,
		title:       row.Title,
		preview:     row.Preview,
		note:        row.Note,
		imagePath:   row.ImagePath,
		imageWidth:  row.ImageWidth,
		imageHeight: row.ImageHeight,
		files:       files,
		textLines:   display.TextMaxLines,
		imageMax:    display.ImageMaxHeight,
		noteDisplay: display.NoteDisplay,
		language:    i18n.Current(),
	}
}

// measureRowHeights returns the height of every row at the panel's current
// width. It keeps the cache bounded to the rows that remain mounted, so a
// replacement never retains measurements for a previous list. The label
// measurements travel with the heights so cell fills can reuse them.
func (p *Panel) measureRowHeights(rows []presentation.HistoryRow) []float64 {
	width := p.rowWidth()
	heights := make([]float64, len(rows))
	measurements := make([]rowMeasurement, len(rows))
	cache := make(map[rowHeightKey]rowMeasurement, len(rows))
	for index, row := range rows {
		key := historyRowHeightKey(row, p.display, width)
		measurement, ok := p.rowHeightCache[key]
		if !ok {
			measurement.height, measurement = historyRowMeasurement(row, p.display, width)
		}
		heights[index] = measurement.heightAt(p.rowRevealProgress(row.ID))
		measurements[index] = measurement
		cache[key] = measurement
	}
	p.rowMetrics = measurements
	p.rowHeightCache = cache
	p.rowHeightsWidth = width
	return heights
}

// rowMetricsAt returns the measured label block for a mounted row. The
// layout pass checks its width before using it, so a cell laid out against
// another width still measures its own text.
func (p *Panel) rowMetricsAt(index int) rowMeasurement {
	if index >= 0 && index < len(p.rowMetrics) {
		return p.rowMetrics[index]
	}
	return rowMeasurement{}
}
