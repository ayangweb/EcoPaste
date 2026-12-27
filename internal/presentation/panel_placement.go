package presentation

// PanelScreenMargin keeps the panel a visible distance from a screen edge.
const PanelScreenMargin = 8.0

// dragVisibleMargin is how much of a dragged window must remain on a screen
// after the drop. Borderless windows can otherwise be dragged completely away
// with no title bar left to grab.
const dragVisibleMargin = 24.0

// PanelPlacement says where the clipboard panel opens. Frame is the
// remembered frame used by the remember mode.
type PanelPlacement struct {
	Mode     string
	Frame    Rect
	HasFrame bool
}

// PanelOrigin computes a panel's origin for a placement mode: the saved
// position, the center of the screen with the pointer, or the pointer itself
// with the panel hanging below it. A mode without a usable saved frame falls
// back to centering, matching the settings behavior for a fresh install.
func PanelOrigin(mode string, size Size, mouse Point, screens []Screen, saved *Point) Point {
	if len(screens) == 0 {
		return Point{X: mouse.X, Y: mouse.Y - size.Height}
	}
	screen, _ := ScreenForPoint(mouse, screens)
	switch mode {
	case "remember":
		if saved != nil {
			frame := Rect{X: saved.X, Y: saved.Y, Width: size.Width, Height: size.Height}
			if remembered, found := ScreenForRect(frame, screens); found {
				return clampOrigin(*saved, size, remembered.Frame)
			}
		}
		fallthrough
	case "center":
		bounds := screen.Frame
		return clampOrigin(Point{
			X: bounds.X + (bounds.Width-size.Width)/2,
			Y: bounds.Y + (bounds.Height-size.Height)/2,
		}, size, bounds)
	default:
		return clampOrigin(Point{X: mouse.X, Y: mouse.Y - size.Height}, size, screen.Frame)
	}
}

// DialogOrigin centers a dialog over an anchor window, such as the clipboard
// panel or the settings window, and keeps it inside the anchor's screen.
func DialogOrigin(size Size, panel Rect, screens []Screen) Point {
	origin := Point{
		X: panel.X + (panel.Width-size.Width)/2,
		Y: panel.Y + (panel.Height-size.Height)/2,
	}
	if screen, ok := ScreenForPoint(panel.Center(), screens); ok {
		return clampOrigin(origin, size, screen.Frame)
	}
	return origin
}

// DragOrigin lets a borderless panel cross the menu bar and move to another
// display, but keeps a grabbable part on some screen. Platforms with titled
// windows already do this; a borderless window needs the guard itself.
func DragOrigin(origin Point, size Size, screens []Screen) Point {
	if len(screens) == 0 {
		return origin
	}
	rect := Rect{X: origin.X, Y: origin.Y, Width: size.Width, Height: size.Height}
	if rectOnAnyScreen(rect, screens) {
		return origin
	}
	screen, ok := ScreenForRect(rect, screens)
	if !ok {
		screen, ok = ScreenForPoint(rect.Center(), screens)
	}
	if !ok {
		return origin
	}
	bounds := screen.Frame
	return Point{
		X: clampAxis(origin.X, size.Width, bounds.X, bounds.Right()),
		Y: clampAxis(origin.Y, size.Height, bounds.Y, bounds.Top()),
	}
}

func rectOnAnyScreen(rect Rect, screens []Screen) bool {
	for _, screen := range screens {
		frame := screen.Frame
		width := min(rect.Right(), frame.Right()) - max(rect.X, frame.X)
		height := min(rect.Top(), frame.Top()) - max(rect.Y, frame.Y)
		if width >= dragVisibleMargin && height >= dragVisibleMargin {
			return true
		}
	}
	return false
}

func clampAxis(origin, length, screenMin, screenMax float64) float64 {
	if origin+length < screenMin+dragVisibleMargin {
		return screenMin + dragVisibleMargin - length
	}
	if origin > screenMax-dragVisibleMargin {
		return screenMax - dragVisibleMargin
	}
	return origin
}

func clampOrigin(origin Point, size Size, bounds Rect) Point {
	minX := bounds.X + PanelScreenMargin
	minY := bounds.Y + PanelScreenMargin
	maxX := max(minX, bounds.X+bounds.Width-size.Width-PanelScreenMargin)
	maxY := max(minY, bounds.Y+bounds.Height-size.Height-PanelScreenMargin)
	return Point{
		X: min(max(origin.X, minX), maxX),
		Y: min(max(origin.Y, minY), maxY),
	}
}
