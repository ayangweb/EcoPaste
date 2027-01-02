//go:build darwin

package macos

import (
	"math"
	"strings"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

// rowContentLeft is the x where the content column starts.
func rowContentLeft() float64 {
	return historyRowTextLeft + historyRowIconSize + historyRowGap
}

// rowContentWidth returns the content column width for a cell of width.
func rowContentWidth(width float64) float64 {
	content := width - historyRowInsetX - historyRowTextInset - rowContentLeft()
	if content < 40 {
		content = 40
	}
	return content
}

// fitImageSize scales an image's natural size to fit the content column
// and the configured maximum height without upscaling small images.
func fitImageSize(natural CGSize, maxWidth, maxHeight float64) CGSize {
	return cgSize(presentation.FitSize(panelSize(natural), maxWidth, maxHeight))
}

// wrappedLines reports how many lines text occupies in a column of width
// at the given text style, capped at maxLines.
func wrappedLines(text string, style rowTextStyle, width float64, maxLines int) int {
	if strings.TrimSpace(text) == "" {
		return 0
	}
	if maxLines == 1 {
		// One line is the answer whatever the width is; wrapping cannot
		// change a height that is already capped at a single line.
		return 1
	}
	rect := send[CGRect](nsString(text), sel("boundingRectWithSize:options:attributes:"),
		CGSize{Width: width, Height: 1e7}, uint64(1|2), style.attributes)
	lineHeight := style.lineHeight
	if lineHeight <= 0 {
		lineHeight = historyRowLineHeight
	}
	lines := int(math.Round(rect.Size.Height / lineHeight))
	if lines < 1 {
		lines = 1
	}
	if maxLines > 0 && lines > maxLines {
		lines = maxLines
	}
	return lines
}

func fontLineHeight(font objc.ID) float64 {
	ascender := send[float64](font, sel("ascender"))
	descender := send[float64](font, sel("descender"))
	leading := send[float64](font, sel("leading"))
	return ascender - descender + leading
}

// rowColorTextInset is the horizontal space the inline color marker takes
// from the title column.
func rowColorTextInset() float64 {
	return historyRowColorSwatchSize + historyRowColorSwatchGap
}

// rowTextContentWidth narrows a text column when the row carries a visible
// color marker. Measurement and layout share this so cached wrapped heights
// match the frame the marker leaves for the title.
func rowTextContentWidth(row presentation.HistoryRow, width float64) float64 {
	if _, ok := rowSwatchFor(row); !ok {
		return width
	}
	if width -= rowColorTextInset(); width < 40 {
		width = 40
	}
	return width
}

func layoutHistoryRow(cell objc.ID, size CGSize) {
	if visible := send[CGRect](cell, sel("visibleRect")); visible.Size.Width > 0 {
		if available := visible.Origin.X + visible.Size.Width; available < size.Width {
			size.Width = available
		}
	}
	left := historyRowTextLeft
	icon := viewWithTag(cell, rowIconTag)
	badge := viewWithTag(cell, rowOrderTag)
	badgeSize := min(historyRowIconSize, selectionBadgeDiameter)
	setFrame(badge, left+(historyRowIconSize-badgeSize)/2, (size.Height-badgeSize)/2, badgeSize, badgeSize)
	setFrame(icon, left, (size.Height-historyRowIconSize)/2, historyRowIconSize, historyRowIconSize)

	contentLeft := rowContentLeft()
	contentRight := size.Width - historyRowInsetX - historyRowTextInset
	if contentRight-contentLeft < 48 {
		contentRight = contentLeft + 48
	}
	width := contentRight - contentLeft
	if width < 40 {
		width = 40
	}

	detail := viewWithTag(cell, rowDetailTag)
	title := viewWithTag(cell, rowTitleTag)
	preview := viewWithTag(cell, rowPreviewTag)
	imageView := viewWithTag(cell, rowImageTag)

	layout := rowLayoutFor(cell)
	if layout == nil {
		setFrame(detail, contentLeft, rowPadY, width, detailLineHeight)
		return
	}

	titleWidth := width
	if layout.showColor {
		titleWidth = max(width-rowColorTextInset(), 40)
	}
	blockHeight, titleHeight, previewHeight := measureRowContent(layout, titleWidth)
	displayedHeight := blockHeight
	noteHeight := 0.0
	if layout.hoverNote != "" {
		if layout.hoverWidth != width || layout.hoverHeight <= 0 {
			layout.hoverHeight = rowNoteBodyHeight(layout.hoverNote, width, layout.hoverLines)
			layout.hoverWidth = width
		}
		noteHeight = layout.hoverHeight
		noteBlock := noteHeight + contentDetailGap + detailLineHeight
		displayedHeight = noteBlock + (blockHeight-noteBlock)*layout.reveal
	}
	y := (size.Height - displayedHeight) / 2
	if y < rowPadY {
		y = rowPadY
	}
	setFrame(detail, contentLeft, y, width, detailLineHeight)
	contentBottom := y + detailLineHeight + contentDetailGap
	contentTop := y + displayedHeight
	// Both bodies share a fixed top edge and a clipped content viewport. A
	// shrinking image or file list must never paint over the metadata.
	host := title.Send(sel("superview"))
	clipBottom, clipTop := 0.0, size.Height
	if layout.hoverNote != "" {
		clipBottom, clipTop = contentBottom, contentTop
		if layout.showColor {
			// The 20pt marker extends 2pt beyond its 16pt title line.
			clipBottom -= (historyRowColorSwatchSize - titleLineHeight) / 2
			clipTop += (historyRowColorSwatchSize - titleLineHeight) / 2
		}
	}
	setFrame(host, 0, clipBottom, size.Width, max(clipTop-clipBottom, 0))
	host.Send(sel("setBoundsOrigin:"), CGPoint{Y: clipBottom})
	if layout.hoverNote != "" {
		layoutRowNote(cell, rowHoverNoteTag, contentLeft, contentTop-noteHeight, width, noteHeight)
		contentBottom = contentTop - (blockHeight - contentDetailGap - detailLineHeight)
	}
	if layout.noteText != "" {
		noteHeight := layout.measureNote(width) - noteContentGap
		layoutRowNote(cell, rowNoteTag, contentLeft, contentBottom, width, noteHeight)
		contentBottom += noteHeight + noteContentGap
	}

	switch {
	case layout.noteOnly:
		layoutRowNote(cell, rowTitleTag, contentLeft, contentBottom, width, titleHeight)
	case layout.showImage:
		imageSize := fitImageSize(layout.imageSize, width, layout.maxImageH)
		setFrame(imageView, contentLeft, contentBottom, imageSize.Width, imageSize.Height)
		title.Send(sel("setHidden:"), true)
		preview.Send(sel("setHidden:"), true)
	case len(layout.files) > 0:
		rows := len(layout.files)
		for index := 0; index < rows; index++ {
			fileY := contentBottom + float64(rows-1-index)*(fileRowHeight+fileRowGap)
			icon := viewWithTag(cell, fileRowIconTag(index))
			label := viewWithTag(cell, fileRowLabelTag(index))
			setFrame(icon, contentLeft, fileY+(fileRowHeight-fileRowIconSize)/2, fileRowIconSize, fileRowIconSize)
			setFrame(label, contentLeft+fileRowIconSize+fileRowIconTextGap, fileY+(fileRowHeight-previewLineHeight)/2,
				width-fileRowIconSize-fileRowIconTextGap, previewLineHeight)
		}
	default:
		titleY := contentBottom
		if previewHeight > 0 {
			setFrame(preview, contentLeft, contentBottom, titleWidth, previewHeight)
			titleY = contentBottom + previewHeight + previewTitleGap
		}
		titleX := contentLeft
		if layout.showColor {
			swatch := rowColorSwatchView(cell)
			setFrame(swatch, contentLeft,
				titleY+titleHeight-titleLineHeight+(titleLineHeight-historyRowColorSwatchSize)/2,
				historyRowColorSwatchSize, historyRowColorSwatchSize)
			titleX += rowColorTextInset()
		}
		setFrame(title, titleX, titleY, titleWidth, titleHeight)
	}
}

// measureRowContent shares text measurements between block centering and
// label frames, avoiding a second AppKit wrapping pass during layout.
func measureRowContent(layout *rowLayout, width float64) (height, titleHeight, previewHeight float64) {
	// The color marker narrows only the original title, never the note surface.
	noteWidth := width
	if layout.showColor {
		noteWidth += rowColorTextInset()
	}
	noteHeight := layout.measureNote(noteWidth)
	switch {
	case layout.noteOnly:
		if layout.textHeights.valid && layout.measuredWidth == width {
			titleHeight = layout.textHeights.titleHeight
		} else {
			titleHeight = rowNoteBodyHeight(layout.titleText, width, layout.titleMax)
		}
		return titleHeight + contentDetailGap + detailLineHeight, titleHeight, 0
	case layout.showImage:
		return fitImageSize(layout.imageSize, width, layout.maxImageH).Height + noteHeight + contentDetailGap + detailLineHeight, 0, 0
	case len(layout.files) > 0:
		rows := float64(len(layout.files))
		return rows*fileRowHeight + (rows-1)*fileRowGap + noteHeight + contentDetailGap + detailLineHeight, 0, 0
	case layout.textHeights.valid && layout.measuredWidth == width:
		// historyRowHeight already wrapped these labels at this width; laying
		// the cell out again must not ask AppKit to measure the same text.
		titleHeight = layout.textHeights.titleHeight
		previewHeight = layout.textHeights.previewHeight
		block := titleHeight
		if layout.hasPreview && previewHeight > 0 {
			block += previewTitleGap + previewHeight
		}
		return block + noteHeight + contentDetailGap + detailLineHeight, titleHeight, previewHeight
	default:
		titleLines := wrappedLines(layout.titleText, rowTextStyleFor(historyRowTitleSize, layout.titleWeight), width, layout.titleMax)
		titleHeight = float64(max(titleLines, 1)) * titleLineHeight
		block := titleHeight
		if layout.hasPreview {
			if lines := wrappedLines(layout.previewText, rowTextStyleFor(historyRowPreviewSize, 0), width, layout.previewMax); lines > 0 {
				previewHeight = float64(lines) * previewLineHeight
				block += previewTitleGap + previewHeight
			}
		}
		return block + noteHeight + contentDetailGap + detailLineHeight, titleHeight, previewHeight
	}
}

// rowTextHeights is the measured label block of a text row. valid is false
// for image and file rows, whose layout never wraps labels.
type rowTextHeights struct {
	titleHeight   float64
	previewHeight float64
	noteHeight    float64
	valid         bool
}

// rowMeasurement couples a card's natural height with the label block it
// measured. The panel keeps one beside each row height so filling a cell
// reuses those measurements instead of wrapping the same text again.
type rowMeasurement struct {
	width          float64
	height         float64
	revealedHeight float64
	normal         rowTextHeights
	revealed       rowTextHeights
}

func (m rowMeasurement) heightAt(reveal float64) float64 {
	return m.height + (m.revealedHeight-m.height)*reveal
}

func historyRowMeasurement(row presentation.HistoryRow, display presentation.PanelDisplay, width float64) (float64, rowMeasurement) {
	contentWidth := rowContentWidth(width)
	height, normal := measureRowDisplay(row, display, contentWidth, false)
	measurement := rowMeasurement{width: contentWidth, normal: normal, revealedHeight: height + 2*rowPadY}
	if display.NoteDisplay == settings.NoteDisplayHover && strings.TrimSpace(row.Note) != "" {
		revealedHeight, revealed := measureRowDisplay(row, display, contentWidth, true)
		measurement.revealedHeight = revealedHeight + 2*rowPadY
		measurement.revealed = revealed
	}
	measurement.height = height + 2*rowPadY
	return measurement.height, measurement
}

func measureRowDisplay(row presentation.HistoryRow, display presentation.PanelDisplay, contentWidth float64, reveal bool) (float64, rowTextHeights) {
	noteMode := presentation.HistoryNoteReplacesContent(row.Note, display.NoteDisplay, reveal)
	noteHeight := 0.0
	if display.NoteDisplay == settings.NoteDisplayBoth {
		noteHeight = rowNoteHeight(presentation.HistoryNotePreview(row.Note), contentWidth, min(max(display.TextMaxLines, 1), 2))
	}
	layout := &rowLayout{maxImageH: float64(display.ImageMaxHeight)}
	if noteMode {
		titleHeight := rowNoteBodyHeight(strings.TrimSpace(row.Note), contentWidth, display.TextMaxLines)
		return titleHeight + contentDetailGap + detailLineHeight, rowTextHeights{titleHeight: titleHeight, valid: true}
	}
	contentWidth = rowTextContentWidth(row, contentWidth)
	if row.ImagePath != "" {
		natural := CGSize{Width: float64(row.ImageWidth), Height: float64(row.ImageHeight)}
		return fitImageSize(natural, contentWidth, layout.maxImageH).Height + noteHeight + contentDetailGap + detailLineHeight, rowTextHeights{noteHeight: noteHeight}
	}
	if len(row.Files) > 0 {
		rows := len(row.Files)
		if rows > maxRowFiles {
			rows = maxRowFiles
		}
		return float64(rows)*fileRowHeight + float64(rows-1)*fileRowGap + noteHeight + contentDetailGap + detailLineHeight, rowTextHeights{noteHeight: noteHeight}
	}
	title, preview, _ := historyRowText(row, display, reveal)
	titleMax := max(display.TextMaxLines, 1)
	previewMax := 0
	if preview != "" && display.TextMaxLines > 1 {
		titleMax = 1
		previewMax = min(display.TextMaxLines-1, 4)
	} else {
		preview = ""
	}
	titleLines := wrappedLines(title, rowTextStyleFor(historyRowTitleSize, historyRowTitleWeight(row.Kind)), contentWidth, titleMax)
	heights := rowTextHeights{titleHeight: float64(max(titleLines, 1)) * titleLineHeight, noteHeight: noteHeight, valid: true}
	block := heights.titleHeight
	if preview != "" {
		if lines := wrappedLines(preview, rowTextStyleFor(historyRowPreviewSize, 0), contentWidth, previewMax); lines > 0 {
			heights.previewHeight = float64(lines) * previewLineHeight
			block += previewTitleGap + heights.previewHeight
		}
	}
	return block + noteHeight + contentDetailGap + detailLineHeight, heights
}

const historyRowTextInset = 16.0
