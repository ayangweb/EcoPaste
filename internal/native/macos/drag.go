//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

// nsNotFound is the NSIndexSet sentinel for "no such index".
const nsNotFound = int(^uint(0) >> 1)

// writeDragItems fills the dragging pasteboard with everything the dragged
// rows offer and reports whether the drag may start. The table view asks for
// the pasteboard before the session begins, so every item is written here:
// rewriting it later, once the session exists, would leave targets reading
// whatever the rewrite happened to produce.
//
// The payload is read synchronously because AppKit builds the dragging
// pasteboard at that moment.
func (p *Panel) writeDragItems(pasteboard, rowIndexes objc.ID) bool {
	if p.drag == nil || pasteboard == 0 || rowIndexes == 0 {
		return false
	}
	var written bool
	// The items and URLs below are autoreleased; the pasteboard copies them
	// while writing, so the pool can drain as soon as the call returns.
	apple.WithAutoreleasePool(func() {
		items := objc.ID(class("NSMutableArray")).Send(sel("array"))
		for index := int(send[int64](rowIndexes, sel("firstIndex"))); index != nsNotFound; index = int(send[int64](rowIndexes, sel("indexGreaterThanIndex:"), index)) {
			if index < 0 || index >= len(p.rows) {
				break
			}
			payload, ok := p.drag(p.rows[index].ID)
			if !ok {
				continue
			}
			rowItems, ok := dragPasteboardItems(payload)
			if !ok {
				continue
			}
			items.Send(sel("addObjectsFromArray:"), rowItems)
		}
		if send[int64](items, sel("count")) == 0 {
			return
		}
		pasteboard.Send(sel("clearContents"))
		written = pasteboard.Send(sel("writeObjects:"), items) != 0
	})
	return written
}

// dragPasteboardItems turns one payload into pasteboard writers:
//
//   - files become one item each, so a drop target receives every path;
//   - images become one item carrying PNG, TIFF and the staged file URL, which
//     covers rich editors and file-only targets alike;
//   - text becomes one item with its plain, rich and link representations, so
//     the receiver picks the one it reads.
func dragPasteboardItems(payload presentation.DragPayload) (objc.ID, bool) {
	items := objc.ID(class("NSMutableArray")).Send(sel("array"))
	hasText := payload.Text != "" || payload.HTML != "" || payload.RTF != "" || payload.URL != ""
	hasMedia := hasText || len(payload.ImageData) > 0
	if len(payload.Files) > 0 {
		for index, path := range payload.Files {
			item := newPasteboardItem()
			item.Send(sel("setString:forType:"), fileURLString(path), nsString(TypeFileURL))
			if index == 0 {
				setDragText(item, payload)
				if len(payload.ImageData) > 0 {
					item.Send(sel("setData:forType:"), nsData(payload.ImageData), nsString(TypePNG))
				}
			}
			items.Send(sel("addObject:"), item)
			item.Send(sel("release"))
		}
		return items, true
	}
	if !hasMedia {
		return 0, false
	}
	item := newPasteboardItem()
	setDragText(item, payload)
	if len(payload.ImageData) > 0 {
		// AppKit derives the TIFF flavour itself when the item is written, so
		// only PNG has to be set; encoding TIFF here would decode and re-encode
		// a full screenshot on every drag start.
		item.Send(sel("setData:forType:"), nsData(payload.ImageData), nsString(TypePNG))
		if payload.ImageFile != "" {
			item.Send(sel("setString:forType:"), fileURLString(payload.ImageFile), nsString(TypeFileURL))
		}
	}
	items.Send(sel("addObject:"), item)
	item.Send(sel("release"))
	return items, true
}

func setDragText(item objc.ID, payload presentation.DragPayload) {
	if payload.Text != "" {
		item.Send(sel("setString:forType:"), nsString(payload.Text), nsString(TypeString))
	}
	if payload.URL != "" {
		item.Send(sel("setString:forType:"), nsString(payload.URL), nsString(TypeURL))
	}
	if payload.HTML != "" {
		item.Send(sel("setString:forType:"), nsString(payload.HTML), nsString(TypeHTML))
	}
	if payload.RTF != "" {
		item.Send(sel("setString:forType:"), nsString(payload.RTF), nsString(TypeRTF))
	}
}

// newPasteboardItem returns a retained empty item; the caller releases it
// once the array that hands it to AppKit holds it.
func newPasteboardItem() objc.ID {
	return objc.ID(class("NSPasteboardItem")).Send(sel("new"))
}

// fileURLString renders a path the way NSURL writes public.file-url, so the
// receiving application can resolve it without guessing at separators or
// escaping.
func fileURLString(path string) objc.ID {
	return objc.ID(class("NSURL")).Send(sel("fileURLWithPath:"), nsString(path)).Send(sel("absoluteString"))
}
