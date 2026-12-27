package desktopui

import (
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

type bareImageStatus uint8

const (
	bareImageLoading bareImageStatus = iota
	bareImageLoaded
	bareImageFailed
)

// bareImage shows an image at a fixed square without ui.Image's rounded inset
// well behind it. File and application icons keep their own artwork and
// transparency, so the placeholder stays centered underneath until the image
// loads and remains visible if loading fails.
func bareImage(cx *core.Scope, source core.ImageSource, size core.Points, placeholder core.Node, testID string) core.Node {
	status := core.NewSignal(cx, bareImageLoading)
	fade := 200 * time.Millisecond
	if ui.ReduceMotion(cx) {
		fade = time.Nanosecond
	}
	fill := core.Style{
		Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0),
	}
	children := make([]core.Node, 0, 2)
	if placeholder != nil {
		children = append(children, core.Show{
			When: func() bool { return status.Get() != bareImageLoaded },
			Then: func(*core.Scope) core.Node {
				return core.View{
					Style:    fill.Merge(core.Style{AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter}),
					Children: []core.Node{placeholder},
				}
			},
		})
	}
	children = append(children, core.Show{
		When: func() bool { return status.Get() != bareImageFailed },
		Then: func(*core.Scope) core.Node {
			return core.Image{
				Source:       source,
				ResizeMode:   core.Contain,
				FadeDuration: fade,
				Style:        fill,
				OnLoad:       func(core.Size) { status.Set(bareImageLoaded) },
				OnError:      func(error) { status.Set(bareImageFailed) },
			}
		},
	})
	return core.View{
		TestID:   testID,
		Style:    core.Style{Width: core.Pt(size), Height: core.Pt(size), FlexShrink: core.NoShrink},
		Children: children,
	}
}
