//go:build darwin

package macos

import (
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ebitengine/purego/objc"
)

func TestPanelCollectionArrowsCycleAndRevealWithoutChangingSearchOrCategory(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.SetProp("groups", overflowingNavGroups)
		p.SetProp("filter", "text")
		p.SetProp("query", "synthetic query")
		for index := range len(overflowingNavGroups) + 2 {
			if !f.key(keyRightArrow, functionModifier|numericPadModifier) {
				t.Fatal("list right arrow was not handled")
			}
			wantGroup, wantFavorite := "", index == 0
			if index > 0 && index <= len(overflowingNavGroups) {
				wantGroup = overflowingNavGroups[index-1].ID
			}
			if p.groupID != wantGroup || p.favoriteOnly != wantFavorite {
				t.Fatalf("step %d selected (%q, %v), want (%q, %v)", index, p.groupID, p.favoriteOnly, wantGroup, wantFavorite)
			}
			if p.query != "synthetic query" || p.filterValue != "text" || p.selectionIntent != selectionFirst {
				t.Error("collection navigation changed query/category or did not reset row selection")
			}
			if p.nav != nil {
				for i, item := range p.nav.items {
					if p.nav.isSelected(item) {
						assertNavCapsuleVisible(t, p.nav, p.nav.capsules[i])
					}
				}
			}
		}
		if !f.key(keyLeftArrow, 0) || p.groupID != "g6" {
			t.Error("left arrow did not wrap from All to the last group")
		}
		p.shortcuts.PreviousCollectionEnabled = false
		if !f.key(keyLeftArrow, 0) || p.groupID != "g6" {
			t.Error("disabled left arrow changed collection")
		}
		for _, flags := range []uint64{shiftModifier, commandModifier, alternateModifier, controlModifier} {
			if f.key(keyRightArrow, flags) || p.groupID != "g6" {
				t.Errorf("modified right arrow %#x changed collection or was swallowed", flags)
			}
		}
	})
}

func TestPanelCollectionArrowsYieldToSearchCompositionAndPreview(t *testing.T) {
	withInteractionPanel(t, func(f *interactionFixture) {
		p := f.panel
		p.SetProp("groups", overflowingNavGroups)
		for _, query := range []string{"", "synthetic query"} {
			p.SetProp("query", query)
			p.focusSearch()
			for _, key := range []uint16{keyLeftArrow, keyRightArrow} {
				if f.key(key, 0) {
					t.Errorf("search %q lost arrow %d", query, key)
				}
			}
		}
		f.focus(t, p.table)
		p.setPreview(presentation.PreviewContent{Active: true, Text: "Synthetic preview"})
		f.focus(t, p.previewText)
		f.events = nil
		for _, key := range []uint16{keyLeftArrow, keyRightArrow} {
			if p.handlePanelKeyEvent(interactionKeyEvent(send[objc.ID](p.previewText, sel("window")), key, 0, false)) {
				t.Error("preview text lost its arrow")
			}
		}
		if p.groupID != "" || p.favoriteOnly {
			t.Error("text editing changed the active collection")
		}
		assertInteractionEvents(t, f)
	})
}
