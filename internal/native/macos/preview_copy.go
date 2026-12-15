//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

// copyPreviewSelection gives Command-C to the preview text view when the user
// selected part of the preview. The panel's key monitor runs before AppKit
// dispatch, so without this handoff the shortcut would always copy the whole
// entry; calling the text view's own copy: keeps the selected fragment and its
// rich formatting on the pasteboard.
func (p *Panel) copyPreviewSelection(key uint16, flags uint64) bool {
	if key != keyC || userModifiers(flags) != commandModifier || !p.previewSelectionActive() {
		return false
	}
	p.previewText.Send(sel("copy:"), objc.ID(0))
	return true
}

// previewSelectionActive reports whether the preview shows a text selection
// the user can copy. A hidden or closing popover keeps its last text, but such
// a stale selection must not override the list shortcut.
func (p *Panel) previewSelectionActive() bool {
	if p.previewText == 0 || p.previewAnchorHide || p.previewClosing {
		return false
	}
	if p.previewPopover == 0 || !send[bool](p.previewPopover, sel("isShown")) {
		return false
	}
	if p.previewScroll != 0 && send[bool](p.previewScroll, sel("isHidden")) {
		return false
	}
	return send[NSRange](p.previewText, sel("selectedRange")).Length > 0
}
