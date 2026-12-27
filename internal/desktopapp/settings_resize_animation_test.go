//go:build windows || linux

package desktopapp

import (
	"math"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSettingsResizeFrameInterpolatesEndpoints(t *testing.T) {
	from := core.WindowFrame{X: 100, Y: 120, Width: 480, Height: 659}
	to := core.WindowFrame{X: 100, Y: 80, Width: 480, Height: 519}
	if got := settingsResizeFrame(from, to, 0); !settingsFramesClose(got, from) {
		t.Fatalf("progress 0 frame = %+v, want %+v", got, from)
	}
	if got := settingsResizeFrame(from, to, 1); !settingsFramesClose(got, to) {
		t.Fatalf("progress 1 frame = %+v, want %+v", got, to)
	}
	if got := settingsResizeFrame(from, to, 2); !settingsFramesClose(got, to) {
		t.Fatalf("progress 2 frame = %+v, want clamped %+v", got, to)
	}
	mid := settingsResizeFrame(from, to, 0.5)
	if math.Abs(float64(mid.Height)-589) > 0.001 || math.Abs(float64(mid.Y)-100) > 0.001 {
		t.Fatalf("mid frame = %+v, want height 589 and y 100", mid)
	}
}

func settingsResizeTestEnv(frame core.WindowFrame) core.Environment {
	return core.Environment{
		OS:          core.OSWindows,
		Idiom:       core.IdiomDesktop,
		Lifecycle:   core.LifecycleActive,
		WindowFrame: frame,
		Displays: []core.DisplayInfo{{
			Main:         true,
			Frame:        core.Bounds{Size: core.Size{Width: 1920, Height: 1080}},
			VisibleFrame: core.Bounds{Size: core.Size{Width: 1920, Height: 1040}},
		}},
	}
}

func startSettingsResizeTest(t *testing.T, env core.Environment) (*nsgotest.App, *nsgotest.Surface, *settingsWindowResizer, *core.Scope) {
	t.Helper()
	var (
		resizer *settingsWindowResizer
		scope   *core.Scope
	)
	app := nsgotest.StartApp(t, func(app *core.Scope) {
		resizer = newSettingsWindowResizer()
		nsgo.SetMainView(app, func(cx *core.Scope) core.Node {
			scope = cx
			return core.View{TestID: "settings-page", Style: core.Style{Height: core.Pt(100)}}
		})
	}, nsgotest.Environment(env), nsgotest.Size(480, 620), nsgotest.ManualFrames())
	app.WaitFor("id:settings-page", 2*time.Second)
	return app, app.Surface("index:0"), resizer, scope
}

func windowFrameRequests(surface *nsgotest.Surface, from int) []nsgotest.WindowRequest {
	var frames []nsgotest.WindowRequest
	for _, request := range surface.Window()[from:] {
		if request.Action == nsgotest.WindowSetFrame {
			frames = append(frames, request)
		}
	}
	return frames
}

func TestSettingsWindowResizeEasesOnFrameClock(t *testing.T) {
	start := core.WindowFrame{X: 100, Y: 120, Move: true, Width: 480, Height: 659}
	app, surface, resizer, scope := startSettingsResizeTest(t, settingsResizeTestEnv(start))
	before := len(surface.Window())

	app.Post(func() { resizer.resize(scope, 400) })
	app.Settle()
	app.Advance(settingsResizeDuration / 2)
	mid := windowFrameRequests(surface, before)
	if len(mid) < 2 {
		t.Fatalf("frames during first half = %d, want several eased steps", len(mid))
	}
	for i, request := range mid {
		if request.Frame.Height >= 659 || request.Frame.Height <= 519 {
			t.Fatalf("frame %d height = %v, want between 519 and 659", i, request.Frame.Height)
		}
		if request.Frame.Move {
			t.Fatalf("frame %d = %+v, want height-only resize", i, request.Frame)
		}
		if i > 0 && request.Frame.Height >= mid[i-1].Frame.Height {
			t.Fatalf("frame %d height = %v, want below previous %v", i, request.Frame.Height, mid[i-1].Frame.Height)
		}
	}
	app.Advance(settingsResizeDuration / 2)
	all := windowFrameRequests(surface, before)
	last := all[len(all)-1]
	if math.Abs(float64(last.Frame.Height)-519) > 0.01 || last.Frame.Move {
		t.Fatalf("settled frame = %+v, want height 519 with no move", last.Frame)
	}
}

func TestSettingsWindowResizeSkipsAnimationUnderReduceMotion(t *testing.T) {
	start := core.WindowFrame{X: 100, Y: 120, Move: true, Width: 480, Height: 659}
	env := settingsResizeTestEnv(start)
	env.ReduceMotion = true
	app, surface, resizer, scope := startSettingsResizeTest(t, env)
	before := len(surface.Window())

	app.Post(func() { resizer.resize(scope, 400) })
	app.Settle()
	frames := windowFrameRequests(surface, before)
	if len(frames) != 1 || math.Abs(float64(frames[0].Frame.Height)-519) > 0.01 || !frames[0].Frame.Move {
		t.Fatalf("reduced-motion frames = %+v, want one immediate move to height 519", frames)
	}
}

func TestSettingsWindowResizeRetargetsFromShownFrame(t *testing.T) {
	start := core.WindowFrame{X: 100, Y: 120, Move: true, Width: 480, Height: 659}
	app, surface, resizer, scope := startSettingsResizeTest(t, settingsResizeTestEnv(start))
	before := len(surface.Window())

	app.Post(func() { resizer.resize(scope, 400) })
	app.Settle()
	app.Advance(settingsResizeDuration / 3)
	shrinking := windowFrameRequests(surface, before)
	if len(shrinking) == 0 {
		t.Fatal("no frames during shrink")
	}
	shown := shrinking[len(shrinking)-1].Frame.Height

	app.Post(func() { resizer.resize(scope, 560) })
	app.Settle()
	app.Advance(settingsResizeDuration)
	requests := windowFrameRequests(surface, before)
	grown := requests[len(shrinking):]
	if len(grown) < 2 {
		t.Fatalf("frames after retarget = %d, want several eased steps", len(grown))
	}
	if first := grown[0].Frame.Height; first <= shown-0.01 || first >= 679 {
		t.Fatalf("first frame after retarget = %v, want continuous growth from shown %v", first, shown)
	}
	last := requests[len(requests)-1]
	if math.Abs(float64(last.Frame.Height)-679) > 0.01 {
		t.Fatalf("settled frame height = %v, want 679", last.Frame.Height)
	}
}

func TestSettingsWindowResizeFixedPositionFitsBelowAnchor(t *testing.T) {
	start := core.WindowFrame{X: 100, Y: 500, Move: true, Width: 480, Height: 659}
	env := settingsResizeTestEnv(start)
	env.ReduceMotion = true
	app, surface, resizer, scope := startSettingsResizeTest(t, env)
	resizer.fixedPosition = true
	before := len(surface.Window())

	app.Post(func() { resizer.resize(scope, 600) })
	app.Settle()
	frames := windowFrameRequests(surface, before)
	if len(frames) != 1 {
		t.Fatalf("fixed-position frames = %d, want 1", len(frames))
	}
	got := frames[0].Frame
	if got.X != start.X || got.Y != start.Y {
		t.Fatalf("fixed-position frame = %+v, want anchor position (%v,%v)", got, start.X, start.Y)
	}
	if want := 1040 - settingsWindowMargin - 500; math.Abs(float64(got.Height)-want) > 0.01 {
		t.Fatalf("fixed-position height = %v, want %v", got.Height, want)
	}
	if got.Move {
		t.Fatalf("fixed-position frame = %+v, want height-only resize", got)
	}
}

func TestSettingsWindowResizeFinishesWhenHidden(t *testing.T) {
	start := core.WindowFrame{X: 100, Y: 120, Move: true, Width: 480, Height: 659}
	app, surface, resizer, scope := startSettingsResizeTest(t, settingsResizeTestEnv(start))
	before := len(surface.Window())

	app.Post(func() { resizer.resize(scope, 400) })
	app.Settle()
	app.Advance(settingsResizeDuration / 3)
	app.Post(func() { scope.CurrentWindow().Hide() })
	app.Settle()
	requests := windowFrameRequests(surface, before)
	last := requests[len(requests)-1]
	if math.Abs(float64(last.Frame.Height)-519) > 0.01 {
		t.Fatalf("frame after hiding = %v, want final 519", last.Frame.Height)
	}
	count := len(requests)
	app.Advance(settingsResizeDuration)
	if after := windowFrameRequests(surface, before); len(after) != count {
		t.Fatalf("frames after hiding = %d, want no further animation", len(after)-count)
	}
}
