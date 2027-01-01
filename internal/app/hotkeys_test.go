package app

import (
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/settings"
)

func TestHotKeySetHonorsClearedShortcuts(t *testing.T) {
	store, err := settings.Open(filepath.Join(t.TempDir(), settings.FileName))
	if err != nil {
		t.Fatal(err)
	}
	keys := newHotKeySet(nil, store)
	if keys.openClipboard != "alt+c" || keys.openPreference != "alt+x" || keys.pastePlain != "" {
		t.Fatalf("defaults = %q, %q, %q", keys.openClipboard, keys.openPreference, keys.pastePlain)
	}

	if _, err := store.Update(map[string]any{
		"shortcuts": map[string]any{"pastePlain": map[string]any{"enabled": true}},
	}); err != nil {
		t.Fatal(err)
	}
	keys.applyStored()
	if keys.pastePlain != "alt+shift+v" {
		t.Fatalf("enabled paste plain = %q, want alt+shift+v", keys.pastePlain)
	}
	if _, err := store.Update(map[string]any{
		"shortcuts": map[string]any{"pastePlain": map[string]any{"enabled": false}},
	}); err != nil {
		t.Fatal(err)
	}
	keys.applyStored()
	if keys.pastePlain != "" {
		t.Fatalf("disabled paste plain still bound = %q", keys.pastePlain)
	}

	if _, err := store.Update(map[string]any{
		"shortcuts": map[string]any{"openClipboard": ""},
	}); err != nil {
		t.Fatal(err)
	}
	keys.applyStored()
	if keys.openClipboard != "" || keys.openPreference != "alt+x" {
		t.Fatalf("after clearing clipboard = %q, %q", keys.openClipboard, keys.openPreference)
	}

	if _, err := store.Update(map[string]any{
		"shortcuts": map[string]any{"openPreference": ""},
	}); err != nil {
		t.Fatal(err)
	}
	keys.applyStored()
	if keys.openClipboard != "" || keys.openPreference != "" {
		t.Fatalf("after clearing both = %q, %q", keys.openClipboard, keys.openPreference)
	}

	if _, err := store.Update(map[string]any{
		"shortcuts": map[string]any{"openPreference": "Alt+C"},
	}); err != nil {
		t.Fatal(err)
	}
	keys.applyStored()
	if keys.openClipboard != "" || keys.openPreference != "alt+c" {
		t.Fatalf("after reassigning = %q, %q", keys.openClipboard, keys.openPreference)
	}

	if _, err := store.Update(map[string]any{
		"shortcuts": map[string]any{"openPreference": map[string]any{"enabled": false}},
	}); err != nil {
		t.Fatal(err)
	}
	keys.applyStored()
	if keys.openClipboard != "" || keys.openPreference != "" {
		t.Fatalf("disabled shortcut still bound = %q, %q", keys.openClipboard, keys.openPreference)
	}
	if got := store.Snapshot().Shortcuts.OpenPreference; got.Enabled || got.Keys != "Alt+C" {
		t.Fatalf("disabled shortcut = %+v, want retained key", got)
	}
}
