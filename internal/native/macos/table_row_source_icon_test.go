//go:build darwin

package macos

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
	"github.com/ebitengine/purego/objc"
)

func TestRowKindSymbolMatchesKind(t *testing.T) {
	cases := []struct {
		name string
		kind string
		want string
	}{
		{name: "text", kind: "text", want: "file-text"},
		{name: "image", kind: "image", want: "image"},
		{name: "files", kind: "files", want: "folder"},
		{name: "unknown", kind: "", want: "file-text"},
	}
	for _, tc := range cases {
		if got := rowKindSymbol(tc.kind).Name(); got != tc.want {
			t.Errorf("%s symbol = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestHistoryRowUsesKubaiSourceIconFallback(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		icon := viewWithTag(cell, rowIconTag)
		for _, test := range []struct {
			name   string
			kind   string
			symbol string
		}{
			{"text", "text", "file-text"},
			{"image", "image", "image"},
			{"files", "files", "folder"},
		} {
			fillHistoryRow(cell, presentation.HistoryRow{Kind: test.kind, Title: "content"},
				presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
			fallback, ok := rowKindIcons[icon]
			if !ok || fallback.symbol.Name() != test.symbol {
				t.Errorf("%s: fallback = %+v, want Kubai %s", test.name, fallback, test.symbol)
				continue
			}
			if icon.Send(sel("image")) != 0 {
				t.Errorf("%s: fallback retained a symbol image", test.name)
			}
			view := objc.ID(fallback.view.Handle())
			if view.Send(sel("superview")) != icon {
				t.Errorf("%s: fallback has no icon slot parent", test.name)
			}
			if frame := objc.Send[CGRect](view, sel("frame")); frame != (CGRect{Size: CGSize{Width: historyRowIconSize, Height: historyRowIconSize}}) {
				t.Errorf("%s: fallback frame = %+v", test.name, frame)
			}
			if objc.Send[bool](view, sel("isAccessibilityElement")) {
				t.Errorf("%s: decorative icon became an accessibility element", test.name)
			}
		}
	})
}

func TestHistoryRowReusesAndReleasesKubaiSourceIcons(t *testing.T) {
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
		icon := viewWithTag(cell, rowIconTag)
		fill := func(row presentation.HistoryRow) {
			fillHistoryRow(cell, row, presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
		}
		fill(presentation.HistoryRow{Kind: "text", Title: "content"})
		first, ok := rowKindIcons[icon]
		if !ok {
			t.Error("row without source icon has no Kubai fallback")
			return
		}
		fill(presentation.HistoryRow{Kind: "text", Title: "other content"})
		if current := rowKindIcons[icon]; current.view != first.view {
			t.Error("same kind recreated its fallback view")
		}
		fill(presentation.HistoryRow{Kind: "image", Title: "photo.png"})
		image := rowKindIcons[icon]
		if image.symbol.Name() != "image" || image.view == first.view {
			t.Error("kind change retained the wrong fallback")
		}
		if first.view.Handle() != 0 {
			t.Error("replacing fallback did not close the previous NSGo view")
		}
		fill(presentation.HistoryRow{Kind: "image", Title: "photo.png", SourceIconPath: cached})
		if _, ok := rowKindIcons[icon]; ok {
			t.Error("source icon retained a Kubai view")
		}
		if icon.Send(sel("image")) == 0 {
			t.Error("source icon image was not displayed")
		}
		if image.view.Handle() != 0 {
			t.Error("source icon did not close its preceding Kubai view")
		}
		fill(presentation.HistoryRow{Kind: "files", Title: "folder", SourceIconPath: filepath.Join(t.TempDir(), "gone.png")})
		folder, ok := rowKindIcons[icon]
		if !ok || folder.symbol.Name() != "folder" {
			t.Error("missing source icon did not fall back to the kind icon")
			return
		}
		if icon.Send(sel("image")) != 0 {
			t.Error("fallback retained the source icon image")
		}
	})
}

func TestHistoryRowClosesKubaiSourceIconWhenCellDeallocates(t *testing.T) {
	onMain(func() {
		if err := registerHistoryRowViews(); err != nil {
			t.Error(err)
			return
		}
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		icon := viewWithTag(cell, rowIconTag)
		fillHistoryRow(cell, presentation.HistoryRow{Kind: "text", Title: "content"},
			presentation.PanelDisplay{NoteDisplay: settings.NoteDisplayHover}, false, false, "")
		fallback, ok := rowKindIcons[icon]
		pool.Send(sel("drain"))
		if !ok {
			t.Error("row without source icon never created a Kubai fallback")
			return
		}
		if _, ok := rowKindIcons[icon]; ok {
			t.Error("deallocated cell retained its fallback entry")
		}
		if fallback.view.Handle() != 0 {
			t.Error("deallocated cell did not close its Kubai view")
		}
	})
}
