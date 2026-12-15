package app

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/presentation"
	"github.com/ayangweb/EcoPaste/internal/settings"
)

func openBehaviorWith(t *testing.T, window map[string]any) presentation.HistoryOpenBehavior {
	t.Helper()
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if window != nil {
		if _, err := store.Update(map[string]any{
			"clipboard": map[string]any{"window": window},
		}); err != nil {
			t.Fatal(err)
		}
	}
	return (&historyModel{store: store}).OpenBehavior()
}

func TestOpenBehaviorDefaults(t *testing.T) {
	behavior := openBehaviorWith(t, nil)
	if behavior.ScrollTop || behavior.Filter != "preserve" || behavior.GroupID != "preserve" {
		t.Errorf("behavior = %+v", behavior)
	}
}

func TestOpenBehaviorClearsFiltersWhenEnabled(t *testing.T) {
	behavior := openBehaviorWith(t, map[string]any{"clearFiltersOnOpen": true})
	if !behavior.ScrollTop || behavior.Filter != "" || behavior.GroupID != "" || !behavior.ResetsView() {
		t.Errorf("behavior = %+v", behavior)
	}
}

func TestOpenBehaviorEnablesScrollTop(t *testing.T) {
	behavior := openBehaviorWith(t, map[string]any{"scrollToTopOnOpen": true})
	if !behavior.ScrollTop || behavior.Filter != "preserve" || behavior.GroupID != "preserve" {
		t.Errorf("behavior = %+v", behavior)
	}
}
