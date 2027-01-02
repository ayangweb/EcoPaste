//go:build darwin

package macos

import (
	"math"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

func TestParseRowColor(t *testing.T) {
	for _, test := range []struct {
		name  string
		value string
		want  rowColor
	}{
		{"short hex", "#fff", rowColor{1, 1, 1, 1}},
		{"hex", "#f7788f", rowColor{247.0 / 255, 120.0 / 255, 143.0 / 255, 1}},
		{"hex alpha", "#f7788f80", rowColor{247.0 / 255, 120.0 / 255, 143.0 / 255, 128.0 / 255}},
		{"short hex alpha", "#f780", rowColor{1, 119.0 / 255, 136.0 / 255, 0}},
		{"rgb", "rgb(255, 128, 0)", rowColor{1, 128.0 / 255, 0, 1}},
		{"rgba", "rgba(0, 0, 0, 0.5)", rowColor{0, 0, 0, 0.5}},
		{"rgb percent", "rgb(100% 50% 0%)", rowColor{1, 0.5, 0, 1}},
		{"rgb slash alpha", "rgb(0 0 255 / 25%)", rowColor{0, 0, 1, 0.25}},
		{"hsl", "hsl(0, 100%, 50%)", rowColor{1, 0, 0, 1}},
		{"hsla", "hsla(120deg, 100%, 25%, 0.4)", rowColor{0, 0.5, 0, 0.4}},
		{"hwb", "hwb(0 0% 0%)", rowColor{1, 0, 0, 1}},
		{"hwb mix", "HWB(120deg 20% 40%)", rowColor{0.2, 0.6, 0.2, 1}},
		{"hwb gray", "hwb(210 60% 60%)", rowColor{0.5, 0.5, 0.5, 1}},
		{"hwb slash alpha", "hwb(0 0% 0% / 25%)", rowColor{1, 0, 0, 0.25}},
		{"hwb legacy alpha", "hwb(240, 0%, 0%, 0.4)", rowColor{0, 0, 1, 0.4}},
		{"invalid hex", "#12", rowColor{}},
		{"invalid function", "rgb(1, 2)", rowColor{}},
		{"invalid hwb", "hwb(0 0%)", rowColor{}},
		{"hwb hue only", "hwb(120)", rowColor{}},
		{"gradient", "linear-gradient(90deg, #fff, #000)", rowColor{}},
		{"unsafe", "url(#x)", rowColor{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, ok := parseRowColor(test.value)
			if test.want == (rowColor{}) {
				if ok {
					t.Fatalf("parseRowColor(%q) = %+v, want failure", test.value, got)
				}
				return
			}
			if !ok {
				t.Fatalf("parseRowColor(%q) failed", test.value)
			}
			if !colorNear(got, test.want) {
				t.Errorf("parseRowColor(%q) = %+v, want %+v", test.value, got, test.want)
			}
		})
	}
}

func colorNear(got, want rowColor) bool {
	const epsilon = 0.01
	return math.Abs(got.Red-want.Red) <= epsilon &&
		math.Abs(got.Green-want.Green) <= epsilon &&
		math.Abs(got.Blue-want.Blue) <= epsilon &&
		math.Abs(got.Alpha-want.Alpha) <= epsilon
}

func TestHistoryRowColorSwatchLayout(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		display := presentation.PanelDisplay{TextMaxLines: 1}

		fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#f7788f"},
			display, false, false, "")
		swatch := rowColorSwatchView(cell)
		if hidden := send[bool](swatch, sel("isHidden")); hidden {
			t.Fatal("color swatch is hidden")
		}
		if got := send[CGRect](swatch, sel("frame")); got != (CGRect{
			Origin: CGPoint{X: 56, Y: 50}, Size: CGSize{Width: 20, Height: 20},
		}) {
			t.Errorf("swatch frame = %+v", got)
		}
		if got := send[CGRect](viewWithTag(cell, rowTitleTag), sel("frame")); got != (CGRect{
			Origin: CGPoint{X: 84, Y: 52}, Size: CGSize{Width: 310, Height: 16},
		}) {
			t.Errorf("title frame = %+v", got)
		}
		if layout := rowLayoutFor(cell); layout == nil || !layout.showColor {
			t.Errorf("row layout does not show color: %+v", layout)
		}

		fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", Title: "plain text"},
			display, false, false, "")
		if hidden := send[bool](swatch, sel("isHidden")); !hidden {
			t.Error("swatch remains visible on a plain text row")
		}
		if layout := rowLayoutFor(cell); layout == nil || layout.showColor {
			t.Errorf("plain row layout shows color: %+v", layout)
		}
		if got := send[CGRect](viewWithTag(cell, rowTitleTag), sel("frame")); got.Origin.X != 56 {
			t.Errorf("plain title x = %.1f, want 56", got.Origin.X)
		}

		fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "hsl(120deg 100% 25%)"},
			display, false, false, "")
		if hidden := send[bool](swatch, sel("isHidden")); hidden {
			t.Error("HSL color swatch is hidden")
		}

		fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "hwb(120 20% 40%)"},
			display, false, false, "")
		if hidden := send[bool](swatch, sel("isHidden")); hidden {
			t.Error("HWB color swatch is hidden")
		}

		// Four-digit hex carries an alpha channel, so #1490 is fully
		// transparent. The row is still a color and must keep the marker.
		fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#1490"},
			display, false, false, "")
		if hidden := send[bool](swatch, sel("isHidden")); hidden {
			t.Error("transparent #1490 swatch is hidden")
		}
		if layout := rowLayoutFor(cell); layout == nil || !layout.showColor {
			t.Errorf("transparent row layout does not show color: %+v", layout)
		}
		if got := send[CGRect](viewWithTag(cell, rowTitleTag), sel("frame")); got.Origin.X != 84 {
			t.Errorf("transparent color title x = %.1f, want 84", got.Origin.X)
		}
	})
}

