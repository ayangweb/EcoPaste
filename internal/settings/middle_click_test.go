package settings

import (
	"path/filepath"
	"testing"
)

func TestMiddleClickSettingsPersistIndependently(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg := store.Snapshot().Clipboard; cfg.Window.MiddleClick || cfg.Content.MiddleClickAction != MiddleClickDisabled {
		t.Fatal("middle-click actions should be disabled by default")
	}
	for _, change := range []struct {
		group, field string
		value        any
		wake         bool
		action       MiddleClickAction
	}{
		{"content", "middleClickAction", string(MiddleClickPastePlain), false, MiddleClickPastePlain},
		{"window", "middleClick", true, true, MiddleClickPastePlain},
		{"content", "middleClickAction", string(MiddleClickDisabled), true, MiddleClickDisabled},
		{"window", "middleClick", false, false, MiddleClickDisabled},
	} {
		if _, err := store.Update(map[string]any{
			"clipboard": map[string]any{change.group: map[string]any{change.field: change.value}},
		}); err != nil {
			t.Fatal(err)
		}
		reopened, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		cfg := reopened.Snapshot().Clipboard
		if cfg.Window.MiddleClick != change.wake || cfg.Content.MiddleClickAction != change.action {
			t.Fatalf("after %s.%s=%v: wake=%v, action=%v; want %v, %v",
				change.group, change.field, change.value, cfg.Window.MiddleClick, cfg.Content.MiddleClickAction, change.wake, change.action)
		}
	}
}

func TestMiddleClickSettingsRejectInvalidTypes(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), FileName))
	if err != nil {
		t.Fatal(err)
	}
	before := store.Snapshot()
	for _, field := range []struct {
		group, name string
		invalid     []any
	}{
		{"window", "middleClick", []any{"true", 1, []bool{true}}},
		{"content", "middleClickAction", []any{"unknown", "", true, 1, []string{"pastePlain"}}},
	} {
		for _, value := range field.invalid {
			if _, err := store.Update(map[string]any{
				"clipboard": map[string]any{field.group: map[string]any{field.name: value}},
			}); err == nil {
				t.Fatalf("%s.%s accepted invalid value %v", field.group, field.name, value)
			}
			if store.Snapshot() != before {
				t.Fatal("invalid middle-click patch changed settings")
			}
		}
	}
}
