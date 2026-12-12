package app

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestSearchBehaviorReadsSettings(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	model := &historyModel{store: store}
	if !model.PanelOptions().Behavior.ClearOnHide {
		t.Fatal("clear search should default to enabled")
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{
			"search": map[string]any{"clearOnHide": false},
		},
	}); err != nil {
		t.Fatal(err)
	}
	if model.PanelOptions().Behavior.ClearOnHide {
		t.Fatal("clear search should follow the disabled setting")
	}
}

func TestSearchBehaviorFallsBackToDefaults(t *testing.T) {
	behavior := (&historyModel{}).PanelOptions().Behavior
	if behavior.ClearOnHide != settings.Default().Clipboard.Search.ClearOnHide {
		t.Fatalf("fallback behavior = %+v", behavior)
	}
}
