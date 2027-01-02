package settings

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/ayangweb/EcoPaste/internal/shortcut"
)

func TestShiftOnlyShortcutsPersistAcrossScopesAndSwitches(t *testing.T) {
	path := filepath.Join(t.TempDir(), FileName)
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []struct {
		path  string
		value any
	}{
		{"shortcuts.openClipboard", " shift + space "},
		{"shortcuts.openPreference", "shift+enter"},
		{"shortcuts.window.copy", "shift+c"},
		{"shortcuts.window.paste", "shift+space"},
		{"shortcuts.openClipboard.enabled", false},
		{"shortcuts.window.copy.enabled", false},
	} {
		change, err := BuildShortcutChange(store.Snapshot(), edit.path, edit.value)
		if err != nil {
			t.Fatalf("BuildShortcutChange(%s): %v", edit.path, err)
		}
		if _, err := store.Update(change.Patch); err != nil {
			t.Fatalf("persist %s: %v", edit.path, err)
		}
	}
	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		action shortcut.Action
		want   ShortcutBinding
	}{
		{shortcut.OpenClipboard, ShortcutBinding{Keys: "Shift+Space"}},
		{shortcut.OpenPreference, ShortcutBinding{Enabled: true, Keys: "Shift+Enter"}},
		{shortcut.Copy, ShortcutBinding{Keys: "Shift+C"}},
		{shortcut.Paste, ShortcutBinding{Enabled: true, Keys: "Shift+Space"}},
	} {
		if got := reopened.Snapshot().Shortcuts.Binding(test.action); got != test.want {
			t.Errorf("persisted %s = %+v, want %+v", test.action, got, test.want)
		}
	}
	for _, action := range []shortcut.Action{shortcut.OpenClipboard, shortcut.Copy} {
		definition, _ := shortcut.DefinitionFor(action)
		change, err := BuildShortcutChange(reopened.Snapshot(), ShortcutPath(definition.Scope, action, true), true)
		if err != nil {
			t.Fatalf("re-enable %s: %v", action, err)
		}
		if _, err := reopened.Update(change.Patch); err != nil {
			t.Fatalf("persist re-enabled %s: %v", action, err)
		}
	}
}

func TestShiftOnlyShortcutsDetectConflictsWithinScope(t *testing.T) {
	current := Default()
	current.Shortcuts.OpenClipboard = ShortcutBinding{Enabled: true, Keys: "Shift+Space"}
	current.Shortcuts.Window.Copy = ShortcutBinding{Enabled: true, Keys: "Shift+C"}
	for _, test := range []struct {
		path string
		keys string
	}{
		{"shortcuts.openPreference", "shift+space"},
		{"shortcuts.window.paste", "shift+c"},
	} {
		if _, err := BuildShortcutChange(current, test.path, test.keys); !errors.Is(err, shortcut.ErrConflict) {
			t.Errorf("%s conflict = %v, want ErrConflict", test.path, err)
		}
	}
	if _, err := BuildShortcutChange(current, "shortcuts.window.paste", "Shift+Space"); err != nil {
		t.Errorf("same combination in a different scope: %v", err)
	}
}

func TestShiftRangeSelectionCannotBeAssignedToAnotherWindowAction(t *testing.T) {
	for _, key := range []string{"Shift+ArrowUp", "Shift+ArrowDown"} {
		for _, enabled := range []bool{true, false} {
			current := Default()
			current.Shortcuts.Window.MoveUp.Enabled = enabled
			current.Shortcuts.Window.MoveDown.Enabled = enabled
			if _, err := BuildShortcutChange(current, "shortcuts.window.copy", key); !errors.Is(err, shortcut.ErrConflict) {
				t.Errorf("assign %s (navigation enabled %t) error = %v, want ErrConflict", key, enabled, err)
			}
			if _, err := BuildShortcutChange(current, "shortcuts.openClipboard", key); err != nil {
				t.Errorf("global assignment of %s: %v", key, err)
			}
		}
	}
}
