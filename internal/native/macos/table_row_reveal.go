//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

// Both native bodies stay mounted, so reversing a hover continues from the
// current opacity without replacing labels, images or file icons.
func applyHistoryRowReveal(cell objc.ID, progress float64) {
	layout := rowLayoutFor(cell)
	if layout == nil {
		return
	}
	if layout.hoverNote == "" {
		progress = 1
	}
	layout.reveal = progress
	text := !layout.showImage && len(layout.files) == 0
	setRowBodyVisibility(viewWithTag(cell, rowTitleTag), text, progress)
	setRowBodyVisibility(viewWithTag(cell, rowPreviewTag), text && layout.hasPreview, progress)
	setRowBodyVisibility(viewWithTag(cell, rowImageTag), layout.showImage, progress)
	setRowBodyVisibility(rowColorSwatchView(cell), layout.showColor, progress)
	for index := range maxRowFiles {
		setRowBodyVisibility(viewWithTag(cell, fileRowIconTag(index)), index < len(layout.files), progress)
		setRowBodyVisibility(viewWithTag(cell, fileRowLabelTag(index)), index < len(layout.files), progress)
	}
	setRowBodyVisibility(viewWithTag(cell, rowHoverNoteTag), layout.hoverNote != "", 1-progress)
	noteOpacity := 1.0
	if layout.hoverNote != "" {
		noteOpacity = 1 - progress
	}
	showNote := layout.noteText != "" || layout.noteOnly || layout.hoverNote != ""
	setRowBodyVisibility(rowNoteSurfaceView(cell), showNote, noteOpacity)
	setRowBodyVisibility(viewWithTag(cell, rowNoteIconTag), showNote, noteOpacity)
}

func setRowBodyVisibility(view objc.ID, visible bool, opacity float64) {
	view.Send(sel("setAlphaValue:"), opacity)
	view.Send(sel("setHidden:"), !visible || opacity <= 0)
}