// TestRowColorSwatchAcceptsAnyParsedAlpha guards the marker's visibility
// rule: only an unparsable title hides it. A transparent #RGBA value like
// #1490 still shows a swatch.
func TestRowColorSwatchAcceptsAnyParsedAlpha(t *testing.T) {
	for _, test := range []struct {
		name  string
		row   presentation.HistoryRow
		ok    bool
		alpha float64
	}{
		{"transparent short hex", presentation.HistoryRow{SubKind: "color", Title: "#1490"}, true, 0},
		{"translucent short hex", presentation.HistoryRow{SubKind: "color", Title: "#1394"}, true, 0x44 / 255.0},
		{"transparent rgba", presentation.HistoryRow{SubKind: "color", Title: "rgba(0, 0, 0, 0)"}, true, 0},
		{"opaque hex", presentation.HistoryRow{SubKind: "color", Title: "#f7788f"}, true, 1},
		{"other subkind", presentation.HistoryRow{SubKind: "text", Title: "#fff"}, false, 0},
		{"invalid hex", presentation.HistoryRow{SubKind: "color", Title: "#12"}, false, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			swatch, ok := rowSwatchFor(test.row)
			if ok != test.ok {
				t.Fatalf("rowSwatchFor(%+v) ok = %v, want %v", test.row, ok, test.ok)
			}
			if ok && math.Abs(swatch.color.Alpha-test.alpha) > 0.01 {
				t.Errorf("alpha = %.3f, want %.3f", swatch.color.Alpha, test.alpha)
			}
		})
	}
}

// TestHistoryRowColorSwatchPaintsTransparentColors guards the drawing path:
// a transparent color paints the checkerboard, so the marker never collapses
// into an empty box.
func TestHistoryRowColorSwatchPaintsTransparentColors(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerColorSwatchViewClass(); err != nil {
			t.Fatal(err)
		}

		transparent := renderRowSwatch(rowSwatch{color: rowColor{Red: 0x11 / 255.0, Green: 0x33 / 255.0, Blue: 0x99 / 255.0}})
		tones := map[float64]bool{}
		for y := 5; y < 15; y++ {
			for x := 5; x < 15; x++ {
				red, _, _, _ := colorSwatchPixel(transparent, x, y)
				tones[math.Round(red*255)] = true
			}
		}
		if len(tones) < 2 {
			t.Errorf("transparent swatch paints %d tone(s), want a checkerboard", len(tones))
		}

		opaque := renderRowSwatch(rowSwatch{color: rowColor{Red: 0xf7 / 255.0, Green: 0x78 / 255.0, Blue: 0x8f / 255.0, Alpha: 1}})
		red, green, blue, alpha := colorSwatchPixel(opaque, 10, 10)
		if math.Abs(red-0xf7/255.0) > 0.02 || math.Abs(green-0x78/255.0) > 0.02 ||
			math.Abs(blue-0x8f/255.0) > 0.02 || alpha < 0.99 {
			t.Errorf("opaque swatch center = (%.3f, %.3f, %.3f, %.3f)", red, green, blue, alpha)
		}
	})
}

