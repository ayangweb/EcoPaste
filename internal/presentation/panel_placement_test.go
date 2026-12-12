package presentation

import "testing"

func testScreens() []Screen {
	main := Rect{X: 0, Y: 0, Width: 1512, Height: 982}
	second := Rect{X: 1512, Y: 0, Width: 1920, Height: 1080}
	return []Screen{{Frame: main}, {Frame: second}}
}

func TestPanelOriginFollowsCursor(t *testing.T) {
	size := Size{Width: 420, Height: 560}
	origin := PanelOrigin("followCursor", size, Point{X: 800, Y: 700}, testScreens(), nil)
	if origin.X != 800 || origin.Y != 700-560 {
		t.Fatalf("origin = %+v", origin)
	}
}

func TestPanelOriginClampsToScreenEdge(t *testing.T) {
	size := Size{Width: 420, Height: 560}
	origin := PanelOrigin("followCursor", size, Point{X: 1500, Y: 100}, testScreens(), nil)
	if origin.X != 1512-420-PanelScreenMargin {
		t.Fatalf("x = %v", origin.X)
	}
	if origin.Y != PanelScreenMargin {
		t.Fatalf("y = %v", origin.Y)
	}
}

func TestPanelOriginAllowsWorkAreaOverlap(t *testing.T) {
	size := Size{Width: 420, Height: 560}
	origin := PanelOrigin("followCursor", size, Point{X: 800, Y: 970}, testScreens(), nil)
	if origin.X != 800 || origin.Y != 970-560 {
		t.Fatalf("origin = %+v", origin)
	}
}

func TestPanelOriginCentersOnPointerScreen(t *testing.T) {
	size := Size{Width: 420, Height: 560}
	origin := PanelOrigin("center", size, Point{X: 2000, Y: 500}, testScreens(), nil)
	if origin.X != 1512+(1920-420)/2 || origin.Y != (1080-560)/2 {
		t.Fatalf("origin = %+v", origin)
	}
}

func TestPanelOriginRememberFallsBackWhenOffScreen(t *testing.T) {
	size := Size{Width: 420, Height: 560}
	saved := Point{X: 5000, Y: 5000}
	origin := PanelOrigin("remember", size, Point{X: 800, Y: 500}, testScreens(), &saved)
	if origin.X != (1512-420)/2 || origin.Y != (982-560)/2 {
		t.Fatalf("origin = %+v", origin)
	}
}

func TestPanelOriginRememberRestoresSavedPosition(t *testing.T) {
	size := Size{Width: 420, Height: 560}
	saved := Point{X: 300, Y: 200}
	origin := PanelOrigin("remember", size, Point{X: 800, Y: 500}, testScreens(), &saved)
	if origin.X != 300 || origin.Y != 200 {
		t.Fatalf("origin = %+v", origin)
	}
}

func TestPanelOriginPicksNearestScreenFromDisplayGap(t *testing.T) {
	size := Size{Width: 420, Height: 560}
	screens := []Screen{
		{Frame: Rect{X: 0, Y: 0, Width: 1000, Height: 800}},
		{Frame: Rect{X: 1100, Y: 0, Width: 800, Height: 800}},
	}
	origin := PanelOrigin("center", size, Point{X: 1070, Y: 400}, screens, nil)
	if origin.X != 1100+(800-420)/2 || origin.Y != (800-560)/2 {
		t.Fatalf("origin = %+v", origin)
	}
}

func TestPanelOriginRememberClampsPartiallyVisibleFrame(t *testing.T) {
	size := Size{Width: 420, Height: 560}
	saved := Point{X: 3400, Y: -120}
	origin := PanelOrigin("remember", size, Point{X: 800, Y: 500}, testScreens(), &saved)
	if origin.X != 1512+1920-420-PanelScreenMargin || origin.Y != PanelScreenMargin {
		t.Fatalf("origin = %+v", origin)
	}
}

