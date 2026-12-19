//go:build windows

package windows

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math/bits"
	"testing"
)

func legacyReferencePNGToDIB(t *testing.T, data []byte) []byte {
	t.Helper()
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	stride := width * 4
	header := make([]byte, dibHeaderSize)
	binary.LittleEndian.PutUint32(header[0:4], dibHeaderSize)
	binary.LittleEndian.PutUint32(header[4:8], uint32(int32(width)))
	binary.LittleEndian.PutUint32(header[8:12], uint32(int32(height)))
	binary.LittleEndian.PutUint16(header[12:14], 1)
	binary.LittleEndian.PutUint16(header[14:16], 32)
	binary.LittleEndian.PutUint32(header[16:20], biRGB)
	binary.LittleEndian.PutUint32(header[20:24], uint32(stride*height))
	pixels := make([]byte, stride*height)
	for y := 0; y < height; y++ {
		dstRow := pixels[(height-1-y)*stride : (height-1-y)*stride+stride]
		for x := 0; x < width; x++ {
			r, g, b, a := src.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			off := x * 4
			dstRow[off] = uint8(b >> 8)
			dstRow[off+1] = uint8(g >> 8)
			dstRow[off+2] = uint8(r >> 8)
			dstRow[off+3] = uint8(a >> 8)
		}
	}
	return append(header, pixels...)
}

func TestPNGToDIBMatchesPerPixelConversion(t *testing.T) {
	images := map[string]image.Image{}
	nrgba := image.NewNRGBA(image.Rect(0, 0, 9, 6))
	for y := 0; y < 6; y++ {
		for x := 0; x < 9; x++ {
			nrgba.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x*37 + y*11),
				G: uint8(x*17 + y*43 + 5),
				B: uint8(y*53 + x*3 + 9),
				A: uint8((x*41 + y*29) % 256),
			})
		}
	}
	images["nrgba"] = nrgba
	opaque := image.NewNRGBA(image.Rect(0, 0, 5, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 5; x++ {
			opaque.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 50), G: uint8(y * 60), B: 120, A: 255})
		}
	}
	images["opaque"] = opaque
	gray := image.NewGray(image.Rect(0, 0, 4, 4))
	for i := range gray.Pix {
		gray.Pix[i] = uint8(i * 17)
	}
	images["gray"] = gray
	paletted := image.NewPaletted(image.Rect(0, 0, 4, 3), color.Palette{
		color.NRGBA{R: 10, G: 20, B: 30, A: 255},
		color.NRGBA{R: 200, G: 100, B: 50, A: 128},
	})
	for i := range paletted.Pix {
		paletted.Pix[i] = uint8(i % 2)
	}
	images["paletted"] = paletted

	for name, src := range images {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			if err := png.Encode(&buf, src); err != nil {
				t.Fatal(err)
			}
			got, err := pngToDIB(buf.Bytes())
			if err != nil {
				t.Fatalf("pngToDIB: %v", err)
			}
			want := legacyReferencePNGToDIB(t, buf.Bytes())
			if !bytes.Equal(got, want) {
				t.Fatalf("pngToDIB pixels differ from per-pixel conversion")
			}
		})
	}
}

func legacyExtractChannel(value, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	shift := bits.TrailingZeros32(mask)
	maxValue := mask >> shift
	if maxValue == 0 {
		return 0
	}
	v := (value >> shift) & maxValue
	return uint8((v*255 + maxValue/2) / maxValue)
}

func TestChannelExtractorMatchesLegacyFormula(t *testing.T) {
	masks := []uint32{0, 0xff, 0xff00, 0xff0000, 0xff000000, 0x3ff00000, 0x000ffc00, 0x000003ff, 0x7fff, 0xaaaa}
	values := []uint32{0, 1, 0x12345678, 0xffffffff, 0x80000000, 0x00abcdef}
	for _, mask := range masks {
		extractor := newChannelExtractor(mask)
		for _, value := range values {
			if got, want := extractor.extract(value), legacyExtractChannel(value, mask); got != want {
				t.Fatalf("mask %#x value %#x = %d, want %d", mask, value, got, want)
			}
		}
	}
}

func benchmarkNRGBA() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 1920, 1080))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i] = uint8(i)
		img.Pix[i+1] = uint8(i >> 3)
		img.Pix[i+2] = uint8(i >> 7)
		img.Pix[i+3] = 255
	}
	return img
}

func BenchmarkDIBToPNG(b *testing.B) {
	img := benchmarkNRGBA()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		b.Fatal(err)
	}
	dib, err := pngToDIB(buf.Bytes())
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := dibToPNG(dib); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPNGToDIB(b *testing.B) {
	img := benchmarkNRGBA()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		b.Fatal(err)
	}
	data := buf.Bytes()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := pngToDIB(data); err != nil {
			b.Fatal(err)
		}
	}
}
