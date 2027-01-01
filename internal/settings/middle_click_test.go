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
	for _, wake := range []bool{false, true} {
		if _, err := store.Update(map[string]any{
			"clipboard": map[string]any{"window": map[string]any{"middleClick": wake}},
		}); err != nil {
			t.Fatal(err)
		}
		for _, action := range []MiddleClickAction{MiddleClickDisabled, MiddleClickCopy, MiddleClickPaste, MiddleClickPastePlain} {
			if _, err := store.Update(map[string]any{
				"clipboard": map[string]any{"content": map[string]any{"middleClickAction": string(action)}},
			}); err != nil {
				t.Fatal(err)
			}
			reopened, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			cfg := reopened.Snapshot().Clipboard
			if cfg.Window.MiddleClick != wake || cfg.Content.MiddleClickAction != action {
				t.Fatalf("after reopen: wake=%v, action=%v; want %v, %v",
					cfg.Window.MiddleClick, cfg.Content.MiddleClickAction, wake, action)
			}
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
