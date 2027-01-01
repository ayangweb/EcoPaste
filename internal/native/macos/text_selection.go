//go:build darwin

package macos

import "github.com/ebitengine/purego/objc"

// copyNativeSelection preserves NSTextView's rich copy behavior. Plain copy
// extracts through NSString so AppKit's UTF-16 range also handles emoji.
// The caller consumes the key even if selection copying fails.
func copyNativeSelection(view objc.ID, plain bool) {
	if !nativeTextSelected(view) {
		return
	}
	if !plain {
		view.Send(sel("copy:"), objc.ID(0))
		return
	}
	writeNativePlainSelection(view, generalPasteboard())
}

func writeNativePlainSelection(view, board objc.ID) {
	if !nativeTextSelected(view) || board == 0 {
		return
	}
	text := send[objc.ID](view, sel("string"))
	selection := send[NSRange](view, sel("selectedRange"))
	fragment := send[objc.ID](text, sel("substringWithRange:"), selection)
	board.Send(sel("clearContents"))
	board.Send(sel("setString:forType:"), fragment, nsString(TypeString))
}
