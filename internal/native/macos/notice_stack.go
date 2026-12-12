//go:build darwin

package macos

import (
	"time"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

const (
	noticeCollapsedPeek      = 14.0
	noticeCollapsedScaleStep = 0.05
)

var (
	noticeStackClass  objc.Class
	noticeButtonClass objc.Class
	noticeHostsByView = map[objc.ID]*noticeHost{}
)

func registerNoticeStack() {
	var err error
	noticeStackClass, err = objc.RegisterClass("EcoPasteNoticeStack", class("NSView"), nil, nil, []objc.MethodDef{
		{Cmd: sel("hitTest:"), Fn: func(self objc.ID, _ objc.SEL, point CGPoint) objc.ID {
			hit := sendSuper[objc.ID](self, noticeStackClass, sel("hitTest:"), point)
			if hit == self {
				if host := noticeHostsByView[self]; host == nil || !pointInRect(point, host.stackBounds) {
					return 0
				}
			}
			return hit
		}},
		{Cmd: sel("mouseDown:"), Fn: func(objc.ID, objc.SEL, objc.ID) {}},
		{Cmd: sel("mouseEntered:"), Fn: func(self objc.ID, _ objc.SEL, _ objc.ID) {
			if host := noticeHostsByView[self]; host != nil {
				host.hoverStack(true, time.Now())
			}
		}},
		{Cmd: sel("mouseExited:"), Fn: func(self objc.ID, _ objc.SEL, event objc.ID) {
			if host := noticeHostsByView[self]; host != nil {
				host.pointerExited(event)
			}
		}},
		{Cmd: sel("accessibilityPerformPress"), Fn: func(self objc.ID, _ objc.SEL) bool {
			if host := noticeHostsByView[self]; host != nil && len(host.cards) > 1 {
				host.hoverStack(!host.expanded, time.Now())
				return true
			}
			return false
		}},
	})
	if err != nil {
		panic(err)
	}
	noticeButtonClass, err = objc.RegisterClass("EcoPasteNoticeButton", iconButtonClass, nil, nil, []objc.MethodDef{
		{Cmd: sel("becomeFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
			accepted := sendSuper[bool](self, noticeButtonClass, sel("becomeFirstResponder"))
			scheduleNoticeFocusChange(self)
			return accepted
		}},
		{Cmd: sel("resignFirstResponder"), Fn: func(self objc.ID, _ objc.SEL) bool {
			accepted := sendSuper[bool](self, noticeButtonClass, sel("resignFirstResponder"))
			scheduleNoticeFocusChange(self)
			return accepted
		}},
	})
	if err != nil {
		panic(err)
	}
}

func newNoticeButton() objc.ID {
	button := objc.ID(noticeButtonClass).Send(sel("alloc")).Send(sel("initWithFrame:"), CGRect{})
	iconButtonHovers[button] = newViewTransition(button)
	return button
}

func scheduleNoticeFocusChange(button objc.ID) {
	// AppKit has not yet stored the new firstResponder inside these callbacks.
	// Reconcile after it finishes, including when a sticky stack has no clock.
	if noticeTarget != 0 {
		noticeTarget.Send(sel("performSelector:withObject:afterDelay:"), sel("noticeFocusChanged:"), button, 0.0)
	}
}

func (h *noticeHost) newStack() {
	h.stack = objc.ID(noticeStackClass).Send(sel("new"))
	h.stack.Send(sel("setFrame:"), bounds(h.owner))
	h.stack.Send(sel("setAutoresizingMask:"), uint64(2|16))
	h.stack.Send(sel("setAccessibilityElement:"), true)
	h.stack.Send(sel("setAccessibilityRole:"), nsString("AXGroup"))
	h.stack.Send(sel("setAccessibilityLabel:"), nsString(i18n.T(i18n.NoticeStack)))
	h.stack.Send(sel("setAccessibilityHelp:"), nsString(i18n.T(i18n.NoticeStackHelp)))
	noticeHostsByView[h.stack] = h
	h.owner.Send(sel("addSubview:"), h.stack)
}

func (h *noticeHost) hoverStack(hovered bool, now time.Time) {
	if h.closed {
		return
	}
	h.advancePaused(now, h.paused())
	h.hovered = hovered && len(h.cards) > 0
	h.consumeAdvance(now, true)
	h.sync(now)
}

func (h *noticeHost) pointerExited(event objc.ID) {
	inside := false
	if event != 0 && h.visible() {
		point := send[CGPoint](h.window(), sel("mouseLocationOutsideOfEventStream"))
		point = send[CGPoint](h.stack, sel("convertPoint:fromView:"), point, objc.ID(0))
		inside = pointInRect(point, h.stackBounds)
	}
	h.hoverStack(inside, time.Now())
}

func (h *noticeHost) trackStack(rect CGRect) {
	h.stack.Send(sel("setFrame:"), bounds(h.owner))
	if rect == h.stackBounds {
		return
	}
	if h.tracking != 0 {
		h.stack.Send(sel("removeTrackingArea:"), h.tracking)
		h.tracking = 0
	}
	h.stackBounds = rect
	if rect.Size.Width == 0 || rect.Size.Height == 0 {
		h.hovered, h.expanded = false, false
		return
	}
	// Child views also forward native enter/exit events, but share this boundary
	// so crossing a card's edge into a gap does not collapse the stack.
	area := objc.ID(class("NSTrackingArea")).Send(sel("alloc")).Send(
		sel("initWithRect:options:owner:userInfo:"), rect, uint64(1|128), h.stack, objc.ID(0))
	h.stack.Send(sel("addTrackingArea:"), area)
	h.tracking = area
	area.Send(sel("release"))
}

func (h *noticeHost) closeStack() {
	if h.tracking != 0 {
		h.stack.Send(sel("removeTrackingArea:"), h.tracking)
		h.tracking = 0
	}
	delete(noticeHostsByView, h.stack)
	h.stack.Send(sel("removeFromSuperview"))
	h.stack.Send(sel("release"))
	h.stack = 0
}

func unionNoticeRect(a, b CGRect) CGRect {
	if a.Size.Width == 0 || a.Size.Height == 0 {
		return b
	}
	left, bottom := min(a.Origin.X, b.Origin.X), min(a.Origin.Y, b.Origin.Y)
	right := max(a.Origin.X+a.Size.Width, b.Origin.X+b.Size.Width)
	top := max(a.Origin.Y+a.Size.Height, b.Origin.Y+b.Size.Height)
	return CGRect{Origin: CGPoint{X: left, Y: bottom}, Size: CGSize{Width: right - left, Height: top - bottom}}
}