// renderRowSwatch draws one marker into a bitmap over white, mirroring the
// card background the panel paints behind it.
func renderRowSwatch(swatch rowSwatch) objc.ID {
	view := newRowColorSwatch()
	view.Send(sel("setAppearance:"), namedAppearance("NSAppearanceNameAqua"))
	setFrame(view, 0, 0, historyRowColorSwatchSize, historyRowColorSwatchSize)
	setRowSwatch(view, swatch)

	edge := int64(historyRowColorSwatchSize)
	bitmap := objc.ID(class("NSBitmapImageRep")).Send(sel("alloc")).Send(
		sel("initWithBitmapDataPlanes:pixelsWide:pixelsHigh:bitsPerSample:samplesPerPixel:hasAlpha:isPlanar:colorSpaceName:bytesPerRow:bitsPerPixel:"),
		objc.ID(0), edge, edge, int64(8), int64(4), true, false,
		nsString("NSDeviceRGBColorSpace"), int64(0), int64(0))
	context := objc.ID(class("NSGraphicsContext")).Send(sel("graphicsContextWithBitmapImageRep:"), bitmap)
	objc.ID(class("NSGraphicsContext")).Send(sel("saveGraphicsState"))
	objc.ID(class("NSGraphicsContext")).Send(sel("setCurrentContext:"), context)
	objc.ID(classNSColor).Send(sel("whiteColor")).Send(sel("setFill"))
	objc.ID(class("NSBezierPath")).Send(sel("fillRect:"),
		CGRect{Size: CGSize{Width: historyRowColorSwatchSize, Height: historyRowColorSwatchSize}})
	drawRowColorSwatch(view, 0, CGRect{})
	objc.ID(class("NSGraphicsContext")).Send(sel("restoreGraphicsState"))
	view.Send(sel("release"))
	return bitmap
}

func colorSwatchPixel(bitmap objc.ID, x, y int) (red, green, blue, alpha float64) {
	color := bitmap.Send(sel("colorAtX:y:"), int64(x), int64(y))
	if color == 0 {
		return 0, 0, 0, 0
	}
	return send[float64](color, sel("redComponent")), send[float64](color, sel("greenComponent")),
		send[float64](color, sel("blueComponent")), send[float64](color, sel("alphaComponent"))
}

func TestHistoryRowColorSwatchFollowsNoteReveal(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		row := presentation.HistoryRow{Kind: "text", SubKind: "color", Title: "#f7788f", Note: "a note"}
		display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 1}
		swatch := rowColorSwatchView(cell)

		fillHistoryRow(cell, row, display, false, false, "")
		if hidden := send[bool](swatch, sel("isHidden")); !hidden {
			t.Error("swatch shows while the note replaces the color")
		}

		fillHistoryRow(cell, row, display, true, false, "")
		if hidden := send[bool](swatch, sel("isHidden")); hidden {
			t.Error("swatch stays hidden while hovering reveals the color")
		}

		display.NoteDisplay = settings.NoteDisplayOnly
		fillHistoryRow(cell, row, display, false, false, "")
		if hidden := send[bool](swatch, sel("isHidden")); !hidden {
			t.Error("swatch shows beside a note when original reveal is disabled")
		}
	})
}

func TestParseRowGradient(t *testing.T) {
	for _, test := range []struct {
		name   string
		value  string
		kind   rowGradientKind
		angle  float64
		center [2]float64
		stops  int
	}{
		{"angle", "linear-gradient(90deg, #ff0000, #0000ff)", gradientLinear, 90, [2]float64{0.5, 0.5}, 2},
		{"direction", "linear-gradient(to bottom right, #ffffff, #000000)", gradientLinear, 135, [2]float64{0.5, 0.5}, 2},
		{"turn", "linear-gradient(0.25turn, #ffffff, #000000)", gradientLinear, 90, [2]float64{0.5, 0.5}, 2},
		{"default direction", "linear-gradient(#ffffff, #000000)", gradientLinear, 180, [2]float64{0.5, 0.5}, 2},
		{"three stops", "linear-gradient(90deg, #ff0000, #00ff00, #0000ff)", gradientLinear, 90, [2]float64{0.5, 0.5}, 3},
		{"stop positions", "linear-gradient(90deg, #ff0000 0%, #0000ff 100%)", gradientLinear, 90, [2]float64{0.5, 0.5}, 2},
		{"function stop", "linear-gradient(90deg, rgb(255 0 0 / 50%) 20%, #0000ff 80%)", gradientLinear, 90, [2]float64{0.5, 0.5}, 2},
		{"radial default", "radial-gradient(#ffffff, #000000)", gradientRadial, 0, [2]float64{0.5, 0.5}, 2},
		{"radial center", "radial-gradient(circle at 30% 70%, #ffffff, #000000)", gradientRadial, 0, [2]float64{0.3, 0.7}, 2},
		{"radial corner", "radial-gradient(at left top, #ffffff, #000000)", gradientRadial, 0, [2]float64{0, 0}, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			gradient, ok := parseRowGradient(test.value)
			if !ok {
				t.Fatalf("parseRowGradient(%q) failed", test.value)
			}
			if gradient.kind != test.kind || math.Abs(gradient.angle-test.angle) > 0.01 {
				t.Errorf("kind/angle = %v/%.1f, want %v/%.1f", gradient.kind, gradient.angle, test.kind, test.angle)
			}
			if math.Abs(gradient.centerX-test.center[0]) > 0.01 || math.Abs(gradient.centerY-test.center[1]) > 0.01 {
				t.Errorf("center = (%.2f, %.2f), want %v", gradient.centerX, gradient.centerY, test.center)
			}
			if len(gradient.stops) != test.stops {
				t.Fatalf("stops = %d, want %d", len(gradient.stops), test.stops)
			}
		})
	}

	for _, value := range []string{
		"conic-gradient(#ff0000, #0000ff)",
		"repeating-linear-gradient(90deg, #ff0000, #0000ff)",
		"linear-gradient(90deg, #ff0000)",
		"linear-gradient(90deg, lab(50% 0 0), #0000ff)",
		"radial-gradient(at 30% 70%)",
	} {
		if gradient, ok := parseRowGradient(value); ok {
			t.Errorf("parseRowGradient(%q) = %+v, want failure", value, gradient)
		}
	}

	gradient, ok := parseRowGradient("linear-gradient(90deg, rgb(255 0 0 / 50%) 20%, #0000ff 80%)")
	if !ok || math.Abs(gradient.stops[0].Alpha-0.5) > 0.01 {
		t.Errorf("function stop alpha = %+v, want 0.5", gradient.stops)
	}
}

