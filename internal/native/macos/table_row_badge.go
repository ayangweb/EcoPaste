//go:build darwin

package macos

import (
	"strconv"
	"sync"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

const (
	selectionBadgeDiameter = 18.0
	selectionBadgeStroke   = 1.5
)

var (
	selectionBadgeClass objc.Class
	selectionBadgeOnce  sync.Once
	selectionBadgeErr   error

	// selectionBadgePositions holds the click-order number drawn inside each
	// badge; zero draws the empty selection circle. Cells are reused, so the
	// value lives beside the view instead of inside the drawn string.
	selectionBadgePositions sync.Map // objc.ID -> int
)

func registerSelectionBadgeViewClass() error {
	selectionBadgeOnce.Do(func() {
		selectionBadgeClass, selectionBadgeErr = objc.RegisterClass("EcoPasteSelectionBadge", class("NSView"), nil, nil,
			[]objc.MethodDef{
				{Cmd: sel("dealloc"), Fn: func(self objc.ID, cmd objc.SEL) {
					selectionBadgePositions.Delete(self)
					sendSuper[objc.ID](self, selectionBadgeClass, cmd)
				}},
				{Cmd: sel("tag"), Fn: func(objc.ID, objc.SEL) int64 { return rowOrderTag }},
				{Cmd: sel("drawRect:"), Fn: drawSelectionBadge},
				{Cmd: sel("viewDidChangeEffectiveAppearance"), Fn: func(self objc.ID, _ objc.SEL) {
					sendSuper[objc.ID](self, selectionBadgeClass, sel("viewDidChangeEffectiveAppearance"))
					self.Send(sel("setNeedsDisplay:"), true)
				}},
			})
	})
	return selectionBadgeErr
}

func newSelectionBadge() objc.ID {
	view := objc.ID(selectionBadgeClass).Send(sel("new"))
	view.Send(sel("setHidden:"), true)
	view.Send(sel("setAccessibilityElement:"), false)
	return view
}

func setSelectionBadgePosition(view objc.ID, position int) {
	if view == 0 {
		return
	}
	previous := selectionBadgePosition(view)
	if previous == position {
		return
	}
	if position > 0 {
		selectionBadgePositions.Store(view, position)
	} else {
		selectionBadgePositions.Delete(view)
	}
	view.Send(sel("setNeedsDisplay:"), true)
}

func selectionBadgePosition(view objc.ID) int {
	value, ok := selectionBadgePositions.Load(view)
	if !ok {
		return 0
	}
	return value.(int)
}

// drawSelectionBadge paints an empty ring for unchecked rows and an inverted
// numbered disc for checked rows. Selected cards already use the system
// selection fill, so the disc switches to the selected text color and the
// number keeps the selection color, staying legible in both appearances.
func drawSelectionBadge(self objc.ID, _ objc.SEL, _ CGRect) {
	rect := bounds(self)
	diameter := min(rect.Size.Width, rect.Size.Height, selectionBadgeDiameter)
	if diameter <= 0 {
		return
	}
	circle := CGRect{
		Origin: CGPoint{
			X: rect.Origin.X + (rect.Size.Width-diameter)/2,
			Y: rect.Origin.Y + (rect.Size.Height-diameter)/2,
		},
		Size: CGSize{Width: diameter, Height: diameter},
	}
	position := selectionBadgePosition(self)
	if position <= 0 {
		inset := selectionBadgeStroke / 2
		ring := CGRect{
			Origin: CGPoint{X: circle.Origin.X + inset, Y: circle.Origin.Y + inset},
			Size:   CGSize{Width: diameter - selectionBadgeStroke, Height: diameter - selectionBadgeStroke},
		}
		path := objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), ring)
		path.Send(sel("setLineWidth:"), selectionBadgeStroke)
		objc.ID(classNSColor).Send(sel("secondaryLabelColor")).Send(sel("setStroke"))
		path.Send(sel("stroke"))
		return
	}
	disc := objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), circle)
	objc.ID(classNSColor).Send(sel("alternateSelectedControlTextColor")).Send(sel("setFill"))
	disc.Send(sel("fill"))

	attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
	fontSize := presentation.SelectionBadgeFontSize(position)
	attributes.Send(sel("setObject:forKey:"), objc.ID(classNSFont).Send(sel("systemFontOfSize:weight:"), fontSize, 0.3), nsString("NSFont"))
	attributes.Send(sel("setObject:forKey:"), objc.ID(classNSColor).Send(sel("selectedContentBackgroundColor")), nsString("NSColor"))
	text := nsString(strconv.Itoa(position))
	measured := send[CGSize](text, sel("sizeWithAttributes:"), attributes)
	point := CGPoint{
		X: circle.Origin.X + (circle.Size.Width-measured.Width)/2,
		Y: circle.Origin.Y + (circle.Size.Height-measured.Height)/2,
	}
	text.Send(sel("drawAtPoint:withAttributes:"), point, attributes)
}
