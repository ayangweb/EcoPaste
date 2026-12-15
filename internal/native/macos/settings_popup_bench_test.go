//go:build darwin

package macos

import (
	"testing"

	"github.com/ebitengine/purego/objc"
)

func BenchmarkSettingsPopupDraw(b *testing.B) {
	for _, text := range []string{"Preserve previous", "保留之前的设置"} {
		b.Run(text, func(b *testing.B) {
			for _, draw := range []struct {
				name string
				fn   func(objc.ID, objc.SEL, CGRect)
			}{{"reference", referenceDrawSettingsPopup}, {"actual", drawSettingsPopup}} {
				b.Run(draw.name, func(b *testing.B) {
					b.ReportAllocs()
					onMain(func() {
						pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
						defer pool.Send(sel("drain"))
						popup := newSettingsPopup(CGRect{Size: CGSize{Width: settingsPopupWidth(text), Height: settingsPopupHeight}})
						defer popup.Send(sel("release"))
						defer discardSettingsPopup(popup)
						popup.Send(sel("addItemWithTitle:"), nsString(text))
						settingsPopupHovers[popup].value = 0.5
						image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithSize:"),
							CGSize{Width: settingsPopupMaxWidth + 2, Height: settingsPopupHeight})
						defer image.Send(sel("release"))
						image.Send(sel("lockFocus"))
						defer image.Send(sel("unlockFocus"))
						for b.Loop() {
							iteration := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
							draw.fn(popup, sel("drawRect:"), bounds(popup))
							iteration.Send(sel("drain"))
						}
					})
				})
			}
		})
	}
}
