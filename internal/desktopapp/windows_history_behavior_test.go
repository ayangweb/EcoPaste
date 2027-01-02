//go:build windows

package desktopapp

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func newBehaviorHistory(t *testing.T) *windowsHistory {
	t.Helper()
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	return &windowsHistory{store: store}
}

func TestWindowsPanelOptionsFollowAutoPasteMode(t *testing.T) {
	cases := []struct {
		mode     settings.AutoPaste
		behavior presentation.PanelBehavior
	}{
		{settings.AutoPasteDisabled, presentation.PanelBehavior{MiddleClickAction: settings.MiddleClickDisabled}},
		{settings.AutoPasteSingleClickPaste, presentation.PanelBehavior{SingleClick: true, Paste: true, MiddleClickAction: settings.MiddleClickDisabled}},
		{settings.AutoPasteSingleClickCopy, presentation.PanelBehavior{SingleClick: true, MiddleClickAction: settings.MiddleClickDisabled}},
		{settings.AutoPasteDoubleClickPaste, presentation.PanelBehavior{DoubleClick: true, Paste: true, MiddleClickAction: settings.MiddleClickDisabled}},
		{settings.AutoPasteDoubleClickCopy, presentation.PanelBehavior{DoubleClick: true, MiddleClickAction: settings.MiddleClickDisabled}},
	}
	for _, tc := range cases {
		history := newBehaviorHistory(t)
		if _, err := history.store.Update(map[string]any{
			"clipboard": map[string]any{"content": map[string]any{"autoPaste": string(tc.mode)}},
		}); err != nil {
			t.Fatal(err)
		}
		if got := history.PanelOptions().Behavior; got != tc.behavior {
			t.Errorf("mode %s behavior = %+v, want %+v", tc.mode, got, tc.behavior)
		}
	}
}

func TestWindowsPanelOptionsFollowDisplayDensity(t *testing.T) {
	cases := []struct {
		density settings.Density
		display presentation.PanelDisplay
	}{
		{settings.DensityCompact, presentation.PanelDisplay{TextMaxLines: 1, ImageMaxHeight: 40, FileMaxCount: 2, NoteDisplay: settings.NoteDisplayHover}},
		{settings.DensityStandard, presentation.PanelDisplay{TextMaxLines: 3, ImageMaxHeight: 64, FileMaxCount: 3, NoteDisplay: settings.NoteDisplayHover}},
		{settings.DensityComfortable, presentation.PanelDisplay{TextMaxLines: 5, ImageMaxHeight: 100, FileMaxCount: 4, NoteDisplay: settings.NoteDisplayHover}},
	}
	for _, tc := range cases {
		history := newBehaviorHistory(t)
		if _, err := history.store.Update(map[string]any{
			"clipboard": map[string]any{"display": map[string]any{"density": string(tc.density)}},
		}); err != nil {
			t.Fatal(err)
		}
		if got := history.PanelOptions().Display; got != tc.display {
			t.Errorf("density %s display = %+v, want %+v", tc.density, got, tc.display)
		}
	}
}

func TestWindowsOpenBehaviorFollowsWindowSettings(t *testing.T) {
	history := newBehaviorHistory(t)
	if got := history.OpenBehavior(); got != (presentation.HistoryOpenBehavior{Filter: "preserve", GroupID: "preserve"}) {
		t.Fatalf("default open behavior = %+v", got)
	}

	if _, err := history.store.Update(map[string]any{
		"clipboard": map[string]any{"window": map[string]any{"scrollToTopOnOpen": true}},
	}); err != nil {
		t.Fatal(err)
	}
	if got := history.OpenBehavior(); got != (presentation.HistoryOpenBehavior{ScrollTop: true, Filter: "preserve", GroupID: "preserve"}) {
		t.Fatalf("scroll-top open behavior = %+v", got)
	}

	if _, err := history.store.Update(map[string]any{
		"clipboard": map[string]any{"window": map[string]any{"clearFiltersOnOpen": true}},
	}); err != nil {
		t.Fatal(err)
	}
	if got := history.OpenBehavior(); got != (presentation.HistoryOpenBehavior{ScrollTop: true}) {
		t.Fatalf("clear-filters open behavior = %+v", got)
	}
	for _, pinned := range []bool{true, false} {
		if _, err := history.store.Update(map[string]any{
			"clipboard": map[string]any{"window": map[string]any{"defaultPinned": pinned}},
		}); err != nil {
			t.Fatal(err)
		}
		if got := history.OpenBehavior(); got != (presentation.HistoryOpenBehavior{DefaultPinned: pinned, ScrollTop: true}) {
			t.Fatalf("default-pinned open behavior = %+v", got)
		}
	}
}
