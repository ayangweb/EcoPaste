package desktopui

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPreviewImageDisplaySizeMatchesMacOS(t *testing.T) {
	const maxWidth, maxHeight = previewImageMaxWidth, previewImageMaxHeight
	cases := []struct {
		name                  string
		width, height         float64
		wantWidth, wantHeight float64
	}{
		{name: "small image is not upscaled", width: 120, height: 80, wantWidth: 120, wantHeight: 80},
		{name: "wide image fits width", width: 2000, height: 1000, wantWidth: maxWidth, wantHeight: maxWidth / 2},
		{name: "tall image fits height", width: 1000, height: 4000, wantWidth: maxHeight / 4, wantHeight: maxHeight},
		{name: "zero image has no size", width: 0, height: 80, wantWidth: 0, wantHeight: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			width, height := previewImageDisplaySize(tc.width, tc.height, maxWidth, maxHeight)
			if math.Abs(width-tc.wantWidth) > 0.001 || math.Abs(height-tc.wantHeight) > 0.001 {
				t.Fatalf("previewImageDisplaySize(%v, %v) = %v x %v, want %v x %v", tc.width, tc.height, width, height, tc.wantWidth, tc.wantHeight)
			}
		})
	}
}

func TestPreviewImageFitsNaturalPixelsInsideCard(t *testing.T) {
	cases := []struct {
		name   string
		pixels core.Size
	}{
		{name: "small image keeps natural size", pixels: core.Size{Width: 120, Height: 80}},
		{name: "wide image fits available width", pixels: core.Size{Width: 2000, Height: 1000}},
		{name: "tall image fits available height", pixels: core.Size{Width: 1000, Height: 4000}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			history := &fakeHistory{
				items: []presentation.HistoryItem{{ID: "img", Kind: "image", Title: "Image row", CreatedAt: time.Now()}},
				preview: presentation.HistoryPreview{
					Enabled:   true,
					Kind:      "image",
					Title:     "Image preview",
					Meta:      "PNG · 12 KB",
					ImagePath: filepath.Join(t.TempDir(), tc.name+".png"),
				},
			}
			app := startPanel(t, Model{History: history})
			app.WaitFor("text:Image row", 2*time.Second)
			app.Press("text:Image row")
			app.Key("space")
			app.WaitFor("id:history-preview", 2*time.Second)
			app.WaitUntil(2*time.Second, func() bool {
				if !app.Exists("id:history-preview-image-viewport") {
					return false
				}
				frame := app.Find("id:history-preview-image-viewport").Frame
				return frame.Size.Width > 0 && frame.Size.Height > 0
			})
			viewport := app.WaitFor("id:history-preview-image-viewport", 2*time.Second)
			// The card body height grows with the available panel space, so
			// the expected height is derived from the measured viewport.
			availWidth := math.Min(previewImageMaxWidth, float64(viewport.Frame.Size.Width))
			availHeight := float64(viewport.Frame.Size.Height)
			wantWidth, wantHeight := previewImageDisplaySize(float64(tc.pixels.Width), float64(tc.pixels.Height), availWidth, availHeight)
			app.Load("id:history-preview-image", tc.pixels)
			app.WaitUntil(2*time.Second, func() bool {
				if !app.Exists("id:history-preview-image") {
					return false
				}
				view := app.Find("id:history-preview-image")
				return math.Abs(float64(view.Frame.Size.Width)-wantWidth) < 1 && math.Abs(float64(view.Frame.Size.Height)-wantHeight) < 1
			})
			box := app.WaitFor("id:history-preview-image-box", 2*time.Second)
			viewport = app.WaitFor("id:history-preview-image-viewport", 2*time.Second)
			if math.Abs(float64(box.Frame.Size.Width)-wantWidth) >= 1 || math.Abs(float64(box.Frame.Size.Height)-wantHeight) >= 1 {
				t.Fatalf("image size = %v x %v, want %v x %v", box.Frame.Size.Width, box.Frame.Size.Height, wantWidth, wantHeight)
			}
			if box.Frame.Size.Height > viewport.Frame.Size.Height+0.5 || box.Frame.Size.Width > viewport.Frame.Size.Width+0.5 {
				t.Fatalf("image %v x %v overflows preview viewport %v x %v", box.Frame.Size.Width, box.Frame.Size.Height, viewport.Frame.Size.Width, viewport.Frame.Size.Height)
			}
			wantX := (float64(viewport.Frame.Size.Width) - float64(box.Frame.Size.Width)) / 2
			wantY := (float64(viewport.Frame.Size.Height) - float64(box.Frame.Size.Height)) / 2
			if math.Abs(float64(box.Frame.Origin.X)-wantX) > 1 || math.Abs(float64(box.Frame.Origin.Y)-wantY) > 1 {
				t.Fatalf("image origin = (%v, %v), want centered at (%v, %v) in viewport %v x %v", box.Frame.Origin.X, box.Frame.Origin.Y, wantX, wantY, viewport.Frame.Size.Width, viewport.Frame.Size.Height)
			}
		})
	}
}
