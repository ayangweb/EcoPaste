//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestLayoutHistoryRowBadgesOnDetailLine(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		cell := newHistoryRow()
		storeRowLayout(cell, &rowLayout{
			titleText: "标题", titleMax: 1,
			showFavorite: true, showPinned: true,
		})
		layoutHistoryRow(cell, CGSize{Width: 420, Height: 100})
		for _, view := range []struct {
			name string
			tag  int64
			want CGRect
		}{
			{"detail", rowDetailTag, CGRect{Origin: CGPoint{X: 56, Y: 32}, Size: CGSize{Width: 306, Height: 14}}},
			{"favorite", rowFavoriteTag, CGRect{Origin: CGPoint{X: 366, Y: 33}, Size: CGSize{Width: 12, Height: 12}}},
			{"pinned", rowPinnedTag, CGRect{Origin: CGPoint{X: 382, Y: 33}, Size: CGSize{Width: 12, Height: 12}}},
		} {
			if got := send[CGRect](viewWithTag(cell, view.tag), sel("frame")); got != view.want {
				t.Errorf("%s frame = %+v, want %+v", view.name, got, view.want)
			}
		}
	})
}

func TestFillHistoryRowTogglesFavoriteAndPinnedBadges(t *testing.T) {
	onMain(func() {
		pool := objc.ID(class("NSAutoreleasePool")).Send(sel("new"))
		defer pool.Send(sel("drain"))
		if err := registerHistoryRowViews(); err != nil {
			t.Fatal(err)
		}
		cell := newHistoryRow()
		setFrame(cell, 0, 0, 420, 100)
		display := presentation.PanelDisplay{TextMaxLines: 1}
		favorite := viewWithTag(cell, rowFavoriteTag)
		pinned := viewWithTag(cell, rowPinnedTag)
		fill := func(row presentation.HistoryRow) {
			t.Helper()
			fillHistoryRow(cell, row, display, false, false, "", 0, false)
		}

		fill(presentation.HistoryRow{Kind: "text", Title: "clip", Detail: "Text · now", Favorite: true})
		if send[bool](favorite, sel("isHidden")) {
			t.Error("favorite badge hidden on a favorite row")
		}
		if !send[bool](pinned, sel("isHidden")) {
			t.Error("pinned badge visible on a favorite-only row")
		}
		if layout := rowLayoutFor(cell); layout == nil || !layout.showFavorite || layout.showPinned {
			t.Errorf("layout flags = %+v", layout)
		}
		if got := send[CGRect](favorite, sel("frame")); got != (CGRect{
			Origin: CGPoint{X: 382, Y: 33}, Size: CGSize{Width: 12, Height: 12},
		}) {
			t.Errorf("favorite frame = %+v", got)
		}
		if got := send[CGRect](viewWithTag(cell, rowDetailTag), sel("frame")); got.Size.Width != 322 {
			t.Errorf("detail width with one badge = %.1f, want 322", got.Size.Width)
		}

		fill(presentation.HistoryRow{Kind: "text", Title: "clip", Detail: "Text · now", Pinned: true})
		if !send[bool](favorite, sel("isHidden")) {
			t.Error("favorite badge visible on a pinned-only row")
		}
		if send[bool](pinned, sel("isHidden")) {
			t.Error("pinned badge hidden on a pinned row")
		}

		fill(presentation.HistoryRow{Kind: "text", Title: "clip", Detail: "Text · now"})
		if !send[bool](favorite, sel("isHidden")) || !send[bool](pinned, sel("isHidden")) {
			t.Error("badges visible on a plain row")
		}
		if got := send[CGRect](viewWithTag(cell, rowDetailTag), sel("frame")); got.Size.Width != 338 {
			t.Errorf("plain detail width = %.1f, want 338", got.Size.Width)
		}
	})
}
