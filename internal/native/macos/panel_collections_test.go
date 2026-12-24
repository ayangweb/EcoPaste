//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
)

func TestPanelCompactCollectionsNeedsNoCustomGroups(t *testing.T) {
	p := &Panel{compactCategories: true}
	if !p.compactCollections() || p.navVisible() {
		t.Fatalf("compact without groups: compactCollections=%v navVisible=%v", p.compactCollections(), p.navVisible())
	}
	p.groups = []presentation.GroupOption{{ID: "g-work", Name: "Work"}}
	if p.compactCollections() || !p.navVisible() {
		t.Fatalf("compact with groups: compactCollections=%v navVisible=%v", p.compactCollections(), p.navVisible())
	}
	p.compactCategories = false
	if p.compactCollections() || !p.navVisible() {
		t.Fatalf("standard layout: compactCollections=%v navVisible=%v", p.compactCollections(), p.navVisible())
	}
}

func TestLayoutHeaderCompactCollectionsFitBeforeClear(t *testing.T) {
	const width, height = 420.0, 560.0
	standard := layoutHeader(width, height)
	if standard.showCollection {
		t.Fatal("standard header unexpectedly shows collection buttons")
	}
	compact := layoutHeaderFor(width, height, true)
	if !compact.showCollection {
		t.Fatal("compact header hides collection buttons")
	}
	if got, want := compact.favoriteX, compact.clearX-panelIconGap-panelIconSize; got != want {
		t.Errorf("favorite x = %v, want %v", got, want)
	}
	if got, want := compact.allX, compact.favoriteX-panelIconGap-panelIconSize; got != want {
		t.Errorf("all x = %v, want %v", got, want)
	}
	if got, want := compact.searchWidth, compact.allX-panelHeaderSearchMargin-panelToolbarGap; got != want {
		t.Errorf("compact search width = %v, want %v", got, want)
	}
	if compact.searchWidth < 150 {
		t.Errorf("compact search width = %v, too narrow", compact.searchWidth)
	}
	if compact.searchWidth >= standard.searchWidth {
		t.Errorf("compact search width %v did not shrink from %v", compact.searchWidth, standard.searchWidth)
	}
	// The right-hand toolbar keeps its standard geometry.
	if compact.clearX != standard.clearX || compact.filterX != standard.filterX ||
		compact.settingsX != standard.settingsX || compact.pinX != standard.pinX {
		t.Errorf("compact toolbar moved: %+v vs %+v", compact, standard)
	}
}
