package settings

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestCollectionShortcutsAreCustomizableAndPersisted(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.copy", "ArrowLeft"); !errors.Is(err, shortcut.ErrConflict) {
		t.Fatalf("reserving default previous collection: %v", err)
	}
	previous, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.previousCollection", "Control+PageUp")
	if err != nil {
		t.Fatalf("customize previous collection: %v", err)
	}
	if previous.Next.Window.PreviousCollection != (ShortcutBinding{Enabled: true, Keys: "Control+PageUp"}) {
		t.Fatalf("custom previous collection = %+v", previous.Next.Window.PreviousCollection)
	}
	if _, err := store.Update(previous.Patch); err != nil {
		t.Fatal(err)
	}
	next, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.nextCollection", "D")
	if err != nil {
		t.Fatalf("customize next collection: %v", err)
	}
	if next.Next.Window.NextCollection != (ShortcutBinding{Enabled: true, Keys: "D"}) {
		t.Fatalf("custom next collection = %+v", next.Next.Window.NextCollection)
	}
	if _, err := store.Update(next.Patch); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.previousCollection", "D"); !errors.Is(err, shortcut.ErrConflict) {
		t.Fatalf("duplicate collection shortcut error = %v, want ErrConflict", err)
	}
	if _, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.nextCollection", "PageUp"); !errors.Is(err, shortcut.ErrConflict) {
		t.Fatalf("fixed page key conflict error = %v, want ErrConflict", err)
	}
	disable, err := BuildShortcutChange(store.Snapshot(), "shortcuts.window.nextCollection.enabled", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Update(disable.Patch); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	window := reopened.Snapshot().Shortcuts.Window
	if !window.PreviousCollection.Enabled || window.PreviousCollection.Keys != "Control+PageUp" ||
		window.NextCollection.Enabled || window.NextCollection.Keys != "D" {
		t.Fatalf("reloaded collection bindings: %+v / %+v", window.PreviousCollection, window.NextCollection)
	}
	if _, err := reopened.Reset(); err != nil {
		t.Fatal(err)
	}
	window = reopened.Snapshot().Shortcuts.Window
	if !window.PreviousCollection.Enabled || window.PreviousCollection.Keys != "ArrowLeft" ||
		!window.NextCollection.Enabled || window.NextCollection.Keys != "ArrowRight" {
		t.Fatal("reset did not restore the default collection bindings")
	}
}

func TestNavigationShortcutCustomizationFreesReplacedDefaults(t *testing.T) {
	current := Default()
	for _, tc := range []struct {
		path string
		keys string
	}{
		{"shortcuts.window.moveUp", "K"},
		{"shortcuts.window.moveDown", "J"},
		{"shortcuts.window.previousCollection", "H"},
		{"shortcuts.window.nextCollection", "L"},
	} {
		change, err := BuildShortcutChange(current, tc.path, tc.keys)
		if err != nil {
			t.Fatalf("%s = %s: %v", tc.path, tc.keys, err)
		}
		current.Shortcuts = change.Next
	}
	window := current.Shortcuts.Window
	if window.MoveUp.Keys != "K" || window.MoveDown.Keys != "J" ||
		window.PreviousCollection.Keys != "H" || window.NextCollection.Keys != "L" {
		t.Fatalf("custom navigation bindings = %+v", window)
	}
	// The replaced arrow defaults are no longer reserved, while the new
	// single-letter bindings are.
	if change, err := BuildShortcutChange(current, "shortcuts.window.copy", "ArrowUp"); err != nil {
		t.Fatalf("reuse freed arrow key: %v", err)
	} else if change.Next.Window.Copy.Keys != "ArrowUp" {
		t.Fatalf("reused arrow copy = %+v", change.Next.Window.Copy)
	}
	if _, err := BuildShortcutChange(current, "shortcuts.window.copy", "K"); !errors.Is(err, shortcut.ErrConflict) {
		t.Fatalf("new letter conflict error = %v, want ErrConflict", err)
	}
	// Fixed Shift+Arrow range-selection gestures stay reserved even after the
	// navigation actions move to other keys, and cannot bind to themselves.
	for _, path := range []string{"shortcuts.window.copy", "shortcuts.window.moveUp", "shortcuts.window.moveDown"} {
		for _, value := range []string{"Shift+ArrowUp", "Shift+ArrowDown"} {
			if _, err := BuildShortcutChange(current, path, value); !errors.Is(err, shortcut.ErrConflict) {
				t.Errorf("%s = %s error = %v, want ErrConflict", path, value, err)
			}
		}
	}
	for _, value := range []string{"Home", "End", "PageUp", "PageDown", shortcut.Primary("ArrowDown")} {
		if _, err := BuildShortcutChange(current, "shortcuts.window.copy", value); !errors.Is(err, shortcut.ErrConflict) {
			t.Errorf("fixed navigation key %q error = %v, want ErrConflict", value, err)
		}
	}
	if _, err := BuildShortcutChange(current, "shortcuts.openClipboard", "K"); !errors.Is(err, shortcut.ErrMissingModifier) {
		t.Fatalf("bare letter global shortcut error = %v, want ErrMissingModifier", err)
	}
}