func TestPanelOriginKeepsTopLeftVisibleOnTinyScreen(t *testing.T) {
	size := Size{Width: 420, Height: 560}
	screens := []Screen{{Frame: Rect{X: -300, Y: 100, Width: 300, Height: 400}}}
	origin := PanelOrigin("center", size, Point{X: -100, Y: 300}, screens, nil)
	if origin.X != -300+PanelScreenMargin || origin.Y != 100+PanelScreenMargin {
		t.Fatalf("origin = %+v", origin)
	}
}

func TestDialogOriginFollowsPanelCenter(t *testing.T) {
	panel := Rect{X: 1000, Y: 277, Width: 420, Height: 560}
	origin := DialogOrigin(Size{Width: 400, Height: 150}, panel, testScreens())
	if origin.X != 1010 || origin.Y != 482 {
		t.Fatalf("origin = %+v", origin)
	}
}

func TestDialogOriginClampsToPanelScreen(t *testing.T) {
	panel := Rect{X: 1512, Y: 0, Width: 420, Height: 560}
	origin := DialogOrigin(Size{Width: 500, Height: 700}, panel, testScreens())
	if origin.X != 1512+PanelScreenMargin || origin.Y != PanelScreenMargin {
		t.Fatalf("origin = %+v", origin)
	}
}

func dragScreens() []Screen {
	return []Screen{
		{Frame: Rect{X: 0, Y: 0, Width: 1512, Height: 982}},
		{Frame: Rect{X: 0, Y: 982, Width: 1512, Height: 982}},
	}
}

func TestDragOriginAllowsMenuBarAndUpperScreen(t *testing.T) {
	size := Size{Width: 420, Height: 618}
	for _, origin := range []Point{
		{X: 500, Y: 900},  // crossing from the lower screen into the upper one
		{X: 500, Y: 1400}, // fully on the screen above
		{X: 500, Y: 1000}, // over the lower screen's menu bar
	} {
		if got := DragOrigin(origin, size, dragScreens()); got != origin {
			t.Errorf("origin %+v was clamped to %+v", origin, got)
		}
	}
}

func TestDragOriginKeepsPartOfRectOnScreen(t *testing.T) {
	size := Size{Width: 420, Height: 618}
	screens := dragScreens()
	cases := []struct {
		name   string
		origin Point
		want   Point
	}{
		{name: "above every screen", origin: Point{X: 500, Y: 1950}, want: Point{X: 500, Y: 1940}},
		{name: "below every screen", origin: Point{X: 500, Y: -700}, want: Point{X: 500, Y: -594}},
		{name: "left of every screen", origin: Point{X: -500, Y: 300}, want: Point{X: -396, Y: 300}},
		{name: "right of every screen", origin: Point{X: 2000, Y: 300}, want: Point{X: 1488, Y: 300}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			if got := DragOrigin(test.origin, size, screens); got != test.want {
				t.Fatalf("origin = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestDragOriginStillReachableOnSmallScreen(t *testing.T) {
	size := Size{Width: 420, Height: 618}
	screens := []Screen{{Frame: Rect{X: -300, Y: 100, Width: 300, Height: 400}}}
	if got := DragOrigin(Point{X: -800, Y: 300}, size, screens); got != (Point{X: -696, Y: 300}) {
		t.Fatalf("origin = %+v", got)
	}
}

func TestDragOriginAllowsSideBySideScreens(t *testing.T) {
	size := Size{Width: 420, Height: 560}
	screens := []Screen{
		{Frame: Rect{X: 0, Y: 0, Width: 1512, Height: 982}},
		{Frame: Rect{X: 1512, Y: 0, Width: 1920, Height: 1080}},
	}
	for _, origin := range []Point{
		{X: 1400, Y: 300}, // straddling the boundary
		{X: 2000, Y: 300}, // fully on the display to the right
	} {
		if got := DragOrigin(origin, size, screens); got != origin {
			t.Errorf("origin %+v was clamped to %+v", origin, got)
		}
	}
}
