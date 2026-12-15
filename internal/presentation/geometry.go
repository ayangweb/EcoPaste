package presentation

import "math"

// Point is a location in desktop screen points.
type Point struct {
	X float64
	Y float64
}

// Size is a width and height in desktop screen points.
type Size struct {
	Width  float64
	Height float64
}

// Rect is a rectangle in desktop screen points. X and Y are its bottom-left
// origin; platforms that report a top-left screen space convert at the edge.
type Rect struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// Right returns the x coordinate of the rectangle's right edge.
func (r Rect) Right() float64 { return r.X + r.Width }

// Top returns the y coordinate of the rectangle's top edge.
func (r Rect) Top() float64 { return r.Y + r.Height }

// Center returns the rectangle's center point.
func (r Rect) Center() Point {
	return Point{X: r.X + r.Width/2, Y: r.Y + r.Height/2}
}

// FitSize scales natural to fit maxWidth and maxHeight without upscaling it.
// Invalid natural dimensions fall back to the largest square that fits.
func FitSize(natural Size, maxWidth, maxHeight float64) Size {
	if maxWidth < 1 {
		maxWidth = 1
	}
	if maxHeight < 20 {
		maxHeight = 20
	}
	if natural.Width <= 0 || natural.Height <= 0 {
		edge := math.Min(maxHeight, maxWidth)
		return Size{Width: edge, Height: edge}
	}
	scale := math.Min(maxWidth/natural.Width, maxHeight/natural.Height)
	if scale > 1 {
		scale = 1
	}
	return Size{
		Width:  math.Max(natural.Width*scale, 1),
		Height: math.Max(natural.Height*scale, 1),
	}
}

// Screen is one display's full frame. The visible frame is deliberately not
// used for panel placement: the panel may open over the menu bar or taskbar
// instead of being kept inside the work area.
type Screen struct {
	Frame Rect
}

// IntersectRect returns the overlap of a and b, or false when they do not
// overlap.
func IntersectRect(a, b Rect) (Rect, bool) {
	x := math.Max(a.X, b.X)
	y := math.Max(a.Y, b.Y)
	right := math.Min(a.Right(), b.Right())
	top := math.Min(a.Top(), b.Top())
	if right <= x || top <= y {
		return Rect{}, false
	}
	return Rect{X: x, Y: y, Width: right - x, Height: top - y}, true
}

// ScreenForPoint prefers the screen containing point and otherwise picks the
// nearest one, so a cursor in a gap between displays still resolves to a
// sensible screen.
func ScreenForPoint(point Point, screens []Screen) (Screen, bool) {
	for _, screen := range screens {
		if rectContains(screen.Frame, point) {
			return screen, true
		}
	}
	var nearest Screen
	bestDistance := 0.0
	for index, screen := range screens {
		distance := pointDistance(point, screen.Frame)
		if index == 0 || distance < bestDistance {
			nearest = screen
			bestDistance = distance
		}
	}
	return nearest, len(screens) > 0
}

// ScreenForRect returns the screen intersecting the rectangle the most. A
// remembered frame that is partly off screen still resolves to that screen
// instead of jumping to the screen under the pointer.
func ScreenForRect(rect Rect, screens []Screen) (Screen, bool) {
	var best Screen
	bestArea := 0.0
	for _, screen := range screens {
		if area := intersectionArea(rect, screen.Frame); area > bestArea {
			best = screen
			bestArea = area
		}
	}
	return best, bestArea > 0
}

func rectContains(rect Rect, point Point) bool {
	return point.X >= rect.X && point.X < rect.Right() &&
		point.Y >= rect.Y && point.Y < rect.Top()
}

func intersectionArea(a, b Rect) float64 {
	width := math.Min(a.Right(), b.Right()) - math.Max(a.X, b.X)
	height := math.Min(a.Top(), b.Top()) - math.Max(a.Y, b.Y)
	if width <= 0 || height <= 0 {
		return 0
	}
	return width * height
}

func pointDistance(point Point, rect Rect) float64 {
	dx := max(rect.X-point.X, 0, point.X-rect.Right())
	dy := max(rect.Y-point.Y, 0, point.Y-rect.Top())
	return dx*dx + dy*dy
}
