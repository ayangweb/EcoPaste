//go:build darwin

package macos

import (
	"sync"
	"unsafe"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

const (
	historyRowColorSwatchSize = 20.0
	historyRowColorSwatchGap  = 8.0
	historyRowColorSwatchRing = 2.0

	// colorSwatchCheckSize, colorSwatchCheckBase and colorSwatchCheckTone
	// shape the transparency checkerboard behind translucent colors.
	colorSwatchCheckSize = 4.0
	colorSwatchCheckBase = 0.10
	colorSwatchCheckTone = 0.28
)

var (
	colorSwatchViewClass objc.Class
	colorSwatchViewsOnce sync.Once
	colorSwatchViewsErr  error
	colorSwatchColors    sync.Map // objc.ID -> rowColor

	associatedRowColorSwatchKey byte
)

func registerColorSwatchViewClass() error {
	colorSwatchViewsOnce.Do(func() {
		colorSwatchViewClass, colorSwatchViewsErr = objc.RegisterClass("EcoPasteColorSwatchView", class("NSView"), nil, nil,
			[]objc.MethodDef{
				{Cmd: sel("dealloc"), Fn: func(self objc.ID, cmd objc.SEL) {
					colorSwatchColors.Delete(self)
					sendSuper[objc.ID](self, colorSwatchViewClass, cmd)
				}},
				{Cmd: sel("drawRect:"), Fn: drawRowColorSwatch},
			})
	})
	return colorSwatchViewsErr
}

func newRowColorSwatch() objc.ID {
	view := objc.ID(colorSwatchViewClass).Send(sel("new"))
	view.Send(sel("setAccessibilityElement:"), false)
	return view
}

func setRowColorSwatchView(cell, swatch objc.ID) {
	objcSetAssociatedObject(uintptr(cell), uintptr(unsafe.Pointer(&associatedRowColorSwatchKey)),
		uintptr(swatch), associationRetainNonatomic)
}

func rowColorSwatchView(cell objc.ID) objc.ID {
	return objc.ID(objcGetAssociatedObject(uintptr(cell), uintptr(unsafe.Pointer(&associatedRowColorSwatchKey))))
}

func setRowColorSwatch(view objc.ID, color rowColor) {
	colorSwatchColors.Store(view, color)
	view.Send(sel("setNeedsDisplay:"), true)
}

func rowColorSwatchColor(view objc.ID) (rowColor, bool) {
	value, ok := colorSwatchColors.Load(view)
	if !ok {
		return rowColor{}, false
	}
	return value.(rowColor), true
}

func clearRowColorSwatch(view objc.ID) {
	colorSwatchColors.Delete(view)
	view.Send(sel("setNeedsDisplay:"), true)
}

// rowColorSwatch resolves the marker color of a row whose title still shows
// the copied color. Four-digit hex carries an alpha channel, so a value like
// #1490 is a fully transparent color and still deserves a marker.
func rowColorSwatch(row presentation.HistoryRow) (rowColor, bool) {
	if row.SubKind != "color" {
		return rowColor{}, false
	}
	return parseRowColor(row.Title)
}

// applyColorSwatch shows the inline color marker copied from the panel's
// older implementation: a full-strength circle inside a half-opacity ring.
// It returns whether the marker is visible for this row.
func applyColorSwatch(cell objc.ID, row presentation.HistoryRow, visible bool) bool {
	swatch := rowColorSwatchView(cell)
	if swatch == 0 {
		return false
	}
	if !visible {
		clearRowColorSwatch(swatch)
		swatch.Send(sel("setHidden:"), true)
		return false
	}
	color, ok := rowColorSwatch(row)
	if !ok {
		clearRowColorSwatch(swatch)
		swatch.Send(sel("setHidden:"), true)
		return false
	}
	setRowColorSwatch(swatch, color)
	swatch.Send(sel("setHidden:"), false)
	return true
}

func drawRowColorSwatch(self objc.ID, _ objc.SEL, _ CGRect) {
	color, ok := rowColorSwatchColor(self)
	if !ok {
		return
	}
	rect := bounds(self)
	// A translucent color is painted over a checkerboard, so its alpha stays
	// readable and a fully transparent color still fills the marker.
	if color.Alpha < 1 {
		drawRowColorChecks(rect)
	}
	// The ring keeps the original color but at half opacity, matching the
	// two stacked circles in the old UI.
	drawRowColorCircle(rect, color, color.Alpha*0.5)
	inner := CGRect{
		Origin: CGPoint{X: rect.Origin.X + historyRowColorSwatchRing, Y: rect.Origin.Y + historyRowColorSwatchRing},
		Size: CGSize{
			Width:  rect.Size.Width - 2*historyRowColorSwatchRing,
			Height: rect.Size.Height - 2*historyRowColorSwatchRing,
		},
	}
	drawRowColorCircle(inner, color, color.Alpha)
}

// drawRowColorChecks fills the circle with the transparency checkerboard used
// by color pickers. Both tones derive from the label color, so light and dark
// appearances get their own contrast without a second resource.
func drawRowColorChecks(rect CGRect) {
	if rect.Size.Width <= 0 || rect.Size.Height <= 0 {
		return
	}
	oval := objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), rect)
	objc.ID(class("NSGraphicsContext")).Send(sel("saveGraphicsState"))
	oval.Send(sel("addClip"))
	objc.ID(classNSColor).Send(sel("labelColor")).Send(sel("colorWithAlphaComponent:"), colorSwatchCheckBase).Send(sel("setFill"))
	objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), rect).Send(sel("fill"))
	objc.ID(classNSColor).Send(sel("labelColor")).Send(sel("colorWithAlphaComponent:"), colorSwatchCheckTone).Send(sel("setFill"))
	for row := 0; float64(row)*colorSwatchCheckSize < rect.Size.Height; row++ {
		for column := 0; float64(column)*colorSwatchCheckSize < rect.Size.Width; column++ {
			if (row+column)%2 == 0 {
				continue
			}
			square := CGRect{
				Origin: CGPoint{
					X: rect.Origin.X + float64(column)*colorSwatchCheckSize,
					Y: rect.Origin.Y + float64(row)*colorSwatchCheckSize,
				},
				Size: CGSize{Width: colorSwatchCheckSize, Height: colorSwatchCheckSize},
			}
			objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithRect:"), square).Send(sel("fill"))
		}
	}
	objc.ID(class("NSGraphicsContext")).Send(sel("restoreGraphicsState"))
}

func drawRowColorCircle(rect CGRect, color rowColor, alpha float64) {
	if rect.Size.Width <= 0 || rect.Size.Height <= 0 || alpha <= 0 {
		return
	}
	fill := objc.ID(classNSColor).Send(sel("colorWithSRGBRed:green:blue:alpha:"),
		color.Red, color.Green, color.Blue, alpha)
	fill.Send(sel("setFill"))
	objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), rect).Send(sel("fill"))
}
