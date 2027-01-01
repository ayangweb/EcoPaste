//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

// NSPopover content layout contract
//
// An NSPopover owns the frame of its content view. When the popover is shown,
// AppKit places that view at an inner origin (about 13pt) inside the popover
// frame to leave room for the arrow and shadow. Writing the root view's frame
// with origin (0,0) therefore shifts every subview into that chrome margin:
// visible padding collapses and text hugs the popover edge. Static popovers
// avoid this by sizing the view only once; dynamic content (preview, and the
// shortcut sheet historically) breaks when it re-frames the root on update.
//
// Every popover must therefore change its content size through
// setPopoverContentSize, which preserves the origin AppKit assigned, and must
// never move the root content view on show or refresh.
const popoverContentPadding = 14.0

// newPopoverContentView creates the root view of a popover and sizes it to the
// requested content size. Subviews are laid out in this coordinate space using
// popoverContentPadding for the outer breathing room.
func newPopoverContentView(width, height float64) objc.ID {
	view := objc.ID(class("NSView")).Send(sel("new"))
	view.Send(sel("setAutoresizesSubviews:"), false)
	setFrame(view, 0, 0, width, height)
	return view
}

// newPopoverController wraps a content view in the NSViewController an
// NSPopover requires.
func newPopoverController(view objc.ID) objc.ID {
	controller := objc.ID(class("NSViewController")).Send(sel("new"))
	controller.Send(sel("setView:"), view)
	return controller
}

// setPopoverContentSize updates the popover's content size and resizes its
// content view while preserving the origin AppKit assigned inside the popover
// frame. Always resize through this helper instead of calling setFrame on the
// root view, otherwise the content shifts into the popover chrome.
func setPopoverContentSize(popover, view objc.ID, width, height float64) {
	popover.Send(sel("setContentSize:"), CGSize{Width: width, Height: height})
	frame := send[CGRect](view, sel("frame"))
	setFrame(view, frame.Origin.X, frame.Origin.Y, width, height)
}

// popoverContentBounds returns the shared padded content rect for a popover of
// the given content size. Business views may subdivide it further, but the
// outer padding stays the same everywhere.
func popoverContentBounds(width, height, padding float64) CGRect {
	return CGRect{
		Origin: CGPoint{X: padding, Y: padding},
		Size:   CGSize{Width: width - 2*padding, Height: height - 2*padding},
	}
}

// showPopover is the single entry point for presenting a popover so every
// surface anchors the same way.
func showPopover(popover, ofView objc.ID, rect CGRect, edge uint64) {
	showPopoverWithKeys(popover, ofView, rect, edge, nil)
}

func showPopoverWithKeys(popover, ofView objc.ID, rect CGRect, edge uint64, key func(objc.ID) bool) {
	registerInteractionPopover(popover, send[objc.ID](ofView, sel("window")), key)
	popover.Send(sel("showRelativeToRect:ofView:preferredEdge:"), rect, ofView, edge)
	if !send[bool](popover, sel("isShown")) {
		forgetInteractionPopover(popover)
	}
}

// newPopoverContentScrollView builds a borderless, transparent scroll view for
// scrolling popover content. Its frame must always span the full popover width
// (see layoutPopoverContentScroll) so the scroller hugs the right edge; the
// content padding lives inside the document view instead of shrinking the
// scroll view.
func newPopoverContentScrollView() objc.ID {
	scroll := objc.ID(class("NSScrollView")).Send(sel("new"))
	scroll.Send(sel("setHasVerticalScroller:"), true)
	scroll.Send(sel("setAutohidesScrollers:"), true)
	scroll.Send(sel("setDrawsBackground:"), false)
	scroll.Send(sel("setBorderType:"), int64(0))
	return scroll
}

// layoutPopoverContentScroll places a content scroll view across the full
// popover width. Keeping the horizontal origin at 0 and the width at the full
// content width pins the vertical scroller to the popover's right edge; the
// document view's own inset provides the horizontal content padding.
func layoutPopoverContentScroll(scroll objc.ID, y, width, height float64) {
	setFrame(scroll, 0, y, width, height)
}

// sidePopoverAnchor points at a row's vertical center on the panel's left or
// right edge, whichever has more room for a popover of the given width, so
// the popover opens beside the panel with its arrow on the row.
func (p *Panel) sidePopoverAnchor(rowID string, width float64) (CGRect, uint64) {
	frame := bounds(p.view)
	centerY := frame.Size.Height / 2
	if index := p.rowIndex(rowID); index >= 0 {
		rowRect := send[CGRect](p.table, sel("rectOfRow:"), int64(index))
		inView := send[CGRect](p.table, sel("convertRect:toView:"), rowRect, p.view)
		centerY = inView.Origin.Y + inView.Size.Height/2
	}
	centerY = min(max(centerY, 0), frame.Size.Height)

	rect := CGRect{Origin: CGPoint{X: frame.Size.Width - 1, Y: centerY - 1}, Size: CGSize{Width: 1, Height: 2}}
	edge := uint64(2) // NSMaxXEdge
	if window := p.view.Send(sel("window")); window != 0 {
		win := send[CGRect](window, sel("frame"))
		rightRoom, leftRoom := 0.0, 0.0
		if screen, ok := presentation.ScreenForRect(panelRect(win), screensBounds()); ok {
			rightRoom = screen.Frame.Right() - (win.Origin.X + win.Size.Width)
			leftRoom = win.Origin.X - screen.Frame.X
		}
		if rightRoom < width+presentation.PanelScreenMargin && rightRoom < leftRoom {
			rect.Origin.X = 0
			edge = 0 // NSMinXEdge
		}
	}
	return rect, edge
}