// TestHistoryRowColorSwatchPaintsGradients guards the native NSGradient path:
// the swatch must run from the start color to the end color across the circle.
func TestHistoryRowColorSwatchPaintsGradients(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerColorSwatchViewClass(); err != nil {
			t.Fatal(err)
		}

		linear, ok := rowSwatchFor(presentation.HistoryRow{SubKind: "color", Title: "linear-gradient(90deg, #ff0000, #0000ff)"})
		if !ok || linear.gradient == nil {
			t.Fatalf("linear gradient did not parse: %+v", linear)
		}
		bitmap := renderRowSwatch(linear)
		leftRed, _, leftBlue, leftAlpha := colorSwatchPixel(bitmap, 4, 10)
		rightRed, _, rightBlue, rightAlpha := colorSwatchPixel(bitmap, 16, 10)
		if leftAlpha < 0.99 || rightAlpha < 0.99 || leftRed <= leftBlue+0.2 || rightBlue <= rightRed+0.2 {
			t.Errorf("linear swatch = left (%.2f, %.2f) alpha %.2f, right (%.2f, %.2f) alpha %.2f",
				leftRed, leftBlue, leftAlpha, rightRed, rightBlue, rightAlpha)
		}
		// The 2pt outer ring keeps the solid marker's half-opacity layer, so
		// the gradient fades toward the card at the edge.
		ringRed, _, ringBlue, _ := colorSwatchPixel(bitmap, 1, 10)
		if ringRed < leftRed || ringBlue <= leftBlue+0.15 {
			t.Errorf("gradient ring = (%.2f, %.2f), inner = (%.2f, %.2f)", ringRed, ringBlue, leftRed, leftBlue)
		}

		radial, ok := rowSwatchFor(presentation.HistoryRow{SubKind: "color", Title: "radial-gradient(#ff0000, #0000ff)"})
		if !ok || radial.gradient == nil {
			t.Fatalf("radial gradient did not parse: %+v", radial)
		}
		bitmap = renderRowSwatch(radial)
		centerRed, _, centerBlue, _ := colorSwatchPixel(bitmap, 10, 10)
		cornerRed, _, cornerBlue, _ := colorSwatchPixel(bitmap, 4, 4)
		if centerRed <= centerBlue+0.2 || cornerBlue <= cornerRed+0.05 {
			t.Errorf("radial swatch = center (%.2f, %.2f), corner (%.2f, %.2f)",
				centerRed, centerBlue, cornerRed, cornerBlue)
		}

		// CSS positions measure from the top-left corner with y pointing
		// down; the offset center must land bottom-left at 30% 70%.
		offset, ok := rowSwatchFor(presentation.HistoryRow{
			SubKind: "color",
			Title:   "radial-gradient(circle at 30% 70%, #ffffff, #000000)",
		})
		if !ok {
			t.Fatal("offset radial gradient did not parse")
		}
		bitmap = renderRowSwatch(offset)
		bottomLeft, _, _, _ := colorSwatchPixel(bitmap, 6, 14)
		topRight, _, _, _ := colorSwatchPixel(bitmap, 14, 6)
		if bottomLeft <= topRight+0.2 {
			t.Errorf("offset radial swatch = bottom-left %.2f, top-right %.2f", bottomLeft, topRight)
		}
	})
}
