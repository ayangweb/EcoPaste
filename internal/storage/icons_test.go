package storage

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"golang.org/x/image/draw"
)

func TestDownscalePNGMatchesResampling(t *testing.T) {
	palette := color.Palette{
		color.NRGBA{},
		color.NRGBA{R: 255, G: 23, B: 87, A: 1},
		color.NRGBA{R: 127, G: 255, A: 127},
		color.NRGBA{R: 23, G: 64, B: 255, A: 128},
		color.NRGBA{R: 255, G: 1, B: 99, A: 254},
		color.NRGBA{R: 17, G: 23, B: 99, A: 255},
	}
	for _, size := range []image.Point{{1, 1}, {3, 2}, {64, 47}, {128, 128}, {129, 80}, {256, 128}} {
		bounds := image.Rectangle{Max: size}
		models := []struct {
			name  string
			image draw.Image
		}{
			{"RGBA", image.NewRGBA(bounds)},
			{"NRGBA", image.NewNRGBA(bounds)},
			{"RGBA64", image.NewRGBA64(bounds)},
			{"NRGBA64", image.NewNRGBA64(bounds)},
			{"Gray", image.NewGray(bounds)},
			{"Gray16", image.NewGray16(bounds)},
			{"Alpha", image.NewAlpha(bounds)},
			{"Alpha16", image.NewAlpha16(bounds)},
			{"Paletted", image.NewPaletted(bounds, palette)},
		}
		for _, model := range models {
			t.Run(fmt.Sprintf("%s/%dx%d", model.name, size.X, size.Y), func(t *testing.T) {
				fillIconImage(model.image)
				data := encodeIconImage(t, model.image)
				got, err := DownscalePNG(data, AppIconMaxEdge)
				if err != nil {
					t.Fatal(err)
				}
				want := resampledIconPNG(t, data, AppIconMaxEdge)
				if !bytes.Equal(got, want) {
					t.Fatal("encoded PNG differs from the resampled output")
				}
				if got[24] != 8 {
					t.Errorf("PNG bit depth = %d, want 8", got[24])
				}
			})
		}
	}
}

func TestDownscalePNGRejectsInvalidInput(t *testing.T) {
	valid := testPNG(t, 3, 2)
	corrupt := bytes.Clone(valid)
	corrupt[29] ^= 0xff
	for _, test := range []struct {
		name    string
		data    []byte
		maxEdge int
		error   string
	}{
		{"empty", nil, 128, "decode PNG:"},
		{"other format", []byte("not a PNG"), 128, "decode PNG:"},
		{"truncated", valid[:24], 128, "decode PNG:"},
		{"corrupt", corrupt, 128, "decode PNG:"},
		{"zero edge", valid, 0, "invalid PNG dimensions"},
		{"negative edge", valid, -1, "invalid PNG dimensions"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := DownscalePNG(test.data, test.maxEdge)
			if err == nil || !strings.HasPrefix(err.Error(), test.error) {
				t.Fatalf("error = %v, want prefix %q", err, test.error)
			}
			if got != nil {
				t.Error("invalid input returned PNG data")
			}
		})
	}
}

func TestIsCanonicalIconPNG(t *testing.T) {
	rgba := encodeIconImage(t, image.NewRGBA(image.Rect(0, 0, AppIconMaxEdge, AppIconMaxEdge)))
	gray := encodeIconImage(t, image.NewGray(image.Rect(0, 0, AppIconMaxEdge, AppIconMaxEdge)))
	sixteen := encodeIconImage(t, image.NewRGBA64(image.Rect(0, 0, AppIconMaxEdge, AppIconMaxEdge)))
	tooWide := encodeIconImage(t, image.NewRGBA(image.Rect(0, 0, AppIconMaxEdge+1, 64)))
	for _, test := range []struct {
		name    string
		data    []byte
		maxEdge int
		want    bool
	}{
		{"8-bit RGBA at the edge", rgba, AppIconMaxEdge, true},
		{"8-bit RGBA above the edge", tooWide, AppIconMaxEdge, false},
		{"gray is not the stored shape", gray, AppIconMaxEdge, false},
		{"16-bit is not normalized yet", sixteen, AppIconMaxEdge, false},
		{"thumbnail edge accepted", rgba, ThumbnailMaxEdge, true},
		{"zero edge", rgba, 0, false},
		{"truncated header", rgba[:25], AppIconMaxEdge, false},
		{"empty", nil, AppIconMaxEdge, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := IsCanonicalIconPNG(test.data, test.maxEdge); got != test.want {
				t.Errorf("IsCanonicalIconPNG() = %v, want %v", got, test.want)
			}
		})
	}
}

func fillIconImage(target draw.Image) {
	alpha := [...]uint16{0, 1, 0x0101, 0x7fff, 0x8080, 0xfffe, 0xffff}
	var state uint32 = 314159
	for y := range target.Bounds().Dy() {
		for x := range target.Bounds().Dx() {
			state = state*1664525 + 1013904223
			red := uint16(state >> 8)
			state = state*1664525 + 1013904223
			green := uint16(state >> 8)
			state = state*1664525 + 1013904223
			blue := uint16(state >> 8)
			target.Set(x, y, color.NRGBA64{R: red, G: green, B: blue, A: alpha[(x+y)%len(alpha)]})
		}
	}
}

func encodeIconImage(t testing.TB, source image.Image) []byte {
	t.Helper()
	var data bytes.Buffer
	if err := png.Encode(&data, source); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func resampledIconPNG(t *testing.T, data []byte, maxEdge int) []byte {
	t.Helper()
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	bounds := source.Bounds()
	scale := min(1.0, float64(maxEdge)/float64(max(bounds.Dx(), bounds.Dy())))
	width := max(1, int(float64(bounds.Dx())*scale))
	height := max(1, int(float64(bounds.Dy())*scale))
	target := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(target, target.Bounds(), source, bounds, draw.Over, nil)
	return encodeIconImage(t, target)
}

func BenchmarkDownscalePNG(b *testing.B) {
	for _, size := range []image.Point{{64, 47}, {128, 128}, {256, 128}} {
		b.Run(fmt.Sprintf("%dx%d", size.X, size.Y), func(b *testing.B) {
			source := image.NewNRGBA(image.Rectangle{Max: size})
			fillIconImage(source)
			data := encodeIconImage(b, source)
			b.ReportAllocs()
			for b.Loop() {
				if _, err := DownscalePNG(data, AppIconMaxEdge); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
