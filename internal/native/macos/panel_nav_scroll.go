//go:build darwin

package macos

import (
	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

var (
	navScrollClass objc.Class
	navsByScroll   = map[objc.ID]*panelNav{}
)

func registerNavScrollClass() error {
	var err error
	navScrollClass, err = objc.RegisterClass("EcoPasteNavScrollView", class("NSScrollView"), nil, nil,
		[]objc.MethodDef{{Cmd: sel("scrollWheel:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			// Leave precise trackpad gestures and their momentum to AppKit.
			// A conventional wheel reports lines on the vertical axis, so map
			// those lines to horizontal movement in this single-row control.
			nav := navsByScroll[self]
			if nav != nil {
				// A later user gesture wins over a collection whose label has
				// not arrived yet; mounting it must not undo manual scrolling.
				nav.revealPending = false
			}
			if nav != nil && !send[bool](event, sel("hasPreciseScrollingDeltas")) &&
				send[float64](event, sel("scrollingDeltaX")) == 0 {
				clip := self.Send(sel("contentView"))
				x := bounds(clip).Origin.X - send[float64](event, sel("scrollingDeltaY"))*send[float64](self, sel("horizontalLineScroll"))
				nav.scrollTo(x)
				return
			}
			sendSuper[objc.ID](self, navScrollClass, sel("scrollWheel:"), event)
		}}})
	if err == nil {
		// Precise gestures still use AppKit's responsive scrolling path.
		objc.ID(navScrollClass).Class().AddMethod(sel("isCompatibleWithResponsiveScrolling"),
			objc.NewIMP(func(objc.ID, objc.SEL) bool { return true }), "B@:")
	}
	return err
}

func (n *panelNav) buildScrollView() {
	n.scroll = objc.ID(navScrollClass).Send(sel("new"))
	n.scroll.Send(sel("setBorderType:"), int64(0))
	n.scroll.Send(sel("setDrawsBackground:"), false)
	// A scrollbar would take height away from the single row when macOS
	// uses legacy scrollers. The native scroll view still handles gestures.
	n.scroll.Send(sel("setHasHorizontalScroller:"), false)
	n.scroll.Send(sel("setHasVerticalScroller:"), false)
	n.scroll.Send(sel("setHorizontalLineScroll:"), panelNavCapsuleH)
	n.scroll.Send(sel("setHorizontalScrollElasticity:"), int64(1)) // NSScrollElasticityNone
	n.scroll.Send(sel("setVerticalScrollElasticity:"), int64(1))
	clip := n.scroll.Send(sel("contentView"))
	clip.Send(sel("setDrawsBackground:"), false)
	navsByScroll[n.scroll] = n
	n.surface.Send(sel("addSubview:"), n.scroll)
	n.scroll.Send(sel("release"))

	// The document keeps the bar's existing empty-space drag behavior.
	n.document = objc.ID(navBackgroundClass).Send(sel("new"))
	n.document.Send(sel("setAutoresizesSubviews:"), false)
	navsByBackground[n.document] = n
	n.scroll.Send(sel("setDocumentView:"), n.document)
	n.document.Send(sel("release"))
}

func (n *panelNav) layout() {
	reveal := n.selectionVisible()
	setFrame(n.effect, 0, 0, n.width, panelNavHeight)
	setFrame(n.tint, 0, 0, n.width, panelNavHeight)
	clip := n.scroll.Send(sel("contentView"))
	offset := bounds(clip).Origin.X
	viewportWidth := max(1, n.width-panelNavPadding-panelNavPaddingEnd-panelNavActionSize-panelNavCapsuleGap)
	setFrame(n.scroll, panelNavPadding, 0, viewportWidth, panelNavHeight)
	n.pad = panelNavCapsulePad
	x := 0.0
	for index, capsule := range n.capsules {
		width := capsuleWidth(n.items[index].label, panelNavCapsulePad)
		setFrame(capsule, x, (panelNavHeight-panelNavCapsuleH)/2, width, panelNavCapsuleH)
		x += width + panelNavCapsuleGap
	}
	setFrame(n.document, 0, 0, max(viewportWidth, x-panelNavCapsuleGap), panelNavHeight)
	n.scrollTo(offset)
	// The action stays outside the scrolling document.
	setFrame(n.plus, n.width-panelNavPaddingEnd-panelNavActionSize,
		(panelNavHeight-panelNavActionSize)/2, panelNavActionSize, panelNavActionSize)
	if reveal {
		n.revealSelection(false)
	}
}

func (n *panelNav) scrollTo(x float64) {
	clip := n.scroll.Send(sel("contentView"))
	limit := max(0, bounds(n.document).Size.Width-bounds(clip).Size.Width)
	clip.Send(sel("scrollToPoint:"), CGPoint{X: min(max(x, 0), limit)})
	n.scroll.Send(sel("reflectScrolledClipView:"), clip)
}

func (n *panelNav) revealSelection(context bool) {
	spans := make([]presentation.CollectionSpan, len(n.capsules))
	for index, capsule := range n.capsules {
		frame := send[CGRect](capsule, sel("frame"))
		spans[index] = presentation.CollectionSpan{Start: frame.Origin.X, End: frame.Origin.X + frame.Size.Width}
	}
	visible := bounds(n.scroll.Send(sel("contentView")))
	for index, item := range n.items {
		if n.isSelected(item) && index < len(spans) {
			span := spans[index]
			if context {
				var ok bool
				span, ok = presentation.CollectionRevealSpan(spans, index, visible.Size.Width)
				if !ok {
					return
				}
			}
			// Move only as far as needed for the requested interval. For an
			// oversized selected capsule, keep its leading edge reachable.
			x := max(visible.Origin.X, span.End-visible.Size.Width)
			x = min(x, span.Start)
			n.scrollTo(x)
			n.revealPending = false
			return
		}
	}
}

// Keep a visible selection in view when labels or the viewport resize, while
// preserving manual scrolling away from the selected collection.
func (n *panelNav) selectionVisible() bool {
	visible := bounds(n.scroll.Send(sel("contentView")))
	for index, item := range n.items {
		if n.isSelected(item) && index < len(n.capsules) {
			frame := send[CGRect](n.capsules[index], sel("frame"))
			return frame.Size.Width > 0 && frame.Origin.X >= visible.Origin.X-0.5 &&
				frame.Origin.X+frame.Size.Width <= visible.Origin.X+visible.Size.Width+0.5
		}
	}
	return false
}
