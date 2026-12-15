package app

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/storage"
)

type capturingIconStore struct {
	data  []byte
	err   error
	calls int
}

func (s *capturingIconStore) StorePNG(data []byte) (string, error) {
	s.calls++
	s.data = append([]byte(nil), data...)
	if s.err != nil {
		return "", s.err
	}
	return "icon.png", nil
}

func encodeIconPNG(t testing.TB, width, height int, imageType func(image.Rectangle) image.Image) []byte {
	t.Helper()
	var buffer bytes.Buffer
	if err := png.Encode(&buffer, imageType(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestStoreIconPNGKeepsCanonicalBytes(t *testing.T) {
	source := encodeIconPNG(t, storage.AppIconMaxEdge, storage.AppIconMaxEdge, func(bounds image.Rectangle) image.Image {
		img := image.NewRGBA(bounds)
		img.Set(bounds.Min.X, bounds.Min.Y, color.RGBA{R: 255, A: 255})
		return img
	})
	store := &capturingIconStore{}
	name := storeIconPNG(store, source, storage.AppIconMaxEdge)
	if name == nil || *name != "icon.png" {
		t.Fatalf("name = %v", name)
	}
	if !bytes.Equal(store.data, source) {
		t.Fatal("canonical icon was decoded and re-encoded")
	}
}

func TestStoreIconPNGResizesOversizedIcon(t *testing.T) {
	source := encodeIconPNG(t, 256, 128, func(bounds image.Rectangle) image.Image {
		return image.NewRGBA(bounds)
	})
	store := &capturingIconStore{}
	if name := storeIconPNG(store, source, storage.AppIconMaxEdge); name == nil {
		t.Fatal("oversized icon was not stored")
	}
	if width, height := storage.PNGDimensions(store.data); width != storage.AppIconMaxEdge || height != 64 {
		t.Errorf("stored dimensions = %dx%d, want 128x64", width, height)
	}
	if store.data[24] != 8 || store.data[25] != 6 {
		t.Errorf("stored PNG depth/color = %d/%d, want 8/6", store.data[24], store.data[25])
	}
}

func TestStoreIconPNGNothingToStore(t *testing.T) {
	store := &capturingIconStore{}
	if name := storeIconPNG(store, nil, storage.AppIconMaxEdge); name != nil {
		t.Errorf("name = %v", name)
	}
	if store.calls != 0 {
		t.Errorf("store called %d times", store.calls)
	}
	store.err = errors.New("disk full")
	if name := storeIconPNG(store, encodeIconPNG(t, 8, 8, func(bounds image.Rectangle) image.Image {
		return image.NewRGBA(bounds)
	}), storage.AppIconMaxEdge); name != nil {
		t.Errorf("store failure returned name %v", name)
	}
}

func BenchmarkStoreIconPNG(b *testing.B) {
	for _, size := range []image.Point{{128, 128}, {256, 128}} {
		name := "canonical"
		if size.X > storage.AppIconMaxEdge {
			name = "oversized"
		}
		b.Run(name, func(b *testing.B) {
			source := encodeIconPNG(b, size.X, size.Y, func(bounds image.Rectangle) image.Image {
				return image.NewRGBA(bounds)
			})
			store := &capturingIconStore{}
			b.ReportAllocs()
			for b.Loop() {
				storeIconPNG(store, source, storage.AppIconMaxEdge)
			}
		})
	}
}
