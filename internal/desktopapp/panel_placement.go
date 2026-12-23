//go:build windows || linux

package desktopapp

import (
	"log/slog"
	"math"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/storage"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

// panelPlacer keeps the clipboard panel on the display chosen by its window
// position setting. NSGo reports desktop geometry with a top-left origin while
// the shared placement rules work in the AppKit-style bottom-left space, so
// frames are flipped at this boundary.
type panelPlacer struct {
	state *storage.WindowState
	mode  func() string
}

func newPanelPlacer(state *storage.WindowState, mode func() string) *panelPlacer {
	return &panelPlacer{state: state, mode: mode}
}

// place moves the panel for its configured position before done shows it.
// apply receives the computed frame and done runs under the app scope only
// when the placement pass finished.
func (p *panelPlacer) place(app *core.Scope, size presentation.Size, apply func(core.WindowFrame), done func()) {
	if p == nil || apply == nil || p.mode == nil {
		done()
		return
	}
	mode := p.mode()
	displays := desktop.Monitors(app)
	app.CursorPoint(func(point core.Point, available bool) {
		if !available {
			app.Post(done)
			return
		}
		frame := panelFrame(mode, size, point, displays, p.saved())
		app.Post(func() {
			apply(frame)
			done()
		})
	})
}

// save records the panel frame when it closes so the remember mode can reopen
// the panel where the user left it.
func (p *panelPlacer) save(panel *desktop.Window) {
	if p == nil || panel == nil {
		return
	}
	p.saveFrame(panel.Frame())
}

func (p *panelPlacer) saveFrame(frame core.WindowFrame) {
	if p == nil || p.state == nil || !frame.Move || frame.Width <= 0 || frame.Height <= 0 {
		return
	}
	err := p.state.SaveFrame(storage.WindowFrame{
		X:      int64(math.Round(float64(frame.X))),
		Y:      int64(math.Round(float64(frame.Y))),
		Width:  int64(math.Round(float64(frame.Width))),
		Height: int64(math.Round(float64(frame.Height))),
	})
	if err != nil {
		slog.Error("save window state", "module", "desktopapp.panel", "error", err)
	}
}

func (p *panelPlacer) saved() *storage.WindowFrame {
	if p == nil || p.state == nil {
		return nil
	}
	if frame, ok := p.state.Frame(); ok {
		return &frame
	}
	return nil
}

// panelFrame computes a panel frame in NSGo's top-left screen coordinates from
// the shared placement policy. saved is the remembered panel frame in those
// same top-left coordinates.
func panelFrame(mode string, size presentation.Size, mouse core.Point, displays []core.DisplayInfo, saved *storage.WindowFrame) core.WindowFrame {
	screens := make([]presentation.Screen, 0, len(displays))
	for _, display := range displays {
		top := float64(display.Frame.Origin.Y)
		height := float64(display.Frame.Size.Height)
		screens = append(screens, presentation.Screen{
			Frame: presentation.Rect{
				X:      float64(display.Frame.Origin.X),
				Y:      -(top + height),
				Width:  float64(display.Frame.Size.Width),
				Height: height,
			},
		})
	}
	var remembered *presentation.Point
	if saved != nil && saved.Width > 0 && saved.Height > 0 {
		remembered = &presentation.Point{
			X: float64(saved.X),
			Y: -(float64(saved.Y) + float64(saved.Height)),
		}
	}
	origin := presentation.PanelOrigin(
		mode,
		size,
		presentation.Point{X: float64(mouse.X), Y: -float64(mouse.Y)},
		screens,
		remembered,
	)
	return core.WindowFrame{
		X:    core.Points(origin.X),
		Y:    core.Points(-(origin.Y + size.Height)),
		Move: true,
	}
}

func panelPlacementSize(panel *desktop.Window) presentation.Size {
	if panel != nil {
		if frame := panel.Frame(); frame.Width > 0 && frame.Height > 0 {
			return presentation.Size{Width: float64(frame.Width), Height: float64(frame.Height)}
		}
	}
	return presentation.Size{Width: panelWidth, Height: panelFallbackHeight()}
}
