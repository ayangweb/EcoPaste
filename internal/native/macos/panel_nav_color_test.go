//go:build darwin

package macos

import (
	"testing"

	"github.com/ebitengine/purego/objc"
)

// TestPanelNavLabelContrastFollowsAppearance guards the capsule label ink.
// The labels are drawn by hand, so their foreground must be a valid NSColor
// attribute that AppKit resolves against the current appearance. Drawing the
// label black on the dark bar is the regression this covers.
func TestPanelNavLabelContrastFollowsAppearance(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		app := objc.ID(class("NSApplication")).Send(sel("sharedApplication"))
		defer app.Send(sel("setAppearance:"), objc.ID(0))

		registerPanelOnce.Do(registerPanelTargets)
		if navCapsuleClass == 0 {
			t.Fatal("nav capsule class was not registered")
		}
		if navColorBackgroundClass == 0 {
			if err := registerNavColorBackground(); err != nil {
				t.Fatal(err)
			}
		}

		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Size: CGSize{Width: 420, Height: panelNavHeight}}, uint64(0), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		background := objc.ID(navColorBackgroundClass).Send(sel("new"))
		window.Send(sel("setContentView:"), background)
		defer func() {
			window.Send(sel("close"))
			window.Send(sel("release"))
			background.Send(sel("release"))
		}()

		nav := &panelNav{panel: &Panel{}, width: 420, surface: background}
		nav.buildScrollView()
		defer delete(navsByScroll, nav.scroll)
		defer delete(navsByBackground, nav.document)
		defer nav.releaseCapsules()
		nav.syncItems()
		nav.layout()
		if len(nav.capsules) != panelNavFixedCapsules {
			t.Fatalf("capsules = %d, want %d category capsules", len(nav.capsules), panelNavFixedCapsules)
		}

		themes := []struct {
			name       string
			appearance string
			// selectedInk and plainInk report whether the label ink separates
			// from the capsule fill. Light themes need a dark minimum, dark
			// themes a light maximum; the selected label is the stronger one.
			selectedInk func(min, max float64) bool
			plainInk    func(min, max float64) bool
		}{
			{"light", "NSAppearanceNameAqua",
				func(min, _ float64) bool { return min < 80 },
				func(min, _ float64) bool { return min < 130 }},
			{"dark", "NSAppearanceNameDarkAqua",
				func(_, max float64) bool { return max > 200 },
				func(_, max float64) bool { return max > 170 }},
		}
		for _, theme := range themes {
			app.Send(sel("setAppearance:"), namedAppearance(theme.appearance))
			for _, selected := range []int{0, 1} {
				nav.applySelection("", selected == 1)
				background.Send(sel("setNeedsDisplay:"), true)
				background.Send(sel("displayIfNeeded"))
				bitmap := background.Send(sel("bitmapImageRepForCachingDisplayInRect:"), bounds(background))
				background.Send(sel("cacheDisplayInRect:toBitmapImageRep:"), bounds(background), bitmap)
				for index, capsule := range nav.capsules[:2] {
					minInk, maxInk := navCapsuleInkRange(bitmap, capsule, background, nav.pad)
					check := theme.plainInk
					if index == selected {
						check = theme.selectedInk
					}
					if !check(minInk, maxInk) {
						t.Errorf("%s selected %d capsule %d: ink range %.0f..%.0f is unreadable on the capsule fill",
							theme.name, selected, index, minInk, maxInk)
					}
				}
			}
		}
	})
}

var navColorBackgroundClass objc.Class

func registerNavColorBackground() error {
	var err error
	navColorBackgroundClass, err = objc.RegisterClass("EcoPasteNavColorBackground", class("NSView"), nil, nil,
		[]objc.MethodDef{
			{Cmd: sel("drawRect:"), Fn: func(self objc.ID, _ objc.SEL, _ CGRect) {
				objc.ID(classNSColor).Send(sel("grayColor")).Send(sel("setFill"))
				objc.ID(class("NSBezierPath")).Send(sel("fillRect:"), bounds(self))
			}},
		})
	return err
}

// navCapsuleInkRange returns the darkest and lightest pixel in the label
// column of a cached nav bar, skipping the dot and the rounded corners.
func navCapsuleInkRange(bitmap, capsule, surface objc.ID, pad float64) (float64, float64) {
	width := float64(objc.Send[int64](bitmap, sel("pixelsWide")))
	height := float64(objc.Send[int64](bitmap, sel("pixelsHigh")))
	frame := send[CGRect](capsule, sel("convertRect:toView:"), bounds(capsule), surface)
	scale := width / 420
	x0 := int((frame.Origin.X + pad + panelNavDotSize + panelNavDotLabelGap + 2) * scale)
	x1 := int((frame.Origin.X + frame.Size.Width - pad - 2) * scale)
	// The cached bitmap's y axis may point either way; the label is centered,
	// so its middle band covers the glyphs in both cases.
	y0 := int((frame.Origin.Y + frame.Size.Height*0.25) * scale)
	y1 := int((frame.Origin.Y + frame.Size.Height*0.75) * scale)
	if y0 < 0 {
		y0 = 0
	}
	if y1 > int(height) {
		y1 = int(height)
	}
	minInk, maxInk := 255.0, 0.0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			color := bitmap.Send(sel("colorAtX:y:"), int64(x), int64(y))
			if color == 0 {
				continue
			}
			r := send[float64](color, sel("redComponent")) * 255
			g := send[float64](color, sel("greenComponent")) * 255
			b := send[float64](color, sel("blueComponent")) * 255
			lum := (r + g + b) / 3
			minInk = min(minInk, lum)
			maxInk = max(maxInk, lum)
		}
	}
	return minInk, maxInk
}
