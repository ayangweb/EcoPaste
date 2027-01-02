//go:build linux

package desktopapp

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestLinuxOpenBehaviorFollowsDefaultPinnedSetting(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	history := &linuxHistory{store: store}
	for _, clear := range []bool{false, true} {
		for _, pinned := range []bool{true, false} {
			if _, err := store.Update(map[string]any{
				"clipboard": map[string]any{"window": map[string]any{"defaultPinned": pinned, "clearFiltersOnOpen": clear}},
			}); err != nil {
				t.Fatal(err)
			}
			if got := history.OpenBehavior(); got.DefaultPinned != pinned || got.ResetsView() != clear {
				t.Fatalf("open behavior=%+v, want defaultPinned=%v clearFilters=%v", got, pinned, clear)
			}
		}
	}
}
