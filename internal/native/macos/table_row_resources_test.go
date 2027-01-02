//go:build darwin

package macos

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

func TestHistoryRowRetainsHoverImageAndReleasesReusedImage(t *testing.T) {
	path := writeHistoryRowTestImage(t, "preview.png")
	imageRow := presentation.HistoryRow{
		Kind: "image", Title: "image title", ImagePath: path,
		ImageWidth: 8, ImageHeight: 6,
	}
	noteRow := imageRow
	noteRow.Note = "note"
	display := presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover, TextMaxLines: 3, ImageMaxHeight: 64}
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		view := viewWithTag(cell, rowImageTag)
		for _, step := range []struct {
			name   string
			row    presentation.HistoryRow
			reveal bool
			image  bool
			title  string
		}{
			{"image", imageRow, false, true, "image title"},
			{"text", presentation.HistoryRow{Kind: "text", Title: "text title"}, false, false, "text title"},
			{"image restored", imageRow, false, true, "image title"},
			{"note", noteRow, false, true, "image title"},
			{"original revealed", noteRow, true, true, "image title"},
		} {
			fillHistoryRow(cell, step.row, display, step.reveal, false, "")
			if got := view.Send(sel("image")) != 0; got != step.image {
				t.Errorf("%s: image present = %t, want %t", step.name, got, step.image)
			}
			visible := step.image && (step.row.Note == "" || step.reveal)
			if got := objc.Send[bool](view, sel("isHidden")); got != !visible {
				t.Errorf("%s: image hidden = %t, want %t", step.name, got, !visible)
			}
			layout := rowLayoutFor(cell)
			if layout == nil {
				t.Errorf("%s: missing row layout", step.name)
				return
			}
			if layout.showImage != step.image || layout.titleText != step.title || len(layout.files) != 0 {
				t.Errorf("%s: unexpected row layout: %+v", step.name, layout)
			}
			wantSize := CGSize{}
			if step.image {
				wantSize = CGSize{Width: 8, Height: 6}
			}
			if layout.imageSize != wantSize {
				t.Errorf("%s: image size = %+v, want %+v", step.name, layout.imageSize, wantSize)
			}
		}
		display.NoteDisplay = settings.NoteDisplayOnly
		fillHistoryRow(cell, noteRow, display, false, false, "")
		if view.Send(sel("image")) != 0 || rowLayoutFor(cell).showImage {
			t.Error("note-only mode retained an unused original image")
		}
	})
}

func TestHistoryRowReleasesHiddenFileIcons(t *testing.T) {
	files := []presentation.HistoryFile{
		{Name: "first", IconPath: writeHistoryRowTestImage(t, "first.png")},
		{Name: "second", IconPath: writeHistoryRowTestImage(t, "second.png")},
	}
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		for _, count := range []int{2, 1, 0, 2} {
			row := presentation.HistoryRow{Kind: "files", Title: "files", Files: files[:count]}
			fillHistoryRow(cell, row, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
			layout := rowLayoutFor(cell)
			if layout == nil {
				t.Errorf("%d files: missing row layout", count)
				return
			}
			if layout.showImage || len(layout.files) != count {
				t.Errorf("%d files: unexpected row layout: %+v", count, layout)
			}
			for index := range maxRowFiles {
				icon := viewWithTag(cell, fileRowIconTag(index))
				label := viewWithTag(cell, fileRowLabelTag(index))
				active := index < count
				if got := icon.Send(sel("image")) != 0; got != active {
					t.Errorf("%d files, slot %d: image present = %t, want %t", count, index, got, active)
				}
				if got := objc.Send[bool](icon, sel("isHidden")); got != !active {
					t.Errorf("%d files, slot %d: icon hidden = %t, want %t", count, index, got, !active)
				}
				if got := objc.Send[bool](label, sel("isHidden")); got != !active {
					t.Errorf("%d files, slot %d: label hidden = %t, want %t", count, index, got, !active)
				}
				if active {
					if got := objc.Send[CGSize](icon.Send(sel("image")), sel("size")); got != (CGSize{Width: 8, Height: 6}) {
						t.Errorf("%d files, slot %d: image size = %+v, want 8x6", count, index, got)
					}
					if got := goString(label.Send(sel("stringValue"))); got != files[index].Name {
						t.Errorf("%d files, slot %d: label = %q, want %q", count, index, got, files[index].Name)
					}
				}
			}
		}
	})
}

func writeHistoryRowTestImage(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	pixels := image.NewRGBA(image.Rect(0, 0, 8, 6))
	pixels.SetRGBA(0, 0, color.RGBA{R: 0xff, A: 0xff})
	encodeErr := png.Encode(file, pixels)
	closeErr := file.Close()
	if encodeErr != nil {
		t.Fatal(encodeErr)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	return path
}
