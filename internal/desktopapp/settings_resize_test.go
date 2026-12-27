//go:build windows || linux

package desktopapp

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestSettingsOuterHeightMatchesMacOSBounds(t *testing.T) {
	cases := []struct {
		name       string
		pageHeight float64
		workHeight float64
		want       float64
	}{
		{name: "short page clamps to minimum", pageHeight: 100, want: 459},
		{name: "content sized page", pageHeight: 400, want: 519},
		{name: "tall page clamps to maximum", pageHeight: 700, want: 719},
		{name: "short work area caps content", pageHeight: 700, workHeight: 500, want: 452},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := settingsOuterHeight(tc.pageHeight, 39, tc.workHeight); got != tc.want {
				t.Fatalf("outer height = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestFitSettingsFrameKeepsWindowInsideWorkArea(t *testing.T) {
	work := core.Bounds{Origin: core.Point{X: 0, Y: 0}, Size: core.Size{Width: 1280, Height: 728}}
	frame := fitSettingsFrame(core.WindowFrame{X: 600, Y: 300, Width: 480, Height: 660}, work)
	if frame.Y != 44 {
		t.Fatalf("frame Y = %v, want 44 (bottom margin)", frame.Y)
	}
	if frame.X != 600 {
		t.Fatalf("frame X moved unnecessarily: %v", frame.X)
	}
	top := fitSettingsFrame(core.WindowFrame{X: -100, Y: -50, Width: 480, Height: 659}, work)
	if top.X != 24 || top.Y != 24 {
		t.Fatalf("frame origin = (%v, %v), want (24, 24)", top.X, top.Y)
	}
}

func TestDesktopSettingsResizeUsesBoundWindowScope(t *testing.T) {
	scope := &core.Scope{}
	var gotScope *core.Scope
	var gotHeight float64
	settings := &desktopSettings{
		resizeSettings: func(scope *core.Scope, height float64) {
			gotScope, gotHeight = scope, height
		},
	}
	settings.SetSettingsScope(scope)
	settings.ResizeSettings(486)
	if gotScope != scope || gotHeight != 486 {
		t.Fatalf("resize = (%p, %v), want (%p, 486)", gotScope, gotHeight, scope)
	}
}

func TestSettingsWorkAreaPrefersDisplayContainingWindow(t *testing.T) {
	displays := []core.DisplayInfo{
		{Frame: core.Bounds{Size: core.Size{Width: 1920, Height: 1080}}, Main: true},
		{Frame: core.Bounds{Origin: core.Point{X: 1920}}, VisibleFrame: core.Bounds{Origin: core.Point{X: 1920}, Size: core.Size{Width: 1920, Height: 1040}}},
	}
	work, ok := settingsWorkArea(core.WindowFrame{X: 2000, Y: 100, Width: 480, Height: 600}, displays)
	if !ok || work.Origin.X != 1920 || work.Size.Height != 1040 {
		t.Fatalf("work area = %+v, ok=%v", work, ok)
	}
}
