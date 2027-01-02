//go:build darwin

package macos

import (
	"strings"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

// historyRowHeight is the test entry point for the height that production
// reads together with its measurements through historyRowMeasurement.
func historyRowHeight(row presentation.HistoryRow, display presentation.PanelDisplay, width float64) float64 {
	height, _ := historyRowMeasurement(row, display, width)
	return height
}

func TestHistoryRowHeightMeasuresNoteAndOriginalIndependently(t *testing.T) {
	display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3, ImageMaxHeight: 64}
	for _, test := range []struct {
		name     string
		row      presentation.HistoryRow
		display  presentation.PanelDisplay
		want     float64
		original float64
	}{
		{"short note and long original", presentation.HistoryRow{Title: strings.Repeat("word ", 100), Note: "short"}, display, 59, 84},
		{"long note and short original", presentation.HistoryRow{Title: "short", Note: strings.Repeat("备注内容", 100)}, display, 89, 52},
		{"whitespace note uses original", presentation.HistoryRow{Title: "标题😀", Preview: "第二行", Note: " \n\t"}, display, 69, 69},
		{"image original is taller", presentation.HistoryRow{ImagePath: "/unused.png", ImageWidth: 480, ImageHeight: 310, Note: "short"}, display, 59, 100},
		{"note is taller than image", presentation.HistoryRow{ImagePath: "/unused.png", ImageWidth: 16, ImageHeight: 16, Note: strings.Repeat("备注内容", 100)}, display, 89, 52},
		{"files original is taller", presentation.HistoryRow{Files: []presentation.HistoryFile{{Name: "a"}, {Name: "b"}}, Note: "short"}, display, 59, 78},
		{"note is taller than files", presentation.HistoryRow{Files: []presentation.HistoryFile{{Name: "a"}}, Note: strings.Repeat("备注内容", 100)}, display, 89, 56},
		{"zero line limit still shows title", presentation.HistoryRow{Title: "标题😀"}, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, 52, 52},
	} {
		t.Run(test.name, func(t *testing.T) {
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				got, metrics := historyRowMeasurement(test.row, test.display, 420)
				if got != test.want {
					t.Errorf("height = %.1f, want %.1f", got, test.want)
				}
				if metrics.revealedHeight != test.original {
					t.Errorf("original height = %.1f, want %.1f", metrics.revealedHeight, test.original)
				}
			})
		})
	}
}

func TestLayoutHistoryRowFrames(t *testing.T) {
	for _, test := range []struct {
		name      string
		layout    rowLayout
		size      CGSize
		detail    CGRect
		title     CGRect
		preview   CGRect
		image     CGRect
		fileIcon  CGRect
		fileLabel CGRect
	}{
		{
			name:    "title and preview",
			layout:  rowLayout{titleText: "标题😀", previewText: "正文内容", hasPreview: true, titleMax: 1, previewMax: 2},
			size:    CGSize{Width: 420, Height: 100},
			detail:  CGRect{Origin: CGPoint{X: 56, Y: 23.5}, Size: CGSize{Width: 338, Height: 14}},
			title:   CGRect{Origin: CGPoint{X: 56, Y: 60.5}, Size: CGSize{Width: 338, Height: 16}},
			preview: CGRect{Origin: CGPoint{X: 56, Y: 43.5}, Size: CGSize{Width: 338, Height: 15}},
		},
		{
			name:    "preview stops at line cap",
			layout:  rowLayout{titleText: "headline", previewText: "第一行\n第二行\n第三行", hasPreview: true, titleMax: 1, previewMax: 2},
			size:    CGSize{Width: 420, Height: 100},
			detail:  CGRect{Origin: CGPoint{X: 56, Y: 16}, Size: CGSize{Width: 338, Height: 14}},
			title:   CGRect{Origin: CGPoint{X: 56, Y: 68}, Size: CGSize{Width: 338, Height: 16}},
			preview: CGRect{Origin: CGPoint{X: 56, Y: 36}, Size: CGSize{Width: 338, Height: 30}},
		},
		{
			name:   "title stops at line cap",
			layout: rowLayout{titleText: "第一行\n第二行\n第三行\n第四行", titleMax: 3},
			size:   CGSize{Width: 420, Height: 100},
			detail: CGRect{Origin: CGPoint{X: 56, Y: 16}, Size: CGSize{Width: 338, Height: 14}},
			title:  CGRect{Origin: CGPoint{X: 56, Y: 36}, Size: CGSize{Width: 338, Height: 48}},
		},
		{
			name:   "empty title keeps one line at narrow width",
			layout: rowLayout{titleText: " \n", titleMax: 1},
			size:   CGSize{Width: 90, Height: 40},
			detail: CGRect{Origin: CGPoint{X: 56, Y: 8}, Size: CGSize{Width: 48, Height: 14}},
			title:  CGRect{Origin: CGPoint{X: 56, Y: 28}, Size: CGSize{Width: 48, Height: 16}},
		},
		{
			name:   "image block",
			layout: rowLayout{showImage: true, imageSize: CGSize{Width: 500, Height: 250}, maxImageH: 64},
			size:   CGSize{Width: 420, Height: 100},
			detail: CGRect{Origin: CGPoint{X: 56, Y: 8}, Size: CGSize{Width: 338, Height: 14}},
			image:  CGRect{Origin: CGPoint{X: 56, Y: 28}, Size: CGSize{Width: 128, Height: 64}},
		},
		{
			name:      "files block",
			layout:    rowLayout{files: []presentation.HistoryFile{{Name: "a"}, {Name: "b"}}},
			size:      CGSize{Width: 420, Height: 100},
			detail:    CGRect{Origin: CGPoint{X: 56, Y: 19}, Size: CGSize{Width: 338, Height: 14}},
			fileIcon:  CGRect{Origin: CGPoint{X: 56, Y: 63}, Size: CGSize{Width: 16, Height: 16}},
			fileLabel: CGRect{Origin: CGPoint{X: 78, Y: 63.5}, Size: CGSize{Width: 316, Height: 15}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			onMain(func() {
				pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
				defer pool.Send(sel("drain"))
				if err := registerHistoryRowViews(); err != nil {
					t.Error(err)
					return
				}
				cell := newHistoryRow()
				storeRowLayout(cell, &test.layout)
				layoutHistoryRow(cell, test.size)
				for _, view := range []struct {
					tag  int64
					want CGRect
				}{
					{rowDetailTag, test.detail}, {rowTitleTag, test.title}, {rowPreviewTag, test.preview},
					{rowImageTag, test.image}, {fileRowIconTag(0), test.fileIcon}, {fileRowLabelTag(0), test.fileLabel},
				} {
					if view.want == (CGRect{}) {
						continue
					}
					if got := objc.Send[CGRect](viewWithTag(cell, view.tag), sel("frame")); got != view.want {
						t.Errorf("tag %d frame = %+v, want %+v", view.tag, got, view.want)
					}
				}
			})
		})
	}
}
