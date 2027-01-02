package settings

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestCollectionShortcutsAreFixedIndependentAndPersisted(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, action := range []shortcut.Action{shortcut.PreviousCollection, shortcut.NextCollection} {
		setting := ShortcutPath(shortcut.ScopeWindow, action, false)
		if _, err := BuildShortcutChange(store.Snapshot(), setting, "Alt+G"); !errors.Is(err, shortcut.ErrNotCustomizable) {
			t.Fatalf("editing %s: %v", action, err)
		}
		if _, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.copy", shortcut.DefaultKeys(action)); !errors.Is(err, shortcut.ErrConflict) {
			t.Fatalf("reserving %s: %v", action, err)
		}
	}
	change, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.previousCollection.enabled", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(change.Patch); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	window := reopened.Snapshot().Shortcuts.Window
	if window.PreviousCollection.Enabled || !window.NextCollection.Enabled || window.PreviousCollection.Keys != "ArrowLeft" || window.NextCollection.Keys != "ArrowRight" {
		t.Fatalf("reloaded collection bindings: %+v / %+v", window.PreviousCollection, window.NextCollection)
	}
	if _, err := reopened.Reset(); err != nil {
		t.Fatal(err)
	}
	if !reopened.Snapshot().Shortcuts.Window.PreviousCollection.Enabled {
		t.Fatal("reset did not restore the default collection binding")
	}
}
