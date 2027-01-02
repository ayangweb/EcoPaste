package settings

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowDefaultPinnedDefaultsAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if store.Snapshot().Clipboard.Window.DefaultPinned {
		t.Fatal("clipboard window is pinned by default")
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{
			"window": map[string]any{"position": string(PositionRemember), "clearFiltersOnOpen": true},
		},
	}); err != nil {
		t.Fatal(err)
	}
	for _, pinned := range []bool{true, false} {
		if _, err := store.Update(map[string]any{
			"clipboard": map[string]any{"window": map[string]any{"defaultPinned": pinned}},
		}); err != nil {
			t.Fatal(err)
		}
		reopened, err := Open(path)
		if err != nil {
			t.Fatal(err)
		}
		window := reopened.Snapshot().Clipboard.Window
		if window.DefaultPinned != pinned || window.Position != PositionRemember || !window.ClearFiltersOnOpen {
			t.Fatalf("reopened window = %+v, want defaultPinned=%v with other window settings retained", window, pinned)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var saved struct {
			Clipboard struct {
				Window map[string]json.RawMessage `json:"window"`
			} `json:"clipboard"`
		}
		if err := json.Unmarshal(data, &saved); err != nil {
			t.Fatal(err)
		}
		want, _ := json.Marshal(pinned)
		if !bytes.Equal(saved.Clipboard.Window["defaultPinned"], want) {
			t.Fatalf("saved defaultPinned = %s, want %s", saved.Clipboard.Window["defaultPinned"], want)
		}
	}
}

func TestWindowDefaultPinnedRejectsInvalidTypes(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(map[string]any{
		"clipboard": map[string]any{"window": map[string]any{"defaultPinned": true}},
	}); err != nil {
		t.Fatal(err)
	}
	before := store.Snapshot()
	beforeData, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []any{"true", 1, []bool{true}, map[string]any{"enabled": true}} {
		if _, err := store.Update(map[string]any{
			"clipboard": map[string]any{"window": map[string]any{"defaultPinned": value}},
		}); err == nil {
			t.Fatalf("accepted invalid defaultPinned value %v", value)
		}
		if store.Snapshot() != before {
			t.Fatal("invalid defaultPinned patch changed settings")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(data, beforeData) {
			t.Fatal("invalid defaultPinned patch changed the settings file")
		}
	}
}
