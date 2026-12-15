//go:build darwin

package macos

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/ebitengine/purego/objc"
)

// TestTextAlignmentConstantsMatchAppKit renders a label through each named
// alignment and reads the ink position back from the bitmap. AppKit stores
// NSTextAlignment as different integers on Apple silicon and Intel, so the
// constants are only correct if the rendered text lands where the name says.
func TestTextAlignmentConstantsMatchAppKit(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		const width = 240.0
		window := objc.ID(class("NSWindow")).Send(sel("alloc")).Send(
			sel("initWithContentRect:styleMask:backing:defer:"),
			CGRect{Origin: CGPoint{X: 100, Y: 100}, Size: CGSize{Width: width, Height: 20}},
			uint64(0), uint64(2), false)
		window.Send(sel("setReleasedWhenClosed:"), false)
		defer func() {
			window.Send(sel("close"))
			window.Send(sel("release"))
		}()

		field := objc.ID(classNSTextField).Send(sel("labelWithString:"), nsString("MMMM"))
		field.Send(sel("setFont:"), systemFont(13))
		setFrame(field, 0, 0, width, 20)
		window.Send(sel("setContentView:"), field)
		window.Send(sel("orderFront:"), objc.ID(0))

		for _, test := range []struct {
			name       string
			alignment  int64
			wantCenter float64 // -1 when the case only checks the right edge
			wantRight  float64 // -1 when the case only checks the center
		}{
			{name: "center", alignment: textAlignmentCenter, wantCenter: width / 2, wantRight: -1},
			{name: "right", alignment: textAlignmentRight, wantCenter: -1, wantRight: width - 3},
		} {
			field.Send(sel("setAlignment:"), test.alignment)
			field.Send(sel("display"))
			rect := bounds(field)
			bitmap := field.Send(sel("bitmapImageRepForCachingDisplayInRect:"), rect)
			field.Send(sel("cacheDisplayInRect:toBitmapImageRep:"), rect, bitmap)
			data := bitmap.Send(sel("representationUsingType:properties:"), uint64(4),
				objc.ID(class("NSDictionary")).Send(sel("dictionary")))
			if data == 0 {
				t.Fatalf("%s: no bitmap data", test.name)
			}
			raw := make([]byte, send[uint](data, sel("length")))
			copy(raw, unsafeSlice(send[*byte](data, sel("bytes")), send[uint](data, sel("length"))))
			decoded, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("%s: decode bitmap: %v", test.name, err)
			}
			ink := imageInk(decoded)
			if ink.Empty() {
				t.Fatalf("%s: bitmap has no ink", test.name)
			}
			scale := width / float64(decoded.Bounds().Dx())
			if test.wantCenter >= 0 {
				got := float64(ink.Min.X+ink.Max.X) / 2 * scale
				if got < test.wantCenter-4 || got > test.wantCenter+4 {
					t.Errorf("%s: ink center = %.1f, want %.1f", test.name, got, test.wantCenter)
				}
			}
			if test.wantRight >= 0 {
				got := float64(ink.Max.X) * scale
				if got < test.wantRight-6 || got > test.wantRight+6 {
					t.Errorf("%s: ink right edge = %.1f, want %.1f", test.name, got, test.wantRight)
				}
			}
		}
	})
}

// TestPanelLabelsUseNamedAlignment pins the semantic alignment of the text
// fields whose position depends on it: the empty state sits centered under
// the illustration and the shortcut keys hug the right edge of their column.
func TestPanelLabelsUseNamedAlignment(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))

		panel := NewPanel(nil).(*Panel)
		defer panel.Close()
		if got := send[int64](panel.empty, sel("alignment")); got != textAlignmentCenter {
			t.Errorf("empty title alignment = %d, want center (%d)", got, textAlignmentCenter)
		}
		if got := send[int64](panel.emptyDetail, sel("alignment")); got != textAlignmentCenter {
			t.Errorf("empty detail alignment = %d, want center (%d)", got, textAlignmentCenter)
		}
		for index, key := range panel.shortcutKeys {
			if got := send[int64](key, sel("alignment")); got != textAlignmentRight {
				t.Errorf("shortcut key %d alignment = %d, want right (%d)", index, got, textAlignmentRight)
			}
		}
	})
}

func imageInk(img image.Image) image.Rectangle {
	ink := image.Rectangle{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			_, _, _, alpha := img.At(x, y).RGBA()
			if alpha < 0x4000 {
				continue
			}
			if ink.Empty() {
				ink = image.Rect(x, y, x+1, y+1)
				continue
			}
			ink = image.Rect(
				min(ink.Min.X, x), min(ink.Min.Y, y),
				max(ink.Max.X, x+1), max(ink.Max.Y, y+1),
			)
		}
	}
	return ink
}
