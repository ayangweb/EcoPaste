//go:build darwin

package macos

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

func TestHistoryFileRowKeepsCachedIconAfterFileDisappears(t *testing.T) {
	path := writeHistoryRowTestImage(t, "cached.png")
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		icon := viewWithTag(cell, fileRowIconTag(0))
		for _, missing := range []bool{false, true, false} {
			entry := presentation.HistoryFile{Name: "notes.txt", IconPath: path, Missing: missing}
			fillHistoryRow(cell, presentation.HistoryRow{Kind: "files", Files: []presentation.HistoryFile{entry}},
				presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
			if image := icon.Send(sel("image")); image == 0 {
				t.Errorf("missing=%t: cached image was discarded", missing)
			} else if size := objc.Send[CGSize](image, sel("size")); size != (CGSize{Width: 8, Height: 6}) {
				t.Errorf("missing=%t: image size = %+v, want cached 8x6 icon", missing, size)
			}
			if _, ok := fileKindIcons[icon]; ok {
				t.Errorf("missing=%t: cached image also has a fallback view", missing)
			}
		}
	})
}

func TestHistoryFileRowUsesKubaiWhenCachedIconIsUnavailable(t *testing.T) {
	corrupt := filepath.Join(t.TempDir(), "corrupt.png")
	if err := os.WriteFile(corrupt, []byte("not an image"), 0o600); err != nil {
		t.Fatal(err)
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
		icon := viewWithTag(cell, fileRowIconTag(0))
		for _, test := range []struct {
			name  string
			entry presentation.HistoryFile
			kind  string
		}{
			{"no cached document", presentation.HistoryFile{Name: "notes.txt", Missing: true}, "file"},
			{"absent cached image", presentation.HistoryFile{Name: "photo.png", IsImage: true, Missing: true,
				IconPath: filepath.Join(t.TempDir(), "gone.png")}, "image"},
			{"corrupt cached folder", presentation.HistoryFile{Name: "folder", IsDir: true, Missing: true,
				IconPath: corrupt}, "folder"},
		} {
			fillHistoryRow(cell, presentation.HistoryRow{Kind: "files", Files: []presentation.HistoryFile{test.entry}},
				presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
			fallback, ok := fileKindIcons[icon]
			if !ok || fallback.symbol.Name() != test.kind {
				t.Errorf("%s: fallback = %+v, want Kubai %s", test.name, fallback, test.kind)
				continue
			}
			if icon.Send(sel("image")) != 0 {
				t.Errorf("%s: fallback retained a stale image", test.name)
			}
			view := objc.ID(fallback.view.Handle())
			if view.Send(sel("superview")) != icon {
				t.Errorf("%s: fallback has no icon slot parent", test.name)
			}
			if frame := objc.Send[CGRect](view, sel("frame")); frame != (CGRect{Size: CGSize{Width: fileRowIconSize, Height: fileRowIconSize}}) {
				t.Errorf("%s: fallback frame = %+v", test.name, frame)
			}
			if objc.Send[bool](view, sel("isAccessibilityElement")) {
				t.Errorf("%s: decorative icon became an accessibility element", test.name)
			}
		}
	})
}

func TestHistoryFileRowReusesAndReleasesKubaiFallbacks(t *testing.T) {
	cached := writeHistoryRowTestImage(t, "cached.png")
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		icon := viewWithTag(cell, fileRowIconTag(0))
		fill := func(files []presentation.HistoryFile) {
			fillHistoryRow(cell, presentation.HistoryRow{Kind: "files", Files: files},
				presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
		}
		fill([]presentation.HistoryFile{{Name: "notes.txt", Missing: true}})
		first, ok := fileKindIcons[icon]
		if !ok {
			t.Error("missing document has no Kubai fallback")
			return
		}
		fill([]presentation.HistoryFile{{Name: "other.md"}})
		if current := fileKindIcons[icon]; current.view != first.view {
			t.Error("same file kind recreated its fallback view")
		}
		fill([]presentation.HistoryFile{{Name: "folder", IsDir: true, Missing: true}})
		folder := fileKindIcons[icon]
		if folder.symbol.Name() != "folder" || folder.view == first.view {
			t.Error("file-to-folder reuse retained the wrong fallback")
		}
		if first.view.Handle() != 0 {
			t.Error("replacing fallback did not close the previous NSGo view")
		}
		fill([]presentation.HistoryFile{{Name: "notes.txt", IconPath: cached, Missing: true}})
		if _, ok := fileKindIcons[icon]; ok {
			t.Error("cached image retained a Kubai view")
		}
		if folder.view.Handle() != 0 {
			t.Error("cached image did not close its preceding Kubai view")
		}
		fill([]presentation.HistoryFile{{Name: "photo.png", IsImage: true, Missing: true}})
		image, ok := fileKindIcons[icon]
		if !ok || image.symbol.Name() != "image" {
			t.Error("cached-to-fallback reuse did not create the image fallback")
			return
		}
		fill(nil)
		if _, ok := fileKindIcons[icon]; ok {
			t.Error("hidden slot retained a Kubai view")
		}
		if image.view.Handle() != 0 {
			t.Error("hidden slot did not close its Kubai view")
		}
	})
}

func TestHistoryFileRowClosesKubaiFallbackWhenCellDeallocates(t *testing.T) {
	onMain(func() {
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		icon := viewWithTag(cell, fileRowIconTag(0))
		fillHistoryRow(cell, presentation.HistoryRow{Kind: "files", Files: []presentation.HistoryFile{{Name: "gone.txt", Missing: true}}},
			presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
		fallback, ok := fileKindIcons[icon]
		pool.Send(sel("drain"))
		if !ok {
			t.Error("missing file never created a Kubai fallback")
			return
		}
		if _, ok := fileKindIcons[icon]; ok {
			t.Error("deallocated cell retained its fallback entry")
		}
		if fallback.view.Handle() != 0 {
			t.Error("deallocated cell did not close its Kubai view")
		}
	})
}
