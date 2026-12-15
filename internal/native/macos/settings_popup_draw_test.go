//go:build darwin

package macos

import (
	"math"
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/i18n"
	"github.com/ebitengine/purego/objc"
)

func referenceDrawSettingsPopup(self objc.ID, _ objc.SEL, _ CGRect) {
	rect := bounds(self)
	width := referenceSettingsPopupWidth(settingsPopupTitle(self))
	if delta := rect.Size.Width - width; delta < -0.5 || delta > 0.5 {
		fitSettingsPopupWidth(self, width)
		rect.Size.Width = width
	}
	radius := rect.Size.Height / 2
	fill := settingsPopupFill(self)
	hover := settingsPopupHoverValue(self)

	if hover > 0.001 {
		fillRoundedRect(rect, radius, fadeColor(fill, hover))
	}

	text := settingsPopupTitle(self)

	iconRect := CGRect{
		Origin: CGPoint{
			X: rect.Size.Width - settingsPopupIconInset - settingsPopupIconSize,
			Y: (rect.Size.Height - settingsPopupIconSize) / 2,
		},
		Size: CGSize{Width: settingsPopupIconSize, Height: settingsPopupIconSize},
	}
	iconPath := objc.ID(class("NSBezierPath")).Send(sel("bezierPathWithOvalInRect:"), iconRect)
	if hover < 0.999 {
		fadeColor(fill, 1-hover).Send(sel("setFill"))
		iconPath.Send(sel("fill"))
	}

	textX := settingsPopupTextInset
	textWidth := rect.Size.Width - textX - settingsPopupGap - settingsPopupIconSize - settingsPopupIconInset
	if textWidth > 0 {
		paragraph := objc.ID(class("NSMutableParagraphStyle")).Send(sel("new"))
		paragraph.Send(sel("setLineBreakMode:"), int64(4))
		attributes := objc.ID(class("NSMutableDictionary")).Send(sel("dictionary"))
		attributes.Send(sel("setObject:forKey:"), systemFont(settingsPopupTextSize), nsString("NSFont"))
		attributes.Send(sel("setObject:forKey:"), settingsPopupTextColor(self), nsString("NSColor"))
		attributes.Send(sel("setObject:forKey:"), paragraph, nsString("NSParagraphStyle"))
		textHeight := objc.Send[CGSize](nsString(text), sel("sizeWithAttributes:"), attributes).Height
		textRect := CGRect{
			Origin: CGPoint{X: textX, Y: (rect.Size.Height - textHeight) / 2},
			Size:   CGSize{Width: textWidth, Height: textHeight},
		}
		nsString(text).Send(sel("drawInRect:withAttributes:"), textRect, attributes)
		paragraph.Send(sel("release"))
	}

	drawSettingsPopupChevrons(self, iconRect)
}

func referenceSettingsPopupWidth(title string) float64 {
	width := settingsPopupTextInset + textWidth(title, settingsPopupTextSize) +
		settingsPopupGap + settingsPopupIconSize + settingsPopupIconInset
	return min(max(width, settingsPopupMinWidth), settingsPopupMaxWidth)
}

func TestSettingsPopupDrawingMatchesReference(t *testing.T) {
	previous := i18n.Current()
	defer i18n.SetLanguage(string(previous))
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		popup := newSettingsPopup(CGRect{Size: CGSize{Width: 120, Height: settingsPopupHeight}})
		defer popup.Send(sel("release"))
		defer discardSettingsPopup(popup)
		for _, language := range []i18n.Language{i18n.LanguageZhCN, i18n.LanguageEnUS, i18n.LanguageZhCN} {
			i18n.SetLanguage(string(language))
			for _, text := range []string{
				i18n.T(i18n.SettingsUnlimited), "", "中文 emoji 👨‍👩‍👧‍👦 😀", "مرحبا e\u0301",
				"first\nsecond", "first\r\nsecond", "left\tright", strings.Repeat("long 中文😀 ", 40),
			} {
				popup.Send(sel("removeAllItems"))
				popup.Send(sel("addItemWithTitle:"), nsString(text))
				for _, appearance := range []string{"NSAppearanceNameAqua", "NSAppearanceNameDarkAqua"} {
					popup.Send(sel("setAppearance:"), namedAppearance(appearance))
					for _, hover := range []float64{0, 0.5, 1} {
						settingsPopupHovers[popup].value = hover
						frame := CGRect{Origin: CGPoint{X: 40, Y: 12}, Size: CGSize{Width: 120, Height: settingsPopupHeight}}
						assertSettingsPopupDrawing(t, popup, frame, string(language)+"/"+appearance, hover)
					}
				}
			}
		}
	})
}

func TestSettingsPopupWidthThresholdAndAnchor(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		popup := newSettingsPopup(CGRect{Size: CGSize{Width: 120, Height: settingsPopupHeight}})
		defer popup.Send(sel("release"))
		defer discardSettingsPopup(popup)
		popup.Send(sel("addItemWithTitle:"), nsString(strings.Repeat("long title ", 40)))
		width := referenceSettingsPopupWidth(settingsPopupTitle(popup))
		if width != settingsPopupMaxWidth {
			t.Errorf("long title width = %v, want %v", width, settingsPopupMaxWidth)
			return
		}
		for _, delta := range []float64{-0.51, -0.5, -0.49, 0, 0.49, 0.5, 0.51} {
			frame := CGRect{Origin: CGPoint{X: 40, Y: 12}, Size: CGSize{Width: width + delta, Height: settingsPopupHeight}}
			assertSettingsPopupDrawing(t, popup, frame, "threshold", delta)
			actual := objc.Send[CGRect](popup, sel("frame"))
			want := frame
			if math.Abs(delta) > 0.5 {
				want.Size.Width = width
				want.Origin.X += frame.Size.Width - width
			}
			if actual != want {
				t.Errorf("delta %v: frame = %+v, want %+v", delta, actual, want)
			}
			if actual.Origin.X+actual.Size.Width != frame.Origin.X+frame.Size.Width {
				t.Errorf("delta %v: right edge moved", delta)
			}
		}
	})
}

func assertSettingsPopupDrawing(t *testing.T, popup objc.ID, frame CGRect, name string, state float64) {
	t.Helper()
	actual, actualFrame := renderSettingsPopup(popup, frame, drawSettingsPopup)
	want, wantFrame := renderSettingsPopup(popup, frame, referenceDrawSettingsPopup)
	if actual == 0 || want == 0 || !objc.Send[bool](actual, sel("isEqualToData:"), want) {
		t.Errorf("%s state %v title %q: rendered output differs from reference", name, state, settingsPopupTitle(popup))
	}
	if actualFrame != wantFrame {
		t.Errorf("%s state %v: frame = %+v, reference %+v", name, state, actualFrame, wantFrame)
	}
	actual.Send(sel("release"))
	want.Send(sel("release"))
}

func renderSettingsPopup(popup objc.ID, frame CGRect, draw func(objc.ID, objc.SEL, CGRect)) (objc.ID, CGRect) {
	popup.Send(sel("setFrame:"), frame)
	image := objc.ID(class("NSImage")).Send(sel("alloc")).Send(sel("initWithSize:"),
		CGSize{Width: settingsPopupMaxWidth + 2, Height: settingsPopupHeight})
	defer image.Send(sel("release"))
	image.Send(sel("lockFocus"))
	draw(popup, sel("drawRect:"), bounds(popup))
	image.Send(sel("unlockFocus"))
	return image.Send(sel("TIFFRepresentation")).Send(sel("retain")), objc.Send[CGRect](popup, sel("frame"))
}
