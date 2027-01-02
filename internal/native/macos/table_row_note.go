//go:build darwin

package macos

import (
	"strings"
	"unsafe"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

const (
	rowNotePaddingX = 8.0
	rowNotePaddingY = 4.0
	rowNoteIconSize = 13.0
	rowNoteIconGap  = 6.0
	rowNoteRadius   = 6.0
	noteContentGap  = 6.0
)

// The same native surface follows the visible note label in all three modes.
// Keeping it inside the body viewport also clips it during a hover collapse.
var (
	associatedRowNoteSurfaceKey byte
	rowNoteIconImage            objc.ID
)

func rowNoteSurfaceView(cell objc.ID) objc.ID {
	return objc.ID(objcGetAssociatedObject(uintptr(cell), uintptr(unsafe.Pointer(&associatedRowNoteSurfaceKey))))
}

func addRowNoteChrome(cell, content objc.ID) {
	surface := objc.ID(classNSBox).Send(sel("new"))
	objcSetAssociatedObject(uintptr(cell), uintptr(unsafe.Pointer(&associatedRowNoteSurfaceKey)),
		uintptr(surface), associationRetainNonatomic)
	surface.Send(sel("setBoxType:"), int64(4))
	surface.Send(sel("setTitlePosition:"), int64(0))
	surface.Send(sel("setBorderWidth:"), 0.0)
	surface.Send(sel("setCornerRadius:"), rowNoteRadius)
	surface.Send(sel("setAccessibilityElement:"), false)
	surface.Send(sel("setAccessibilityHidden:"), true)
	surface.Send(sel("setHidden:"), true)
	content.Send(sel("addSubview:"), surface)
	surface.Send(sel("release"))

	icon := newRowImageView(rowNoteIconTag)
	icon.Send(sel("setAccessibilityHidden:"), true)
	icon.Send(sel("setImage:"), rowNoteIconImage)
	icon.Send(sel("setHidden:"), true)
	content.Send(sel("addSubview:"), icon)
	icon.Send(sel("release"))
}

func rowNoteTextWidth(width float64) float64 {
	return max(width-2*rowNotePaddingX-rowNoteIconSize-rowNoteIconGap, 1)
}

func rowNoteBodyHeight(note string, width float64, maxLines int) float64 {
	lines := wrappedLines(note, rowTextStyleFor(historyRowPreviewSize, 0), rowNoteTextWidth(width), max(maxLines, 1))
	return float64(max(lines, 1))*previewLineHeight + 2*rowNotePaddingY
}

func rowNoteHeight(note string, width float64, maxLines int) float64 {
	if strings.TrimSpace(note) == "" {
		return 0
	}
	return rowNoteBodyHeight(note, width, maxLines) + noteContentGap
}

func (layout *rowLayout) measureNote(width float64) float64 {
	if layout.noteText == "" {
		return 0
	}
	if layout.noteWidth != width || layout.noteHeight <= 0 {
		layout.noteHeight = rowNoteHeight(layout.noteText, width, layout.noteMax)
		layout.noteWidth = width
	}
	return layout.noteHeight
}

func layoutRowNote(cell objc.ID, labelTag int64, x, y, width, height float64) {
	setFrame(rowNoteSurfaceView(cell), x, y, width, height)
	setFrame(viewWithTag(cell, rowNoteIconTag), x+rowNotePaddingX,
		y+height-rowNotePaddingY-(previewLineHeight+rowNoteIconSize)/2, rowNoteIconSize, rowNoteIconSize)
	setFrame(viewWithTag(cell, labelTag), x+rowNotePaddingX+rowNoteIconSize+rowNoteIconGap,
		y+rowNotePaddingY, rowNoteTextWidth(width), height-2*rowNotePaddingY)
}

func applyRowNoteSemantics(cell objc.ID, note string, mode settings.NoteDisplay, layout *rowLayout) {
	for _, tag := range []int64{rowTitleTag, rowNoteTag, rowHoverNoteTag} {
		label := viewWithTag(cell, tag)
		label.Send(sel("setAccessibilityLabel:"), objc.ID(0))
		label.Send(sel("setToolTip:"), objc.ID(0))
	}
	if strings.TrimSpace(note) != "" {
		tag := int64(rowNoteTag)
		if layout.hoverNote != "" {
			tag = rowHoverNoteTag
		} else if layout.noteOnly {
			tag = rowTitleTag
		}
		label := viewWithTag(cell, tag)
		description := nsString(i18n.T(i18n.NoteDetailPrefix) + strings.TrimSpace(note))
		label.Send(sel("setAccessibilityLabel:"), description)
		// Hover mode already reveals the original body at the same position.
		if mode != settings.NoteDisplayHover {
			label.Send(sel("setToolTip:"), description)
		}
	}
}

func applyRowNoteColors(cell objc.ID, selected bool) {
	ink := objc.ID(classNSColor).Send(sel("labelColor"))
	icon := objc.ID(classNSColor).Send(sel("secondaryLabelColor"))
	alpha := 0.045
	if appearanceIsDark(cell) {
		alpha = 0.08
	}
	if selected {
		ink = objc.ID(classNSColor).Send(sel("alternateSelectedControlTextColor"))
		icon = ink.Send(sel("colorWithAlphaComponent:"), 0.85)
		alpha = 0.12
	}
	rowNoteSurfaceView(cell).Send(sel("setFillColor:"), ink.Send(sel("colorWithAlphaComponent:"), alpha))
	viewWithTag(cell, rowNoteIconTag).Send(sel("setContentTintColor:"), icon)
}
