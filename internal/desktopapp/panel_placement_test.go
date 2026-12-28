//go:build windows || linux

package desktopapp

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
)

func testDisplay(x, y, width, height float32) core.DisplayInfo {
	return core.DisplayInfo{
		Frame: core.Bounds{
			Origin: core.Point{X: core.Points(x), Y: core.Points(y)},
			Size:   core.Size{Width: core.Points(width), Height: core.Points(height)},
		},
	}
}

func TestPanelFrameFollowsCursorBelowPointer(t *testing.T) {
	displays := []core.DisplayInfo{testDisplay(0, 0, 1920, 1080)}
	size := presentation.Size{Width: 420, Height: 560}

	frame := panelFrame("followCursor", size, panelFallbackHeight(), core.Point{X: 500, Y: 300}, displays, nil)
	if frame != (core.WindowFrame{X: 500, Y: 300, Move: true}) {
		t.Fatalf("followCursor frame = %+v, want top-left at pointer (500, 300)", frame)
	}

	frame = panelFrame("followCursor", size, panelFallbackHeight(), core.Point{X: 1900, Y: 1070}, displays, nil)
	want := core.WindowFrame{
		X:    core.Points(1920 - size.Width - presentation.PanelScreenMargin),
		Y:    core.Points(1080 - size.Height - presentation.PanelScreenMargin),
		Move: true,
	}
	if frame != want {
		t.Fatalf("clamped followCursor frame = %+v, want %+v", frame, want)
	}
}

func TestPanelFrameCentersOnPointerDisplay(t *testing.T) {
	displays := []core.DisplayInfo{
		testDisplay(0, 0, 1920, 1080),
		testDisplay(1920, 0, 1280, 1024),
	}
	size := presentation.Size{Width: 420, Height: 560}

	frame := panelFrame("center", size, panelFallbackHeight(), core.Point{X: 2500, Y: 100}, displays, nil)
	want := core.WindowFrame{
		X:    core.Points(1920 + (1280-size.Width)/2),
		Y:    core.Points((1024 - size.Height) / 2),
		Move: true,
	}
	if frame != want {
		t.Fatalf("center frame = %+v, want %+v", frame, want)
	}
}

func TestPanelFrameRememberUsesSavedFrameAndClamps(t *testing.T) {
	displays := []core.DisplayInfo{testDisplay(0, 0, 1920, 1080)}
	size := panelPlacementSize()
	mainHeight := panelFallbackHeight()
	saved := &storage.WindowFrame{X: 300, Y: 200, Width: 420, Height: int64(mainHeight)}

	frame := panelFrame("remember", size, mainHeight, core.Point{X: 1200, Y: 700}, displays, saved)
	if frame != (core.WindowFrame{X: 300, Y: 200, Move: true}) {
		t.Fatalf("remember frame = %+v, want saved frame (300, 200)", frame)
	}

	saved = &storage.WindowFrame{X: -100, Y: -50, Width: 420, Height: int64(mainHeight)}
	frame = panelFrame("remember", size, mainHeight, core.Point{X: 1200, Y: 700}, displays, saved)
	want := core.WindowFrame{
		X:    core.Points(presentation.PanelScreenMargin),
		Y:    core.Points(presentation.PanelScreenMargin),
		Move: true,
	}
	if frame != want {
		t.Fatalf("clamped remember frame = %+v, want %+v", frame, want)
	}

	saved = &storage.WindowFrame{X: 5000, Y: 5000, Width: 420, Height: int64(mainHeight)}
	frame = panelFrame("remember", size, mainHeight, core.Point{X: 250, Y: 150}, displays, saved)
	want = core.WindowFrame{
		X:    core.Points((1920 - size.Width) / 2),
		Y:    core.Points((1080 - size.Height) / 2),
		Move: true,
	}
	if frame != want {
		t.Fatalf("offscreen remember frame = %+v, want centered %+v", frame, want)
	}
}

func TestPanelFrameRememberIgnoresStoredSize(t *testing.T) {
	displays := []core.DisplayInfo{testDisplay(0, 0, 1920, 1080)}
	size := panelPlacementSize()
	mainHeight := panelFallbackHeight()
	mouse := core.Point{X: 1200, Y: 700}

	saved := &storage.WindowFrame{X: 300, Y: 200, Width: 420, Height: int64(mainHeight)}
	want := panelFrame("remember", size, mainHeight, mouse, displays, saved)
	if want != (core.WindowFrame{X: 300, Y: 200, Move: true}) {
		t.Fatalf("remember frame = %+v, want saved top-left (300, 200)", want)
	}

	inflated := &storage.WindowFrame{X: 300, Y: 200, Width: 3191, Height: 4253}
	if got := panelFrame("remember", size, mainHeight, mouse, displays, inflated); got != want {
		t.Fatalf("remember frame with inflated saved size = %+v, want %+v", got, want)
	}
}

func TestPanelFixedFrameReplacesInflatedSizeAndKeepsPosition(t *testing.T) {
	frame := panelFixedFrame(core.WindowFrame{X: 120, Y: 90, Width: 3191, Height: 4253, Move: true})
	want := core.WindowFrame{
		X:      120,
		Y:      90,
		Width:  core.Points(panelWidth),
		Height: core.Points(panelFallbackHeight()),
		Move:   true,
	}
	if frame != want {
		t.Fatalf("panelFixedFrame() = %+v, want %+v", frame, want)
	}
}

func TestPanelPlacerSavesWindowFrame(t *testing.T) {
	state, err := storage.OpenWindowState(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	placer := newPanelPlacer(state, nil)

	placer.saveFrame(core.WindowFrame{Width: 420, Height: 560})
	if _, ok := state.Frame(); ok {
		t.Fatal("frame without Move was saved")
	}

	placer.saveFrame(core.WindowFrame{X: 120.4, Y: 90.6, Width: 419.6, Height: 560.2, Move: true})
	got, ok := state.Frame()
	if !ok {
		t.Fatal("moved frame was not saved")
	}
	want := storage.WindowFrame{X: 120, Y: 91, Width: 420, Height: 560}
	if got != want {
		t.Fatalf("saved frame = %+v, want %+v", got, want)
	}
}
