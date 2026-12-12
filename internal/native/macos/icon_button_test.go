//go:build darwin

package macos

import (
	"math"
	"testing"

	"github.com/ebitengine/purego/objc"
)

func TestCircularIconButtonUsesRoundHoverFill(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerIconButtonClass(); err != nil {
			t.Fatal(err)
		}
		normal := newIconButton()
		defer discardIconButton(normal)
		circular := newCircularIconButton()
		setFrame(normal, 0, 0, 24, 24)
		setFrame(circular, 0, 0, 24, 24)

		normalRect := iconButtonBackgroundRect(normal)
		if got := iconButtonCornerRadius(normal, normalRect); got != iconButtonRadius {
			t.Errorf("toolbar icon corner radius = %.1f, want %.1f", got, iconButtonRadius)
		}
		circularRect := iconButtonBackgroundRect(circular)
		if circularRect != normalRect {
			t.Errorf("circular background rect = %+v, want the same rect as the toolbar icon %+v", circularRect, normalRect)
		}
		if got := iconButtonCornerRadius(circular, circularRect); got != circularRect.Size.Height/2 {
			t.Errorf("circular icon corner radius = %.1f, want %.1f", got, circularRect.Size.Height/2)
		}

		discardIconButton(circular)
		if iconButtonCircular[circular] {
			t.Error("discarded circular icon kept its shape flag")
		}
	})
}

func TestIconButtonFillStaysSubtle(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		hover := send[float64](iconButtonFill(false), sel("alphaComponent"))
		pressed := send[float64](iconButtonFill(true), sel("alphaComponent"))
		if math.Abs(hover-iconButtonHoverAlpha) > 1e-6 {
			t.Errorf("hover fill alpha = %.3f, want %.3f", hover, iconButtonHoverAlpha)
		}
		if math.Abs(pressed-iconButtonPressedAlpha) > 1e-6 {
			t.Errorf("pressed fill alpha = %.3f, want %.3f", pressed, iconButtonPressedAlpha)
		}
		if hover >= pressed {
			t.Errorf("hover fill alpha %.3f is not lighter than pressed %.3f", hover, pressed)
		}
		if pressed >= 0.2 {
			t.Errorf("pressed fill alpha %.3f reads as a dark chip", pressed)
		}
	})
}
