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
	colorSwatchValues    sync.Map // objc.ID -> rowSwatch

	associatedRowColorSwatchKey byte
)

func registerColorSwatchViewClass() error {
	colorSwatchViewsOnce.Do(func() {
		colorSwatchViewClass, colorSwatchViewsErr = objc.RegisterClass("EcoPasteColorSwatchView", class("NSView"), nil, nil,
			[]objc.MethodDef{
				{Cmd: sel("dealloc"), Fn: func(self objc.ID, cmd objc.SEL) {
					colorSwatchValues.Delete(self)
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

func setRowSwatch(view objc.ID, swatch rowSwatch) {
	colorSwatchValues.Store(view, swatch)
	view.Send(sel("setNeedsDisplay:"), true)
}

func rowSwatchValue(view objc.ID) (rowSwatch, bool) {
	value, ok := colorSwatchValues.Load(view)
	if !ok {
		return rowSwatch{}, false
	}
	return value.(rowSwatch), true
}

func clearRowColorSwatch(view objc.ID) {
	colorSwatchValues.Delete(view)
	view.Send(sel("setNeedsDisplay:"), true)
}

// rowSwatch is one parsed marker: a solid color or a native gradient. The
// zero value is empty, so callers only need the boolean to decide whether the
// row carries a marker.
type rowSwatch struct {
	color    rowColor
	gradient *rowGradient
}

// rowSwatchFor resolves the marker of a row whose title still shows the copied
// value. Four-digit hex carries an alpha channel, so a value like #1490 is a
// fully transparent color and still deserves a marker.
func rowSwatchFor(row presentation.HistoryRow) (rowSwatch, bool) {
	if row.SubKind != "color" {
		return rowSwatch{}, false
	}
	if color, ok := parseRowColor(row.Title); ok {
		return rowSwatch{color: color}, true
	}
	if gradient, ok := parseRowGradient(row.Title); ok {
		return rowSwatch{gradient: &gradient}, true
	}
	return rowSwatch{}, false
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
	value, ok := rowSwatchFor(row)
	if !ok {
		clearRowColorSwatch(swatch)
		swatch.Send(sel("setHidden:"), true)
		return false
	}
	setRowSwatch(swatch, value)
	swatch.Send(sel("setHidden:"), false)
	return true
}

func drawRowColorSwatch(self objc.ID, _ objc.SEL, _ CGRect) {
	swatch, ok := rowSwatchValue(self)
	if !ok {
		return
	}
	rect := bounds(self)
	if swatch.gradient != nil {
		drawRowGradientSwatch(rect, *swatch.gradient)
		return
	}
	color := swatch.color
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

// drawRowGradientSwatch paints a gradient into the same two stacked circles
// the solid path uses: a half-opacity disc under a full-opacity core. Both
// circles draw the gradient over the same rect, so only the opacity steps at
// the ring and the color stays continuous.
func drawRowGradientSwatch(rect CGRect, gradient rowGradient) {
	if rect.Size.Width <= 0 || rect.Size.Height <= 0 || len(gradient.stops) < 2 {
		return
	}
	for _, stop := range gradient.stops {
		if stop.Alpha < 1 {
			drawRowColorChecks(rect)
			break
		}
	}
	inner := CGRect{
		Origin: CGPoint{X: rect.Origin.X + historyRowColorSwatchRing, Y: rect.Origin.Y + historyRowColorSwatchRing},
		Size: CGSize{
			Width:  rect.Size.Width - 2*historyRowColorSwatchRing,
			Height: rect.Size.Height - 2*historyRowColorSwatchRing,
		},
	}
	drawRowGradientCircle(rect, rect, gradient, 0.5)
	drawRowGradientCircle(inner, rect, gradient, 1)
}

// drawRowGradientCircle clips to mark and draws the gradient over draw, with
// every stop's alpha scaled by alphaScale.
func drawRowGradientCircle(mark, draw CGRect, gradient rowGradient, alphaScale float64) {
	colors := objc.ID(class("NSMutableArray")).Send(sel("array"))
	for _, stop := range gradient.stops {
		colors.Send(sel("addObject:"), objc.ID(classNSColor).Send(sel("colorWithSRGBRed:green:blue:alpha:"),
			stop.Red, stop.Green, stop.Blue, stop.Alpha*alphaScale))
	}
	native := objc.ID(class("NSGradient")).Send(sel("alloc")).Send(sel("initWithColors:"), colors)
	if native == 0 {
		return
	}
	defer native.Send(sel("release"))
	objc.ID(class("NSGraphicsContext")).Send(sel("saveGraphicsState"))
	defer objc.ID(class("NSGraphicsContext")).Send(sel("restoreGraphicsState"))
	objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), mark).Send(sel("addClip"))
	if gradient.kind == gradientRadial {
		// NSGradient measures the relative center from the middle of the
		// rect with the AppKit y axis pointing up; CSS measures it from the
		// top-left corner with y pointing down.
		native.Send(sel("drawInRect:relativeCenterPosition:"), draw,
			CGPoint{X: 2*gradient.centerX - 1, Y: 1 - 2*gradient.centerY})
		return
	}
	// NSGradient angles are counterclockwise from the x axis; CSS angles are
	// clockwise from up.
	native.Send(sel("drawInRect:angle:"), draw, 90-gradient.angle)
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
