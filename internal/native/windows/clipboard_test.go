//go:build windows

package windows

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestHTMLRoundTrip(t *testing.T) {
	fragment := `<p lang="zh">你好 <b>世界</b></p>`
	wrapped := wrapHTML(fragment)
	if got := extractHTMLFragment([]byte(wrapped)); got != fragment {
		t.Fatalf("extractHTMLFragment() = %q, want %q", got, fragment)
	}
	if got := extractHTMLFragment([]byte("<b>raw</b>")); got != "<b>raw</b>" {
		t.Fatalf("raw HTML = %q", got)
	}
}

func TestDIBRoundTrip(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	src.SetNRGBA(2, 0, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	src.SetNRGBA(0, 1, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	src.SetNRGBA(1, 1, color.NRGBA{R: 40, G: 50, B: 60, A: 255})
	src.SetNRGBA(2, 1, color.NRGBA{R: 70, G: 80, B: 90, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	dib, err := pngToDIB(buf.Bytes())
	if err != nil {
		t.Fatalf("pngToDIB: %v", err)
	}
	encoded, err := dibToPNG(dib)
	if err != nil {
		t.Fatalf("dibToPNG: %v", err)
	}
	decoded, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	for y := 0; y < 2; y++ {
		for x := 0; x < 3; x++ {
			want := color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
			got := color.NRGBAModel.Convert(decoded.At(x, y)).(color.NRGBA)
			if got != want {
				t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
			}
		}
	}
}

func TestDIBBitfieldsAndTopDown(t *testing.T) {
	// 1x1 32bpp top-down BI_BITFIELDS: BGRA byte order with standard masks.
	header := make([]byte, 52)
	put := func(off int, v uint32) {
		header[off] = byte(v)
		header[off+1] = byte(v >> 8)
		header[off+2] = byte(v >> 16)
		header[off+3] = byte(v >> 24)
	}
	put(0, 40)
	put(4, 1)
	put(8, uint32(0xffffffff)) // -1: top-down
	header[12], header[13] = 1, 0
	header[14], header[15] = 32, 0
	put(16, biBitfields)
	put(40, 0x00ff0000)
	put(44, 0x0000ff00)
	put(48, 0x000000ff)
	data := append(header, 0x01, 0x02, 0x03, 0xff)
	encoded, err := dibToPNG(data)
	if err != nil {
		t.Fatalf("dibToPNG: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(encoded))
	if err != nil {
		t.Fatal(err)
	}
	got := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
	if got != (color.NRGBA{R: 3, G: 2, B: 1, A: 255}) {
		t.Fatalf("pixel = %+v", got)
	}
}

func TestTextClipboardRoundTripWhenClipboardIsTextOnly(t *testing.T) {
	if err := open(); err != nil {
		t.Skipf("clipboard unavailable: %v", err)
	}
	empty := true
	textOnly := true
	for format, _, _ := enumClipboard.Call(0); format != 0; format, _, _ = enumClipboard.Call(format) {
		empty = false
		switch format {
		case cfText, 7, cfUnicodeText, 16: // text, OEM text, Unicode text, locale
		default:
			textOnly = false
		}
	}
	var previous string
	if raw, ok := clipboardBytes(cfUnicodeText); ok {
		previous = decodeUTF16Z(raw)
	}
	closeClipboard.Call()
	if !empty && !textOnly {
		t.Skip("clipboard holds non-text content; skip live round trip")
	}
	const sentinel = "EcoPaste clipboard round trip ✓"
	if err := WritePasteboard(WriteContent{Text: sentinel}); err != nil {
		t.Fatalf("write: %v", err)
	}
	got, err := ReadPasteboard()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if got.Text != sentinel {
		t.Fatalf("text = %q, want %q", got.Text, sentinel)
	}
	if empty {
		openClipboard.Call(0)
		emptyClipboard.Call()
		closeClipboard.Call()
		return
	}
	if err := WritePasteboard(WriteContent{Text: previous}); err != nil {
		t.Errorf("restore clipboard: %v", err)
	}
}

func TestForegroundApp(t *testing.T) {
	_, _ = ForegroundApp()
}
