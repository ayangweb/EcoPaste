//go:build darwin

package macos

import (
	"math"
	"runtime"
	"testing"

	"github.com/ebitengine/purego/objc"
	"github.com/nsgo-dev/nsgo/apple"
)

func TestSettingsCardFillColorAvailability(t *testing.T) {
	onMain(func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		fallback := settingsCardFillColorForAvailability(false)
		if fallback == 0 {
			t.Fatal("settings card fill fallback returned nil")
		}

		available := send[bool](objc.ID(classNSColor), sel("respondsToSelector:"), sel("quaternarySystemFillColor"))
		if available {
			if got := settingsCardFillColorForAvailability(true); got == 0 {
				t.Fatal("settings card fill color returned nil when quaternarySystemFillColor is available")
			}
		}
		current := settingsCardFillColor()
		if current == 0 {
			t.Fatal("settings card fill color returned nil")
		}
		if available {
			if !colorsEqual(current, objc.ID(classNSColor).Send(sel("quaternarySystemFillColor"))) {
				t.Error("settings card fill did not use quaternarySystemFillColor on a system that provides it")
			}
			return
		}
		red, green, blue, alpha := resolvedSettingsRGBA(current, "NSAppearanceNameAqua")
		assertSettingsColorComponents(t, "macOS 13 fallback", red, green, blue, alpha, 0, 0, 0, settingsCardFillAlpha)
	})
}

func TestSettingsCardFillColorFallbackMatchesSystemFill(t *testing.T) {
	onMain(func() {
		// The drawing appearance is thread-local; keep this test on one thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		fallback := settingsCardFillColorFallback()
		systemAvailable := send[bool](objc.ID(classNSColor), sel("respondsToSelector:"), sel("quaternarySystemFillColor"))
		tests := []struct {
			name       string
			appearance string
			channel    float64
		}{
			{name: "light", appearance: "NSAppearanceNameAqua", channel: 0},
			{name: "dark", appearance: "NSAppearanceNameDarkAqua", channel: 1},
		}
		for _, test := range tests {
			red, green, blue, alpha := resolvedSettingsRGBA(fallback, test.appearance)
			assertSettingsColorComponents(t, test.name+" fallback", red, green, blue, alpha,
				test.channel, test.channel, test.channel, settingsCardFillAlpha)
			if !systemAvailable {
				continue
			}
			system := objc.ID(classNSColor).Send(sel("quaternarySystemFillColor"))
			systemRed, systemGreen, systemBlue, systemAlpha := resolvedSettingsRGBA(system, test.appearance)
			assertSettingsColorComponents(t, test.name+" fallback vs quaternarySystemFillColor",
				red, green, blue, alpha, systemRed, systemGreen, systemBlue, systemAlpha)
		}
	})
}

func resolvedSettingsRGBA(color objc.ID, appearance string) (red, green, blue, alpha float64) {
	var resolved objc.ID
	block := apple.NewBlock(func(_ objc.Block) {
		sRGB := objc.ID(class("NSColorSpace")).Send(sel("sRGBColorSpace"))
		resolved = color.Send(sel("colorUsingColorSpace:"), sRGB)
	})
	defer block.Release()
	namedAppearance(appearance).Send(sel("performAsCurrentDrawingAppearance:"), objc.ID(block))
	if resolved == 0 {
		return 0, 0, 0, 0
	}
	return send[float64](resolved, sel("redComponent")),
		send[float64](resolved, sel("greenComponent")),
		send[float64](resolved, sel("blueComponent")),
		send[float64](resolved, sel("alphaComponent"))
}

func assertSettingsColorComponents(t *testing.T, label string, red, green, blue, alpha, wantRed, wantGreen, wantBlue, wantAlpha float64) {
	t.Helper()
	const tolerance = 0.002
	if math.Abs(red-wantRed) > tolerance || math.Abs(green-wantGreen) > tolerance ||
		math.Abs(blue-wantBlue) > tolerance || math.Abs(alpha-wantAlpha) > tolerance {
		t.Errorf("%s RGBA = (%.4f, %.4f, %.4f, %.4f); want (%.4f, %.4f, %.4f, %.4f)",
			label, red, green, blue, alpha, wantRed, wantGreen, wantBlue, wantAlpha)
	}
}
